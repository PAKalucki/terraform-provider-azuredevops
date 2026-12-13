//go:build (all || core || data_sources || data_group) && (!exclude_data_sources || !exclude_data_group)
// +build all core data_sources data_group
// +build !exclude_data_sources !exclude_data_group

package graph

import (
	"context"
	"errors"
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

// A helper type that is used in some of these tests to make initializing
// graph entities easier
type groupMeta struct {
	name       string
	descriptor string
	domain     string
	origin     string
	originId   string
}

// verifies that the translation for project_id to project_descriptor has proper error handling
func TestGroupDataSource_DoesNotSwallowProjectDescriptorLookupError_Generic(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	projectID := uuid.New()
	resourceData := createResourceData(t, projectID.String(), "group-name")

	graphClient := azdosdkmocks.NewMockGraphClient(ctrl)
	clients := &client.AggregatedClient{GraphClient: graphClient, Ctx: context.Background()}

	expectedArgs := graph.GetDescriptorArgs{StorageKey: &projectID}
	graphClient.
		EXPECT().
		GetDescriptor(clients.Ctx, expectedArgs).
		Return(nil, errors.New("GetDescriptor() Failed"))

	err := dataSourceGroupRead(resourceData, clients)
	require.Contains(t, err.Error(), "GetDescriptor() Failed")
}

// verifies that the translation for project_id to project_descriptor has proper error handling
func TestGroupDataSource_DoesNotSwallowProjectDescriptorLookupError_NotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	projectID := uuid.New()
	resourceData := createResourceData(t, projectID.String(), "group-name")

	graphClient := azdosdkmocks.NewMockGraphClient(ctrl)
	clients := &client.AggregatedClient{GraphClient: graphClient, Ctx: context.Background()}

	expectedArgs := graph.GetDescriptorArgs{StorageKey: &projectID}
	graphClient.
		EXPECT().
		GetDescriptor(clients.Ctx, expectedArgs).
		Return(nil, azuredevops.WrappedError{
			StatusCode: converter.Int(404),
		})

	err := dataSourceGroupRead(resourceData, clients)
	require.Contains(t, err.Error(), "was not found")
}

// verifies that the group lookup functionality has proper error handling
func TestGroupDataSource_DoesNotSwallowListGroupError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	projectID := uuid.New()
	resourceData := createResourceData(t, projectID.String(), "group-name")

	graphClient := azdosdkmocks.NewMockGraphClient(ctrl)
	clients := &client.AggregatedClient{GraphClient: graphClient, Ctx: context.Background()}

	expectedProjectDescriptorLookupArgs := graph.GetDescriptorArgs{StorageKey: &projectID}
	projectDescriptor := converter.String("descriptor")
	projectDescriptorResponse := graph.GraphDescriptorResult{Value: projectDescriptor}
	graphClient.
		EXPECT().
		GetDescriptor(clients.Ctx, expectedProjectDescriptorLookupArgs).
		Return(&projectDescriptorResponse, nil)

	expectedListGroupArgs := graph.ListGroupsArgs{ScopeDescriptor: projectDescriptor}
	graphClient.
		EXPECT().
		ListGroups(clients.Ctx, expectedListGroupArgs).
		Return(nil, errors.New("ListGroups() Failed"))

	err := dataSourceGroupRead(resourceData, clients)
	require.Contains(t, err.Error(), "ListGroups() Failed")
}

