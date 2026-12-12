package permissions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/identity"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/security"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestPermissionsNamespaceScope(t *testing.T) {
	const project = "00000000-0000-0000-0000-000000000001"
	const principal = "aad.example"
	const descriptor = "Identity;user"
	const library = "b7e84409-6553-448a-bbb2-af228e07cbeb"
	const buildNamespace = "33344d9c-fc72-4d6f-aba5-fa317101a7e9"
	for _, tc := range []struct {
		name     string
		ns       string
		token    string
		action   string
		resource *schema.Resource
		create   func(*schema.ResourceData, interface{}) error
	}{
		{"library", library, "Library/" + project, "View", ResourceLibraryPermissions(), resourceLibraryPermissionsCreateOrUpdate},
		{"variable group", library, "Library/" + project + "/VariableGroup/42", "Administer", ResourceVariableGroupPermissions(), resourceVariableGroupPermissionsCreateOrUpdate},
		{"nested build folder", buildNamespace, project + "/team/ci", "EditPipelineQueueConfigurationPermission", ResourceBuildFolderPermissions(), resourceBuildFolderPermissionsCreateOrUpdate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ns := uuid.MustParse(tc.ns)
			ctrl := gomock.NewController(t)
			ids := azdosdkmocks.NewMockIdentityClient(ctrl)
			sec := azdosdkmocks.NewMockSecurityClient(ctrl)
			clients := &client.AggregatedClient{Ctx: t.Context(), IdentityClient: ids, SecurityClient: sec}
			config := map[string]interface{}{"project_id": project, "principal": principal, "permissions": map[string]interface{}{tc.action: "Allow"}}
			if tc.ns == buildNamespace {
				builds := azdosdkmocks.NewMockBuildClient(ctrl)
				clients.BuildClient = builds
				path := "\\team\\ci"
				config["path"] = path
				builds.EXPECT().GetFolders(t.Context(), build.GetFoldersArgs{Project: converter.String(project), Path: &path}).Return(&[]build.Folder{{Path: &path}}, nil).Times(2)
			} else if tc.resource.Schema["variable_group_id"] != nil {
				config["variable_group_id"] = "42"
			}
			ids.EXPECT().ReadIdentities(gomock.Any(), identity.ReadIdentitiesArgs{SubjectDescriptors: converter.String(principal)}).Return(&[]identity.Identity{{SubjectDescriptor: converter.String(principal), Descriptor: converter.String(descriptor)}}, nil).AnyTimes()
			sec.EXPECT().QuerySecurityNamespaces(gomock.Any(), security.QuerySecurityNamespacesArgs{SecurityNamespaceId: &ns}).Return(&[]security.SecurityNamespaceDescription{{Actions: &[]security.ActionDefinition{{Name: &tc.action, Bit: converter.Int(4)}}}}, nil).AnyTimes()
			aclArgs := security.QueryAccessControlListsArgs{SecurityNamespaceId: &ns, Token: &tc.token, Descriptors: converter.String(descriptor), IncludeExtendedInfo: converter.Bool(true)}
			sec.EXPECT().QueryAccessControlLists(gomock.Any(), aclArgs).Return(&[]security.AccessControlList{}, nil)
			sec.EXPECT().SetAccessControlEntries(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, args security.SetAccessControlEntriesArgs) (*[]security.AccessControlEntry, error) {
				require.Equal(t, ns, *args.SecurityNamespaceId)
				var body struct {
					Token                string
					AccessControlEntries []security.AccessControlEntry
				}
				raw, err := json.Marshal(args.Container)
				require.NoError(t, err)
				require.NoError(t, json.Unmarshal(raw, &body))
				require.Equal(t, tc.token, body.Token)
				require.Len(t, body.AccessControlEntries, 1)
				ace := body.AccessControlEntries[0]
				require.Equal(t, descriptor, *ace.Descriptor)
				require.Equal(t, 4, *ace.Allow)
				require.Zero(t, *ace.Deny)
				return &body.AccessControlEntries, nil
			})
			sec.EXPECT().QueryAccessControlLists(gomock.Any(), aclArgs).Return(&[]security.AccessControlList{{Token: &tc.token, AcesDictionary: &map[string]security.AccessControlEntry{descriptor: {Allow: converter.Int(4), Deny: converter.Int(0)}}}}, nil).Times(2)
			d := schema.TestResourceDataRaw(t, tc.resource.Schema, config)
			require.NoError(t, tc.create(d, clients))
			require.Equal(t, tc.token+"/"+principal, d.Id())
			require.Equal(t, map[string]interface{}{tc.action: "allow"}, d.Get("permissions"))
		})
	}
}
