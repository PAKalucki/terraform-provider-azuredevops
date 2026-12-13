package serviceendpoint

import (
	"maps"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestAzureCRManagedIdentity(t *testing.T) {
	project, id, tenant, sub := uuid.NewString(), uuid.New(), uuid.NewString(), uuid.NewString()
	r := ResourceServiceEndpointAzureCR()
	config := map[string]any{
		"project_id": project, "service_endpoint_name": "registry", "azurecr_name": "testacr", "resource_group": "rg",
		"azurecr_spn_tenantid": tenant, "azurecr_subscription_id": sub, "azurecr_subscription_name": "demo",
		"service_endpoint_authentication_scheme": "ManagedServiceIdentity",
	}
	raw := terraform.NewResourceConfigRaw(config)
	diff, err := r.Diff(t.Context(), nil, raw, nil)
	require.NoError(t, err)
	require.False(t, diff.Empty())
	d := schema.TestResourceDataRaw(t, r.Schema, config)
	ep, err := expandServiceEndpointAzureCR(d)
	require.NoError(t, err)
	scope := "/subscriptions/" + sub + "/resourceGroups/rg/providers/Microsoft.ContainerRegistry/registries/testacr"
	require.Equal(t, "ManagedServiceIdentity", *ep.Authorization.Scheme)
	require.Equal(t, map[string]string{"tenantid": tenant, "loginServer": "testacr.azurecr.io", "scope": scope}, *ep.Authorization.Parameters)
	require.Equal(t, map[string]string{"registryId": scope, "registrytype": "ACR", "creationMode": "Manual", "subscriptionId": sub, "subscriptionName": "demo"}, *ep.Data)
	ep.Id = &id
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
	for _, variant := range []string{"hosted", "stale principal", "registryId fallback", "missing tenant", "malformed scope"} {
		t.Run(variant, func(t *testing.T) {
			params := maps.Clone(*ep.Authorization.Parameters)
			switch variant {
			case "stale principal":
				params["serviceprincipalid"] = uuid.NewString()
			case "registryId fallback":
				delete(params, "scope")
				delete(params, "tenantid")
				params["tenantId"] = tenant
			case "missing tenant":
				delete(params, "tenantid")
			case "malformed scope":
				params["scope"] = "/subscriptions/other/resourceGroups/rg/providers/Microsoft.ContainerRegistry/registries/x"
			}
			remote := *ep
			remote.Authorization = &serviceendpoint.EndpointAuthorization{Scheme: ep.Authorization.Scheme, Parameters: &params}
			api.EXPECT().GetServiceEndpointDetails(t.Context(), gomock.Any()).Return(&remote, nil).Times(2)
			imported := r.Data(nil)
			imported.SetId(project + "/" + id.String())
			_, err := r.Importer.State(imported, clients) //nolint:staticcheck // Existing project-qualified SDK importer.
			require.NoError(t, err)
			resourceErr := resourceServiceEndpointAzureCRRead(imported, clients)
			lookup := schema.TestResourceDataRaw(t, DataResourceServiceEndpointAzureCR().Schema, map[string]any{"project_id": project, "service_endpoint_id": id.String()})
			dataErr := dataSourceServiceEndpointAzureCRRead(lookup, clients)
			if variant == "missing tenant" || variant == "malformed scope" {
				require.Error(t, resourceErr)
				require.Error(t, dataErr)
				require.Equal(t, id.String(), imported.Id())
				return
			}
			require.NoError(t, resourceErr)
			require.NoError(t, dataErr)
			for _, state := range []*schema.ResourceData{imported, lookup} {
				require.Equal(t, tenant, state.Get("azurecr_spn_tenantid"))
				require.Equal(t, "testacr", state.Get("azurecr_name"))
				require.Empty(t, state.Get("service_principal_id"))
			}
			require.Empty(t, imported.Get("credentials"))
			diff, err := r.Diff(t.Context(), imported.State(), raw, clients)
			require.NoError(t, err)
			require.True(t, diff.Empty(), "%v", diff)
			changed := maps.Clone(config)
			changed["service_endpoint_authentication_scheme"] = "WorkloadIdentityFederation"
			diff, err = r.Diff(t.Context(), imported.State(), terraform.NewResourceConfigRaw(changed), clients)
			require.NoError(t, err)
			require.True(t, diff.RequiresNew())
		})
	}
	for k, v := range map[string]any{"resource_group": "", "credentials": []any{map[string]any{"serviceprincipalid": "principal"}}} {
		bad := maps.Clone(config)
		bad[k] = v
		_, err = r.Diff(t.Context(), nil, terraform.NewResourceConfigRaw(bad), nil)
		require.ErrorContains(t, err, k)
		_, err = expandServiceEndpointAzureCR(schema.TestResourceDataRaw(t, r.Schema, bad))
		require.ErrorContains(t, err, k)
	}
}

func TestAzureCRManagedIdentityRefreshClearsSPN(t *testing.T) {
	d := schema.TestResourceDataRaw(t, ResourceServiceEndpointAzureCR().Schema, map[string]any{
		"project_id": uuid.NewString(), "credentials": []any{map[string]any{"serviceprincipalid": "previous"}},
	})
	require.NoError(t, d.Set("workload_identity_federation_issuer", "previous"))
	require.NoError(t, d.Set("service_principal_id", "previous"))
	ep := &serviceendpoint.ServiceEndpoint{
		Data:          &map[string]string{"creationMode": "Manual", "registryId": "/subscriptions/sub/resourceGroups/rg/providers/Microsoft.ContainerRegistry/registries/registry"},
		Authorization: &serviceendpoint.EndpointAuthorization{Scheme: converter.String("ManagedServiceIdentity"), Parameters: &map[string]string{"tenantid": "tenant"}},
	}
	flattenServiceEndpointAzureCR(d, ep)
	require.Empty(t, d.Get("credentials"))
	require.Empty(t, d.Get("service_principal_id"))
	require.Empty(t, d.Get("workload_identity_federation_issuer"))
}
