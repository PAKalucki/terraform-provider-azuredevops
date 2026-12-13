package approvalsandchecks

import (
	"strings"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/utils/sdk/pipelineschecksextras"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
)

func TestApprovalKindReadAndPlan(t *testing.T) {
	project, approver := uuid.NewString(), uuid.NewString()
	for _, tc := range []struct{ kind, definition string }{
		{"approval", ""},
		{"approval", "26014962-64a0-49f4-885b-4b874119a5cc"},
		{"pre_check", "0f52a19b-c67e-468f-b8eb-0ae83b532c99"},
		{"post_check", "06441319-13fb-4756-b198-c2da116894a4"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			r := ResourceCheckApproval()
			settings := map[string]any{
				"approvers":    []any{map[string]any{"id": approver}},
				"instructions": "Verify release", "requesterCannotBeApprover": true, "minRequiredApprovers": float64(1),
			}
			if tc.definition != "" {
				settings["definitionRef"] = map[string]any{"id": strings.ToUpper(tc.definition)}
			}
			check := &pipelineschecksextras.CheckConfiguration{
				Id: converter.Int(53), Type: approvalAndCheckType.Approval, Version: converter.Int(3),
				Resource: &pipelineschecksextras.Resource{Id: converter.String("12"), Type: converter.String("environment")},
				Settings: settings, Timeout: converter.Int(47),
			}
			d := r.Data(nil)
			d.SetId(project + "/53")
			_, err := r.Importer.StateContext(t.Context(), d, nil)
			require.NoError(t, err)
			require.NoError(t, flattenCheckApproval(d, check, project))
			require.Equal(t, tc.kind, d.Get("approval_kind"))
			out, _, err := expandCheckApproval(d)
			require.NoError(t, err)
			require.Equal(t, 53, *out.Id)
			require.Equal(t, 47, *out.Timeout)
			payload := out.Settings.(map[string]any)
			require.Equal(t, settings["approvers"], payload["approvers"])
			require.Equal(t, true, payload["requesterCannotBeApprover"])
			if tc.kind == "approval" {
				require.NotContains(t, payload, "definitionRef")
			} else {
				require.Equal(t, map[string]any{"id": tc.definition}, payload["definitionRef"])
			}
			config := map[string]any{
				"project_id": project, "target_resource_type": "environment", "target_resource_id": "12",
				"timeout": 47, "instructions": "Verify release", "minimum_required_approvers": 1, "approvers": []any{approver},
			}
			if tc.kind != "approval" {
				config["approval_kind"] = tc.kind
			}
			diff, err := r.Diff(t.Context(), d.State(), terraform.NewResourceConfigRaw(config), nil)
			require.NoError(t, err)
			require.True(t, diff.Empty(), "%v", diff)

			config["approval_kind"] = "approval"
			if tc.kind == "approval" {
				config["approval_kind"] = "post_check"
			}
			diff, err = r.Diff(t.Context(), d.State(), terraform.NewResourceConfigRaw(config), nil)
			require.NoError(t, err)
			require.False(t, diff.RequiresNew())
			require.Contains(t, diff.Attributes, "approval_kind")
			updated, err := schema.InternalMap(r.Schema).Data(d.State(), diff)
			require.NoError(t, err)
			out, _, err = expandCheckApproval(updated)
			require.NoError(t, err)
			require.Equal(t, map[string]any{"id": approvalDefinitions[config["approval_kind"].(string)]}, out.Settings.(map[string]any)["definitionRef"])
		})
	}
}

func TestApprovalKindInvalid(t *testing.T) {
	r := ResourceCheckApproval()
	_, errs := r.Schema["approval_kind"].ValidateFunc("other", "approval_kind")
	require.NotEmpty(t, errs)
	d := r.Data(nil)
	for _, ref := range []any{nil, 5, map[string]any{}, map[string]any{"id": "unknown"}, map[string]any{"id": 5}} {
		check := &pipelineschecksextras.CheckConfiguration{Type: approvalAndCheckType.Approval, Settings: map[string]any{"definitionRef": ref}}
		require.ErrorContains(t, flattenCheckApproval(d, check, uuid.NewString()), "definitionRef")
	}
}
