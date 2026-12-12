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

func TestGenericV2RefreshOmittedShares(t *testing.T) {
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
	id, project := uuid.New(), uuid.New()
	d := schema.TestResourceDataRaw(t, ResourceServiceEndpointGenericV2().Schema, map[string]interface{}{"project_id": project.String()})
	d.SetId(id.String())
	api.EXPECT().GetServiceEndpointDetails(t.Context(), gomock.Any()).Return(&serviceendpoint.ServiceEndpoint{
		Id: &id, Type: converter.String("generic"), Data: &map[string]string{},
		ServiceEndpointProjectReferences: &[]serviceendpoint.ServiceEndpointProjectReference{
			{ProjectReference: &serviceendpoint.ProjectReference{Id: &project}},
		},
	}, nil).Times(2)
	require.Empty(t, resourceServiceEndpointGenericV2Read(t.Context(), d, clients))
	require.NotContains(t, d.State().Attributes, "shared_project_ids.#")

	require.NoError(t, d.Set("shared_project_ids", []string{uuid.NewString()}))
	require.Empty(t, resourceServiceEndpointGenericV2Read(t.Context(), d, clients))
	require.Empty(t, d.Get("shared_project_ids"))
}
