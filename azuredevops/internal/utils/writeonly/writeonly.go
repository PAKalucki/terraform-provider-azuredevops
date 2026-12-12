// Package writeonly adds opt-in, non-persistent alternatives to secret inputs.
// API expanders read secrets from raw configuration; they are never copied into
// the legacy ResourceData fields. Versions, not secret values, drive updates.
package writeonly

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

type Reader interface {
	Get(string) interface{}
	GetRawConfig() cty.Value
}

type field struct {
	path         string
	schema       *schema.Schema
	requiredWith []string
}

// Resource decorates a managed resource. Set members are deliberately excluded:
// SDKv2 forbids write-only attributes inside sets. Collections use variable_wo.
func Resource(r *schema.Resource) *schema.Resource {
	fields := map[string]*field{}
	var collect func(map[string]*schema.Schema, string)
	collect = func(attrs map[string]*schema.Schema, prefix string) {
		for name, s := range attrs {
			path := prefix + name
			if child, ok := s.Elem.(*schema.Resource); ok && s.Type == schema.TypeList {
				collect(child.Schema, path+".0.")
			}
			if s.Sensitive && !s.WriteOnly && !s.Computed && (s.Type == schema.TypeString || s.Type == schema.TypeMap) {
				fields[path] = &field{path: path, schema: s, requiredWith: append([]string(nil), s.RequiredWith...)}
			}
		}
	}
	collect(r.Schema, "")
	if len(fields) == 0 {
		return r
	}
	// Snapshot before extending the maps to avoid revisiting newly added fields.
	paths := make([]string, 0, len(fields))
	for path := range fields {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		f := fields[path]
		attrs, name := schemaAt(r.Schema, path)
		s := f.schema
		wo := attrs[name+"_wo"]
		if wo == nil {
			wo = &schema.Schema{
				Type: schema.TypeString, Optional: true, WriteOnly: true, Sensitive: true,
				Description: "Write-only alternative to " + name + ". Requires Terraform 1.11+. Increment " + name + "_wo_version to rotate; the value is not stored in plans or state.",
			}
			if s.Type == schema.TypeMap {
				wo.Description += " Supply a JSON object of string values using jsonencode()."
			}
			attrs[name+"_wo"] = wo
		}
		// Validation messages deliberately do not include secret values.
		wo.ValidateFunc = func(value interface{}, key string) ([]string, []error) {
			if s.Type == schema.TypeMap {
				var values map[string]string
				if err := json.Unmarshal([]byte(value.(string)), &values); err != nil || values == nil {
					return nil, []error{fmt.Errorf("%s must encode a JSON object with string values", key)}
				}
			}
			if s.Type == schema.TypeString && s.ValidateFunc != nil {
				_, errs := s.ValidateFunc(value, key)
				if len(errs) > 0 {
					return nil, []error{fmt.Errorf("%s does not satisfy the secret's validation rules", key)}
				}
			}
			return nil, nil
		}
		attrs[name+"_wo_version"] = &schema.Schema{
			Type: schema.TypeInt, Optional: true, ForceNew: s.ForceNew, ValidateFunc: validation.IntAtLeast(1),
			Description: "Positive revision of " + name + "_wo. Increment to submit a changed secret.",
		}
		if s.Required {
			s.Required = false
			s.Optional = true
			s.ExactlyOneOf = []string{path, path + "_wo"}
		}
		s.ConflictsWith = append(s.ConflictsWith, path+"_wo")
		wo.ConflictsWith = append(append([]string(nil), s.ConflictsWith[:len(s.ConflictsWith)-1]...), path)
		wo.ExactlyOneOf = append([]string(nil), s.ExactlyOneOf...)
		wo.AtLeastOneOf = append([]string(nil), s.AtLeastOneOf...)
	}
	// Extend cross-field authentication alternatives, including fields which are
	// not secrets (for example the username paired with a password).
	var requirements []field
	var extend func(map[string]*schema.Schema, string)
	expandPaths := func(paths []string) []string {
		result := append([]string(nil), paths...)
		for _, path := range paths {
			if _, ok := fields[path]; ok {
				found := false
				for _, p := range result {
					if p == path+"_wo" {
						found = true
					}
				}
				if !found {
					result = append(result, path+"_wo")
				}
			}
		}
		return result
	}
	extend = func(attrs map[string]*schema.Schema, prefix string) {
		for name, s := range attrs {
			if child, ok := s.Elem.(*schema.Resource); ok && s.Type == schema.TypeList {
				extend(child.Schema, prefix+name+".0.")
			}
			if strings.HasSuffix(name, "_wo") || strings.HasSuffix(name, "_wo_version") {
				continue
			}
			path := prefix + name
			s.ExactlyOneOf = expandPaths(s.ExactlyOneOf)
			s.AtLeastOneOf = expandPaths(s.AtLeastOneOf)
			// Do not add a conflict against this field's own write-only alternative twice.
			s.ConflictsWith = expandPaths(s.ConflictsWith)
			if len(s.RequiredWith) > 0 {
				affected := fields[path] != nil
				for _, p := range s.RequiredWith {
					affected = affected || fields[p] != nil
				}
				if affected {
					requirements = append(requirements, field{path: path, requiredWith: append([]string(nil), s.RequiredWith...)})
					s.RequiredWith = nil
				}
			}
			if fields[path] != nil {
				wo := attrs[name+"_wo"]
				wo.ExactlyOneOf = expandPaths(wo.ExactlyOneOf)
				wo.AtLeastOneOf = expandPaths(wo.AtLeastOneOf)
				conflicts := []string{path}
				for _, p := range s.ConflictsWith {
					if p != path+"_wo" {
						conflicts = append(conflicts, p)
					}
				}
				wo.ConflictsWith = conflicts
			}
		}
	}
	extend(r.Schema, "")
	validate := func(d Reader, applying bool) error {
		for _, path := range paths {
			raw := Raw(d, path+"_wo")
			version := d.Get(path + "_wo_version").(int)
			if !raw.IsKnown() {
				if applying {
					return fmt.Errorf("%s_wo is unknown during apply", path)
				}
				continue
			}
			present := !raw.IsNull()
			if present && version < 1 {
				return fmt.Errorf("%s_wo requires a positive %s_wo_version", path, path)
			}
			if !present && version > 0 {
				return fmt.Errorf("%s_wo_version requires %s_wo", path, path)
			}
			if present {
				attrs, name := schemaAt(r.Schema, path)
				_, errs := attrs[name+"_wo"].ValidateFunc(raw.AsString(), path+"_wo")
				if len(errs) > 0 {
					return errs[0]
				}
			}
		}
		for _, req := range requirements {
			keys := append([]string{req.path}, req.requiredWith...)
			anySet, allSet, unknown := false, true, false
			for _, key := range keys {
				raw := Raw(d, key+"_wo")
				if !raw.IsKnown() {
					unknown = true
					continue
				}
				_, set := GetOk(d, key)
				set = set || !raw.IsNull()
				anySet = anySet || set
				allSet = allSet && set
			}
			if !unknown && anySet && !allSet {
				return fmt.Errorf("%s must be configured together (secret fields also accept _wo alternatives)", strings.Join(keys, ", "))
			}
		}
		return nil
	}
	previousDiff := r.CustomizeDiff
	r.CustomizeDiff = func(ctx context.Context, d *schema.ResourceDiff, m interface{}) error {
		if err := validate(d, false); err != nil {
			return err
		}
		if previousDiff != nil {
			return previousDiff(ctx, d, m)
		}
		return nil
	}
	scrub := func(d *schema.ResourceData) {
		for _, path := range paths {
			if version, ok := d.Get(path + "_wo_version").(int); !ok || version < 1 {
				continue
			}
			parts := strings.Split(path, ".")
			if len(parts) == 1 {
				if fields[path].schema.Type == schema.TypeMap {
					// Scrub any echoed values without turning an absent map into
					// an empty one on the first refresh.
					if len(d.Get(path).(map[string]interface{})) > 0 {
						d.Set(path, map[string]interface{}{})
					}
				} else {
					d.Set(path, nil)
				}
				continue
			}
			root := clone(d.Get(parts[0]))
			clearPath(root, parts[1:])
			d.Set(parts[0], root)
		}
	}
	// Scrub also after errors and after create/update callbacks which directly call
	// their legacy read function. This prevents an API echo from persisting secrets.
	wrap := func(fn func(*schema.ResourceData, interface{}) error, check bool) func(*schema.ResourceData, interface{}) error {
		if fn == nil {
			return nil
		}
		return func(d *schema.ResourceData, m interface{}) error {
			defer scrub(d)
			if check {
				if err := validate(d, true); err != nil {
					return err
				}
			}
			return fn(d, m)
		}
	}
	wrapContext := func(fn func(context.Context, *schema.ResourceData, interface{}) diag.Diagnostics, check bool) func(context.Context, *schema.ResourceData, interface{}) diag.Diagnostics {
		if fn == nil {
			return nil
		}
		return func(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
			defer scrub(d)
			if check {
				if err := validate(d, true); err != nil {
					return diag.FromErr(err)
				}
			}
			return fn(ctx, d, m)
		}
	}
	r.Create = wrap(r.Create, true)  //nolint:staticcheck // Exercise and wrap existing legacy SDK callbacks without changing their lifecycle.
	r.Update = wrap(r.Update, true)  //nolint:staticcheck // Exercise and wrap existing legacy SDK callbacks without changing their lifecycle.
	r.Read = wrap(r.Read, false)     //nolint:staticcheck // Exercise and wrap existing legacy SDK callbacks without changing their lifecycle.
	r.Delete = wrap(r.Delete, false) //nolint:staticcheck // Exercise and wrap existing legacy SDK callbacks without changing their lifecycle.
	r.CreateContext = wrapContext(r.CreateContext, true)
	r.UpdateContext = wrapContext(r.UpdateContext, true)
	r.ReadContext = wrapContext(r.ReadContext, false)
	r.DeleteContext = wrapContext(r.DeleteContext, false)
	return r
}

