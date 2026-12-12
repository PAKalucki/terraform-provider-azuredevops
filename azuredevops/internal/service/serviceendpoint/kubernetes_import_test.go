package serviceendpoint

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
	"github.com/stretchr/testify/require"
)

func TestImportKubernetesClusterAdmin(t *testing.T) {
	for _, tc := range []struct {
		value         string
		want, invalid bool
	}{{"absent", false, false}, {"", false, false}, {"true", true, false}, {"false", false, false}, {"invalid", false, true}} {
		t.Run(tc.value, func(t *testing.T) {
			data := map[string]string{"authorizationType": "AzureSubscription", "clusterId": "/resourcegroups/rg/managedClusters/test"}
			if tc.value != "absent" {
				data["clusterAdmin"] = tc.value
			}
			resource := ResourceServiceEndpointKubernetes()
			d := schema.TestResourceDataRaw(t, resource.Schema, nil)
			ep := &serviceendpoint.ServiceEndpoint{Data: &data, Authorization: &serviceendpoint.EndpointAuthorization{Parameters: &map[string]string{}}}
			err := flattenServiceEndpointKubernetes(d, ep)
			if tc.invalid {
				require.ErrorContains(t, err, "cluster_admin")
				return
			}
			require.NoError(t, err)
			blocks := d.Get("azure_subscription").(*schema.Set).List()
			require.Len(t, blocks, 1)
			fields := blocks[0].(map[string]interface{})
			require.Equal(t, tc.want, fields["cluster_admin"])
			require.Equal(t, "test", fields["cluster_name"])
		})
	}
}
