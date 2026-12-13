package repository

import (
	"context"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/policy"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func searchFixture(repo string, branches ...any) *policy.PolicyConfiguration {
	return &policy.PolicyConfiguration{
		Id: converter.Int(71), Revision: converter.Int(4), IsEnabled: converter.Bool(true), IsBlocking: converter.Bool(true),
		Type:     &policy.PolicyTypeRef{Id: &searchPolicyType},
		Settings: map[string]any{"scope": []any{map[string]any{"repositoryId": repo}}, "searchBranches": branches},
	}
}

func TestSearchPolicyImportAndUpdate(t *testing.T) {
	ctx := t.Context()
	api := azdosdkmocks.NewMockPolicyClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: ctx, PolicyClient: api}
	project, repo := uuid.NewString(), uuid.NewString()
	r := ResourceRepositoryPolicySearchableBranches()
	d := r.Data(nil)
	d.SetId(project + "/71")
	_, err := r.Importer.State(d, clients) //nolint:staticcheck // SDK integer importer.
	require.NoError(t, err)
	initial := searchFixture(repo, "Release/B", "release/a")
	initial.Settings.(map[string]any)["unknown"] = map[string]any{"feature": false}
	initial.Settings.(map[string]any)["scope"].([]any)[0].(map[string]any)["extra"] = "preserve"
	read := policy.GetPolicyConfigurationArgs{Project: &project, ConfigurationId: initial.Id}
	api.EXPECT().GetPolicyConfiguration(ctx, read).Return(initial, nil)
	require.Empty(t, r.ReadContext(ctx, d, clients))
	cfg := map[string]any{"project_id": project, "repository_ids": []any{repo}, "searchable_branches": []any{"release/a", "Release/B"}}
	diff, err := r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), clients)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
	cfg["searchable_branches"] = []any{"Release/B", "Stable"}
	diff, err = r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), clients)
	require.NoError(t, err)
	require.False(t, diff.RequiresNew())
	next := searchFixture(repo, "Stable", "Release/B")
	api.EXPECT().GetPolicyConfiguration(gomock.Any(), read).Return(initial, nil)
	api.EXPECT().UpdatePolicyConfiguration(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, args policy.UpdatePolicyConfigurationArgs) (*policy.PolicyConfiguration, error) {
		settings := args.Configuration.Settings.(map[string]any)
		require.Equal(t, initial.Settings.(map[string]any)["scope"], settings["scope"])
		require.Equal(t, map[string]any{"feature": false}, settings["unknown"])
		require.ElementsMatch(t, cfg["searchable_branches"], settings["searchBranches"])
		require.Equal(t, initial.Revision, args.Configuration.Revision)
		return next, nil
	})
	api.EXPECT().GetPolicyConfiguration(gomock.Any(), read).Return(next, nil)
	state, diags := r.Apply(ctx, d.State(), diff, clients)
	require.False(t, diags.HasError(), "%v", diags)
	diff, err = r.Diff(ctx, state, terraform.NewResourceConfigRaw(cfg), clients)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
	api.EXPECT().GetPolicyConfiguration(ctx, read).Return(initial, nil)
	api.EXPECT().UpdatePolicyConfiguration(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, args policy.UpdatePolicyConfigurationArgs) (*policy.PolicyConfiguration, error) {
		settings := args.Configuration.Settings.(map[string]any)
		require.NotContains(t, settings, "searchBranches")
		require.Contains(t, settings, "unknown")
		return args.Configuration, nil
	})
	require.Empty(t, r.DeleteContext(ctx, d, clients))
}

func TestSearchPolicyOwnership(t *testing.T) {
	for _, scenario := range []string{"existing", "other repo", "wrong type", "wrong scope", "missing", "disabled", "foreign key", "branch only", "shared flags", "multiple scopes"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := t.Context()
			api := azdosdkmocks.NewMockPolicyClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: ctx, PolicyClient: api}
			project, repo := uuid.NewString(), uuid.NewString()
			r := ResourceRepositoryPolicySearchableBranches()
			d := schema.TestResourceDataRaw(t, r.Schema, map[string]any{"project_id": project, "repository_ids": []any{repo}, "searchable_branches": []any{"Release/A"}})
			remote := searchFixture(repo, "Release/A")
			settings := remote.Settings.(map[string]any)
			if scenario == "existing" || scenario == "other repo" {
				other := searchFixture(repo, "Stable")
				if scenario == "other repo" {
					other = searchFixture(uuid.NewString(), "Stable")
				}
				api.EXPECT().GetPolicyConfigurations(ctx, policy.GetPolicyConfigurationsArgs{Project: &project, PolicyType: &searchPolicyType}).Return(&policy.GetPolicyConfigurationsResponseValue{Value: []policy.PolicyConfiguration{*other}}, nil)
				if scenario == "other repo" {
					api.EXPECT().CreatePolicyConfiguration(ctx, gomock.Any()).Return(remote, nil)
					api.EXPECT().GetPolicyConfiguration(ctx, gomock.Any()).Return(remote, nil)
				}
				require.Equal(t, scenario == "existing", r.CreateContext(ctx, d, clients).HasError())
				return
			}
			d.SetId("71")
			switch scenario {
			case "shared flags":
				remote.IsEnabled = converter.Bool(false)
				settings["other"] = true
				api.EXPECT().GetPolicyConfiguration(ctx, gomock.Any()).Return(remote, nil)
				require.True(t, r.UpdateContext(ctx, d, clients).HasError())
				return
			case "wrong type":
				remote.Type.Id = &ReservedNames
			case "wrong scope":
				remote = searchFixture(uuid.NewString(), "Stable")
			case "multiple scopes":
				settings["scope"] = []any{map[string]any{"repositoryId": repo}, map[string]any{"repositoryId": uuid.NewString()}}
			case "foreign key":
				delete(settings, "searchBranches")
			case "missing":
				remote.IsDeleted = converter.Bool(true)
			case "disabled":
				remote.IsEnabled = converter.Bool(false)
			}
			api.EXPECT().GetPolicyConfiguration(ctx, gomock.Any()).Return(remote, nil)
			if scenario == "branch only" {
				api.EXPECT().DeletePolicyConfiguration(ctx, policy.DeletePolicyConfigurationArgs{Project: &project, ConfigurationId: remote.Id}).Return(nil)
				require.Empty(t, r.DeleteContext(ctx, d, clients))
				return
			}
			diags := r.ReadContext(ctx, d, clients)
			switch scenario {
			case "missing":
				require.Empty(t, diags)
				require.Empty(t, d.Id())
			case "disabled":
				require.Empty(t, diags)
				require.Equal(t, false, d.Get("enabled"))
			default:
				require.True(t, diags.HasError())
				require.Equal(t, "71", d.Id())
			}
		})
	}
}
