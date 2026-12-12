package build

import (
	"encoding/json"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
	"github.com/stretchr/testify/require"
)

func TestBuildVariableValidation(t *testing.T) {
	r := ResourceBuildDefinition()
	fields := r.Schema["variable"].Elem.(*schema.Resource).Schema
	require.True(t, fields["secret_value"].Sensitive)
	require.False(t, fields["value"].Sensitive)
	require.True(t, r.Schema["variable_wo"].Elem.(*schema.Resource).Schema["value_wo"].WriteOnly)
	null := cty.NullVal(cty.String)
	input := cty.StringVal("sample-input")
	for _, tc := range []struct {
		name                    string
		isSecret, value, secret cty.Value
		invalid                 bool
	}{
		{"plain", cty.False, input, null, false},
		{"legacy", cty.True, null, input, false},
		{"upstream1167", cty.True, input, null, true},
		{"both", cty.True, input, input, true},
		{"missing flag", cty.NullVal(cty.Bool), null, input, true},
		{"unknown flag", cty.UnknownVal(cty.Bool), null, input, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := cty.ObjectVal(map[string]cty.Value{
				"variable": cty.SetVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{
					"name": cty.StringVal("example"), "is_secret": tc.isSecret,
					"value": tc.value, "secret_value": tc.secret,
				})}),
			})
			response := &schema.ValidateResourceConfigFuncResponse{}
			for _, validate := range r.ValidateRawResourceConfigFuncs {
				validate(t.Context(), schema.ValidateResourceConfigFuncRequest{RawConfig: raw}, response)
			}
			require.Equal(t, tc.invalid, response.Diagnostics.HasError())
			if tc.invalid {
				require.Contains(t, response.Diagnostics[0].Summary, "secret_value")
				require.NotContains(t, response.Diagnostics[0].Summary, "sample-input")
				_, err := expandVariables(r.Data(&terraform.InstanceState{RawConfig: raw}))
				require.ErrorContains(t, err, "secret_value")
			}
		})
	}
}

func TestBuildVariableRequests(t *testing.T) {
	r := ResourceBuildDefinition()
	config := func(name string, version int) map[string]interface{} {
		return map[string]interface{}{
			"project_id": "project", "name": name,
			"repository": []interface{}{map[string]interface{}{
				"repo_type": "TfsGit", "repo_id": "repo", "yml_path": "pipeline.yml",
			}},
			"variable": []interface{}{
				map[string]interface{}{"name": "plain", "value": "visible", "is_secret": false},
				map[string]interface{}{"name": "legacy", "is_secret": true, "secret_value": "initial"},
			},
			"variable_wo": []interface{}{
				map[string]interface{}{"name": "session", "value_wo_version": version},
			},
		}
	}
	var state *terraform.InstanceState
	for _, step := range []struct {
		name    string
		version int
		secret  string
		want    string
	}{
		{"create", 1, "first", `{"allowOverride":false,"isSecret":true,"value":"first"}`},
		{"rename", 1, "unplanned", `{"allowOverride":false,"isSecret":true}`},
		{"rotate", 2, "second", `{"allowOverride":false,"isSecret":true,"value":"second"}`},
	} {
		next := terraform.NewResourceConfigRaw(config(step.name, step.version))
		diff, err := r.Diff(t.Context(), state, next, nil)
		require.NoError(t, err)
		require.NotNil(t, diff)
		diff.RawConfig = cty.ObjectVal(map[string]cty.Value{
			"variable_wo": cty.ListVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{
				"name": cty.StringVal("session"), "value_wo": cty.StringVal(step.secret),
				"value_wo_version": cty.NumberIntVal(int64(step.version)), "allow_override": cty.False,
			})}),
		})
		d, err := schema.InternalMap(r.Schema).Data(state, diff)
		require.NoError(t, err)
		definition, _, err := expandBuildDefinition(d, nil)
		require.NoError(t, err)
		request := *definition.Variables
		check := func(name, want string) {
			t.Helper()
			body, err := json.Marshal(request[name])
			require.NoError(t, err)
			require.JSONEq(t, want, string(body))
		}
		check("plain", `{"allowOverride":true,"isSecret":false,"value":"visible"}`)
		if state == nil {
			check("legacy", `{"allowOverride":true,"isSecret":true,"value":"initial"}`)
		} else {
			check("legacy", `{"allowOverride":true,"isSecret":true}`)
		}
		check("session", step.want)
		// The API returns no value for either type of secret.
		for _, k := range []string{"legacy", "session"} {
			v := request[k]
			v.Value = nil
			request[k] = v
		}
		d.SetId("42")
		require.NoError(t, d.Set("variable", flattenBuildVariables(d, definition)))
		state = d.State()
		require.Empty(t, state.Attributes["variable_wo.0.value_wo"])
		require.Equal(t, 2, d.Get("variable.#"))
		after, err := r.Diff(t.Context(), state, next, nil)
		require.NoError(t, err)
		require.True(t, after.Empty())
	}
}