// verifies that the group lookup functionality will make multiple API calls using the continuation token
// returned from the `ListGroups` api, until the API no longer returns a token
func TestGroupDataSource_HandlesContinuationToken_And_SelectsCorrectGroup(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	projectID := uuid.New()
	originID := uuid.New()
	resourceData := createResourceData(t, projectID.String(), "name1")

	graphClient := azdosdkmocks.NewMockGraphClient(ctrl)
	clients := &client.AggregatedClient{GraphClient: graphClient, Ctx: context.Background()}

	expectedProjectDescriptorLookupArgs := graph.GetDescriptorArgs{StorageKey: &projectID}
	projectDescriptor := converter.String("descriptor")
	projectDescriptorResponse := graph.GraphDescriptorResult{Value: projectDescriptor}
	graphClient.
		EXPECT().
		GetDescriptor(clients.Ctx, expectedProjectDescriptorLookupArgs).
		Return(&projectDescriptorResponse, nil)

	graphClient.
		EXPECT().
		GetStorageKey(clients.Ctx, gomock.Any()).
		Return(&graph.GraphStorageKeyResult{
			Links: "",
			Value: &id,
		}, nil).
		Times(1)

	firstListGroupCallArgs := graph.ListGroupsArgs{ScopeDescriptor: projectDescriptor}
	continuationToken := "continuation-token"
	firstListGroupCallResponse := createPaginatedResponse(continuationToken, groupMeta{domain: "vstfs:///Classification/TeamProject/" + projectID.String(), name: "name1", descriptor: "descriptor1", origin: "vsts", originId: originID.String()})
	firstCall := graphClient.
		EXPECT().
		ListGroups(clients.Ctx, firstListGroupCallArgs).
		Return(firstListGroupCallResponse, nil)

	secondListGroupCallArgs := graph.ListGroupsArgs{ScopeDescriptor: projectDescriptor, ContinuationToken: &continuationToken}
	secondListGroupCallResponse := createPaginatedResponse("", groupMeta{domain: "vstfs:///Classification/TeamProject/" + projectID.String(), name: "name2", descriptor: "descriptor2", origin: "vsts", originId: uuid.New().String()})
	secondCall := graphClient.
		EXPECT().
		ListGroups(clients.Ctx, secondListGroupCallArgs).
		Return(secondListGroupCallResponse, nil)

	gomock.InOrder(firstCall, secondCall)

	err := dataSourceGroupRead(resourceData, clients)
	require.Nil(t, err)
	require.Equal(t, "descriptor1", resourceData.Id())
	require.Equal(t, "vsts", resourceData.Get("origin").(string))
	require.Equal(t, originID.String(), resourceData.Get("origin_id").(string))
}

func TestGroupDataSource_HandlesCollectionGroups_And_ReturnsErrorOnProjectGroup(t *testing.T) {
	resourceData := createResourceData(t, "", "name1")

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	originID := uuid.New()
	graphClient := azdosdkmocks.NewMockGraphClient(ctrl)
	clients := &client.AggregatedClient{GraphClient: graphClient, Ctx: context.Background()}

	listGroupCallArgs := graph.ListGroupsArgs{}
	listGroupCallResponse := createPaginatedResponse("",
		groupMeta{name: "name1", descriptor: "descriptor1", origin: "vsts", originId: originID.String()},
	)
	graphClient.
		EXPECT().
		ListGroups(clients.Ctx, listGroupCallArgs).
		Return(listGroupCallResponse, nil)
	err := dataSourceGroupRead(resourceData, clients)

	require.NotNil(t, err)
	require.Error(t, err, "Could not find group with name name1")
}

func TestGroupDataSource_HandlesCollectionGroups_And_ReturnsCorrectGroup(t *testing.T) {
	resourceData := createResourceData(t, "", "name3")

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	graphClient := azdosdkmocks.NewMockGraphClient(ctrl)
	clients := &client.AggregatedClient{GraphClient: graphClient, Ctx: context.Background()}
	graphClient.
		EXPECT().
		GetStorageKey(clients.Ctx, gomock.Any()).
		Return(&graph.GraphStorageKeyResult{
			Links: "",
			Value: &id,
		}, nil)

	listGroupCallArgs := graph.ListGroupsArgs{}
	listGroupCallResponse := createPaginatedResponse("",
		groupMeta{name: "name2", descriptor: "descriptor2", origin: "vsts", originId: uuid.New().String()},
		groupMeta{name: "name5", descriptor: "descriptor5", origin: "vsts", originId: uuid.New().String(), domain: "vstfs:///Classification/TeamProject/" + uuid.New().String()},
		groupMeta{name: "name3", descriptor: "descriptor3", origin: "vsts", originId: uuid.New().String(), domain: "vstfs:///Framework/IdentityDomain/" + uuid.New().String()},
		groupMeta{name: "name4", descriptor: "descriptor4", origin: "vsts", originId: uuid.New().String(), domain: "vstfs:///Classification/TeamProject/" + uuid.New().String()},
	)
	graphClient.
		EXPECT().
		ListGroups(clients.Ctx, listGroupCallArgs).
		Return(listGroupCallResponse, nil)
	err := dataSourceGroupRead(resourceData, clients)

	require.Nil(t, err)
	require.Equal(t, "descriptor3", resourceData.Id())
	require.Equal(t, "name3", resourceData.Get("name"))
	require.Empty(t, resourceData.Get("project_id"))
}

func createPaginatedResponse(continuationToken string, groups ...groupMeta) *graph.PagedGraphGroups {
	continuationTokenList := []string{continuationToken}
	return &graph.PagedGraphGroups{
		ContinuationToken: &continuationTokenList,
		GraphGroups:       createGroupsWithDescriptors(groups...),
	}
}

