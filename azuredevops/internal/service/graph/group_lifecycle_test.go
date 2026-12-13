//go:build (all || core || resource_group) && !exclude_resource_group

package graph

import (
	"context"
	"net/http"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/graph"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestGroupDestroyRetainsLinkedGroups(t *testing.T) {
	for _, tc := range []struct{ descriptor, origin string }{
		{"aadgp.shared", "aad"}, {"adgp.shared", "ad"}, {"aadgp.imported", ""},
	} {
		t.Run(tc.descriptor, func(t *testing.T) {
			graphClient := azdosdkmocks.NewMockGraphClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: context.Background(), GraphClient: graphClient}
			d := schema.TestResourceDataRaw(t, ResourceGroup().Schema, nil)
			d.SetId(tc.descriptor)
			require.NoError(t, d.Set("origin", tc.origin))
			require.NoError(t, resourceGroupDelete(d, clients))
		})
	}
}

func TestGroupDestroyNativeDeletesOnce(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNotFound, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			graphClient := azdosdkmocks.NewMockGraphClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: context.Background(), GraphClient: graphClient}
			d := schema.TestResourceDataRaw(t, ResourceGroup().Schema, nil)
			d.SetId("vssgp.native")
			require.NoError(t, d.Set("origin", "vsts"))
			require.NoError(t, d.Set("origin_id", "computed-on-read"))
			desc := converter.String(d.Id())
			graphClient.EXPECT().DeleteGroup(clients.Ctx, graph.DeleteGroupArgs{GroupDescriptor: desc}).Return(nil)
			read := graphClient.EXPECT().GetGroup(clients.Ctx, graph.GetGroupArgs{GroupDescriptor: desc})
			if status == http.StatusOK {
				read.Return(&graph.GraphGroup{IsDeleted: converter.Bool(true)}, nil)
			} else {
				read.Return(nil, azuredevops.WrappedError{StatusCode: &status})
			}
			err := resourceGroupDelete(d, clients)
			if status == http.StatusForbidden {
				require.ErrorContains(t, err, "403")
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestGroupLinkErrorsPreserveServiceResponse(t *testing.T) {
	for _, code := range []int{http.StatusForbidden, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			graphClient := azdosdkmocks.NewMockGraphClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: context.Background(), GraphClient: graphClient}
			d := schema.TestResourceDataRaw(t, ResourceGroup().Schema, map[string]interface{}{"origin_id": originID})
			serviceErr := azuredevops.WrappedError{StatusCode: &code}
			graphClient.EXPECT().CreateGroupOriginId(clients.Ctx, graph.CreateGroupOriginIdArgs{
				CreationContext: &graph.GraphGroupOriginIdCreationContext{OriginId: &originID},
			}).Return(nil, serviceErr)
			err := resourceGroupCreate(d, clients)
			require.ErrorIs(t, err, serviceErr)
			require.ErrorContains(t, err, "origin_id")
		})
	}
}

func TestGroupUpdateWaitsForMetadata(t *testing.T) {
	api := azdosdkmocks.NewMockGraphClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: context.Background(), GraphClient: api}
	d := schema.TestResourceDataRaw(t, ResourceGroup().Schema, map[string]interface{}{
		"display_name": "new name", "description": "new description",
	})
	descriptor := "vssgp.native"
	d.SetId(descriptor)
	old := &graph.GraphGroup{Descriptor: &descriptor, DisplayName: converter.String("old name"), Description: converter.String("old description")}
	updated := &graph.GraphGroup{Descriptor: &descriptor, DisplayName: converter.String("new name"), Description: converter.String("new description")}
	args := graph.GetGroupArgs{GroupDescriptor: &descriptor}
	key := uuid.New()
	gomock.InOrder(
		api.EXPECT().UpdateGroup(clients.Ctx, gomock.Any()).Return(updated, nil),
		api.EXPECT().GetGroup(clients.Ctx, args).Return(updated, nil),
		api.EXPECT().GetGroup(clients.Ctx, args).Return(old, nil),
		api.EXPECT().GetGroup(clients.Ctx, args).Return(updated, nil).Times(2),
		api.EXPECT().ListMemberships(clients.Ctx, gomock.Any()).Return(&[]graph.GraphMembership{}, nil),
		api.EXPECT().GetStorageKey(clients.Ctx, gomock.Any()).Return(&graph.GraphStorageKeyResult{Value: &key}, nil),
	)
	require.NoError(t, resourceGroupUpdate(d, clients))
	require.Equal(t, "new name", d.Get("display_name"))
	require.Equal(t, "new description", d.Get("description"))
}

func TestGroupLinkWaitsForGraphVisibility(t *testing.T) {
	api := azdosdkmocks.NewMockGraphClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: context.Background(), GraphClient: api}
	d := schema.TestResourceDataRaw(t, ResourceGroup().Schema, map[string]interface{}{"origin_id": originID})
	group := &graph.GraphGroup{Descriptor: converter.String("aadgp.shared"), Origin: converter.String("aad"), OriginId: &originID}
	args := graph.GetGroupArgs{GroupDescriptor: group.Descriptor}
	key := uuid.New()
	gomock.InOrder(
		api.EXPECT().CreateGroupOriginId(clients.Ctx, gomock.Any()).Return(group, nil),
		api.EXPECT().GetGroup(clients.Ctx, args).Return(nil, azuredevops.WrappedError{StatusCode: converter.Int(404)}),
		api.EXPECT().GetGroup(clients.Ctx, args).Return(group, nil),
		api.EXPECT().ListMemberships(clients.Ctx, gomock.Any()).Return(&[]graph.GraphMembership{}, nil),
		api.EXPECT().GetStorageKey(clients.Ctx, gomock.Any()).Return(&graph.GraphStorageKeyResult{Value: &key}, nil),
	)
	require.NoError(t, resourceGroupCreate(d, clients))
	require.Equal(t, *group.Descriptor, d.Id())
	require.Equal(t, key.String(), d.Get("group_id"))
	require.Equal(t, originID, d.Get("origin_id"))
	require.NoError(t, resourceGroupDelete(d, clients))
}

func TestGroupUpdateRejectsIncompleteReads(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result *graph.GraphGroup
		err    error
	}{
		{"nil", nil, nil},
		{"missing descriptor", &graph.GraphGroup{}, nil},
		{"forbidden", nil, azuredevops.WrappedError{StatusCode: converter.Int(403)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := azdosdkmocks.NewMockGraphClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: context.Background(), GraphClient: api}
			d := schema.TestResourceDataRaw(t, ResourceGroup().Schema, map[string]interface{}{"description": "new description"})
			d.SetId("vssgp.native")
			api.EXPECT().UpdateGroup(clients.Ctx, gomock.Any()).Return(nil, nil)
			api.EXPECT().GetGroup(clients.Ctx, gomock.Any()).Return(tc.result, tc.err)
			err := resourceGroupUpdate(d, clients)
			require.Error(t, err)
			require.Equal(t, "vssgp.native", d.Id())
			if tc.err != nil {
				require.ErrorContains(t, err, "403")
			}
		})
	}
}
