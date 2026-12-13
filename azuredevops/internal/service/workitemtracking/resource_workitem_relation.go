package workitemtracking

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/webapi"
	wit "github.com/microsoft/azure-devops-go-api/azuredevops/v7/workitemtracking"
)

var relationTypes = map[string]string{
	"related":     "System.LinkTypes.Related",
	"successor":   "System.LinkTypes.Dependency-Forward",
	"predecessor": "System.LinkTypes.Dependency-Reverse",
}

func ResourceWorkItemRelation() *schema.Resource {
	return &schema.Resource{
		CreateContext: createWorkItemRelation,
		ReadContext:   readWorkItemRelation,
		DeleteContext: deleteWorkItemRelation,
		Importer:      &schema.ResourceImporter{StateContext: importWorkItemRelation},
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
			if d.NewValueKnown("source_id") && d.NewValueKnown("target_id") && d.Get("source_id") == d.Get("target_id") {
				return fmt.Errorf("a work item cannot be linked to itself")
			}
			return nil
		},
		Schema: map[string]*schema.Schema{
			"project_id":    {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"source_id":     {Type: schema.TypeInt, Required: true, ForceNew: true, ValidateFunc: validation.IntAtLeast(1)},
			"relation_type": {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.StringInSlice([]string{"related", "successor", "predecessor"}, false)},
			"target_id":     {Type: schema.TypeInt, Required: true, ForceNew: true, ValidateFunc: validation.IntAtLeast(1)},
		},
	}
}

type workItemLink struct {
	project string
	source  int
	kind    string
	target  int
}

func (l workItemLink) id() string {
	return fmt.Sprintf("%s/%d/%s/%d", l.project, l.source, l.kind, l.target)
}

func importWorkItemRelation(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	parts := strings.Split(d.Id(), "/")
	if len(parts) != 4 || uuid.Validate(parts[0]) != nil || relationTypes[parts[2]] == "" {
		return nil, fmt.Errorf("expected project_id/source_id/relation_type/target_id")
	}
	source, e1 := strconv.Atoi(parts[1])
	target, e2 := strconv.Atoi(parts[3])
	if e1 != nil || e2 != nil || source < 1 || target < 1 || source == target {
		return nil, fmt.Errorf("expected two distinct positive work item IDs")
	}
	link := workItemLink{parts[0], source, parts[2], target}
	d.SetId(link.id())
	d.Set("project_id", link.project)
	d.Set("source_id", source)
	d.Set("relation_type", link.kind)
	d.Set("target_id", target)
	return []*schema.ResourceData{d}, nil
}

// The index is meaningful only for this revision of the source work item.
// It must never become part of the Terraform ID or be reused after a read.
type linkSnapshot struct {
	workItemLink
	url   string
	rev   int
	index int
}

// Work item IDs are organization-wide. Hosted responses may insert
// the target project GUID even when the submitted URL omitted it.
func matchesWorkItemURL(raw, org string, target int) bool {
	root := strings.TrimRight(org, "/") + "/"
	if len(raw) < len(root) || !strings.EqualFold(raw[:len(root)], root) {
		return false
	}
	path := strings.TrimRight(raw[len(root):], "/")
	if project, relative, ok := strings.Cut(path, "/"); ok && uuid.Validate(project) == nil {
		path = relative
	}
	return strings.EqualFold(path, fmt.Sprintf("_apis/wit/workItems/%d", target))
}

func inspectLink(ctx context.Context, d *schema.ResourceData, c *client.AggregatedClient) (*linkSnapshot, error) {
	link := workItemLink{d.Get("project_id").(string), d.Get("source_id").(int), d.Get("relation_type").(string), d.Get("target_id").(int)}
	if relationTypes[link.kind] == "" || link.source == link.target || link.source <= 0 || link.target <= 0 || link.project == "" || c.OrganizationURL == "" || d.Id() != "" && d.Id() != link.id() {
		return nil, fmt.Errorf("invalid work item relation identity")
	}
	item, err := c.WorkItemTrackingClient.GetWorkItem(ctx, wit.GetWorkItemArgs{
		Project: &link.project, Id: &link.source, Expand: &wit.WorkItemExpandValues.Relations,
	})
	if utils.ResponseWasNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if item == nil || item.Id == nil || *item.Id != link.source || item.Rev == nil || *item.Rev <= 0 {
		return nil, fmt.Errorf("missing work item identity or revision for %d", link.source)
	}
	snapshot := &linkSnapshot{
		workItemLink: link, rev: *item.Rev, index: -1,
		url: fmt.Sprintf("%s/_apis/wit/workItems/%d", strings.TrimRight(c.OrganizationURL, "/"), link.target),
	}
	if item.Relations != nil {
		for idx, r := range *item.Relations {
			if r.Rel == nil || r.Url == nil {
				return nil, fmt.Errorf("incomplete relation on work item %d", link.source)
			}
			if *r.Rel != relationTypes[link.kind] || !matchesWorkItemURL(*r.Url, c.OrganizationURL, link.target) {
				continue
			}
			if snapshot.index >= 0 {
				return nil, fmt.Errorf("ambiguous work item relation %s", link.id())
			}
			snapshot.index = idx
		}
	}
	return snapshot, nil
}

func (l *linkSnapshot) apply(ctx context.Context, api wit.Client, change webapi.JsonPatchOperation) error {
	ops := []webapi.JsonPatchOperation{
		{Op: &webapi.OperationValues.Test, Path: converter.String("/rev"), Value: l.rev},
		change,
	}
	_, err := api.UpdateWorkItem(ctx, wit.UpdateWorkItemArgs{Project: &l.project, Id: &l.source, Document: &ops})
	if err != nil {
		return fmt.Errorf("updating relation at work item revision %d, refresh before retrying: %w", l.rev, err)
	}
	return nil
}

func createWorkItemRelation(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	c := m.(*client.AggregatedClient)
	link, err := inspectLink(ctx, d, c)
	if err != nil {
		return diag.FromErr(err)
	}
	if link == nil {
		return diag.Errorf("source work item not found")
	}
	if link.index >= 0 {
		return diag.Errorf("relation already exists, import %s to manage it", link.id())
	}
	err = link.apply(ctx, c.WorkItemTrackingClient, webapi.JsonPatchOperation{
		Op: &webapi.OperationValues.Add, Path: converter.String("/relations/-"),
		Value: map[string]string{"rel": relationTypes[link.kind], "url": link.url},
	})
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(link.id())
	return readWorkItemRelation(ctx, d, m)
}

func readWorkItemRelation(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	link, err := inspectLink(ctx, d, m.(*client.AggregatedClient))
	if err != nil {
		return diag.FromErr(err)
	}
	if link == nil || link.index < 0 {
		d.SetId("")
	}
	return nil
}

func deleteWorkItemRelation(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	c := m.(*client.AggregatedClient)
	link, err := inspectLink(ctx, d, c)
	if err != nil {
		return diag.FromErr(err)
	}
	if link == nil || link.index < 0 {
		return nil
	}
	err = link.apply(ctx, c.WorkItemTrackingClient, webapi.JsonPatchOperation{
		Op: &webapi.OperationValues.Remove, Path: converter.String(fmt.Sprintf("/relations/%d", link.index)),
	})
	if err != nil {
		return diag.FromErr(err)
	}
	return nil
}
