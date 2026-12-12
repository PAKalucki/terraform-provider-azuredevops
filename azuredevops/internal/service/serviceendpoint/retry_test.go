package serviceendpoint

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func checkUpdateError(t *testing.T, r *schema.Resource, ep *serviceendpoint.ServiceEndpoint, flatten func(*schema.ResourceData, *serviceendpoint.ServiceEndpoint)) {
	t.Helper()
	d := schema.TestResourceDataRaw(t, r.Schema, nil)
	require.NoError(t, d.Set("project_id", (*ep.ServiceEndpointProjectReferences)[0].ProjectReference.Id.String()))
	flatten(d, ep)
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{ServiceEndpointClient: api, Ctx: context.Background()}
	api.EXPECT().UpdateServiceEndpoint(clients.Ctx, serviceendpoint.UpdateServiceEndpointArgs{
		Endpoint: ep, EndpointId: ep.Id,
	}).Return(nil, errors.New("UpdateServiceEndpoint() Failed"))
	require.ErrorContains(t, r.Update(d, clients), "UpdateServiceEndpoint() Failed") //nolint:staticcheck // Legacy SDK callback.
}

// Exercise the real retry loop without waiting for its backoff on every endpoint.
func runWithVirtualTime(t *testing.T, operation func() error) error {
	t.Helper()
	var err error
	synctest.Test(t, func(t *testing.T) {
		err = operation()
	})
	return err
}

func TestGenericEndpointWriteErrors(t *testing.T) {
	r := ResourceServiceEndpointGeneric()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"project_id":            "00000000-0000-0000-0000-000000000001",
		"service_endpoint_name": "example",
		"server_url":            "https://example.invalid",
		"username":              "user",
	})
	d.SetId("00000000-0000-0000-0000-000000000002")
	ep := expandServiceEndpointGeneric(d)
	checkUpdateError(t, r, ep, flattenServiceEndpointGeneric)

	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{ServiceEndpointClient: api, Ctx: context.Background()}
	api.EXPECT().DeleteServiceEndpoint(clients.Ctx, serviceendpoint.DeleteServiceEndpointArgs{
		ProjectIds: &[]string{d.Get("project_id").(string)}, EndpointId: ep.Id,
	}).Return(errors.New("delete failed")).Times(3)
	err := runWithVirtualTime(t, func() error { return r.Delete(d, clients) }) //nolint:staticcheck // Legacy SDK callback.
	require.ErrorContains(t, err, "delete failed")
}
