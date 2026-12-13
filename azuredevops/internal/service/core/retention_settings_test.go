package core

import (
	"strconv"
	"testing"
	"testing/synctest"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func retentionFixture(runs int) *build.ProjectRetentionSetting {
	field := func(minimum, maximum, value int) *build.RetentionSetting {
		return &build.RetentionSetting{Min: &minimum, Max: &maximum, Value: &value}
	}
	return &build.ProjectRetentionSetting{PurgeArtifacts: field(1, 60, 30), PurgeRuns: field(30, 731, runs), PurgePullRequestRuns: field(1, 30, 10), RetainRunsPerProtectedBranch: field(0, 50, 3)}
}

func retentionConfig(values map[string]int) *schema.ResourceData {
	state := &terraform.InstanceState{Attributes: map[string]string{"project_id": settingsProjectID}}
	raw := map[string]cty.Value{"project_id": cty.StringVal(settingsProjectID)}
	for key, setting := range retentionFields(retentionFixture(45)) {
		state.Attributes[key] = strconv.Itoa(*setting.Value)
		raw[key] = cty.NullVal(cty.Number)
	}
	for key, value := range values {
		state.Attributes[key] = strconv.Itoa(value)
		raw[key] = cty.NumberIntVal(int64(value))
	}
	state.RawConfig = cty.ObjectVal(raw)
	return ResourceProjectPipelineRetentionSettings().Data(state)
}

func TestRetentionPatch(t *testing.T) {
	current := retentionFixture(90)
	patch, err := retentionPatch(retentionConfig(nil), current)
	require.NoError(t, err)
	require.Nil(t, patch)
	patch, err = retentionPatch(retentionConfig(map[string]int{"purge_runs": 90, "retain_runs_per_protected_branch": 0}), current)
	require.NoError(t, err)
	zero := 0
	require.Equal(t, &build.UpdateProjectRetentionSettingModel{RetainRunsPerProtectedBranch: &build.UpdateRetentionSettingModel{Value: &zero}}, patch)
	patch, err = retentionPatch(retentionConfig(map[string]int{"purge_runs": 60, "purge_pull_request_runs": 8, "purge_artifacts": 20}), current)
	require.NoError(t, err)
	require.Equal(t, 60, *patch.RunRetention.Value)
	require.Equal(t, 8, *patch.PullRequestRunRetention.Value)
	require.Equal(t, 20, *patch.ArtifactsRetention.Value)
	require.Nil(t, patch.RetainRunsPerProtectedBranch)
	for _, cfg := range []map[string]int{{"purge_runs": 29}, {"purge_artifacts": 61}, {"purge_pull_request_runs": 31}, {"retain_runs_per_protected_branch": -1}, {"purge_runs": 30, "purge_artifacts": 40}} {
		_, err = retentionPatch(retentionConfig(cfg), current)
		require.Error(t, err)
	}
	*current.PurgeArtifacts.Value = 45
	_, err = retentionPatch(retentionConfig(map[string]int{"purge_runs": 30}), current)
	require.ErrorContains(t, err, "implicit reduction")
	current.PurgeRuns.Max = nil
	_, err = retentionPatch(retentionConfig(map[string]int{"purge_runs": 100}), current)
	require.ErrorContains(t, err, "bounds")
	current.PurgeRuns = nil
	_, err = retentionPatch(retentionConfig(nil), current)
	require.Error(t, err)
}

func TestRetentionConvergence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		api := azdosdkmocks.NewMockBuildClient(gomock.NewController(t))
		clients := &client.AggregatedClient{Ctx: t.Context(), BuildClient: api}
		d := retentionConfig(map[string]int{"purge_runs": 60})
		id := settingsProjectID
		reads := build.GetRetentionSettingsArgs{Project: &id}
		days := 60
		gomock.InOrder(
			api.EXPECT().GetRetentionSettings(t.Context(), reads).Return(retentionFixture(45), nil),
			api.EXPECT().UpdateRetentionSettings(t.Context(), build.UpdateRetentionSettingsArgs{Project: &id, UpdateModel: &build.UpdateProjectRetentionSettingModel{RunRetention: &build.UpdateRetentionSettingModel{Value: &days}}}).Return(retentionFixture(60), nil),
			api.EXPECT().GetRetentionSettings(t.Context(), reads).Return(retentionFixture(45), nil),
			api.EXPECT().GetRetentionSettings(t.Context(), reads).Return(retentionFixture(60), nil),
		)
		r := ResourceProjectPipelineRetentionSettings()
		require.Empty(t, r.CreateContext(t.Context(), d, clients))
		require.Equal(t, id, d.Id())
		require.Equal(t, 60, d.Get("purge_runs"))
		imported := r.Data(nil)
		imported.SetId(id)
		_, err := r.Importer.StateContext(t.Context(), imported, clients)
		require.NoError(t, err)
		config := terraform.NewResourceConfigRaw(map[string]any{"project_id": id, "purge_runs": 60})
		for _, runs := range []int{60, 50} {
			api.EXPECT().GetRetentionSettings(t.Context(), reads).Return(retentionFixture(runs), nil)
			require.Empty(t, r.ReadContext(t.Context(), imported, clients))
			diff, err := r.Diff(t.Context(), imported.State(), config, clients)
			require.NoError(t, err)
			require.Equal(t, runs == 60, diff.Empty())
		}
		require.Empty(t, r.DeleteContext(t.Context(), imported, clients))
	})
}
