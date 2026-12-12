package permissions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/permissions/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/identity"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/security"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestServiceEndpointPermissionsRemoveManagedActions(t *testing.T) {
	const project = "00000000-0000-0000-0000-000000000001"
	const subject = "vssgp.group"
	const descriptor = "Group;one"
	const token = "endpoints/" + project
	ns := uuid.UUID(utils.SecurityNamespaceIDValues.ServiceEndpoints)
	for _, replace := range []bool{true, false} {
		t.Run(map[bool]string{true: "replace", false: "merge"}[replace], func(t *testing.T) {
			ctrl := gomock.NewController(t)
			ids := azdosdkmocks.NewMockIdentityClient(ctrl)
			sec := azdosdkmocks.NewMockSecurityClient(ctrl)
			clients := &client.AggregatedClient{Ctx: t.Context(), IdentityClient: ids, SecurityClient: sec}
			ids.EXPECT().ReadIdentities(gomock.Any(), identity.ReadIdentitiesArgs{SubjectDescriptors: converter.String(subject)}).Return(&[]identity.Identity{{SubjectDescriptor: converter.String(subject), Descriptor: converter.String(descriptor)}}, nil).AnyTimes()
			sec.EXPECT().QuerySecurityNamespaces(gomock.Any(), security.QuerySecurityNamespacesArgs{SecurityNamespaceId: &ns}).Return(&[]security.SecurityNamespaceDescription{{Actions: &[]security.ActionDefinition{
				{Name: converter.String("Use"), Bit: converter.Int(1)},
				{Name: converter.String("Administer"), Bit: converter.Int(2)},
				{Name: converter.String("Create"), Bit: converter.Int(4)},
				{Name: converter.String("ViewEndpoint"), Bit: converter.Int(8)},
			}}}, nil).AnyTimes()
			// Bits 16 and 32 are outside Terraform management.
			acl := map[string]security.AccessControlEntry{
				descriptor:  {Descriptor: converter.String(descriptor), Allow: converter.Int(1 | 16), Deny: converter.Int(2 | 4 | 32)},
				"Group;two": {Allow: converter.Int(7), Deny: converter.Int(8)},
			}
			sec.EXPECT().QueryAccessControlLists(gomock.Any(), security.QueryAccessControlListsArgs{SecurityNamespaceId: &ns, Token: converter.String(token), Descriptors: converter.String(descriptor), IncludeExtendedInfo: converter.Bool(true)}).DoAndReturn(func(context.Context, security.QueryAccessControlListsArgs) (*[]security.AccessControlList, error) {
				return &[]security.AccessControlList{{Token: converter.String(token), AcesDictionary: &map[string]security.AccessControlEntry{descriptor: acl[descriptor]}}}, nil
			}).AnyTimes()
			sec.EXPECT().SetAccessControlEntries(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, args security.SetAccessControlEntriesArgs) (*[]security.AccessControlEntry, error) {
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
				require.Len(t, body.AccessControlEntries, 1)
				ace := body.AccessControlEntries[0]
				require.Equal(t, descriptor, *ace.Descriptor)
				require.Equal(t, 8|16, *ace.Allow)
				require.Equal(t, 1|32, *ace.Deny)
				require.False(t, body.Merge)
				acl[descriptor] = ace
				return &body.AccessControlEntries, nil
			})

			r := ResourceServiceEndpointPermissions()
			config := map[string]interface{}{"project_id": project, "principal": subject, "replace": replace, "permissions": map[string]interface{}{"Use": "allow", "Administer": "deny", "Create": "deny"}}
			prior := schema.TestResourceDataRaw(t, r.Schema, config)
			prior.SetId(token + "/" + subject)
			state := prior.State()
			config["permissions"] = map[string]interface{}{"Use": "deny", "ViewEndpoint": "allow"}
			diff, err := r.Diff(t.Context(), state, terraform.NewResourceConfigRaw(config), clients)
			require.NoError(t, err)
			next, diags := r.Apply(t.Context(), state, diff, clients)
			require.False(t, diags.HasError(), "%v", diags)
			require.Equal(t, "2", next.Attributes["permissions.%"])
			require.NotContains(t, next.Attributes, "permissions.Create")
			require.NotContains(t, next.Attributes, "permissions.Administer")
			require.Equal(t, 7, *acl["Group;two"].Allow)
			require.Equal(t, 8, *acl["Group;two"].Deny)
		})
	}
}
