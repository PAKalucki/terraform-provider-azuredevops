package taskagent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/taskagent"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestVariableGroupPermissionOnlyUpdate(t *testing.T) {
	const project = "00000000-0000-0000-0000-000000000001"
	r := ResourceVariableGroup()
	config := map[string]interface{}{
		"project_id": project, "name": "sample", "allow_access": false,
		"variable": []interface{}{
			map[string]interface{}{"name": "token", "is_secret": true, "secret_value": "original"},
		},
	}
	prior := schema.TestResourceDataRaw(t, r.Schema, config)
	prior.SetId("10")
	state := prior.State()
	config["allow_access"] = true
	next := terraform.NewResourceConfigRaw(config)
	diff, err := r.Diff(t.Context(), state, next, nil)
	require.NoError(t, err)
	require.NotNil(t, diff)
	diff.RawConfig = cty.ObjectVal(map[string]cty.Value{"variable": cty.NullVal(cty.String)})
	ctrl := gomock.NewController(t)
	groups := azdosdkmocks.NewMockTaskagentClient(ctrl)
	auth := azdosdkmocks.NewMockBuildClient(ctrl)
	clients := &client.AggregatedClient{Ctx: t.Context(), TaskAgentClient: groups, BuildClient: auth}
	refs := &[]build.DefinitionResourceReference{{
		Id: converter.String("10"), Type: converter.String("variablegroup"),
		Name: converter.String("sample"), Authorized: converter.Bool(true),
	}}
	auth.EXPECT().AuthorizeProjectResources(clients.Ctx, build.AuthorizeProjectResourcesArgs{Project: converter.String(project), Resources: refs}).Return(refs, nil)
	groups.EXPECT().GetVariableGroup(clients.Ctx, taskagent.GetVariableGroupArgs{Project: converter.String(project), GroupId: converter.Int(10)}).Return(&taskagent.VariableGroup{
		Id: converter.Int(10), Name: converter.String("sample"),
		Variables: &map[string]interface{}{"token": map[string]interface{}{"value": nil, "isSecret": true}},
	}, nil)
	auth.EXPECT().GetProjectResources(clients.Ctx, gomock.Any()).Return(refs, nil)
	// No UpdateVariableGroup call should be made for an authorization-only plan.
	updated, diags := r.Apply(t.Context(), state, diff, clients)
	require.False(t, diags.HasError(), "%v", diags)
	after, err := r.Diff(t.Context(), updated, next, nil)
	require.NoError(t, err)
	require.True(t, after.Empty())
}

