package git

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// Offline-only 7.2-preview.3 projection. Missing fields are unavailable,
// and there is no provider resource that can submit these changes.
type productSettings struct {
	Code *struct {
		Enabled *bool `json:"codeSecurityEnabled,omitempty"`
	} `json:"codeSecurityFeatures,omitempty"`
	Secret *struct {
		Enabled *bool `json:"secretProtectionEnabled,omitempty"`
	} `json:"secretProtectionFeatures,omitempty"`
}

func securityProductDelta(before, desired productSettings) (map[string]any, error) {
	patch := map[string]any{}
	if desired.Code != nil && desired.Code.Enabled != nil {
		if before.Code == nil || before.Code.Enabled == nil {
			return nil, fmt.Errorf("code security unavailable")
		}
		if *desired.Code.Enabled != *before.Code.Enabled {
			patch["codeSecurityFeatures"] = desired.Code
		}
	}
	if desired.Secret != nil && desired.Secret.Enabled != nil {
		if before.Secret == nil || before.Secret.Enabled == nil {
			return nil, fmt.Errorf("secret protection unavailable")
		}
		if *desired.Secret.Enabled != *before.Secret.Enabled {
			patch["secretProtectionFeatures"] = desired.Secret
		}
	}
	return patch, nil
}

func TestAdvancedSecurityContract(t *testing.T) {
	parse := func(input string) productSettings {
		var result productSettings
		require.NoError(t, json.Unmarshal([]byte(input), &result))
		return result
	}
	before := parse(`{"codeSecurityFeatures":{"codeSecurityEnabled":false,"autofixEnabled":false},"secretProtectionFeatures":{"secretProtectionEnabled":true,"blockPushes":true},"custom":true}`)
	for _, want := range []string{`{}`, `{"codeSecurityFeatures":{"codeSecurityEnabled":false}}`, `{"secretProtectionFeatures":null}`} {
		patch, err := securityProductDelta(before, parse(want))
		require.NoError(t, err)
		require.Empty(t, patch)
	}
	for _, want := range []string{`{"codeSecurityFeatures":{"codeSecurityEnabled":true}}`, `{"secretProtectionFeatures":{"secretProtectionEnabled":false}}`} {
		patch, err := securityProductDelta(before, parse(want))
		require.NoError(t, err)
		wire, err := json.Marshal(patch)
		require.NoError(t, err)
		require.JSONEq(t, want, string(wire))
		for _, unknown := range []string{`{}`, `{"isEnabled":true}`, `{"enableCodeSecurityOnCreate":true}`} {
			_, err = securityProductDelta(parse(unknown), parse(want))
			require.Error(t, err)
		}
	}
}
