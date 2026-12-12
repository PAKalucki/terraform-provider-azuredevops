package serviceendpoint

import (
	"context"
	"errors"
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

func TestEndpointSharesProtectOwnerAndUnmanagedReferences(t *testing.T) {
	owner, target, unmanaged, endpoint := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	r := ResourceServiceEndpointProjectPermissions()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"project_id": owner.String(), "serviceendpoint_id": endpoint.String(), "project_reference": []interface{}{map[string]interface{}{"project_id": target.String(), "service_endpoint_name": "shared"}}})
	d.SetId(owner.String() + "/" + endpoint.String())
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: context.Background(), ServiceEndpointClient: api}
	ep := &serviceendpoint.ServiceEndpoint{Id: &endpoint, ServiceEndpointProjectReferences: &[]serviceendpoint.ServiceEndpointProjectReference{}}
	for _, id := range []uuid.UUID{owner, target, unmanaged} {
		*ep.ServiceEndpointProjectReferences = append(*ep.ServiceEndpointProjectReferences, serviceendpoint.ServiceEndpointProjectReference{ProjectReference: &serviceendpoint.ProjectReference{Id: converter.ToPtr(id)}, Name: converter.String("shared")})
	}
	api.EXPECT().GetServiceEndpointDetails(gomock.Any(), gomock.Any()).Return(ep, nil).Times(2)
	require.Empty(t, r.ReadContext(context.Background(), d, clients))
	require.Equal(t, 1, d.Get("project_reference").(*schema.Set).Len())
	api.EXPECT().DeleteServiceEndpoint(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, args serviceendpoint.DeleteServiceEndpointArgs) error {
		require.Equal(t, []string{target.String()}, *args.ProjectIds)
		require.False(t, *args.Deep)
		return nil
	})
	require.Empty(t, r.DeleteContext(context.Background(), d, clients))
	require.Empty(t, d.Id())
	require.Error(t, unshareEndpointProject(context.Background(), clients, &endpoint, owner.String(), owner.String()))
}

func TestEndpointSharesReadPermissionErrorRetainsState(t *testing.T) {
	r := ResourceServiceEndpointProjectPermissions()
	id := uuid.New().String()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"project_id": id, "serviceendpoint_id": id})
	d.SetId(id + "/" + id)
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	api.EXPECT().GetServiceEndpointDetails(gomock.Any(), gomock.Any()).Return(nil, errors.New("access denied"))
	require.True(t, r.ReadContext(context.Background(), d, &client.AggregatedClient{ServiceEndpointClient: api}).HasError())
	require.NotEmpty(t, d.Id())
}

func TestEndpointSharesRejectDuplicateAndOwner(t *testing.T) {
	r := ResourceServiceEndpointProjectPermissions()
	owner := uuid.New().String()
	target := uuid.New().String()
	for _, refs := range [][]interface{}{
		{map[string]interface{}{"project_id": owner}},
		{map[string]interface{}{"project_id": target, "service_endpoint_name": "one"}, map[string]interface{}{"project_id": target, "service_endpoint_name": "two"}},
	} {
		d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"project_reference": refs})
		require.Error(t, validateEndpointShares(owner, d.Get("project_reference").(*schema.Set)))
	}
}

func TestEndpointSharesEmptyManagedSetDoesNotAdoptUnrelatedShare(t *testing.T) {
	owner, target, endpoint := uuid.New(), uuid.New(), uuid.New()
	r := ResourceServiceEndpointProjectPermissions()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"project_id": owner.String(), "serviceendpoint_id": endpoint.String()})
	d.SetId(owner.String() + "/" + endpoint.String())
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	ep := &serviceendpoint.ServiceEndpoint{Id: &endpoint, ServiceEndpointProjectReferences: &[]serviceendpoint.ServiceEndpointProjectReference{{ProjectReference: &serviceendpoint.ProjectReference{Id: &target}, Name: converter.String("unmanaged")}}}
	api.EXPECT().GetServiceEndpointDetails(gomock.Any(), gomock.Any()).Return(ep, nil)
	require.Empty(t, r.ReadContext(context.Background(), d, &client.AggregatedClient{ServiceEndpointClient: api}))
	require.Equal(t, 0, d.Get("project_reference").(*schema.Set).Len())
}

