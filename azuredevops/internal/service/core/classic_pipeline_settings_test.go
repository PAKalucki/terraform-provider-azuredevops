package core

import (
	"context"
	"encoding/json"
	"testing"
	"testing/synctest"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/utils/sdk/buildextras"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
	"github.com/stretchr/testify/require"
)

type pipelineSettingsFixture struct {
	current  buildextras.GeneralSettings
	enforced bool
	updates  []buildextras.GeneralSettings
}

func (s *pipelineSettingsFixture) Get(context.Context, string) (*buildextras.GeneralSettings, error) {
	return &s.current, nil
}

func (s *pipelineSettingsFixture) Update(_ context.Context, _ string, patch buildextras.GeneralSettings) error {
	s.updates = append(s.updates, patch)
	if !s.enforced {
		if v := patch.DisableClassicBuildPipelineCreation; v != nil {
			s.current.DisableClassicBuildPipelineCreation = v
		}
		if v := patch.DisableClassicReleasePipelineCreation; v != nil {
			s.current.DisableClassicReleasePipelineCreation = v
		}
	}
	return nil
}

func TestClassicPipelineFlags(t *testing.T) {
	yes, no := true, false
	legacy := &buildextras.GeneralSettings{PipelineGeneralSettings: build.PipelineGeneralSettings{DisableClassicPipelineCreation: &yes}}
	b, r := classicFlags(legacy)
	require.True(t, *b && *r)
	_, err := classicPatch(legacy, &no, nil)
	require.ErrorContains(t, err, "combined")
	legacy.DisableClassicBuildPipelineCreation = &no
	_, err = classicPatch(legacy, nil, &yes)
	require.Error(t, err)
	b, r = classicFlags(legacy)
	require.False(t, *b)
	require.Nil(t, r)
}

func TestClassicPipelineSettingsLifecycle(t *testing.T) {
	for _, key := range []string{"disable_classic_build_pipeline_creation", "disable_classic_release_pipeline_creation"} {
		for _, enforced := range []bool{false, true} {
			synctest.Test(t, func(t *testing.T) {
				yes, no := true, false
				fixture := &pipelineSettingsFixture{enforced: enforced, current: buildextras.GeneralSettings{
					PipelineGeneralSettings:             build.PipelineGeneralSettings{DisableClassicPipelineCreation: &no, EnforceJobAuthScope: &yes},
					DisableClassicBuildPipelineCreation: &yes, DisableClassicReleasePipelineCreation: &yes,
				}}
				clients := &client.AggregatedClient{Ctx: t.Context(), BuildSettingsClient: fixture}
				r := ResourceProjectPipelineSettings()
				raw := map[string]cty.Value{}
				for k := range r.Schema {
					raw[k] = cty.NullVal(cty.Bool)
				}
				raw["project_id"] = cty.StringVal(settingsProjectID)
				raw[key] = cty.False
				d := r.Data(&terraform.InstanceState{RawConfig: cty.ObjectVal(raw), Attributes: map[string]string{"project_id": settingsProjectID, key: "false"}})
				diags := r.CreateContext(t.Context(), d, clients)
				require.Len(t, fixture.updates, 1)
				body, err := json.Marshal(fixture.updates[0])
				require.NoError(t, err)
				expected := "{\"disableClassicBuildPipelineCreation\":false}"
				if key == "disable_classic_release_pipeline_creation" {
					expected = "{\"disableClassicReleasePipelineCreation\":false}"
				}
				require.JSONEq(t, expected, string(body))
				if enforced {
					require.True(t, diags.HasError())
					require.Contains(t, diags[0].Summary, "organization-level")
					return
				}
				require.Empty(t, diags)
				imported := r.Data(nil)
				imported.SetId(settingsProjectID)
				_, err = r.Importer.StateContext(t.Context(), imported, clients)
				require.NoError(t, err)
				require.Empty(t, r.ReadContext(t.Context(), imported, clients))
				require.True(t, imported.Get("enforce_job_scope").(bool))
				require.False(t, imported.Get(key).(bool))
				cfg := terraform.NewResourceConfigRaw(map[string]any{"project_id": settingsProjectID, key: false})
				diff, err := r.Diff(t.Context(), imported.State(), cfg, clients)
				require.NoError(t, err)
				require.True(t, diff.Empty(), "%v", diff)

				// Exercise the other direction with a second explicit change and
				// verify unrelated inherited controls still stay out of the PATCH.
				raw[key] = cty.True
				raw["status_badges_are_private"] = cty.False
				d = r.Data(&terraform.InstanceState{ID: settingsProjectID, RawConfig: cty.ObjectVal(raw), Attributes: map[string]string{"project_id": settingsProjectID, key: "true", "status_badges_are_private": "false"}})
				require.Empty(t, r.UpdateContext(t.Context(), d, clients))
				require.Len(t, fixture.updates, 2)
				patch := fixture.updates[1]
				require.Nil(t, patch.DisableClassicPipelineCreation)
				require.Nil(t, patch.EnforceJobAuthScope)
				require.Equal(t, &no, patch.StatusBadgesArePrivate)
				if key == "disable_classic_build_pipeline_creation" {
					require.Equal(t, &yes, patch.DisableClassicBuildPipelineCreation)
					require.Nil(t, patch.DisableClassicReleasePipelineCreation)
				} else {
					require.Equal(t, &yes, patch.DisableClassicReleasePipelineCreation)
					require.Nil(t, patch.DisableClassicBuildPipelineCreation)
				}
			})
		}
	}
}
