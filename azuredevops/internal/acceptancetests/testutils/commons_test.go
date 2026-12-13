package testutils

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPreCheckWithoutPAT(t *testing.T) {
	t.Setenv("AZDO_ORG_SERVICE_URL", "https://dev.azure.com/example")
	t.Setenv("AZDO_PERSONAL_ACCESS_TOKEN", "")
	require.NoError(t, os.Unsetenv("AZDO_PERSONAL_ACCESS_TOKEN"))
	PreCheck(t, nil)
}