func TestVariableGroupSecretCreation(t *testing.T) {
	r := ResourceVariableGroup()
	config := terraform.NewResourceConfigRaw(map[string]interface{}{
		"project_id": "00000000-0000-0000-0000-000000000001", "name": "sample",
		"variable": []interface{}{
			map[string]interface{}{"name": "token", "is_secret": true, "secret_value": "initial"},
		},
		"variable_wo": []interface{}{
			map[string]interface{}{"name": "session", "value_wo_version": 1},
		},
	})
	diff, err := r.Diff(t.Context(), nil, config, nil)
	require.NoError(t, err)
	diff.RawConfig = cty.ObjectVal(map[string]cty.Value{
		"variable":    cty.NullVal(cty.String),
		"variable_wo": cty.ListVal([]cty.Value{rawSecret("session", "initial-ephemeral", 1)}),
	})
	data, err := schema.InternalMap(r.Schema).Data(nil, diff)
	require.NoError(t, err)
	params, _, err := expandVariableGroupParameters(nil, data)
	require.NoError(t, err)
	body, err := json.Marshal(params.Variables)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"token":{"value":"initial","isSecret":true},
		"session":{"value":"initial-ephemeral","isSecret":true}
	}`, string(body))
}

func rawSecret(name, value string, version int64) cty.Value {
	return cty.ObjectVal(map[string]cty.Value{
		"name": cty.StringVal(name), "value_wo": cty.StringVal(value),
		"value_wo_version": cty.NumberIntVal(version), "allow_override": cty.False,
	})
}

func TestVariableGroupSecretUpdates(t *testing.T) {
	secret := func(name, value string) map[string]interface{} {
		return map[string]interface{}{"name": name, "is_secret": true, "secret_value": value}
	}
	revision := func(name string, version int) map[string]interface{} {
		return map[string]interface{}{"name": name, "value_wo_version": version}
	}
	config := func(variables, writeOnly []interface{}) map[string]interface{} {
		return map[string]interface{}{
			"project_id": "00000000-0000-0000-0000-000000000001",
			"name":       "sample", "variable": variables, "variable_wo": writeOnly,
		}
	}
	r := ResourceVariableGroup()
	prior := schema.TestResourceDataRaw(t, r.Schema, config([]interface{}{
		secret("preserve", "prior-secret"),
		secret("rotate", "old"),
		secret("rename", "rename-secret"),
		secret("clear", "old"),
		map[string]interface{}{"name": "promote", "value": "old"},
		map[string]interface{}{"name": "plain", "value": "old"},
	}, []interface{}{revision("unchanged", 1), revision("rotated", 2)}))
	prior.SetId("10")
	next := config([]interface{}{
		map[string]interface{}{"name": "plain", "value": "new"},
		secret("rotate", "new-secret"),
		secret("renamed", "rename-secret"),
		secret("promote", "old"),
		secret("preserve", "prior-secret"),
		secret("clear", ""),
		secret("added", "added-secret"),
	}, []interface{}{revision("rotated", 3), revision("unchanged", 1), revision("addedwo", 1)})
	state := prior.State()
	diff, err := r.Diff(t.Context(), state, terraform.NewResourceConfigRaw(next), nil)
	require.NoError(t, err)
	require.NotNil(t, diff)
	// Raw config contains ephemeral inputs that are absent from the SDK diff.
	diff.RawConfig = cty.ObjectVal(map[string]cty.Value{
		"variable": cty.NullVal(cty.String),
		"variable_wo": cty.ListVal([]cty.Value{
			rawSecret("rotated", "new-ephemeral", 3),
			rawSecret("unchanged", "unplanned-ephemeral", 1),
			rawSecret("addedwo", "added-ephemeral", 1),
		}),
	})
	// Check the serialized body. A nil SDK pointer with omitempty drops the key.
	const expected = `{
		"plain":{"value":"new","isSecret":false},
		"preserve":{"value":null,"isSecret":true},
		"rotate":{"value":"new-secret","isSecret":true},
		"renamed":{"value":"rename-secret","isSecret":true},
		"promote":{"value":"old","isSecret":true},
		"clear":{"value":"","isSecret":true},
		"added":{"value":"added-secret","isSecret":true},
		"addedwo":{"value":"added-ephemeral","isSecret":true},
		"unchanged":{"value":null,"isSecret":true},
		"rotated":{"value":"new-ephemeral","isSecret":true}
	}`
	ctrl := gomock.NewController(t)
	groups := azdosdkmocks.NewMockTaskagentClient(ctrl)
	auth := azdosdkmocks.NewMockBuildClient(ctrl)
	clients := &client.AggregatedClient{Ctx: t.Context(), TaskAgentClient: groups, BuildClient: auth}
	group := &taskagent.VariableGroup{Id: converter.Int(10), Name: converter.String("sample")}
	groups.EXPECT().UpdateVariableGroup(clients.Ctx, gomock.Any()).DoAndReturn(func(_ context.Context, args taskagent.UpdateVariableGroupArgs) (*taskagent.VariableGroup, error) {
		body, err := json.Marshal(args.VariableGroupParameters.Variables)
		require.NoError(t, err)
		require.JSONEq(t, expected, string(body))
		// Model the API masking every secret on both PUT and GET.
		require.NoError(t, json.Unmarshal(body, &group.Variables))
		for _, variable := range *group.Variables {
			entry := variable.(map[string]interface{})
			if entry["isSecret"].(bool) {
				entry["value"] = nil
			}
		}
		return group, nil
	})
	groups.EXPECT().GetVariableGroup(clients.Ctx, gomock.Any()).Return(group, nil)
	auth.EXPECT().GetProjectResources(clients.Ctx, gomock.Any()).Return(nil, nil)
	updated, diags := r.Apply(t.Context(), state, diff, clients)
	require.False(t, diags.HasError(), "%v", diags)
	require.Empty(t, updated.Attributes["variable_wo.0.value_wo"])
	after, err := r.Diff(t.Context(), updated, terraform.NewResourceConfigRaw(next), nil)
	require.NoError(t, err)
	require.True(t, after.Empty())
}

func TestVariableGroupRejectsPlainValueForSecret(t *testing.T) {
	r := ResourceVariableGroup()
	for _, value := range []cty.Value{cty.StringVal("dummy-credential"), cty.NullVal(cty.String)} {
		state := &terraform.InstanceState{RawConfig: cty.ObjectVal(map[string]cty.Value{
			"variable": cty.SetVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{
				"name": cty.StringVal("sample"), "value": value,
				"is_secret": cty.True, "secret_value": cty.NullVal(cty.String),
			})}),
		})}
		_, _, err := expandVariableGroupParameters(nil, r.Data(state))
		require.ErrorContains(t, err, "secret_value")
		require.NotContains(t, err.Error(), "dummy-credential")
	}
}
