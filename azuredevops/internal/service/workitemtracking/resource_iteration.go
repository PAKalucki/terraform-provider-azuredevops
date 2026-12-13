package workitemtracking

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	wit "github.com/microsoft/azure-devops-go-api/azuredevops/v7/workitemtracking"
)

func ResourceIteration() *schema.Resource {
	return &schema.Resource{
		CreateContext: createIteration,
		ReadContext:   readIteration,
		UpdateContext: updateIteration,
		DeleteContext: deleteIteration,
		Importer:      &schema.ResourceImporter{StateContext: importIteration},
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
			if d.NewValueKnown("start_date") && d.NewValueKnown("finish_date") {
				_, err := iterationDates(d.Get("start_date").(string), d.Get("finish_date").(string))
				return err
			}
			return nil
		},
		Schema: map[string]*schema.Schema{
			"project_id": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.IsUUID,
			},
			"name": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validateClassificationNodeName,
			},
			"parent_iteration_id": {
				Type: schema.TypeInt, Optional: true,
				ValidateFunc: validation.IntAtLeast(1),
			},
			"start_date":  {Type: schema.TypeString, Optional: true, RequiredWith: []string{"finish_date"}},
			"finish_date": {Type: schema.TypeString, Optional: true, RequiredWith: []string{"start_date"}},
			"node_id":     {Type: schema.TypeInt, Computed: true},
			"identifier":  {Type: schema.TypeString, Computed: true},
			"path":        {Type: schema.TypeString, Computed: true},
		},
	}
}

func iterationDates(start, finish string) (*map[string]interface{}, error) {
	if start == "" && finish == "" {
		return nil, nil
	}
	for _, day := range []string{start, finish} {
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			return nil, fmt.Errorf("set start_date and finish_date together as YYYY-MM-DD")
		}
	}
	if start > finish {
		return nil, fmt.Errorf("finish_date must not precede start_date")
	}
	return &map[string]interface{}{
		"startDate":  start + "T00:00:00Z",
		"finishDate": finish + "T00:00:00Z",
	}, nil
}

func importIteration(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	project, raw, _ := strings.Cut(d.Id(), "/")
	id, err := strconv.Atoi(raw)
	if uuid.Validate(project) != nil || err != nil || id <= 0 {
		return nil, fmt.Errorf("expected project_id/numeric_node_id")
	}
	d.SetId(strconv.Itoa(id))
	d.Set("project_id", project)
	return []*schema.ResourceData{d}, nil
}

// Use the current node ID and path for every mutation. The configured name
// may have been reused after a move or an out-of-band rename.
func findIteration(ctx context.Context, api wit.Client, project string, id int) (*wit.WorkItemClassificationNode, string, error) {
	nodes, err := api.GetClassificationNodes(ctx, wit.GetClassificationNodesArgs{
		Project:     &project,
		Ids:         &[]int{id},
		ErrorPolicy: &wit.ClassificationNodesErrorPolicyValues.Omit,
	})
	if utils.ResponseWasNotFound(err) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	if nodes == nil || len(*nodes) > 1 {
		return nil, "", fmt.Errorf("invalid classification response for iteration %d", id)
	}
	if len(*nodes) == 0 {
		return nil, "", nil
	}
	node := &(*nodes)[0]
	// With errorPolicy=omit the API can return [null], decoded as a zero struct.
	if *node == (wit.WorkItemClassificationNode{}) {
		return nil, "", nil
	}
	path, err := iterationPath(node, id)
	return node, path, err
}

func iterationPath(node *wit.WorkItemClassificationNode, id int) (string, error) {
	if node == nil || node.Id == nil || *node.Id != id ||
		node.Identifier == nil || *node.Identifier == uuid.Nil || node.Name == nil || node.Path == nil ||
		node.StructureType == nil || *node.StructureType != wit.TreeNodeStructureTypeValues.Iteration {
		return "", fmt.Errorf("incomplete or mismatched iteration %d", id)
	}
	parts := strings.Split(*node.Path, "\\")
	if len(parts) < 4 || parts[0] != "" || parts[1] == "" ||
		!strings.EqualFold(parts[2], "Iteration") || parts[len(parts)-1] != *node.Name {
		return "", fmt.Errorf("refusing to manage the iteration root or invalid path for node %d", id)
	}
	for _, part := range parts[3:] {
		if part == "" || part == "." || part == ".." || strings.Contains(part, "/") {
			return "", fmt.Errorf("invalid iteration path for node %d", id)
		}
	}
	return strings.Join(parts[3:], "/"), nil
}

func currentIteration(ctx context.Context, api wit.Client, d *schema.ResourceData) (*wit.WorkItemClassificationNode, string, error) {
	id, err := strconv.Atoi(d.Id())
	if err != nil || id <= 0 {
		return nil, "", fmt.Errorf("invalid iteration ID %q", d.Id())
	}
	n, path, err := findIteration(ctx, api, d.Get("project_id").(string), id)
	if err == nil && n != nil {
		if expected := d.Get("identifier").(string); expected != "" && !strings.EqualFold(expected, n.Identifier.String()) {
			return nil, "", fmt.Errorf("iteration %d changed identity", id)
		}
	}
	return n, path, err
}

func iterationParent(ctx context.Context, api wit.Client, d *schema.ResourceData) (string, error) {
	id := d.Get("parent_iteration_id").(int)
	if id == 0 {
		return "", nil
	}
	n, path, err := findIteration(ctx, api, d.Get("project_id").(string), id)
	if err != nil {
		return "", err
	}
	if n == nil {
		return "", fmt.Errorf("parent iteration %d not found", id)
	}
	return path, nil
}

