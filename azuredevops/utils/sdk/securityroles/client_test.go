package securityroles

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestReadAssignmentResponse(t *testing.T) {
	id := uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000001")
	for _, test := range []struct {
		name, body     string
		found, invalid bool
	}{
		{"empty response", "", false, false},
		{"missing details", `{"count":1}`, false, false},
		{"invalid identity", `{"count":0,"value":[]}`, false, true},
		{"malformed", `{"count":1,`, false, true},
		{"unrelated", `{"count":1,"value":[{"identity":{"id":"other"}}]}`, false, false},
		{"matched", `{"count":3,"value":[{},{"identity":{"id":"other"}},{"identity":{"id":"AAAAAAAA-0000-0000-0000-000000000001"},"role":{"scope":"pool","name":"Administrator"}}]}`, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := readAssignmentResponse(strings.NewReader(test.body), id)
			if test.invalid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			if !test.found {
				require.Nil(t, got)
				return
			}
			require.Equal(t, "pool", *got.Role.Scope)
			require.Equal(t, "Administrator", *got.Role.Name)
		})
	}
}
