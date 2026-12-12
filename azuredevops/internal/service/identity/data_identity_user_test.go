//go:build (all || core || data_sources || data_users) && (!exclude_data_sources || !exclude_data_users)
// +build all core data_sources data_users
// +build !exclude_data_sources !exclude_data_users

package identity

// The tests in this file use the mock clients in mock_client.go to mock out
// the Azure DevOps client operations.

import (
	"context"
	"errors"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/identity"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestUserNotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	userName := "SomeUser"
	searchFilter := "General"

	identityClient := azdosdkmocks.NewMockIdentityClient(ctrl)
	clients := &client.AggregatedClient{
		IdentityClient: identityClient,
		Ctx:            context.Background(),
	}

	// Set up the mock expectations for ReadIdentities
	setUpMockReadIdentities(identityClient, clients.Ctx, userName, searchFilter, nil, errors.New("User not found"))

	// Set up the resource data with input values
	resourceData := schema.TestResourceDataRaw(t, DataIdentityUser().Schema, nil)
	resourceData.Set("name", userName)
	resourceData.Set("search_filter", searchFilter)

	// Execute the function and check for the expected error
	err := dataIdentitySourceUserRead(resourceData, clients)
	require.Contains(t, err.Error(), "Finding user with filter")
}

func TestErrorNotSwallowed(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	userName := "SomeUser"
	searchFilter := "General"

	identityClient := azdosdkmocks.NewMockIdentityClient(ctrl)
	clients := &client.AggregatedClient{
		IdentityClient: identityClient,
		Ctx:            context.Background(),
	}

	// Set up the mock expectations for ReadIdentities
	setUpMockReadIdentities(identityClient, clients.Ctx, userName, searchFilter, nil, errors.New("Some other error"))

	// Set up the resource data with input values
	resourceData := schema.TestResourceDataRaw(t, DataIdentityUser().Schema, nil)
	resourceData.Set("name", userName)

	// Execute the function and check for the expected error
	err := dataIdentitySourceUserRead(resourceData, clients)
	require.Error(t, err)
	require.Contains(t, err.Error(), "Finding user with filter")
	require.Contains(t, err.Error(), "with filter "+searchFilter)
}

func setUpMockReadIdentities(identityClient *azdosdkmocks.MockIdentityClient, ctx context.Context, userName, searchFilter string, identities *[]identity.Identity, err error) {
	expectedArgs := identity.ReadIdentitiesArgs{
		FilterValue:  &userName,
		SearchFilter: &searchFilter,
	}
	identityClient.EXPECT().ReadIdentities(ctx, expectedArgs).Return(identities, err)
}

func TestIdentityUserIndirectMembership(t *testing.T) {
	for _, users := range []*[]identity.Identity{nil, {}, {{Properties: nil}}, {{IsContainer: converter.Bool(true), Properties: map[string]interface{}{"Mail": map[string]interface{}{"$value": "user@example.com"}}}}} {
		api := azdosdkmocks.NewMockIdentityClient(gomock.NewController(t))
		clients := &client.AggregatedClient{Ctx: context.Background(), IdentityClient: api}
		d := schema.TestResourceDataRaw(t, DataIdentityUser().Schema, map[string]interface{}{"name": "user@example.com", "search_filter": "MailAddress"})
		setUpMockReadIdentities(api, clients.Ctx, "user@example.com", "MailAddress", users, nil)
		err := dataIdentitySourceUserRead(d, clients)
		require.ErrorContains(t, err, "group membership")
		require.Empty(t, d.Id())
	}
}

func TestIdentityUserMailSkipsPartialMatches(t *testing.T) {
	id := uuid.New()
	users := []identity.Identity{
		{Id: &id, Properties: map[string]interface{}{"Mail": map[string]interface{}{"$value": "other-user@example.com"}}},
		{Id: &id, SubjectDescriptor: converter.String("aad.correct"), Properties: map[string]interface{}{"Mail": map[string]interface{}{"$value": "USER@example.com"}}},
	}
	user := validateIdentityUser(&users, "user@example.com", "MailAddress")
	require.NotNil(t, user)
	require.Equal(t, converter.String("aad.correct"), user.SubjectDescriptor)
}
