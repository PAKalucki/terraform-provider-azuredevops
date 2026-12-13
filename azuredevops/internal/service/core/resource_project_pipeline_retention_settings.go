package core

import (
	"context"
	"fmt"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
)

func ResourceProjectPipelineRetentionSettings() *schema.Resource {
	fields := map[string]*schema.Schema{
		"project_id": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validation.IsUUID,
		},
	}
	for key := range retentionFields(&build.ProjectRetentionSetting{}) {
		minValue := 1
		if key == "retain_runs_per_protected_branch" {
			minValue = 0
		}
		fields[key] = &schema.Schema{
			Type: schema.TypeInt, Optional: true, Computed: true,
			ValidateFunc: validation.IntAtLeast(minValue),
		}
	}
	return &schema.Resource{
		Schema:        fields,
		Importer:      &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
		CreateContext: applyRetention,
		UpdateContext: applyRetention,
		ReadContext:   readRetention,
		// Stopping management must never shorten the project's retention period.
		DeleteContext: schema.NoopContext,
	}
}

func retentionFields(v *build.ProjectRetentionSetting) map[string]*build.RetentionSetting {
	return map[string]*build.RetentionSetting{
		"purge_artifacts":                  v.PurgeArtifacts,
		"purge_runs":                       v.PurgeRuns,
		"purge_pull_request_runs":          v.PurgePullRequestRuns,
		"retain_runs_per_protected_branch": v.RetainRunsPerProtectedBranch,
	}
}

func readRetention(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	project := d.Id()
	settings, err := m.(*client.AggregatedClient).BuildClient.GetRetentionSettings(ctx, build.GetRetentionSettingsArgs{
		Project: &project,
	})
	if utils.ResponseWasNotFound(err) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return diag.FromErr(err)
	}
	if settings == nil {
		return diag.Errorf("empty project retention response")
	}
	d.Set("project_id", project)
	for key, field := range retentionFields(settings) {
		if field == nil || field.Value == nil {
			return diag.Errorf("missing effective retention setting %s", key)
		}
		d.Set(key, *field.Value)
	}
	return nil
}

// Reads and patches have different property names. Only patch configured
// values, never computed defaults or values recovered from imported state.
func retentionPatch(d *schema.ResourceData, current *build.ProjectRetentionSetting) (*build.UpdateProjectRetentionSettingModel, error) {
	if current == nil {
		return nil, fmt.Errorf("empty project retention response")
	}
	raw := d.GetRawConfig()
	if raw.IsNull() || !raw.IsKnown() {
		return nil, fmt.Errorf("missing project retention configuration")
	}
	config := raw.AsValueMap()
	changes := map[string]*build.UpdateRetentionSettingModel{}
	for key, field := range retentionFields(current) {
		if field == nil || field.Value == nil {
			return nil, fmt.Errorf("missing effective retention setting %s", key)
		}
		input, ok := config[key]
		if !ok || input.IsNull() {
			continue
		}
		if !input.IsKnown() {
			return nil, fmt.Errorf("unknown value for %s", key)
		}
		value := d.Get(key).(int)
		if *field.Value == value {
			continue
		}
		if field.Min == nil || field.Max == nil || *field.Min > *field.Max {
			return nil, fmt.Errorf("missing or invalid service bounds for %s", key)
		}
		if value < *field.Min || value > *field.Max {
			return nil, fmt.Errorf("%s must be between %d and %d for this project", key, *field.Min, *field.Max)
		}
		changes[key] = &build.UpdateRetentionSettingModel{Value: &value}
	}
	if len(changes) == 0 {
		return nil, nil
	}
	runs, artifacts := *current.PurgeRuns.Value, *current.PurgeArtifacts.Value
	if change := changes["purge_runs"]; change != nil {
		runs = *change.Value
	}
	if change := changes["purge_artifacts"]; change != nil {
		artifacts = *change.Value
	}
	if artifacts > runs && (changes["purge_runs"] != nil || changes["purge_artifacts"] != nil) {
		return nil, fmt.Errorf("purge_artifacts cannot exceed purge_runs, configure both explicitly to avoid an implicit reduction")
	}
	return &build.UpdateProjectRetentionSettingModel{
		ArtifactsRetention:           changes["purge_artifacts"],
		RunRetention:                 changes["purge_runs"],
		PullRequestRunRetention:      changes["purge_pull_request_runs"],
		RetainRunsPerProtectedBranch: changes["retain_runs_per_protected_branch"],
	}, nil
}

func applyRetention(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).BuildClient
	project := d.Get("project_id").(string)
	current, err := api.GetRetentionSettings(ctx, build.GetRetentionSettingsArgs{
		Project: &project,
	})
	if err != nil {
		return diag.FromErr(err)
	}
	patch, err := retentionPatch(d, current)
	if err != nil {
		return diag.FromErr(err)
	}
	if patch != nil {
		_, err = api.UpdateRetentionSettings(ctx, build.UpdateRetentionSettingsArgs{
			Project:     &project,
			UpdateModel: patch,
		})
		if err != nil {
			return diag.FromErr(err)
		}
	}
	d.SetId(project)
	return confirmProjectSettings(ctx, d, m, readRetention, []string{"purge_artifacts", "purge_runs", "purge_pull_request_runs", "retain_runs_per_protected_branch"})
}
