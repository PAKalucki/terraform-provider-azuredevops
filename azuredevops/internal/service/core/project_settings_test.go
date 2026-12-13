package core

import (
	"context"
	"errors"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/featuremanagement"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const settingsProjectID = "00000000-0000-0000-0000-000000000001"

func TestProjectPipelineReleaseScopeIsIndependent(t *testing.T) {
	for _, tc := range []struct {
		name          string
		scope, badges *bool
	}{
		{"enable scope", converter.Bool(true), nil},
		{"disable scope", converter.Bool(false), nil},
		{"only badges", nil, converter.Bool(true)},
		{"neither", nil, nil},
		{"both", converter.Bool(true), converter.Bool(false)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := ResourceProjectPipelineSettings()
			fields := map[string]cty.Value{"project_id": cty.StringVal(settingsProjectID)}
			for key := range r.Schema {
				if key != "project_id" {
					fields[key] = cty.NullVal(cty.Bool)
				}
			}
			if tc.scope != nil {
				fields["enforce_job_scope_for_release"] = cty.BoolVal(*tc.scope)
			}
			if tc.badges != nil {
				fields["status_badges_are_private"] = cty.BoolVal(*tc.badges)
			}
			d := r.Data(&terraform.InstanceState{RawConfig: cty.ObjectVal(fields)})
			api := azdosdkmocks.NewMockBuildClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), BuildClient: api}
			if tc.scope != nil || tc.badges != nil {
				api.EXPECT().UpdateBuildGeneralSettings(clients.Ctx, build.UpdateBuildGeneralSettingsArgs{
					Project:     converter.String(settingsProjectID),
					NewSettings: &build.PipelineGeneralSettings{EnforceJobAuthScopeForReleases: tc.scope, StatusBadgesArePrivate: tc.badges},
				}).Return(nil, nil)
			}
			require.NoError(t, configureProjectPipelineGeneralSettings(clients, settingsProjectID, d))
		})
	}
}

func TestProjectFeaturesImportAndPartialRefresh(t *testing.T) {
	r := ResourceProjectFeatures()
	api := azdosdkmocks.NewMockFeaturemanagementClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), FeatureManagementClient: api}
	states := map[string]featuremanagement.ContributedFeatureState{}
	want := map[string]interface{}{}
	for id, key := range projectFeatureNameMap {
		state := featuremanagement.ContributedFeatureEnabledValueValues.Enabled
		if key == ProjectFeatureTypeValues.TestPlans {
			state = featuremanagement.ContributedFeatureEnabledValueValues.Disabled
		}
		states[id] = featuremanagement.ContributedFeatureState{State: &state}
		want[string(key)] = string(state)
	}
	api.EXPECT().QueryFeatureStates(t.Context(), gomock.Any()).DoAndReturn(func(_ context.Context, args featuremanagement.QueryFeatureStatesArgs) (*featuremanagement.ContributedFeatureStateQuery, error) {
		require.Equal(t, settingsProjectID, (*args.Query.ScopeValues)["project"])
		return &featuremanagement.ContributedFeatureStateQuery{FeatureStates: &states}, nil
	}).Times(2)
	d := r.Data(nil)
	d.SetId(settingsProjectID)
	imported, err := r.Importer.StateContext(t.Context(), d, clients)
	require.NoError(t, err)
	require.Len(t, imported, 1)
	d = imported[0]
	require.Empty(t, r.ReadContext(t.Context(), d, clients))
	require.Equal(t, settingsProjectID, d.Get("project_id"))
	require.Equal(t, want, d.Get("features"))
	diff, err := r.Diff(t.Context(), d.State(), terraform.NewResourceConfigRaw(map[string]interface{}{"project_id": settingsProjectID, "features": want}), clients)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "import should not result in replacement")
	require.NoError(t, d.Set("features", map[string]interface{}{"testplans": "enabled"}))
	require.Empty(t, r.ReadContext(t.Context(), d, clients))
	require.Equal(t, map[string]interface{}{"testplans": "disabled"}, d.Get("features"))
}

func TestProjectFeaturesReadErrors(t *testing.T) {
	for _, tc := range []struct {
		name     string
		response *featuremanagement.ContributedFeatureStateQuery
		err      error
	}{
		{"nil result", nil, nil},
		{"missing map", &featuremanagement.ContributedFeatureStateQuery{}, nil},
		{"missing state", &featuremanagement.ContributedFeatureStateQuery{FeatureStates: &map[string]featuremanagement.ContributedFeatureState{"ms.vss-test-web.test": {}}}, nil},
		{"permission denied", nil, errors.New("access denied")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := azdosdkmocks.NewMockFeaturemanagementClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), FeatureManagementClient: api}
			api.EXPECT().QueryFeatureStates(clients.Ctx, gomock.Any()).Return(tc.response, tc.err)
			r := ResourceProjectFeatures()
			d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"project_id": settingsProjectID, "features": map[string]interface{}{"testplans": "disabled"}})
			d.SetId(settingsProjectID)
			diagnostics := r.ReadContext(t.Context(), d, clients)
			require.True(t, diagnostics.HasError())
			require.Equal(t, settingsProjectID, d.Id())
			require.Equal(t, "disabled", d.Get("features.testplans"))
		})
	}
}