func createIteration(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).WorkItemTrackingClient
	project, name := d.Get("project_id").(string), d.Get("name").(string)
	parent, err := iterationParent(ctx, api, d)
	if err != nil {
		return diag.FromErr(err)
	}
	attrs, err := iterationDates(d.Get("start_date").(string), d.Get("finish_date").(string))
	if err != nil {
		return diag.FromErr(err)
	}
	n, err := api.CreateOrUpdateClassificationNode(ctx, wit.CreateOrUpdateClassificationNodeArgs{
		Project:        &project,
		StructureGroup: &wit.TreeStructureGroupValues.Iterations,
		Path:           &parent,
		PostedNode:     &wit.WorkItemClassificationNode{Name: &name, Attributes: attrs},
	})
	if err != nil {
		return diag.FromErr(err)
	}
	if n == nil || n.Id == nil || *n.Id <= 0 {
		return diag.Errorf("missing ID for created iteration")
	}
	d.SetId(strconv.Itoa(*n.Id))
	return readIteration(ctx, d, m)
}

func readIteration(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).WorkItemTrackingClient
	project := d.Get("project_id").(string)
	n, path, err := currentIteration(ctx, api, d)
	if err != nil {
		return diag.FromErr(err)
	}
	if n == nil {
		d.SetId("")
		return nil
	}
	parent := 0
	if i := strings.LastIndex(path, "/"); i >= 0 {
		prefix := path[:i]
		p, err := api.GetClassificationNode(ctx, wit.GetClassificationNodeArgs{
			Project:        &project,
			StructureGroup: &wit.TreeStructureGroupValues.Iterations,
			Path:           &prefix,
		})
		if err != nil {
			return diag.FromErr(err)
		}
		if p == nil || p.Id == nil || *p.Id <= 0 {
			return diag.Errorf("missing parent iteration ID for %s", path)
		}
		parent = *p.Id
	}
	d.Set("node_id", *n.Id)
	d.Set("identifier", n.Identifier.String())
	d.Set("name", *n.Name)
	d.Set("path", path)
	d.Set("parent_iteration_id", parent)
	for key, attr := range map[string]string{
		"start_date":  "startDate",
		"finish_date": "finishDate",
	} {
		day := ""
		if n.Attributes != nil && (*n.Attributes)[attr] != nil {
			raw, _ := (*n.Attributes)[attr].(string)
			instant, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				return diag.Errorf("invalid %s for iteration %d", attr, *n.Id)
			}
			day = instant.UTC().Format(time.DateOnly)
		}
		d.Set(key, day)
	}
	return nil
}

func updateIteration(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).WorkItemTrackingClient
	project := d.Get("project_id").(string)
	n, path, err := currentIteration(ctx, api, d)
	if err != nil {
		return diag.FromErr(err)
	}
	if n == nil {
		return diag.Errorf("iteration %s no longer exists", d.Id())
	}
	change := &wit.WorkItemClassificationNode{}
	if d.HasChange("name") {
		name := d.Get("name").(string)
		change.Name = &name
	}
	if d.HasChanges("start_date", "finish_date") {
		change.Attributes, err = iterationDates(d.Get("start_date").(string), d.Get("finish_date").(string))
		if err != nil {
			return diag.FromErr(err)
		}
		if change.Attributes == nil {
			change.Attributes = &map[string]interface{}{
				"startDate":  nil,
				"finishDate": nil,
			}
		}
	}
	if d.HasChange("parent_iteration_id") {
		parent, err := iterationParent(ctx, api, d)
		if err != nil {
			return diag.FromErr(err)
		}
		if strings.EqualFold(parent, path) || strings.HasPrefix(strings.ToLower(parent), strings.ToLower(path)+"/") {
			return diag.Errorf("cannot move an iteration under itself")
		}
		moved, err := api.CreateOrUpdateClassificationNode(ctx, wit.CreateOrUpdateClassificationNodeArgs{
			Project:        &project,
			StructureGroup: &wit.TreeStructureGroupValues.Iterations,
			Path:           &parent,
			PostedNode:     &wit.WorkItemClassificationNode{Id: n.Id},
		})
		if err != nil {
			return diag.FromErr(err)
		}
		path, err = iterationPath(moved, *n.Id)
		if err != nil {
			return diag.FromErr(err)
		}
	}
	if change.Name != nil || change.Attributes != nil {
		_, err = api.UpdateClassificationNode(ctx, wit.UpdateClassificationNodeArgs{
			Project:        &project,
			StructureGroup: &wit.TreeStructureGroupValues.Iterations,
			Path:           &path,
			PostedNode:     change,
		})
		if err != nil {
			return diag.FromErr(err)
		}
	}
	return readIteration(ctx, d, m)
}

func deleteIteration(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).WorkItemTrackingClient
	project := d.Get("project_id").(string)
	n, path, err := currentIteration(ctx, api, d)
	if err != nil {
		return diag.FromErr(err)
	}
	if n == nil {
		return nil
	}
	if n.HasChildren == nil || *n.HasChildren || (n.Children != nil && len(*n.Children) > 0) {
		return diag.Errorf("refusing to delete iteration %s without confirming it has no children", path)
	}
	err = api.DeleteClassificationNode(ctx, wit.DeleteClassificationNodeArgs{
		Project:        &project,
		StructureGroup: &wit.TreeStructureGroupValues.Iterations,
		Path:           &path,
	})
	if err != nil && !utils.ResponseWasNotFound(err) {
		return diag.FromErr(err)
	}
	return nil
}