func schemaAt(attrs map[string]*schema.Schema, path string) (map[string]*schema.Schema, string) {
	parts := strings.Split(path, ".")
	for len(parts) > 1 {
		attrs = attrs[parts[0]].Elem.(*schema.Resource).Schema
		parts = parts[2:]
	}
	return attrs, parts[0]
}

// Raw safely retrieves configuration, including during refresh and import where
// configuration may be absent. Unknowns remain unknown for plan-time checks.
func Raw(d Reader, path string) cty.Value {
	value := d.GetRawConfig()
	for _, part := range strings.Split(path, ".") {
		if value.IsNull() {
			return cty.NullVal(cty.String)
		}
		if !value.IsKnown() {
			return cty.UnknownVal(cty.String)
		}
		switch {
		case value.Type().IsObjectType():
			if !value.Type().HasAttribute(part) {
				return cty.NullVal(cty.String)
			}
			value = value.GetAttr(part)
		case value.Type().IsListType() || value.Type().IsTupleType():
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= value.LengthInt() {
				return cty.NullVal(cty.String)
			}
			value = value.Index(cty.NumberIntVal(int64(i)))
		default:
			return cty.NullVal(cty.String)
		}
	}
	return value
}

// Get returns an in-memory copy with raw write-only values overlaid for API use.
// It never writes to ResourceData. Callers must not log the returned value.
func Get(d Reader, path string) interface{} {
	value := clone(d.Get(path))
	raw := Raw(d, path+"_wo")
	if raw.IsKnown() && !raw.IsNull() && raw.Type().Equals(cty.String) {
		if _, ok := value.(map[string]interface{}); ok {
			var values map[string]interface{}
			if json.Unmarshal([]byte(raw.AsString()), &values) == nil {
				return values
			}
			return value
		}
		return raw.AsString()
	}
	return overlay(value, Raw(d, path))
}