func createGroupsWithDescriptors(groups ...groupMeta) *[]graph.GraphGroup {
	var graphs []graph.GraphGroup
	for _, group := range groups {
		graphs = append(graphs, graph.GraphGroup{
			Descriptor:  converter.String(group.descriptor),
			DisplayName: converter.String(group.name),
			Domain:      converter.String(group.domain),
			Origin:      converter.String(group.origin),
			OriginId:    converter.String(group.originId),
		})
	}

	return &graphs
}

func createResourceData(t *testing.T, projectID string, groupName string) *schema.ResourceData {
	resourceData := schema.TestResourceDataRaw(t, DataGroup().Schema, nil)
	resourceData.Set("name", groupName)
	if projectID != "" {
		resourceData.Set("project_id", projectID)
	}
	return resourceData
}

func TestGroupDataSourceStorageKey(t *testing.T) {
	project := uuid.New()
	origin, local := uuid.New(), uuid.New()
	projectDescriptor := "project"
	domain := "vstfs:///Classification/TeamProject/" + project.String()
	for _, tc := range []struct {
		name   string
		result *graph.GraphStorageKeyResult
	}{
		{"local ID", &graph.GraphStorageKeyResult{Value: &local}},
		{"missing key", &graph.GraphStorageKeyResult{}},
		{"missing response", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := createResourceData(t, project.String(), "Reviewers")
			api := azdosdkmocks.NewMockGraphClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), GraphClient: api}
			api.EXPECT().GetDescriptor(clients.Ctx, graph.GetDescriptorArgs{StorageKey: &project}).Return(&graph.GraphDescriptorResult{Value: &projectDescriptor}, nil)
			page := createPaginatedResponse("", groupMeta{name: "Reviewers", descriptor: "vssgp.group", domain: domain, origin: "vsts", originId: origin.String()})
			api.EXPECT().ListGroups(clients.Ctx, graph.ListGroupsArgs{ScopeDescriptor: &projectDescriptor}).Return(page, nil)
			api.EXPECT().GetStorageKey(clients.Ctx, graph.GetStorageKeyArgs{SubjectDescriptor: converter.String("vssgp.group")}).Return(tc.result, nil)
			err := dataSourceGroupRead(d, clients)
			if tc.result == nil || tc.result.Value == nil {
				require.ErrorContains(t, err, "storage key")
				return
			}
			require.NoError(t, err)
			require.Equal(t, "vssgp.group", d.Id())
			require.Equal(t, origin.String(), d.Get("origin_id"))
			require.Equal(t, local.String(), d.Get("group_id"))
		})
	}
}

func TestGroupDataSourceSkipsIncompleteProjectGroups(t *testing.T) {
	api := azdosdkmocks.NewMockGraphClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), GraphClient: api}
	page := createPaginatedResponse("", groupMeta{name: "Reviewers", domain: "vstfs:///Classification/TeamProject/" + uuid.NewString()})
	*page.GraphGroups = append(*page.GraphGroups, graph.GraphGroup{})
	api.EXPECT().ListGroups(clients.Ctx, gomock.Any()).Return(page, nil)
	groups, err := getGroupsForDescriptor(clients, "project")
	require.NoError(t, err)
	require.Len(t, *groups, 1)
}

func TestStorageKeyDataSourceResponses(t *testing.T) {
	key := uuid.New()
	for _, tc := range []struct {
		name   string
		result *graph.GraphStorageKeyResult
		err    error
		want   string
	}{
		{"resolved", &graph.GraphStorageKeyResult{Value: &key}, nil, ""},
		{"missing descriptor", nil, azuredevops.WrappedError{StatusCode: converter.Int(404)}, "vssgp.group"},
		{"no response", nil, nil, "storage key"},
		{"empty response", &graph.GraphStorageKeyResult{}, nil, "storage key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := azdosdkmocks.NewMockGraphClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), GraphClient: api}
			d := schema.TestResourceDataRaw(t, DataStorageKey().Schema, map[string]interface{}{"descriptor": "vssgp.group"})
			api.EXPECT().GetStorageKey(t.Context(), graph.GetStorageKeyArgs{SubjectDescriptor: converter.String("vssgp.group")}).Return(tc.result, tc.err)
			diags := dataSourceDataStorageKeyRead(t.Context(), d, clients)
			if tc.want != "" {
				require.True(t, diags.HasError())
				require.Contains(t, diags[0].Summary, tc.want)
				return
			}
			require.Empty(t, diags)
			require.Equal(t, key.String(), d.Id())
			require.Equal(t, key.String(), d.Get("storage_key"))
		})
	}
}
