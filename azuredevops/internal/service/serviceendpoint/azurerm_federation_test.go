package serviceendpoint

import (
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/approvalsandchecks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/build"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/utils/sdk/pipelineschecksextras"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/pipelinepermissions"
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

// A conversion takes place outside Terraform. Only a GET is expected. An
// update, replacement or attempt to change the backing identity must fail.
func TestAzureRMIssuerConversionRefresh(t *testing.T) {
	for _, mode := range []string{"Manual", "Automatic"} {
		t.Run(mode, func(t *testing.T) {
			project, shared, id, principal := uuid.New(), uuid.New(), uuid.New(), uuid.NewString()
			api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
			r := ResourceServiceEndpointAzureRM()
			config := map[string]any{
				"project_id": project.String(), "service_endpoint_name": "release", "azurerm_subscription_id": uuid.NewString(),
				"azurerm_subscription_name": "test", "azurerm_spn_tenantid": uuid.NewString(),
				"service_endpoint_authentication_scheme": "WorkloadIdentityFederation",
			}
			if mode == "Manual" {
				config["credentials"] = []any{map[string]any{"serviceprincipalid": principal}}
			}
			d := schema.TestResourceDataRaw(t, r.Schema, config)
			d.SetId(id.String())
			ep, err := expandServiceEndpointAzureRM(d)
			require.NoError(t, err)
			require.Equal(t, mode, (*ep.Data)["creationMode"])
			*ep.ServiceEndpointProjectReferences = append(*ep.ServiceEndpointProjectReferences, serviceendpoint.ServiceEndpointProjectReference{
				Name: converter.String("shared"), ProjectReference: &serviceendpoint.ProjectReference{Id: &shared},
			})
			params := *ep.Authorization.Parameters
			params["serviceprincipalid"] = principal
			params["workloadIdentityFederationIssuer"] = "https://vstoken.dev.azure.com/old"
			params["workloadIdentityFederationSubject"] = "sc://organization/project/release"
			flattenServiceEndpointAzureRM(d, ep)
			old := d.State()
			params["workloadIdentityFederationIssuer"] = "https://login.microsoftonline.com/tenant/v2.0"
			params["workloadIdentityFederationSubject"] = "/eid1/c/pub/t/test/sc/org/endpoint"
			args, err := serviceEndpointGetArgs(d)
			require.NoError(t, err)
			api.EXPECT().GetServiceEndpointDetails(t.Context(), *args).Return(ep, nil)
			state, diags := r.RefreshWithoutUpgrade(t.Context(), old, clients)
			require.False(t, diags.HasError(), "%v", diags)
			require.Equal(t, id.String(), state.ID)
			require.Equal(t, project.String(), state.Attributes["project_id"])
			require.Equal(t, principal, state.Attributes["service_principal_id"])
			require.Equal(t, params["workloadIdentityFederationIssuer"], state.Attributes["workload_identity_federation_issuer"])
			require.Equal(t, params["workloadIdentityFederationSubject"], state.Attributes["workload_identity_federation_subject"])
			verifyConvertedEndpointDependencies(t, ep, project, shared)
			diff, err := r.Diff(t.Context(), state, terraform.NewResourceConfigRaw(config), clients)
			require.NoError(t, err)
			require.True(t, diff.Empty(), "%v", diff)
		})
	}
}

// Simulate the independent resources refreshing after the conversion. Every
// request must still address the original endpoint and only GETs are allowed.
func verifyConvertedEndpointDependencies(t *testing.T, ep *serviceendpoint.ServiceEndpoint, project, shared uuid.UUID) {
	t.Helper()
	id := ep.Id.String()
	ctrl := gomock.NewController(t)
	endpoints := azdosdkmocks.NewMockServiceendpointClient(ctrl)
	grants := azdosdkmocks.NewMockPipelinepermissionsClient(ctrl)
	checks := azdosdkmocks.NewMockPipelineschecksextrasClient(ctrl)
	clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: endpoints, PipelinePermissionsClient: grants, PipelinesChecksClientExtras: checks}
	refresh := func(r *schema.Resource, resourceID string, cfg map[string]any) {
		t.Helper()
		d := schema.TestResourceDataRaw(t, r.Schema, cfg)
		d.SetId(resourceID)
		state, diags := r.RefreshWithoutUpgrade(t.Context(), d.State(), clients)
		require.False(t, diags.HasError(), "%v", diags)
		require.NotNil(t, state)
		require.Equal(t, resourceID, state.ID)
		diff, err := r.Diff(t.Context(), state, terraform.NewResourceConfigRaw(cfg), clients)
		require.NoError(t, err)
		require.True(t, diff.Empty(), "%v", diff)
	}
	endpoints.EXPECT().GetServiceEndpointDetails(gomock.Any(), serviceendpoint.GetServiceEndpointDetailsArgs{Project: converter.String(project.String()), EndpointId: ep.Id}).Return(ep, nil)
	refresh(ResourceServiceEndpointProjectPermissions(), project.String()+"/"+id, map[string]any{
		"project_id": project.String(), "serviceendpoint_id": id, "project_reference": []any{map[string]any{"project_id": shared.String(), "service_endpoint_name": "shared"}},
	})
	grants.EXPECT().GetPipelinePermissionsForResource(t.Context(), pipelinepermissions.GetPipelinePermissionsForResourceArgs{
		Project: converter.String(project.String()), ResourceType: converter.String("endpoint"), ResourceId: &id,
	}).Return(&pipelinepermissions.ResourcePipelinePermissions{Pipelines: &[]pipelinepermissions.PipelinePermission{{Id: converter.Int(7), Authorized: converter.Bool(true)}}}, nil)
	refresh(build.ResourcePipelineAuthorization(), project.String()+"/endpoint/"+id+";pipeline_id=7", map[string]any{
		"project_id": project.String(), "type": "endpoint", "resource_id": id, "pipeline_id": 7,
	})
	approver := uuid.NewString()
	checks.EXPECT().GetCheckConfiguration(t.Context(), pipelineschecksextras.GetCheckConfigurationArgs{
		Project: converter.String(project.String()), Id: converter.Int(24), Expand: converter.ToPtr(pipelineschecksextras.CheckConfigurationExpandParameterValues.Settings),
	}).Return(&pipelineschecksextras.CheckConfiguration{
		Id: converter.Int(24), Type: &pipelineschecksextras.CheckType{Id: converter.UUID("8c6f20a7-a545-4486-9777-f762fafe0d4d")},
		Resource: &pipelineschecksextras.Resource{Type: converter.String("endpoint"), Id: &id},
		Settings: map[string]any{"approvers": []any{map[string]any{"id": approver}}, "requesterCannotBeApprover": true},
	}, nil)
	refresh(approvalsandchecks.ResourceCheckApproval(), "24", map[string]any{
		"project_id": project.String(), "target_resource_id": id, "target_resource_type": "endpoint", "approvers": []any{approver},
	})
}
