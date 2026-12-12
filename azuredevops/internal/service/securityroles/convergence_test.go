package securityroles

import (
	"errors"
	"testing"
	"testing/synctest"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	sdk "github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/utils/sdk/securityroles"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestAssignmentConvergence(t *testing.T) {
	id := uuid.New()
	for _, tc := range []struct {
		name, role, scope, state string
		failure                  error
	}{
		{"lower role", "Reader", "pool", "syncing", nil},
		{"different scope", "Administrator", "other", "syncing", nil},
		{"exact", "Administrator", "pool", "succeed", nil},
		{"denied", "", "", "failed", errors.New("access denied")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			roles := azdosdkmocks.NewMockSecurityrolesClient(gomock.NewController(t))
			clients := client.AggregatedClient{Ctx: t.Context(), SecurityRolesClient: roles}
			result := &sdk.SecurityRoleAssignment{Identity: &sdk.SecurityRoleIdentity{ID: converter.String(id.String())}, Role: &sdk.SecurityRoleDefinition{Scope: &tc.scope, Name: &tc.role}}
			roles.EXPECT().GetSecurityRoleAssignment(clients.Ctx, gomock.Any()).Return(result, tc.failure)
			_, state, err := getSecurityRoleAssignment(clients, "pool", "Administrator", "1", id)()
			require.ErrorIs(t, err, tc.failure)
			require.Equal(t, tc.state, state)
		})
	}
}

func TestAssignmentConfirmation(t *testing.T) {
	for _, mode := range []string{"confirmed", "missing", "reader"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				api := azdosdkmocks.NewMockSecurityrolesClient(gomock.NewController(t))
				clients := &client.AggregatedClient{Ctx: t.Context(), SecurityRolesClient: api}
				id := uuid.NewString()
				d := schema.TestResourceDataRaw(t, ResourceSecurityRoleAssignment().Schema, map[string]interface{}{
					"resource_id": "1", "identity_id": id, "scope": "pool", "role_name": "Administrator",
				})
				assignment := func(role string) *sdk.SecurityRoleAssignment {
					return &sdk.SecurityRoleAssignment{
						Identity: &sdk.SecurityRoleIdentity{ID: &id},
						Role:     &sdk.SecurityRoleDefinition{Scope: converter.String("pool"), Name: &role},
					}
				}
				result := assignment("Administrator")
				switch mode {
				case "missing":
					result = nil
				case "reader":
					result = assignment("Reader")
				}
				api.EXPECT().SetSecurityRoleAssignment(clients.Ctx, gomock.Any()).Return(result, nil)
				if mode != "confirmed" {
					api.EXPECT().GetSecurityRoleAssignment(clients.Ctx, gomock.Any()).Return(nil, nil)
					api.EXPECT().GetSecurityRoleAssignment(clients.Ctx, gomock.Any()).Return(assignment("Administrator"), nil).Times(2)
				}
				require.NoError(t, resourceSecurityRoleAssignmentCreateOrUpdate(d, clients))
				require.Equal(t, "pool/1/"+id, d.Id())
			})
		})
	}
}