func TestEndpointSharesRenameUsesPutAndPreservesUnmanagedMetadata(t *testing.T) {
	owner, target, unmanaged, endpoint := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	r := ResourceServiceEndpointProjectPermissions()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"project_id": owner.String(), "serviceendpoint_id": endpoint.String(), "project_reference": []interface{}{map[string]interface{}{"project_id": target.String(), "service_endpoint_name": "renamed", "description": ""}}})
	ep := &serviceendpoint.ServiceEndpoint{Id: &endpoint, Name: converter.String("owner-name"), Type: converter.String("generic"), Url: converter.String("https://example.invalid"), ServiceEndpointProjectReferences: &[]serviceendpoint.ServiceEndpointProjectReference{}}
	for _, id := range []uuid.UUID{owner, target, unmanaged} {
		*ep.ServiceEndpointProjectReferences = append(*ep.ServiceEndpointProjectReferences, serviceendpoint.ServiceEndpointProjectReference{ProjectReference: &serviceendpoint.ProjectReference{Id: converter.ToPtr(id)}, Name: converter.String("existing"), Description: converter.String("")})
	}
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{ServiceEndpointClient: api}
	api.EXPECT().GetServiceEndpointDetails(gomock.Any(), gomock.Any()).Return(ep, nil).Times(2)
	api.EXPECT().UpdateServiceEndpoint(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, args serviceendpoint.UpdateServiceEndpointArgs) (*serviceendpoint.ServiceEndpoint, error) {
		require.Equal(t, "owner-name", *args.Endpoint.Name)
		require.Len(t, *args.Endpoint.ServiceEndpointProjectReferences, 3)
		for _, ref := range *args.Endpoint.ServiceEndpointProjectReferences {
			if *ref.ProjectReference.Id == target {
				require.Equal(t, "renamed", *ref.Name)
			} else {
				require.Equal(t, "existing", *ref.Name)
			}
		}
		return args.Endpoint, nil
	})
	require.Empty(t, r.CreateContext(context.Background(), d, clients))
}

func TestEndpointSharesFailedRemovalKeepsOwnershipForRetry(t *testing.T) {
	owner, oldTarget, newTarget, endpoint := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	r := ResourceServiceEndpointProjectPermissions()
	initial := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"project_id": owner.String(), "serviceendpoint_id": endpoint.String(), "project_reference": []interface{}{map[string]interface{}{"project_id": oldTarget.String(), "service_endpoint_name": "shared"}}})
	initial.SetId(owner.String() + "/" + endpoint.String())
	d := r.Data(initial.State())
	require.NoError(t, d.Set("project_reference", []interface{}{map[string]interface{}{"project_id": newTarget.String(), "service_endpoint_name": "shared"}}))
	ep := &serviceendpoint.ServiceEndpoint{Id: &endpoint, ServiceEndpointProjectReferences: &[]serviceendpoint.ServiceEndpointProjectReference{{ProjectReference: &serviceendpoint.ProjectReference{Id: &oldTarget}, Name: converter.String("shared")}}}
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	api.EXPECT().GetServiceEndpointDetails(gomock.Any(), gomock.Any()).Return(ep, nil).Times(2)
	api.EXPECT().ShareServiceEndpoint(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, args serviceendpoint.ShareServiceEndpointArgs) error {
		*ep.ServiceEndpointProjectReferences = append(*ep.ServiceEndpointProjectReferences, (*args.EndpointProjectReferences)...)
		return nil
	})
	api.EXPECT().DeleteServiceEndpoint(gomock.Any(), gomock.Any()).Return(errors.New("temporary failure"))
	require.True(t, r.UpdateContext(context.Background(), d, &client.AggregatedClient{ServiceEndpointClient: api}).HasError())
	require.Equal(t, 2, d.Get("project_reference").(*schema.Set).Len())
	require.NotEmpty(t, d.Id())
}
