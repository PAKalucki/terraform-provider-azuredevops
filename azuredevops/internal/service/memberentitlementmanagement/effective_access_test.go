package memberentitlementmanagement

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/memberentitlementmanagement"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestEffectiveEntitlements(t *testing.T) {
	for _, test := range []struct{ name, level, status, assignment string }{
		{"github", `{"licensingSource":"github","gitHubLicenseType":"enterprise","status":"active"}`, "active", ""},
		{"msdn", `{"licensingSource":"msdn","msdnLicenseType":"enterprise","status":"active"}`, "active", ""},
		{"inherited", `{"licensingSource":"account","accountLicenseType":"stakeholder","assignmentSource":"groupRule","status":"active"}`, "active", "groupRule"},
		{"disabled", `{"licensingSource":"account","accountLicenseType":"stakeholder","status":"disabled"}`, "disabled", ""},
		{"unsupported", "", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := azdosdkmocks.NewMockMemberentitlementmanagementClient(gomock.NewController(t))
			c := &client.AggregatedClient{Ctx: t.Context(), MemberEntitleManagementClient: api}
			r := ResourceUserEntitlement()
			d := r.Data(nil)
			id := uuid.New()
			d.SetId(id.String())
			var ent memberentitlementmanagement.UserEntitlement
			expected := api.EXPECT().GetUserEntitlement(t.Context(), memberentitlementmanagement.GetUserEntitlementArgs{UserId: &id})
			if test.name == "unsupported" {
				expected.Return(nil, azuredevops.WrappedError{StatusCode: converter.Int(400)})
				require.Error(t, resourceUserEntitlementRead(d, c))
				require.Equal(t, id.String(), d.Id())
				return
			}
			require.NoError(t, json.Unmarshal([]byte(fmt.Sprintf(`{"user":{"origin":"aad","descriptor":"aad.test","principalName":"test@example.invalid"},"accessLevel":%s}`, test.level)), &ent))
			expected.Return(&ent, nil)
			require.NoError(t, resourceUserEntitlementRead(d, c))
			require.Equal(t, test.status, d.Get("status"))
			require.Equal(t, test.assignment, d.Get("assignment_source"))
			require.Equal(t, string(*ent.AccessLevel.LicensingSource), d.Get("licensing_source"))
			cfg := terraform.NewResourceConfigRaw(map[string]interface{}{"principal_name": "test@example.invalid", "account_license_type": "express", "licensing_source": "account"})
			diff, err := r.Diff(t.Context(), d.State(), cfg, c)
			require.NoError(t, err)
			require.False(t, diff.RequiresNew())
			require.False(t, diff.Empty())
			_, diags := r.Apply(t.Context(), d.State(), diff, c)
			require.True(t, diags.HasError())
			require.Contains(t, diags[0].Summary, "refusing")
		})
	}
}
