package branch

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/policy"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func reviewerPolicyConfig(project, repo string) map[string]interface{} {
	return map[string]interface{}{
		"project_id": project, "enabled": true, "blocking": true,
		"settings": []interface{}{map[string]interface{}{
			"reviewer_count": 1,
			"scope": []interface{}{
				map[string]interface{}{"match_type": "Exact", "repository_id": repo, "repository_ref": "refs/heads/main"},
				map[string]interface{}{"match_type": "Prefix", "repository_ref": "refs/heads/releases/"},
			},
		}},
	}
}

func TestBranchPolicyRefreshDrift(t *testing.T) {
	project, repo := uuid.NewString(), uuid.NewString()
	config := reviewerPolicyConfig(project, repo)
	r := ResourceBranchPolicyMinReviewers()
	for _, tc := range []struct {
		name                      string
		drift, deleted, wrongType bool
	}{
		{name: "revision only"},
		{name: "changed reviewer count and enabled", drift: true},
		{name: "removed configuration ID", deleted: true},
		{name: "wrong type imported", wrongType: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := azdosdkmocks.NewMockPolicyClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: context.Background(), PolicyClient: api}
			d := schema.TestResourceDataRaw(t, r.Schema, config)
			d.SetId("10")
			current, _, err := minReviewersExpandFunc(d, MinReviewerCount)
			require.NoError(t, err)
			current.Revision = converter.Int(2)
			if tc.deleted {
				current.IsDeleted = converter.Bool(true)
			}
			if tc.drift {
				current.IsEnabled = converter.Bool(false)
				current.Settings.(map[string]interface{})["minimumApproverCount"] = 3
			}
			if tc.wrongType {
				current.Type.Id = &BuildValidation
			}
			api.EXPECT().GetPolicyConfiguration(clients.Ctx, policy.GetPolicyConfigurationArgs{
				Project: &project, ConfigurationId: converter.Int(10),
			}).Return(current, nil)
			state, diags := r.RefreshWithoutUpgrade(clients.Ctx, d.State(), clients)
			if tc.wrongType {
				require.True(t, diags.HasError())
				require.Contains(t, diags[0].Summary, "type")
				return
			}
			require.False(t, diags.HasError(), "%v", diags)
			if tc.deleted {
				require.Nil(t, state)
				return
			}
			require.Equal(t, "10", state.ID)
			diff, err := r.Diff(clients.Ctx, state, terraform.NewResourceConfigRaw(config), nil)
			require.NoError(t, err)
			if !tc.drift {
				require.True(t, diff.Empty(), "%v", diff)
				return
			}
			require.False(t, diff.RequiresNew())
			require.Equal(t, "false", diff.Attributes["enabled"].Old)
			require.Equal(t, "true", diff.Attributes["enabled"].New)
			require.Equal(t, "3", diff.Attributes["settings.0.reviewer_count"].Old)
			require.Equal(t, "1", diff.Attributes["settings.0.reviewer_count"].New)
		})
	}
}

func TestBranchPolicyConflictDiagnostic(t *testing.T) {
	project, repo := uuid.NewString(), uuid.NewString()
	r := ResourceBranchPolicyMinReviewers()
	main := map[string]interface{}{"repositoryId": strings.ToUpper(repo), "matchKind": "exact", "refName": "refs/heads/main"}
	releases := map[string]interface{}{"repositoryId": nil, "matchKind": "prefix", "refName": "refs/heads/releases/"}
	other := map[string]interface{}{"repositoryId": repo, "matchKind": "exact", "refName": "refs/heads/Main"}
	config := func(id int, scopes ...map[string]interface{}) policy.PolicyConfiguration {
		return policy.PolicyConfiguration{
			Id: &id, Type: &policy.PolicyTypeRef{Id: &MinReviewerCount},
			Settings: map[string]interface{}{"scope": scopes},
		}
	}
	deleted := config(8, main, releases)
	deleted.IsDeleted = converter.Bool(true)
	wrongType := config(9, main, releases)
	wrongType.Type.Id = &AutoReviewers
	overlap := []policy.PolicyConfiguration{config(1, main), config(2, other, releases), config(3, main, main), deleted, wrongType}
	for _, tc := range []struct {
		name   string
		result policy.GetPolicyConfigurationsResponseValue
		want   string
	}{
		{name: "partial overlap", result: policy.GetPolicyConfigurationsResponseValue{Value: overlap}},
		{name: "all scopes match in different order", result: policy.GetPolicyConfigurationsResponseValue{Value: append(overlap, config(12, releases, main))}, want: project + "/12"},
		{name: "ambiguous", result: policy.GetPolicyConfigurationsResponseValue{Value: []policy.PolicyConfiguration{config(12, main, releases), config(13, releases, main)}}, want: "multiple"},
		{name: "incomplete list", result: policy.GetPolicyConfigurationsResponseValue{Value: []policy.PolicyConfiguration{config(12, main, releases)}, ContinuationToken: "next"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := azdosdkmocks.NewMockPolicyClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: context.Background(), PolicyClient: api}
			diff, err := r.Diff(clients.Ctx, nil, terraform.NewResourceConfigRaw(reviewerPolicyConfig(project, repo)), nil)
			require.NoError(t, err)
			api.EXPECT().CreatePolicyConfiguration(clients.Ctx, gomock.Any()).Return(nil, azuredevops.WrappedError{
				StatusCode: converter.Int(http.StatusConflict), Message: converter.String("duplicate policy"),
			})
			api.EXPECT().GetPolicyConfigurations(clients.Ctx, policy.GetPolicyConfigurationsArgs{
				Project: &project, PolicyType: &MinReviewerCount,
			}).Return(&tc.result, nil)
			state, diags := r.Apply(clients.Ctx, nil, diff, clients)
			require.Nil(t, state)
			require.True(t, diags.HasError())
			require.Contains(t, diags[0].Summary, "duplicate policy")
			if tc.want == "" {
				require.Equal(t, "creating policy in Azure DevOps: duplicate policy", diags[0].Summary)
			} else {
				require.Contains(t, diags[0].Summary, tc.want)
			}
		})
	}
}

func TestBranchPolicySuccessfulCreateUsesReturnedID(t *testing.T) {
	api := azdosdkmocks.NewMockPolicyClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: context.Background(), PolicyClient: api}
	r := ResourceBranchPolicyMinReviewers()
	project, repo := uuid.NewString(), uuid.NewString()
	config := reviewerPolicyConfig(project, repo)
	diff, err := r.Diff(clients.Ctx, nil, terraform.NewResourceConfigRaw(config), nil)
	require.NoError(t, err)
	d := schema.TestResourceDataRaw(t, r.Schema, config)
	created, _, err := minReviewersExpandFunc(d, MinReviewerCount)
	require.NoError(t, err)
	created.Id = converter.Int(31)
	// Successful creates must never look for other policies on the same scopes.
	api.EXPECT().CreatePolicyConfiguration(clients.Ctx, gomock.Any()).Return(created, nil)
	api.EXPECT().GetPolicyConfiguration(clients.Ctx, policy.GetPolicyConfigurationArgs{
		Project: &project, ConfigurationId: created.Id,
	}).Return(created, nil)
	state, diags := r.Apply(clients.Ctx, nil, diff, clients)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, "31", state.ID)
}
