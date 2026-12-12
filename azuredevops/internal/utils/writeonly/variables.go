package writeonly

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// VariableSchema uses a list because write-only attributes cannot occur in sets.
func VariableSchema() *schema.Schema {
	return &schema.Schema{Type: schema.TypeList, Optional: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{
		"name":             {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringIsNotWhiteSpace},
		"value_wo":         {Type: schema.TypeString, Required: true, Sensitive: true, WriteOnly: true},
		"value_wo_version": {Type: schema.TypeInt, Required: true, ValidateFunc: validation.IntAtLeast(1)},
		"allow_override":   {Type: schema.TypeBool, Optional: true, Default: false},
	}}}
}

type Variable struct {
	Name          string
	Value         string
	AllowOverride bool
}

func Variables(d *schema.ResourceData) ([]Variable, error) {
	raw := Raw(d, "variable_wo")
	if raw.IsNull() {
		return nil, nil
	}
	if !raw.IsWhollyKnown() {
		return nil, fmt.Errorf("variable_wo must be known during apply")
	}
	result := []Variable{}
	seen := map[string]bool{}
	for it := raw.ElementIterator(); it.Next(); {
		_, item := it.Element()
		name := item.GetAttr("name").AsString()
		if seen[name] {
			return nil, fmt.Errorf("duplicate variable_wo name %q", name)
		}
		seen[name] = true
		value := item.GetAttr("value_wo")
		if value.IsNull() {
			return nil, fmt.Errorf("variable_wo %q requires value_wo", name)
		}
		override := item.GetAttr("allow_override")
		result = append(result, Variable{Name: name, Value: value.AsString(), AllowOverride: !override.IsNull() && override.True()})
	}
	return result, nil
}

func VariableNames(d *schema.ResourceData) map[string]bool {
	names := map[string]bool{}
	if items, ok := d.Get("variable_wo").([]interface{}); ok {
		for _, item := range items {
			names[item.(map[string]interface{})["name"].(string)] = true
		}
	}
	return names
}

// RefreshVariables drops missing/non-secret remote variables from the list so a
// subsequent plan restores them. Secret values are never populated from the API.
func RefreshVariables(d *schema.ResourceData, remote map[string]bool) {
	items, ok := d.Get("variable_wo").([]interface{})
	if !ok {
		return
	}
	values := []interface{}{}
	for _, item := range items {
		m := item.(map[string]interface{})
		if remote[m["name"].(string)] {
			m["value_wo"] = nil
			values = append(values, m)
		}
	}
	d.Set("variable_wo", values)
}
