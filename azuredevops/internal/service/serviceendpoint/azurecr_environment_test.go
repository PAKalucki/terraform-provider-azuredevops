package serviceendpoint

import (
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestAzureCRCloud(t *testing.T) {
	for _, tc := range []struct {
		cloud, host, authority string
	}{
		{"AzureCloud", "testacr.azurecr.io", ""},
		{"AzureChinaCloud", "testacr.azurecr.cn", "https://login.chinacloudapi.cn/"},
		{"AzureUSGovernment", "testacr.azurecr.us", "https://login.microsoftonline.us/"},
	} {
		for _, scheme := range []string{"ServicePrincipal", "WorkloadIdentityFederation", "ManagedServiceIdentity"} {
			t.Run(tc.cloud+scheme, func(t *testing.T) {
				r := ResourceServiceEndpointAzureCR()
				config := map[string]interface{}{
					"project_id": uuid.NewString(), "azurecr_name": "TestAcr", "resource_group": "rg",
					"azurecr_spn_tenantid": "tenant", "azurecr_subscription_id": "subscription", "azurecr_subscription_name": "demo",
					"service_endpoint_authentication_scheme": scheme, "environment": tc.cloud,
				}
				if scheme == "WorkloadIdentityFederation" {
					config["credentials"] = []interface{}{map[string]interface{}{"serviceprincipalid": "principal"}}
				}
				d := schema.TestResourceDataRaw(t, r.Schema, config)
				ep, err := expandServiceEndpointAzureCR(d)
				require.NoError(t, err)
				require.Equal(t, "https://"+tc.host, *ep.Url)
				require.Equal(t, tc.host, (*ep.Authorization.Parameters)["loginServer"])
				require.Equal(t, tc.authority, (*ep.Data)["environmentAuthorityUrl"])
				if tc.authority != "" {
					require.Equal(t, tc.cloud, (*ep.Data)["environment"])
				}
				for _, omitEnvironment := range []bool{false, true} {
					if omitEnvironment {
						delete(*ep.Data, "environment")
					}
					imported := schema.TestResourceDataRaw(t, r.Schema, nil)
					flattenServiceEndpointAzureCR(imported, ep)
					require.Equal(t, tc.cloud, imported.Get("environment"))
				}
			})
		}
	}
}

func TestAzureCRDataSourceEnvironment(t *testing.T) {
	id := uuid.New()
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
	d := schema.TestResourceDataRaw(t, DataResourceServiceEndpointAzureCR().Schema, map[string]interface{}{"project_id": uuid.NewString(), "service_endpoint_id": id.String()})
	ep := &serviceendpoint.ServiceEndpoint{
		Id: &id, Type: converter.String("dockerregistry"), Data: &map[string]string{}, Url: converter.String("https://registry.azurecr.cn/"),
		Authorization: &serviceendpoint.EndpointAuthorization{Parameters: &map[string]string{
			"scope": "/subscriptions/sub/resourceGroups/rg/providers/Microsoft.ContainerRegistry/registries/registry",
		}},
	}
	api.EXPECT().GetServiceEndpointDetails(clients.Ctx, gomock.Any()).Return(ep, nil)
	require.NoError(t, dataSourceServiceEndpointAzureCRRead(d, clients))
	require.Equal(t, "AzureChinaCloud", d.Get("environment"))
	require.Equal(t, "registry", d.Get("azurecr_name"))
}
