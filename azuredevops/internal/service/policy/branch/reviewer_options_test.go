package branch

import (
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
)

func TestReviewerVoteOptionValidation(t *testing.T) {
	r := ResourceBranchPolicyMinReviewers()
	for _, resetKey := range []string{"on_push_reset_approved_votes", "on_push_reset_all_votes"} {
		for _, tc := range []struct {
			name        string
			last, reset bool
		}{
			{"reset", false, true},
			{"last", true, false},
			{"neither", false, false},
			{"conflict", true, true},
		} {
			t.Run(resetKey+"/"+tc.name, func(t *testing.T) {
				values := map[string]interface{}{
					"reviewer_count":                 1,
					"on_last_iteration_require_vote": tc.last,
					resetKey:                         tc.reset,
					"scope":                          []interface{}{map[string]interface{}{"match_type": "DefaultBranch"}},
				}
				config := map[string]interface{}{"project_id": "project", "settings": []interface{}{values}}
				// SDK schema validation checks presence. Value comparisons run in the raw validator.
				require.False(t, r.Validate(terraform.NewResourceConfigRaw(config)).HasError())
				settings := map[string]cty.Value{
					"on_last_iteration_require_vote": cty.BoolVal(tc.last),
					"on_push_reset_approved_votes":   cty.NullVal(cty.Bool),
					"on_push_reset_all_votes":        cty.NullVal(cty.Bool),
				}
				settings[resetKey] = cty.BoolVal(tc.reset)
				raw := cty.ObjectVal(map[string]cty.Value{"settings": cty.ListVal([]cty.Value{cty.ObjectVal(settings)})})
				response := &schema.ValidateResourceConfigFuncResponse{}
				for _, validate := range r.ValidateRawResourceConfigFuncs {
					validate(t.Context(), schema.ValidateResourceConfigFuncRequest{RawConfig: raw}, response)
				}
				require.Equal(t, tc.last && tc.reset, response.Diagnostics.HasError())
				_, err := r.Diff(t.Context(), nil, terraform.NewResourceConfigRaw(config), nil)
				require.Equal(t, tc.last && tc.reset, err != nil)
			})
		}
	}
}

func TestReviewerVoteOptionsDeferUnknownValues(t *testing.T) {
	block := cty.ObjectVal(map[string]cty.Value{
		"on_last_iteration_require_vote": cty.True,
		"on_push_reset_approved_votes":   cty.UnknownVal(cty.Bool),
		"on_push_reset_all_votes":        cty.NullVal(cty.Bool),
	})
	for _, settings := range []cty.Value{
		cty.UnknownVal(cty.List(block.Type())),
		cty.ListValEmpty(block.Type()),
		cty.ListVal([]cty.Value{cty.UnknownVal(block.Type())}),
		cty.ListVal([]cty.Value{block}),
	} {
		raw := cty.ObjectVal(map[string]cty.Value{"settings": settings})
		response := &schema.ValidateResourceConfigFuncResponse{}
		validateReviewerVoteOptions(t.Context(), schema.ValidateResourceConfigFuncRequest{RawConfig: raw}, response)
		require.Empty(t, response.Diagnostics)
	}
}

func TestReviewerVoteOnEachIterationRoundTrip(t *testing.T) {
	r := ResourceBranchPolicyMinReviewers()
	settings := map[string]interface{}{
		"on_each_iteration_require_vote": true,
		"on_last_iteration_require_vote": true,
		"reviewer_count":                 1,
		"scope":                          []interface{}{map[string]interface{}{"match_type": "DefaultBranch"}},
	}
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"project_id": "project", "settings": []interface{}{settings}})
	config, project, err := minReviewersExpandFunc(d, MinReviewerCount)
	require.NoError(t, err)
	require.Equal(t, true, config.Settings.(map[string]interface{})["requireVoteOnEachIteration"])
	imported := r.Data(nil)
	require.NoError(t, minReviewersFlattenFunc(imported, config, project))
	require.Equal(t, true, imported.Get("settings.0.on_each_iteration_require_vote"))
}
