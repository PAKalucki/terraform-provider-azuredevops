package feed

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/validate"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/feed"
)

func ResourceFeedUpstreamSources() *schema.Resource {
	source := map[string]*schema.Schema{
		"name":     {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringIsNotWhiteSpace},
		"protocol": {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringIsNotWhiteSpace, StateFunc: func(v interface{}) string { return strings.ToLower(v.(string)) }},
		"type":     {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringInSlice([]string{"public", "internal"}, false)},
		"location": {Type: schema.TypeString, Optional: true, ValidateFunc: validate.PublicHTTPS},
	}
	for _, key := range []string{"collection_id", "project_id", "feed_id", "view_id", "service_endpoint_id", "service_endpoint_project_id"} {
		source[key] = &schema.Schema{Type: schema.TypeString, Optional: true, ValidateFunc: validation.IsUUID}
	}
	return &schema.Resource{
		CreateContext: applyUpstreams,
		UpdateContext: applyUpstreams,
		ReadContext:   readUpstreams,
		DeleteContext: schema.NoopContext,
		Importer:      &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
		Schema: map[string]*schema.Schema{
			"project_id": {Type: schema.TypeString, Optional: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"feed_id":    {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"source":     {Type: schema.TypeList, Optional: true, Elem: &schema.Resource{Schema: source}},
			"clear":      {Type: schema.TypeBool, Optional: true, Default: false},
			"source_ids": {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}},
		},
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
			if d.NewValueKnown("clear") && d.GetRawConfig().IsWhollyKnown() {
				if _, err := desiredUpstreams(d, nil); err != nil {
					return err
				}
			}
			if d.HasChange("source") {
				return d.SetNewComputed("source_ids")
			}
			return nil
		},
	}
}

func upstreamScope(id string) (feed.GetFeedArgs, error) {
	project, feedID, scoped := strings.Cut(id, "/")
	if !scoped {
		feedID = project
	}
	a := feed.GetFeedArgs{FeedId: &feedID}
	if scoped {
		a.Project = &project
	}
	if uuid.Validate(feedID) != nil || feedID == uuid.Nil.String() || scoped && (uuid.Validate(project) != nil || project == uuid.Nil.String()) {
		return a, fmt.Errorf("expected feed_id or project_id/feed_id")
	}
	return a, nil
}

func upstreamFields(s *feed.UpstreamSource) map[string]**uuid.UUID {
	return map[string]**uuid.UUID{
		"collection_id": &s.InternalUpstreamCollectionId, "project_id": &s.InternalUpstreamProjectId,
		"feed_id": &s.InternalUpstreamFeedId, "view_id": &s.InternalUpstreamViewId,
		"service_endpoint_id": &s.ServiceEndpointId, "service_endpoint_project_id": &s.ServiceEndpointProjectId,
	}
}

func sourceValues(s feed.UpstreamSource) (map[string]interface{}, error) {
	if s.Name == nil || *s.Name == "" || s.Protocol == nil || s.UpstreamSourceType == nil {
		return nil, fmt.Errorf("incomplete upstream source")
	}
	v := map[string]interface{}{"name": *s.Name, "protocol": strings.ToLower(*s.Protocol), "type": string(*s.UpstreamSourceType)}
	for key, ptr := range upstreamFields(&s) {
		if *ptr != nil {
			v[key] = (*ptr).String()
		}
	}
	switch *s.UpstreamSourceType {
	case feed.UpstreamSourceTypeValues.Public:
		if s.Location == nil || !validate.PublicHTTPSURL(*s.Location) {
			return nil, fmt.Errorf("unsupported or potentially confidential upstream URL, use service endpoint IDs for credentials")
		}
		v["location"] = *s.Location
	case feed.UpstreamSourceTypeValues.Internal:
		if s.InternalUpstreamCollectionId == nil || s.InternalUpstreamFeedId == nil || s.InternalUpstreamViewId == nil {
			return nil, fmt.Errorf("internal upstream requires collection_id, feed_id and view_id")
		}
	default:
		return nil, fmt.Errorf("unsupported upstream type")
	}
	return v, nil
}

func desiredUpstreams(d interface{ Get(string) interface{} }, existing []feed.UpstreamSource) ([]feed.UpstreamSource, error) {
	rows := d.Get("source").([]interface{})
	if d.Get("clear").(bool) == (len(rows) > 0) {
		return nil, fmt.Errorf("provide source blocks or set clear = true")
	}
	prior := make(map[string]feed.UpstreamSource, len(existing))
	for _, old := range existing {
		if old.Name == nil || old.Id == nil || *old.Id == uuid.Nil {
			return nil, fmt.Errorf("incomplete upstream identity")
		}
		if _, found := prior[*old.Name]; found {
			return nil, fmt.Errorf("ambiguous upstream name")
		}
		prior[*old.Name] = old
	}
	sources := make([]feed.UpstreamSource, 0, len(rows))
	names := map[string]bool{}
	for _, row := range rows {
		v, ok := row.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("empty upstream source")
		}
		name, _ := v["name"].(string)
		protocol, _ := v["protocol"].(string)
		sourceType, _ := v["type"].(string)
		if name == "" || protocol == "" || sourceType == "" {
			return nil, fmt.Errorf("each upstream requires a name, protocol and type")
		}
		key := strings.ToLower(name)
		if names[key] {
			return nil, fmt.Errorf("upstream source names must be unique")
		}
		names[key] = true
		kind := feed.UpstreamSourceType(sourceType)
		s := feed.UpstreamSource{Name: &name, Protocol: converter.String(strings.ToLower(protocol)), UpstreamSourceType: &kind}
		if loc, _ := v["location"].(string); loc != "" {
			s.Location = &loc
		}
		for field, ptr := range upstreamFields(&s) {
			if raw, ok := v[field].(string); ok && raw != "" {
				id, e := uuid.Parse(raw)
				if e != nil || id == uuid.Nil {
					return nil, fmt.Errorf("invalid %s", field)
				}
				*ptr = &id
			}
		}
		if (s.ServiceEndpointId == nil) != (s.ServiceEndpointProjectId == nil) {
			return nil, fmt.Errorf("supply both service endpoint IDs together")
		}
		if kind == "public" && (s.InternalUpstreamCollectionId != nil || s.InternalUpstreamProjectId != nil || s.InternalUpstreamFeedId != nil || s.InternalUpstreamViewId != nil) || kind == "internal" && s.Location != nil {
			return nil, fmt.Errorf("use location for public sources and feed identifiers for internal sources")
		}
		fields, err := sourceValues(s)
		if err != nil {
			return nil, err
		}
		// IDs follow sources when the list is reordered. A new endpoint or
		// location must never inherit the ID at its former list position.
		if old, found := prior[name]; found {
			prev, e := sourceValues(old)
			if e != nil {
				return nil, e
			}
			if reflect.DeepEqual(prev, fields) {
				s.Id = old.Id
			}
		}
		sources = append(sources, s)
	}
	return sources, nil
}