func GetOk(d Reader, path string) (interface{}, bool) {
	v := Get(d, path)
	if v == nil {
		return v, false
	}
	if set, ok := v.(*schema.Set); ok {
		return v, set.Len() > 0
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Map, reflect.Slice:
		return v, rv.Len() > 0
	}
	return v, !rv.IsZero()
}

func overlay(value interface{}, raw cty.Value) interface{} {
	if raw.IsNull() || !raw.IsKnown() {
		return value
	}
	switch v := value.(type) {
	case []interface{}:
		if raw.Type().IsListType() || raw.Type().IsTupleType() {
			for i := range v {
				if i < raw.LengthInt() {
					v[i] = overlay(v[i], raw.Index(cty.NumberIntVal(int64(i))))
				}
			}
		}
		return v
	case map[string]interface{}:
		if raw.Type().IsObjectType() {
			for key, child := range raw.AsValueMap() {
				if strings.HasSuffix(key, "_wo") && child.IsKnown() && !child.IsNull() && child.Type().Equals(cty.String) {
					v[strings.TrimSuffix(key, "_wo")] = child.AsString()
				} else if old, ok := v[key]; ok {
					v[key] = overlay(old, child)
				}
			}
		}
		return v
	}
	return value
}

func clone(v interface{}) interface{} {
	switch x := v.(type) {
	case map[string]interface{}:
		out := map[string]interface{}{}
		for k, v := range x {
			out[k] = clone(v)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(x))
		for i, v := range x {
			out[i] = clone(v)
		}
		return out
	}
	return v
}

func clearPath(value interface{}, parts []string) {
	if len(parts) == 0 {
		return
	}
	switch v := value.(type) {
	case []interface{}:
		for _, child := range v {
			clearPath(child, parts[1:])
		}
	case map[string]interface{}:
		if len(parts) == 1 {
			v[parts[0]] = nil
		} else {
			clearPath(v[parts[0]], parts[1:])
		}
	}
}
