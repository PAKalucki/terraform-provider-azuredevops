package security

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/identity"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/security"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestGenericPermissionsAgentPool(t *testing.T) {
	ns := uuid.MustParse("101eae8c-1709-47f9-b228-0e476c35b3ba")
	const token = "AgentPool/23"
	const principal = "aad.example"
	const descriptor = "Identity;example"
	for _, tc := range []struct {
		name        string
		replace     bool
		lookupError error
		malformed   bool
	}{
		{"replace", true, nil, false},
		{"merge", false, nil, false},
		{"unauthorized", false, errors.New("401 Unauthorized"), false},
		{"malformed", false, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			ids := azdosdkmocks.NewMockIdentityClient(ctrl)
			sec := azdosdkmocks.NewMockSecurityClient(ctrl)
			clients := &client.AggregatedClient{Ctx: t.Context(), IdentityClient: ids, SecurityClient: sec}
			r := ResourceGenericPermissions()
			config := map[string]interface{}{"namespace_id": ns.String(), "token": token, "principal": principal, "permissions": map[string]interface{}{"Use": "Allow", "Manage": "Allow"}, "replace": tc.replace}
			d := schema.TestResourceDataRaw(t, r.Schema, config)
			resolved := identity.Identity{SubjectDescriptor: converter.String(principal), Descriptor: converter.String(descriptor)}
			if tc.malformed {
				resolved.Descriptor = converter.String("")
			}
			ids.EXPECT().ReadIdentities(t.Context(), identity.ReadIdentitiesArgs{SubjectDescriptors: converter.String(principal)}).Return(&[]identity.Identity{resolved}, tc.lookupError).AnyTimes()
			if tc.lookupError != nil || tc.malformed {
				d.SetId("existing")
				require.Error(t, resourceGenericPermissionsRead(d, clients))
				require.Equal(t, "existing", d.Id())
				require.Error(t, resourceGenericPermissionsDelete(d, clients))
				require.Error(t, resourceGenericPermissionsCreateOrUpdate(d, clients))
				return
			}
			sec.EXPECT().QuerySecurityNamespaces(t.Context(), security.QuerySecurityNamespacesArgs{SecurityNamespaceId: &ns}).Return(&[]security.SecurityNamespaceDescription{{Actions: &[]security.ActionDefinition{
				{Name: converter.String("Use"), Bit: converter.Int(1)},
				{Name: converter.String("Manage"), Bit: converter.Int(2)},
			}}}, nil).Times(2)
			sec.EXPECT().SetAccessControlEntries(t.Context(), gomock.Any()).DoAndReturn(func(_ context.Context, args security.SetAccessControlEntriesArgs) (*[]security.AccessControlEntry, error) {
				require.Equal(t, ns, *args.SecurityNamespaceId)
				var body struct {
					Token                string
					Merge                bool
					AccessControlEntries []security.AccessControlEntry
				}
				raw, err := json.Marshal(args.Container)
				require.NoError(t, err)
				require.NoError(t, json.Unmarshal(raw, &body))
				require.Equal(t, token, body.Token)
				require.Equal(t, !tc.replace, body.Merge)
				require.Len(t, body.AccessControlEntries, 1)
				ace := body.AccessControlEntries[0]
				require.Equal(t, descriptor, *ace.Descriptor)
				require.Equal(t, 3, *ace.Allow)
				require.Zero(t, *ace.Deny)
				return &body.AccessControlEntries, nil
			})
			sec.EXPECT().QueryAccessControlLists(t.Context(), security.QueryAccessControlListsArgs{SecurityNamespaceId: &ns, Token: converter.String(token), Descriptors: converter.String(descriptor), IncludeExtendedInfo: converter.Bool(true)}).Return(&[]security.AccessControlList{{Token: converter.String(token), AcesDictionary: &map[string]security.AccessControlEntry{
				descriptor: {Allow: converter.Int(3), Deny: converter.Int(0), ExtendedInfo: &security.AceExtendedInformation{EffectiveDeny: converter.Int(7)}},
			}}}, nil).Times(2)
			require.NoError(t, resourceGenericPermissionsCreateOrUpdate(d, clients))
			require.Equal(t, ns.String()+"/"+token+"/"+principal, d.Id())
			diff, err := r.Diff(t.Context(), d.State(), terraform.NewResourceConfigRaw(config), clients)
			require.NoError(t, err)
			require.True(t, diff.Empty(), "case-only changes must not rewrite the ACE")
		})
	}
}
