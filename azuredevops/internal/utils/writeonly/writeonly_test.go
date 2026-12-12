package writeonly

import (
	"errors"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
)

func dataWithRaw(t *testing.T, r *schema.Resource, config map[string]interface{}, raw cty.Value) *schema.ResourceData {
	t.Helper()
	initial := schema.TestResourceDataRaw(t, r.Schema, config)
	initial.SetId("test")
	state := initial.State()
	state.RawConfig = raw
	return r.Data(state)
}

func TestSecretReadDoesNotPopulateLegacyState(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "error"}[failure], func(t *testing.T) {
			r := Resource(&schema.Resource{Schema: map[string]*schema.Schema{"password": {Type: schema.TypeString, Required: true, Sensitive: true}}, Create: func(d *schema.ResourceData, _ interface{}) error {
				require.Equal(t, "ephemeral-secret", Get(d, "password"))
				require.Empty(t, d.Get("password"))
				// Model a server echo in a legacy flattener, including a failed callback.
				d.Set("password", "ephemeral-secret")
				d.SetId("endpoint")
				if failure {
					return errors.New("upstream failure")
				}
				return nil
			}, Read: schema.Noop, Delete: schema.RemoveFromState})
			raw := cty.ObjectVal(map[string]cty.Value{"password_wo": cty.StringVal("ephemeral-secret")})
			d := dataWithRaw(t, r, map[string]interface{}{"password_wo_version": 1}, raw)
			err := r.Create(d, nil) //nolint:staticcheck // Exercise and wrap existing legacy SDK callbacks without changing their lifecycle.
			require.Equal(t, failure, err != nil)
			require.Empty(t, d.Get("password"))
			require.NotContains(t, d.State().Attributes, "password_wo")
			require.NotContains(t, d.State().Attributes["password"], "ephemeral-secret")
		})
	}
}

func TestOmittedLegacyMapStaysAbsentOnRefresh(t *testing.T) {
	r := Resource(&schema.Resource{Schema: map[string]*schema.Schema{
		"parameters": {Type: schema.TypeMap, Optional: true, Sensitive: true, Elem: &schema.Schema{Type: schema.TypeString}},
	}, Create: schema.Noop, Read: schema.Noop, Delete: schema.RemoveFromState})
	d := dataWithRaw(t, r, map[string]interface{}{"parameters_wo_version": 1}, cty.NullVal(cty.EmptyObject))
	require.NoError(t, r.Read(d, nil)) //nolint:staticcheck // Exercise the wrapped legacy read callback.
	require.NotContains(t, d.State().Attributes, "parameters.%")
}

func TestNestedSecretsAndMapSecrets(t *testing.T) {
	r := Resource(&schema.Resource{Schema: map[string]*schema.Schema{
		"auth":       {Type: schema.TypeList, Optional: true, MaxItems: 1, Elem: &schema.Resource{Schema: map[string]*schema.Schema{"token": {Type: schema.TypeString, Required: true, Sensitive: true}}}},
		"parameters": {Type: schema.TypeMap, Optional: true, Sensitive: true, Elem: &schema.Schema{Type: schema.TypeString}},
	}, Read: func(d *schema.ResourceData, _ interface{}) error {
		d.Set("auth", []interface{}{map[string]interface{}{"token": "echo", "token_wo_version": 1}})
		d.Set("parameters", map[string]interface{}{"token": "echo"})
		return nil
	}, Create: schema.Noop, Delete: schema.RemoveFromState})
	raw := cty.ObjectVal(map[string]cty.Value{"auth": cty.ListVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{"token_wo": cty.StringVal("nested-secret")})}), "parameters_wo": cty.StringVal(`{"token":"map-secret"}`)})
	d := dataWithRaw(t, r, map[string]interface{}{"auth": []interface{}{map[string]interface{}{"token_wo_version": 1}}, "parameters_wo_version": 1}, raw)
	require.Equal(t, "nested-secret", Get(d, "auth").([]interface{})[0].(map[string]interface{})["token"])
	require.Equal(t, "map-secret", Get(d, "parameters").(map[string]interface{})["token"])
	require.Empty(t, d.Get("auth.0.token"))
	require.NoError(t, r.Read(d, nil)) //nolint:staticcheck // Exercise and wrap existing legacy SDK callbacks without changing their lifecycle.
	require.Empty(t, d.Get("auth.0.token"))
	require.Empty(t, d.Get("parameters"))
}

func TestVersionAndAuthenticationValidation(t *testing.T) {
	r := Resource(&schema.Resource{Schema: map[string]*schema.Schema{
		"password": {Type: schema.TypeString, Optional: true, Sensitive: true, RequiredWith: []string{"username"}},
		"username": {Type: schema.TypeString, Optional: true, RequiredWith: []string{"password"}},
	}, Create: schema.Noop, Read: schema.Noop, Update: schema.Noop, Delete: schema.RemoveFromState})
	for _, tc := range []struct {
		name      string
		config    map[string]interface{}
		wantError bool
	}{
		{"legacy", map[string]interface{}{"username": "user", "password": "legacy"}, false},
		{"write only", map[string]interface{}{"username": "user", "password_wo": "secret", "password_wo_version": 1}, false},
		{"no version", map[string]interface{}{"username": "user", "password_wo": "secret"}, true},
		{"no value", map[string]interface{}{"username": "user", "password_wo_version": 1}, true},
		{"no username", map[string]interface{}{"password_wo": "secret", "password_wo_version": 1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := map[string]cty.Value{}
			for k, v := range tc.config {
				switch v := v.(type) {
				case string:
					raw[k] = cty.StringVal(v)
				case int:
					raw[k] = cty.NumberIntVal(int64(v))
				}
			}
			d := dataWithRaw(t, r, tc.config, cty.ObjectVal(raw))
			err := r.Create(d, nil) //nolint:staticcheck // Exercise and wrap existing legacy SDK callbacks without changing their lifecycle.
			require.Equal(t, tc.wantError, err != nil, "%v", err)
		})
	}
}

func TestSecretValidationDoesNotEchoValue(t *testing.T) {
	r := Resource(&schema.Resource{Schema: map[string]*schema.Schema{"password": {Type: schema.TypeString, Required: true, Sensitive: true, ValidateFunc: func(v interface{}, k string) ([]string, []error) { return nil, []error{errors.New(v.(string))} }}}})
	_, errs := r.Schema["password_wo"].ValidateFunc("do-not-print-me", "password_wo")
	require.Len(t, errs, 1)
	require.NotContains(t, errs[0].Error(), "do-not-print-me")
}