func fetchUpstreams(ctx context.Context, api feed.Client, a feed.GetFeedArgs) ([]feed.UpstreamSource, error) {
	f, err := api.GetFeed(ctx, a)
	if err != nil {
		return nil, err
	}
	if f == nil || f.Id == nil || !strings.EqualFold(*a.FeedId, f.Id.String()) || f.UpstreamSources == nil {
		return nil, fmt.Errorf("missing feed identity or upstream sources")
	}
	if a.Project == nil && f.Project != nil || a.Project != nil && (f.Project == nil || f.Project.Id == nil || !strings.EqualFold(*a.Project, f.Project.Id.String())) {
		return nil, fmt.Errorf("feed project scope mismatch")
	}
	return *f.UpstreamSources, nil
}

func flattenSources(sources []feed.UpstreamSource) ([]interface{}, map[string]string, error) {
	rows := make([]interface{}, 0, len(sources))
	ids := map[string]string{}
	for _, source := range sources {
		v, err := sourceValues(source)
		if err != nil {
			return nil, nil, err
		}
		if source.Id == nil || *source.Id == uuid.Nil || ids[*source.Name] != "" {
			return nil, nil, fmt.Errorf("missing source ID or duplicate upstream name")
		}
		ids[*source.Name] = source.Id.String()
		rows = append(rows, v)
	}
	return rows, ids, nil
}

func readUpstreams(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	a, err := upstreamScope(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	sources, err := fetchUpstreams(ctx, m.(*client.AggregatedClient).FeedClient, a)
	if utils.ResponseWasNotFound(err) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return diag.Errorf("cannot read upstreams, check feed identity, project and permissions")
	}
	rows, ids, err := flattenSources(sources)
	if err != nil {
		return diag.FromErr(err)
	}
	d.Set("feed_id", *a.FeedId)
	if a.Project != nil {
		d.Set("project_id", *a.Project)
	}
	d.Set("clear", len(rows) == 0)
	if err = d.Set("source", rows); err != nil {
		return diag.FromErr(err)
	}
	if err = d.Set("source_ids", ids); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func applyUpstreams(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).FeedClient
	id := d.Get("feed_id").(string)
	if project, ok := d.GetOk("project_id"); ok {
		id = project.(string) + "/" + id
	}
	a, err := upstreamScope(id)
	if err != nil {
		return diag.FromErr(err)
	}
	existing, err := fetchUpstreams(ctx, api, a)
	if err != nil {
		return diag.Errorf("cannot verify feed and upstreams before update")
	}
	desired, err := desiredUpstreams(d, existing)
	if err != nil {
		return diag.FromErr(err)
	}
	patch := &feed.FeedUpdate{UpstreamSources: &desired}
	if len(desired) > 0 {
		patch.UpstreamEnabled = converter.Bool(true)
	}
	_, err = api.UpdateFeed(ctx, feed.UpdateFeedArgs{Project: a.Project, FeedId: a.FeedId, Feed: patch})
	if err != nil {
		return diag.Errorf("updating upstreams failed, check protocols, locations, feed views and permissions")
	}
	d.SetId(id)
	err = retry.RetryContext(ctx, 30*time.Second, func() *retry.RetryError {
		found, e := fetchUpstreams(ctx, api, a)
		if e != nil {
			return retry.NonRetryableError(fmt.Errorf("cannot read updated upstreams"))
		}
		rows, ids, e := flattenSources(found)
		if e != nil {
			return retry.NonRetryableError(e)
		}
		stale := retry.RetryableError(fmt.Errorf("ordered upstream sources have not converged"))
		if len(rows) != len(desired) {
			return stale
		}
		for i, s := range desired {
			fields, e := sourceValues(s)
			if e != nil {
				return retry.NonRetryableError(e)
			}
			if !reflect.DeepEqual(fields, rows[i]) {
				return stale
			}
		}
		if e = d.Set("source", rows); e != nil {
			return retry.NonRetryableError(e)
		}
		if e = d.Set("source_ids", ids); e != nil {
			return retry.NonRetryableError(e)
		}
		return nil
	})
	return diag.FromErr(err)
}
