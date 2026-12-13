package release

import (
	"context"
	"fmt"
	"sort"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/release"
)

func DataReleaseDefinition() *schema.Resource {
	return &schema.Resource{
		ReadContext: readReleaseDefinition,
		Schema: map[string]*schema.Schema{
			"project_id":    {Type: schema.TypeString, Required: true, ValidateFunc: validation.IsUUID},
			"definition_id": {Type: schema.TypeInt, Required: true, ValidateFunc: validation.IntAtLeast(1)},
			"name":          {Type: schema.TypeString, Computed: true},
			"path":          {Type: schema.TypeString, Computed: true},
			"stages": {Type: schema.TypeList, Computed: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{
				"name": {Type: schema.TypeString, Computed: true},
				"rank": {Type: schema.TypeInt, Computed: true},
			}}},
		},
	}
}

func readReleaseDefinition(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	project, id := d.Get("project_id").(string), d.Get("definition_id").(int)
	def, err := m.(*client.AggregatedClient).ReleaseClient.GetReleaseDefinition(ctx, release.GetReleaseDefinitionArgs{Project: &project, DefinitionId: &id})
	if err != nil {
		return diag.Errorf("unable to read classic release definition %d, check the project, ID and permissions", id)
	}
	if def == nil || def.Id == nil || *def.Id != id || def.Name == nil || def.Path == nil || def.Environments == nil || converter.ToBool(def.IsDeleted, false) {
		return diag.Errorf("missing or incomplete classic release definition %d", id)
	}
	// Deliberately omit task inputs, variables, revisions and server-generated stage IDs.
	stages := make([]map[string]interface{}, 0, len(*def.Environments))
	ranks := map[int]bool{}
	for _, env := range *def.Environments {
		if env.Name == nil || env.Rank == nil || *env.Rank < 1 || ranks[*env.Rank] {
			return diag.Errorf("missing stage name or ambiguous stage rank")
		}
		ranks[*env.Rank] = true
		stages = append(stages, map[string]interface{}{"rank": *env.Rank, "name": *env.Name})
	}
	sort.Slice(stages, func(i, j int) bool { return stages[i]["rank"].(int) < stages[j]["rank"].(int) })
	d.Set("name", *def.Name)
	d.Set("path", *def.Path)
	if err := d.Set("stages", stages); err != nil {
		return diag.FromErr(err)
	}
	d.SetId(fmt.Sprintf("%s/%d", project, id))
	return nil
}
