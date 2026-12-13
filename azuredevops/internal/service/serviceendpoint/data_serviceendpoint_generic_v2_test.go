package serviceendpoint

import (
	"encoding/json"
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

func TestGenericEndpointLookupShares(t *testing.T) {
	for _, kind := range []string{"generic", "jfrogArtifactoryService", "jfrogDistributionService", "jfrogPlatformService", "jfrogXrayService"} {
		t.Run(kind, func(t *testing.T) {
			api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
			id, owner, other := uuid.New(), uuid.New(), uuid.New()
			project := owner.String()
			d := schema.TestResourceDataRaw(t, DataServiceEndpointGenericV2().Schema, map[string]interface{}{"project_id": project, "id": id.String()})
			endpoint := &serviceendpoint.ServiceEndpoint{
				Id: &id, Name: converter.String("endpoint"), Type: &kind,
				ServiceEndpointProjectReferences: &[]serviceendpoint.ServiceEndpointProjectReference{
					{},
					{ProjectReference: &serviceendpoint.ProjectReference{}},
					{ProjectReference: &serviceendpoint.ProjectReference{Id: &owner}},
					{ProjectReference: &serviceendpoint.ProjectReference{Id: &other}},
				},
			}
			api.EXPECT().GetServiceEndpointDetails(t.Context(), serviceendpoint.GetServiceEndpointDetailsArgs{Project: &project, EndpointId: &id}).Return(endpoint, nil).Times(2)
			require.Empty(t, dataServiceEndpointGenericV2Read(t.Context(), d, clients))
			require.Equal(t, kind, d.Get("type"))
			require.Equal(t, []interface{}{other.String()}, d.Get("shared_project_ids").(*schema.Set).List())
			endpoint.ServiceEndpointProjectReferences = nil
			require.Empty(t, dataServiceEndpointGenericV2Read(t.Context(), d, clients))
			require.Empty(t, d.Get("shared_project_ids").(*schema.Set).List())
		})
	}
}

func TestGenericEndpointLookupAmbiguousName(t *testing.T) {
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
	project, name := uuid.NewString(), "shared"
	first, second := uuid.New(), uuid.New()
	d := schema.TestResourceDataRaw(t, DataServiceEndpointGenericV2().Schema, map[string]interface{}{"project_id": project, "name": name})
	api.EXPECT().GetServiceEndpoints(t.Context(), serviceendpoint.GetServiceEndpointsArgs{Project: &project}).Return(&[]serviceendpoint.ServiceEndpoint{
		{Name: &name, Id: &first}, {Name: &name, Id: &second},
	}, nil)
	diags := dataServiceEndpointGenericV2Read(t.Context(), d, clients)
	require.True(t, diags.HasError())
	require.Contains(t, diags[0].Summary, "multiple")
	require.Empty(t, d.Id())
}

func TestGenericEndpointLookupExactName(t *testing.T) {
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
	project, name := uuid.NewString(), "shared"
	id, other := uuid.New(), uuid.New()
	d := schema.TestResourceDataRaw(t, DataServiceEndpointGenericV2().Schema, map[string]interface{}{"project_id": project, "name": name})
	api.EXPECT().GetServiceEndpoints(t.Context(), serviceendpoint.GetServiceEndpointsArgs{Project: &project}).Return(&[]serviceendpoint.ServiceEndpoint{
		{}, {Name: &name}, {Name: converter.String("shared-prefix"), Id: &other}, {Name: &name, Id: &id},
	}, nil)
	api.EXPECT().GetServiceEndpointDetails(t.Context(), serviceendpoint.GetServiceEndpointDetailsArgs{Project: &project, EndpointId: &id}).Return(&serviceendpoint.ServiceEndpoint{Id: &id, Name: &name, Type: converter.String("generic")}, nil)
	require.Empty(t, dataServiceEndpointGenericV2Read(t.Context(), d, clients))
	require.Equal(t, id.String(), d.Id())
}

func TestGenericEndpointLookupPublicMetadata(t *testing.T) {
	for _, kind := range []string{"generic", "jfrogArtifactoryService", "jfrogDistributionService", "jfrogPlatformService", "jfrogXrayService"} {
		t.Run(kind, func(t *testing.T) {
			api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
			project, id, tenant, sub := uuid.NewString(), uuid.New(), uuid.NewString(), uuid.NewString()
			d := schema.TestResourceDataRaw(t, DataServiceEndpointGenericV2().Schema, map[string]interface{}{
				"project_id": project, "id": id.String(), "expected_type": kind,
			})
			const canary = "unpublished-credential"
			ep := &serviceendpoint.ServiceEndpoint{
				Id: &id, Name: converter.String("test"), Type: &kind,
				Url:  converter.String("https://user:" + canary + "@example.invalid/artifactory?key=" + canary + "#" + canary),
				Data: &map[string]string{"subscriptionId": sub, "extensionValue": canary, "creationMode": canary, "environment": canary},
				Authorization: &serviceendpoint.EndpointAuthorization{
					Scheme:     converter.String("UsernamePassword"),
					Parameters: &map[string]string{"tenantId": tenant, "clientId": canary, "password": canary, "ApiKey": canary, "unknown": canary},
				},
			}
			api.EXPECT().GetServiceEndpointDetails(t.Context(), gomock.Any()).Return(ep, nil).Times(2)
			require.Empty(t, dataServiceEndpointGenericV2Read(t.Context(), d, clients))
			require.Equal(t, "https://example.invalid/artifactory", d.Get("server_url"))
			require.Equal(t, map[string]interface{}{"tenantId": tenant}, d.Get("authorization_parameters"))
			require.Equal(t, map[string]interface{}{"subscriptionId": sub}, d.Get("data"))
			state, err := json.Marshal(d.State())
			require.NoError(t, err)
			require.NotContains(t, string(state), canary)
			ep.Authorization, ep.Data, ep.Url = nil, nil, nil
			require.Empty(t, dataServiceEndpointGenericV2Read(t.Context(), d, clients))
			for _, key := range []string{"authorization_parameters", "data", "authorization_scheme", "server_url"} {
				require.Empty(t, d.Get(key), key)
			}
		})
	}
}

func TestGenericEndpointLookupRejectsWrongOrIncompleteEndpoint(t *testing.T) {
	project, id, wrong := uuid.NewString(), uuid.New(), uuid.New()
	name, kind := "generic-test", "generic"
	for _, ep := range []*serviceendpoint.ServiceEndpoint{
		nil,
		{},
		{Id: &id, Name: &name},
		{Id: &id, Type: &kind},
		{Id: &wrong, Type: &kind, Name: &name},
		{Id: &id, Type: &kind, Name: &name},
	} {
		api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
		clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
		d := schema.TestResourceDataRaw(t, DataServiceEndpointGenericV2().Schema, map[string]interface{}{
			"project_id": project, "id": id.String(), "expected_type": "jfrogPlatformService",
		})
		api.EXPECT().GetServiceEndpointDetails(t.Context(), gomock.Any()).Return(ep, nil)
		require.True(t, dataServiceEndpointGenericV2Read(t.Context(), d, clients).HasError())
		require.Empty(t, d.Id())
	}
}
