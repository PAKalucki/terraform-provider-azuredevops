package feed

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/feed"
)

func DataFeedPackages() *schema.Resource {
	return &schema.Resource{
		ReadContext: readFeedPackages,
		Schema: map[string]*schema.Schema{
			"feed_id":     {Type: schema.TypeString, Required: true, ValidateFunc: validation.IsUUID},
			"project_id":  {Type: schema.TypeString, Optional: true, ValidateFunc: validation.IsUUID},
			"protocol":    {Type: schema.TypeString, Optional: true, ValidateFunc: validation.StringIsNotWhiteSpace},
			"name":        {Type: schema.TypeString, Optional: true, ValidateFunc: validation.StringIsNotWhiteSpace},
			"latest_only": {Type: schema.TypeBool, Optional: true, Default: false},
			"packages": {Type: schema.TypeList, Computed: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{
				"id":       {Type: schema.TypeString, Computed: true},
				"name":     {Type: schema.TypeString, Computed: true},
				"protocol": {Type: schema.TypeString, Computed: true},
				"versions": {Type: schema.TypeList, Computed: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{
					"id":        {Type: schema.TypeString, Computed: true},
					"version":   {Type: schema.TypeString, Computed: true},
					"is_latest": {Type: schema.TypeBool, Computed: true},
				}}},
			}}},
		},
	}
}

func readFeedPackages(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).FeedClient
	id := d.Get("feed_id").(string)
	project := d.Get("project_id").(string)
	protocol := d.Get("protocol").(string)
	name := d.Get("name").(string)
	latest := d.Get("latest_only").(bool)
	args := feed.GetPackagesArgs{FeedId: &id, Top: converter.Int(100), IncludeUrls: converter.Bool(false), IncludeDescription: converter.Bool(false), IncludeDeleted: converter.Bool(false), IncludeAllVersions: converter.Bool(true)}
	if project != "" {
		args.Project = &project
	}
	if protocol != "" {
		args.ProtocolType = &protocol
	}
	if name != "" {
		args.PackageNameQuery = &name
	}
	seen := map[uuid.UUID]bool{}
	packages := []map[string]interface{}{}
	for skip := 0; ; {
		args.Skip = converter.Int(skip)
		page, err := api.GetPackages(ctx, args)
		if err != nil {
			return diag.Errorf("listing feed packages: %s", err)
		}
		if page == nil {
			return diag.Errorf("missing feed packages response")
		}
		if len(*page) == 0 {
			break
		}
		for _, p := range *page {
			if p.Id == nil || p.Name == nil || p.ProtocolType == nil {
				return diag.Errorf("incomplete package metadata")
			}
			if seen[*p.Id] {
				return diag.Errorf("package repeated across pages, retry after the feed stabilizes")
			}
			seen[*p.Id] = true
			if name != "" && !strings.EqualFold(name, *p.Name) || protocol != "" && !strings.EqualFold(protocol, *p.ProtocolType) {
				continue
			}
			versions := []map[string]interface{}{}
			if p.Versions != nil {
				for _, v := range *p.Versions {
					isLatest := converter.ToBool(v.IsLatest, false)
					if converter.ToBool(v.IsDeleted, false) || latest && !isLatest {
						continue
					}
					if v.Id == nil || v.Version == nil {
						return diag.Errorf("incomplete version metadata for package %s", p.Id)
					}
					versions = append(versions, map[string]interface{}{"id": v.Id.String(), "version": *v.Version, "is_latest": isLatest})
				}
			}
			sortPackageMetadata(versions, "version", "id")
			packages = append(packages, map[string]interface{}{"id": p.Id.String(), "name": *p.Name, "protocol": *p.ProtocolType, "versions": versions})
		}
		skip += len(*page)
	}
	sortPackageMetadata(packages, "protocol", "name", "id")
	if err := d.Set("packages", packages); err != nil {
		return diag.FromErr(err)
	}
	key := fmt.Sprintf("%q/%q/%q/%q/%t", project, id, protocol, name, latest)
	d.SetId(fmt.Sprintf("%x", sha256.Sum256([]byte(key))))
	return nil
}

func sortPackageMetadata(rows []map[string]interface{}, keys ...string) {
	sort.Slice(rows, func(i, j int) bool {
		for _, k := range keys {
			a, b := rows[i][k].(string), rows[j][k].(string)
			if a != b {
				return a < b
			}
		}
		return false
	})
}
