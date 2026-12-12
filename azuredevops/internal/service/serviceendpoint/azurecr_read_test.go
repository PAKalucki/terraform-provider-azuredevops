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

func TestAzureCRReadDeletedOrIncomplete(t *testing.T) {
	id := uuid.New()
	partial := &serviceendpoint.ServiceEndpoint{Id: &id, Type: converter.String("dockerregistry"), Data: &map[string]string{}}
	for _, tc := range []struct {
		name    string
		ep      *serviceendpoint.ServiceEndpoint
		err     error
		missing bool
	}{
		{"null", nil, nil, true},
		{"empty", &serviceendpoint.ServiceEndpoint{}, nil, true},
		{"notFound", nil, azuredevops.WrappedError{StatusCode: converter.Int(404)}, true},
		{"forbidden", nil, azuredevops.WrappedError{StatusCode: converter.Int(403), Message: converter.String("forbidden")}, false},
		{"missingAuthorization", partial, nil, false},
		{"partial", &serviceendpoint.ServiceEndpoint{Id: &id}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
			d := schema.TestResourceDataRaw(t, ResourceServiceEndpointAzureCR().Schema, map[string]interface{}{"project_id": uuid.NewString()})
			d.SetId(id.String())
			api.EXPECT().GetServiceEndpointDetails(clients.Ctx, gomock.Any()).Return(tc.ep, tc.err)
			err := resourceServiceEndpointAzureCRRead(d, clients)
			if tc.missing {
				require.NoError(t, err)
				require.Empty(t, d.Id())
			} else {
				require.Error(t, err)
				require.Equal(t, id.String(), d.Id())
			}
		})
	}
}
