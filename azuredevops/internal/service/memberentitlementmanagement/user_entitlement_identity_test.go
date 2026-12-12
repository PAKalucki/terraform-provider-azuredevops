//go:build (all || resource_user_entitlement) && !exclude_resource_user_entitlement

package memberentitlementmanagement

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/accounts"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/identity"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/licensing"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/memberentitlementmanagement"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestUserEntitlementReadPreservesStateOnErrors(t *testing.T) {
	deleted := &memberentitlementmanagement.UserEntitlement{AccessLevel: &licensing.AccessLevel{Status: &accounts.AccountUserStatusValues.Deleted}}
	for _, tc := range []struct {
		name    string
		result  *memberentitlementmanagement.UserEntitlement
		err     error
		removed bool
	}{
		{"forbidden", nil, azuredevops.WrappedError{StatusCode: converter.Int(http.StatusForbidden)}, false},
		{"unavailable", nil, azuredevops.WrappedError{StatusCode: converter.Int(http.StatusServiceUnavailable)}, false},
		{"not found", nil, azuredevops.WrappedError{StatusCode: converter.Int(http.StatusNotFound)}, true},
		{"deleted", deleted, nil, true},
		{"incomplete", &memberentitlementmanagement.UserEntitlement{}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := azdosdkmocks.NewMockMemberentitlementmanagementClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: context.Background(), MemberEntitleManagementClient: api}
			id := uuid.New()
			d := schema.TestResourceDataRaw(t, ResourceUserEntitlement().Schema, nil)
			d.SetId(id.String())
			api.EXPECT().GetUserEntitlement(clients.Ctx, memberentitlementmanagement.GetUserEntitlementArgs{UserId: &id}).Return(tc.result, tc.err)
			err := resourceUserEntitlementRead(d, clients)
			if tc.removed {
				require.NoError(t, err)
				require.Empty(t, d.Id())
			} else {
				require.Error(t, err)
				require.Equal(t, id.String(), d.Id())
				if tc.err != nil {
					require.ErrorIs(t, err, tc.err)
				}
			}
		})
	}
}

func TestUserEntitlementIdentityRequest(t *testing.T) {
	r := ResourceUserEntitlement()
	for _, tc := range []struct {
		config map[string]interface{}
		want   string
	}{
		{map[string]interface{}{"principal_name": "test@example.com"}, `{"subjectKind":"user","principalName":"test@example.com"}`},
		{map[string]interface{}{"origin": "aad", "origin_id": "external-id"}, `{"subjectKind":"user","origin":"aad","originId":"external-id"}`},
		{map[string]interface{}{}, ""},
		{map[string]interface{}{"origin_id": "external-id"}, ""},
		{map[string]interface{}{"origin": "aad", "principal_name": "test@example.com"}, ""},
	} {
		tc.config["account_license_type"] = "basic"
		tc.config["licensing_source"] = "auto"
		diags := r.Validate(terraform.NewResourceConfigRaw(tc.config))
		if tc.want == "" {
			require.True(t, diags.HasError(), "%v", tc.config)
			continue
		}
		require.False(t, diags.HasError(), "%v", diags)
		d := schema.TestResourceDataRaw(t, r.Schema, tc.config)
		request, err := expandUserEntitlement(d)
		require.NoError(t, err)
		got, err := json.Marshal(request.User)
		require.NoError(t, err)
		require.JSONEq(t, tc.want, string(got))
	}
}

func TestUserEntitlementImportRequiresSingleUser(t *testing.T) {
	id := uuid.New()
	for _, results := range [][]identity.Identity{nil, {{Id: &id, IsContainer: converter.Bool(true)}}, {{Id: &id}, {Id: &id}}, {{}}} {
		api := azdosdkmocks.NewMockIdentityClient(gomock.NewController(t))
		clients := &client.AggregatedClient{Ctx: context.Background(), IdentityClient: api}
		d := schema.TestResourceDataRaw(t, ResourceUserEntitlement().Schema, nil)
		d.SetId("test@example.com")
		api.EXPECT().ReadIdentities(clients.Ctx, gomock.Any()).Return(&results, nil)
		_, err := importUserEntitlement(d, clients)
		require.Error(t, err)
	}
}

func TestUserEntitlementInvitationErrors(t *testing.T) {
	for _, tc := range []struct{ code, hint string }{
		{"5102", "invite external users"}, {"5107", "still exists"},
	} {
		var key, value interface{} = tc.code, "service message"
		message := getUserEntitlementAPIErrorMessage(&[]memberentitlementmanagement.UserEntitlementOperationResult{
			{IsSuccess: converter.Bool(false), Errors: &[]azuredevops.KeyValuePair{{Key: &key, Value: &value}}},
		})
		require.Contains(t, message, "("+tc.code+") service message")
		require.Contains(t, message, tc.hint)
	}
}
