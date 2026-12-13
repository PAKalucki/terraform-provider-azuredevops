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
	api.EXPECT().GetServiceEndpointDetails(t.Context(), serviceendpoint.GetServiceEndpointDetailsArgs{Project: &project, EndpointId: &id}).Return(&serviceendpoint.ServiceEndpoint{Id: &id, Name: &name}, nil)
	require.Empty(t, dataServiceEndpointGenericV2Read(t.Context(), d, clients))
	require.Equal(t, id.String(), d.Id())
}