func TestBuildVariableRefresh(t *testing.T) {
	r := ResourceBuildDefinition()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"variable": []interface{}{
			map[string]interface{}{"name": "legacy", "is_secret": true, "secret_value": "known"},
			map[string]interface{}{"name": "promoted", "value": "old"},
		},
		"variable_wo": []interface{}{map[string]interface{}{"name": "session", "value_wo_version": 2}},
	})
	d.SetId("42")
	masked := build.BuildDefinitionVariable{Value: converter.String("api-echo"), IsSecret: converter.Bool(true)}
	remote := &build.BuildDefinition{Variables: &map[string]build.BuildDefinitionVariable{
		"legacy": masked, "promoted": masked, "imported": masked, "session": masked,
	}}
	require.NoError(t, d.Set("variable", flattenBuildVariables(d, remote)))
	require.Equal(t, 3, d.Get("variable.#"))
	for _, item := range d.Get("variable").(*schema.Set).List() {
		v := item.(map[string]interface{})
		require.Empty(t, v["value"])
		require.Equal(t, true, v["is_secret"])
		require.Equal(t, false, v["allow_override"])
		if v["name"] == "legacy" {
			require.Equal(t, "known", v["secret_value"])
		} else {
			require.Empty(t, v["secret_value"])
		}
	}
	vars, err := expandVariables(r.Data(d.State()))
	require.NoError(t, err)
	require.Nil(t, (*vars)["imported"].Value)
	require.Nil(t, (*vars)["promoted"].Value)
	flattenBuildVariables(d, &build.BuildDefinition{})
	require.Empty(t, d.Get("variable_wo"))
}

func TestBuildVariableLegacyUpdate(t *testing.T) {
	r := ResourceBuildDefinition()
	legacy := func(name, value string) map[string]interface{} {
		return map[string]interface{}{"name": name, "is_secret": true, "secret_value": value}
	}
	prior := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"variable": []interface{}{legacy("clear", "original"), legacy("rotate", "original")},
	})
	prior.SetId("42")
	next := terraform.NewResourceConfigRaw(map[string]interface{}{
		"variable": []interface{}{legacy("clear", ""), legacy("rotate", "new"), legacy("added", "")},
	})
	state := prior.State()
	diff, err := r.Diff(t.Context(), state, next, nil)
	require.NoError(t, err)
	diff.RawConfig = cty.ObjectVal(map[string]cty.Value{
		"variable": cty.SetVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{
			"name": cty.StringVal("clear"), "value": cty.NullVal(cty.String),
			"is_secret": cty.True, "secret_value": cty.StringVal(""),
		})}),
	})
	d, err := schema.InternalMap(r.Schema).Data(state, diff)
	require.NoError(t, err)
	vars, err := expandVariables(d)
	require.NoError(t, err)
	require.Equal(t, converter.String(""), (*vars)["clear"].Value)
	require.Equal(t, converter.String("new"), (*vars)["rotate"].Value)
	require.Equal(t, converter.String(""), (*vars)["added"].Value)
}
