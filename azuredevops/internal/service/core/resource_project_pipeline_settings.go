package core

import (
	"context"
	"fmt"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/utils/sdk/buildextras"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
)

func ResourceProjectPipelineSettings() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceProjectPipelineSettingsCreateUpdate,
		ReadContext:   resourceProjectPipelineSettingsRead,
		UpdateContext: resourceProjectPipelineSettingsCreateUpdate,
		DeleteContext: resourceProjectPipelineSettingsDelete,
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(10 * time.Minute),
			Read:   schema.DefaultTimeout(5 * time.Minute),
			Update: schema.DefaultTimeout(10 * time.Minute),
			Delete: schema.DefaultTimeout(10 * time.Minute),
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"project_id": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.IsUUID,
			},
			"disable_classic_build_pipeline_creation":   {Type: schema.TypeBool, Optional: true, Computed: true},
			"disable_classic_release_pipeline_creation": {Type: schema.TypeBool, Optional: true, Computed: true},
			"enforce_job_scope": {
				Description: "Limit job authorization scope to current project for non-release pipelines",
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
			},
			"enforce_referenced_repo_scoped_token": {
				Description: "Protect access to repositories in YAML pipelines",
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
			},
			"enforce_settable_var": {
				Description: "Limit variables that can be set at queue time",
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
			},
			"publish_pipeline_metadata": {
				Description: "Publish metadata from pipelines",
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
			},
			"status_badges_are_private": {
				Description: "Disable anonymous access to badges",
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
			},
			"enforce_job_scope_for_release": {
				Type:     schema.TypeBool,
				Optional: true,
				Computed: true,
			},
		},
	}
}

func resourceProjectPipelineSettingsCreateUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	clients := m.(*client.AggregatedClient)
	projectID := d.Get("project_id").(string)

	err := configureProjectPipelineGeneralSettings(clients, projectID, d)
	if err != nil {
		return diag.FromErr(fmt.Errorf("creating/updating project build general settings: %v", err))
	}
	d.SetId(projectID)
	return confirmProjectSettings(ctx, d, m, resourceProjectPipelineSettingsRead, []string{"disable_classic_build_pipeline_creation", "disable_classic_release_pipeline_creation"})
}

func resourceProjectPipelineSettingsRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	clients := m.(*client.AggregatedClient)

	projectId := d.Id()
	buildSettings, err := clients.BuildSettingsClient.Get(ctx, projectId)
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			d.SetId("")
			return nil
		}
		return diag.FromErr(fmt.Errorf("Error reading project build general settings: %v", err))
	}

	if buildSettings == nil {
		return diag.Errorf("empty project pipeline settings response")
	}
	buildFlag, releaseFlag := classicFlags(buildSettings)
	d.Set("disable_classic_build_pipeline_creation", buildFlag)
	d.Set("disable_classic_release_pipeline_creation", releaseFlag)
	d.Set("project_id", projectId)
	d.Set("enforce_job_scope", buildSettings.EnforceJobAuthScope)
	d.Set("enforce_referenced_repo_scoped_token", buildSettings.EnforceReferencedRepoScopedToken)
	d.Set("enforce_settable_var", buildSettings.EnforceSettableVar)
	d.Set("publish_pipeline_metadata", buildSettings.PublishPipelineMetadata)
	d.Set("status_badges_are_private", buildSettings.StatusBadgesArePrivate)
	d.Set("enforce_job_scope_for_release", buildSettings.EnforceJobAuthScopeForReleases)
	return nil
}

func resourceProjectPipelineSettingsDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// nothing to do, as the original settings are unknown.
	return nil
}

func configureProjectPipelineGeneralSettings(clients *client.AggregatedClient, projectId string, d *schema.ResourceData) error {
	// GetOk cannot distinguish an explicit false from an omitted setting.
	raw := d.GetRawConfig().AsValueMap()
	configured := func(key string) *bool {
		v, ok := raw[key]
		if !ok || v.IsNull() {
			return nil
		}
		return converter.Bool(v.True())
	}
	settings := build.PipelineGeneralSettings{
		EnforceJobAuthScope:              configured("enforce_job_scope"),
		EnforceReferencedRepoScopedToken: configured("enforce_referenced_repo_scoped_token"),
		EnforceSettableVar:               configured("enforce_settable_var"),
		PublishPipelineMetadata:          configured("publish_pipeline_metadata"),
		StatusBadgesArePrivate:           configured("status_badges_are_private"),
		EnforceJobAuthScopeForReleases:   configured("enforce_job_scope_for_release"),
	}
	buildFlag := configured("disable_classic_build_pipeline_creation")
	releaseFlag := configured("disable_classic_release_pipeline_creation")
	if buildFlag != nil || releaseFlag != nil {
		current, err := clients.BuildSettingsClient.Get(clients.Ctx, projectId)
		if err != nil {
			return err
		}
		patch, err := classicPatch(current, buildFlag, releaseFlag)
		if err != nil {
			return err
		}
		patch.PipelineGeneralSettings = settings
		return clients.BuildSettingsClient.Update(clients.Ctx, projectId, patch)
	}
	if settings == (build.PipelineGeneralSettings{}) {
		return nil
	}
	_, err := clients.BuildClient.UpdateBuildGeneralSettings(clients.Ctx, build.UpdateBuildGeneralSettingsArgs{Project: &projectId, NewSettings: &settings})
	return err
}

// A legacy combined value is informative on read. Never use it to apply a
// single requested control, which could also change the other pipeline kind.
func classicFlags(s *buildextras.GeneralSettings) (*bool, *bool) {
	b, r := s.DisableClassicBuildPipelineCreation, s.DisableClassicReleasePipelineCreation
	if b == nil && r == nil {
		return s.DisableClassicPipelineCreation, s.DisableClassicPipelineCreation
	}
	return b, r
}

func classicPatch(current *buildextras.GeneralSettings, b, r *bool) (buildextras.GeneralSettings, error) {
	if current == nil || (b != nil && current.DisableClassicBuildPipelineCreation == nil) || (r != nil && current.DisableClassicReleasePipelineCreation == nil) {
		return buildextras.GeneralSettings{}, fmt.Errorf("service does not expose the requested independent classic pipeline controls, refusing to change the combined policy")
	}
	return buildextras.GeneralSettings{DisableClassicBuildPipelineCreation: b, DisableClassicReleasePipelineCreation: r}, nil
}
