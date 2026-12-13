package build

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/pipelines"
)

func DataPipelinePreview() *schema.Resource {
	return &schema.Resource{
		ReadContext: readPipelinePreview,
		Schema: map[string]*schema.Schema{
			"project_id":  {Type: schema.TypeString, Required: true, ValidateFunc: validation.IsUUID},
			"pipeline_id": {Type: schema.TypeInt, Required: true, ValidateFunc: validation.IntAtLeast(1)},
			"ref_name":    {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringMatch(regexp.MustCompile(`^refs/(heads|tags)/[^[:space:]]+$`), "use a fully qualified branch or tag ref")},
			"valid":       {Type: schema.TypeBool, Computed: true},
		},
	}
}

func readPipelinePreview(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	project, id, ref := d.Get("project_id").(string), d.Get("pipeline_id").(int), d.Get("ref_name").(string)
	// Use the preview route exclusively. Neither expanded YAML nor service
	// error messages are safe to put into Terraform state or diagnostics.
	result, err := m.(*client.AggregatedClient).PipelinesClient.Preview(ctx, pipelines.PreviewArgs{
		Project: &project, PipelineId: &id,
		RunParameters: &pipelines.RunPipelineParameters{
			PreviewRun: converter.Bool(true),
			Resources: &pipelines.RunResourcesParameters{
				Repositories: &map[string]pipelines.RepositoryResourceParameters{"self": {RefName: &ref}},
			},
		},
	})
	if err != nil {
		switch {
		case utils.ResponseWasTypeKey(err, "DefinitionDisabledException"):
			return diag.Errorf("pipeline preview unavailable for a disabled definition")
		case utils.ResponseWasTypeKey(err, "PipelineValidationException"), utils.ResponseWasTypeKey(err, "YamlValidationException"):
			return diag.Errorf("pipeline preview rejected the requested ref, YAML or one of its templates")
		case utils.ResponseWasStatusCode(err, http.StatusUnauthorized), utils.ResponseWasStatusCode(err, http.StatusForbidden):
			return diag.Errorf("pipeline preview access denied, check pipeline and repository permissions")
		case utils.ResponseWasStatusCode(err, http.StatusNotFound):
			return diag.Errorf("pipeline preview could not find the pipeline, repository or requested ref")
		case utils.ResponseWasStatusCode(err, http.StatusBadRequest), utils.ResponseWasStatusCode(err, http.StatusUnprocessableEntity):
			return diag.Errorf("pipeline preview rejected the request, check YAML, templates, required parameters and the requested ref")
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			return diag.Errorf("pipeline preview was canceled or timed out")
		default:
			if e := utils.SDKError(err); e != nil && e.StatusCode != nil {
				return diag.Errorf("pipeline preview failed with HTTP %d", *e.StatusCode)
			}
			return diag.Errorf("pipeline preview failed, check connectivity and Azure DevOps availability")
		}
	}
	if result == nil || result.FinalYaml == nil || strings.TrimSpace(*result.FinalYaml) == "" {
		return diag.Errorf("pipeline preview returned no expanded YAML")
	}
	d.SetId(fmt.Sprintf("%s/%d/%s", project, id, ref))
	d.Set("valid", true)
	return nil
}
