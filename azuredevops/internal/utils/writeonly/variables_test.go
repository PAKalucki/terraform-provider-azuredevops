package writeonly

import (
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
)

func TestWriteOnlyVariableValidation(t *testing.T) {
	r := &schema.Resource{Schema: map[string]*schema.Schema{"variable_wo": VariableSchema()}}
	entry := func(value cty.Value) cty.Value {
		return cty.ObjectVal(map[string]cty.Value{
			"name":           cty.StringVal("token"),
			"value_wo":       value,
			"allow_override": cty.True,
		})
	}
	token := entry(cty.StringVal("dummy-secret"))
	for _, tc := range []struct {
		name string
		list cty.Value
		want string
	}{
		{"duplicate", cty.ListVal([]cty.Value{token, token}), "duplicate variable_wo"},
		{"null", cty.ListVal([]cty.Value{entry(cty.NullVal(cty.String))}), "requires value_wo"},
		{"unknown", cty.ListVal([]cty.Value{entry(cty.UnknownVal(cty.String))}), "must be known"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := dataWithRaw(t, r, nil, cty.ObjectVal(map[string]cty.Value{"variable_wo": tc.list}))
			got, err := Variables(d)
			require.ErrorContains(t, err, tc.want)
			require.NotContains(t, err.Error(), "dummy-secret")
			require.Empty(t, got)
		})
	}
	d := dataWithRaw(t, r, nil, cty.ObjectVal(map[string]cty.Value{"variable_wo": cty.ListVal([]cty.Value{token})}))
	got, err := Variables(d)
	require.NoError(t, err)
	require.Equal(t, []Variable{{Name: "token", Value: "dummy-secret", AllowOverride: true}}, got)
	require.NotContains(t, d.State().Attributes, "variable_wo.0.value_wo")
}

func TestRefreshWriteOnlyVariablesDetectsDrift(t *testing.T) {
	config := []interface{}{}
	for _, name := range []string{"missing", "token", "now-public"} {
		config = append(config, map[string]interface{}{"name": name, "value_wo_version": 3, "allow_override": true})
	}
	d := schema.TestResourceDataRaw(t, map[string]*schema.Schema{"variable_wo": VariableSchema()}, map[string]interface{}{"variable_wo": config})
	d.SetId("fixture")
	RefreshVariables(d, map[string]bool{"token": true, "now-public": false, "unmanaged": true})
	require.Equal(t, map[string]bool{"token": true}, VariableNames(d))
	require.Equal(t, 3, d.Get("variable_wo.0.value_wo_version"))
	require.Equal(t, true, d.Get("variable_wo.0.allow_override"))
	require.Empty(t, d.Get("variable_wo.0.value_wo"))
}
