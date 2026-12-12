package serviceendpoint

import (
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestAzureRMFederation(t *testing.T) {
	for _, tc := range []struct{ mode, principal, issuer, subject string }{
		{"Manual", "client", "https://login.microsoftonline.com/tenant/v2.0", "/eid1/c/pub/t/test/sc/org/endpoint"},
		{"Automatic", "", "https://vstoken.dev.azure.com/org", "sc://org/project/endpoint"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			project, other := uuid.New(), uuid.New()
			config := map[string]interface{}{
				"project_id": project.String(), "azurerm_subscription_id": "sub", "azurerm_subscription_name": "demo",
				"azurerm_spn_tenantid": "tenant", "service_endpoint_authentication_scheme": "WorkloadIdentityFederation",
				"environment": "AzureChinaCloud",
			}
			if tc.mode == "Manual" {
				config["credentials"] = []interface{}{map[string]interface{}{"serviceprincipalid": tc.principal}}
			}
			d := schema.TestResourceDataRaw(t, ResourceServiceEndpointAzureRM().Schema, config)
			ep, err := expandServiceEndpointAzureRM(d)
			require.NoError(t, err)
			require.Equal(t, "https://management.chinacloudapi.cn/", *ep.Url)
			require.Equal(t, tc.mode, (*ep.Data)["creationMode"])
			require.Equal(t, map[string]string{"tenantid": "tenant", "serviceprincipalid": tc.principal}, *ep.Authorization.Parameters)
			(*ep.Authorization.Parameters)["workloadIdentityFederationIssuer"] = tc.issuer
			(*ep.Authorization.Parameters)["workloadIdentityFederationSubject"] = tc.subject
			ep.ServiceEndpointProjectReferences = &[]serviceendpoint.ServiceEndpointProjectReference{
				{ProjectReference: &serviceendpoint.ProjectReference{Id: &other}},
				{ProjectReference: &serviceendpoint.ProjectReference{Id: &project}},
			}
			flattenServiceEndpointAzureRM(d, ep)
			require.Equal(t, project.String(), d.Get("project_id"))
			require.Equal(t, tc.issuer, d.Get("workload_identity_federation_issuer"))
			require.Equal(t, tc.subject, d.Get("workload_identity_federation_subject"))
		})
	}
}

func TestEndpointProvisioningFailures(t *testing.T) {
	for _, message := range []string{
		"TF14045: identity could not be found",
		"A valid refresh token was not found",
		"Insufficient privileges to complete the operation in Microsoft Graph",
		"Failed to obtain an access token using cached refresh token. Sign-in required.",
		"AuthorizationFailed: Microsoft.Authorization/roleAssignments/write",
	} {
		api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
		clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
		id, project := uuid.New(), uuid.New()
		api.EXPECT().GetServiceEndpointDetails(clients.Ctx, gomock.Any()).Return(&serviceendpoint.ServiceEndpoint{
			OperationStatus: map[string]interface{}{"state": "Failed", "statusMessage": message},
		}, nil)
		_, status, err := getServiceEndpoint(clients, &id, &project)()
		require.Equal(t, opState.Failed, status)
		require.ErrorContains(t, err, message)
	}
}

func TestAzureRMUnauthorized(t *testing.T) {
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
	id, project := uuid.NewString(), uuid.NewString()
	d := schema.TestResourceDataRaw(t, ResourceServiceEndpointAzureRM().Schema, map[string]interface{}{"project_id": project})
	d.SetId(id)
	api.EXPECT().GetServiceEndpointDetails(clients.Ctx, gomock.Any()).Return(nil, azuredevops.WrappedError{StatusCode: converter.Int(401), Message: converter.String("Unauthorized")})
	err := resourceServiceEndpointAzureRMRead(d, clients)
	require.ErrorContains(t, err, "Unauthorized")
	require.ErrorContains(t, err, project)
	require.Equal(t, id, d.Id())
}
