package taskagent

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/taskagent"
	"github.com/stretchr/testify/require"
)

func TestImportKeyVaultSearchDepth(t *testing.T) {
	const id = "00000000-0000-0000-0000-000000000001"
	group := &taskagent.VariableGroup{ProviderData: map[string]interface{}{"vault": "sample", "serviceEndpointId": id}}
	d := schema.TestResourceDataRaw(t, ResourceVariableGroup().Schema, nil)
	for _, depth := range []int{20, 0, 42} {
		if depth != 20 {
			require.NoError(t, d.Set("key_vault", []map[string]interface{}{{"name": "sample", "service_endpoint_id": id, "search_depth": depth}}))
		}
		result, err := flattenKeyVault(d, group)
		require.NoError(t, err)
		require.NoError(t, d.Set("key_vault", result))
		require.Equal(t, depth, d.Get("key_vault.0.search_depth"))
	}
}
