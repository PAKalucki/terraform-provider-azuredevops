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
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/identity"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/security"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestBuildDefinitionPermissionImport(t *testing.T) {
	const project = "00000000-0000-0000-0000-000000000001"
	const principal = "svc.build"
	const descriptor = "ServiceIdentity;build"
	const token = project + "/team/ci/42"
	ns := uuid.UUID(utils.SecurityNamespaceIDValues.Build)
	r := ResourceBuildDefinitionPermissions()
	require.NotNil(t, r.Importer)
	for _, id := range []string{"bad", project + "/0/" + principal, project + "/42/", project + "/x/" + principal, "unknown/42/" + principal} {
		d := r.Data(nil)
		d.SetId(id)
		_, err := r.Importer.StateContext(t.Context(), d, nil)
		require.Error(t, err)
	}
	for _, tc := range []struct {
		name  string
		allow int
		deny  int
		valid bool
	}{
		{"explicit", 1 | 64, 2, true},
		{"inherited or unknown only", 64, 0, false},
		{"conflicting bits", 1, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			builds := azdosdkmocks.NewMockBuildClient(ctrl)
			ids := azdosdkmocks.NewMockIdentityClient(ctrl)
			sec := azdosdkmocks.NewMockSecurityClient(ctrl)
			clients := &client.AggregatedClient{Ctx: t.Context(), BuildClient: builds, IdentityClient: ids, SecurityClient: sec}
			builds.EXPECT().GetDefinition(t.Context(), build.GetDefinitionArgs{Project: converter.String(project), DefinitionId: converter.Int(42)}).Return(&build.BuildDefinition{Id: converter.Int(42), Path: converter.String("\\team\\ci")}, nil).AnyTimes()
			ids.EXPECT().ReadIdentities(gomock.Any(), identity.ReadIdentitiesArgs{SubjectDescriptors: converter.String(principal)}).Return(&[]identity.Identity{{SubjectDescriptor: converter.String(principal), Descriptor: converter.String(descriptor)}}, nil).AnyTimes()
			sec.EXPECT().QuerySecurityNamespaces(gomock.Any(), security.QuerySecurityNamespacesArgs{SecurityNamespaceId: &ns}).Return(&[]security.SecurityNamespaceDescription{{Actions: &[]security.ActionDefinition{
				{Name: converter.String("ViewBuilds"), Bit: converter.Int(1)},
				{Name: converter.String("QueueBuilds"), Bit: converter.Int(2)},
				{Name: converter.String("EditBuildDefinition"), Bit: converter.Int(4)},
			}}}, nil).AnyTimes()
			sec.EXPECT().QueryAccessControlLists(gomock.Any(), security.QueryAccessControlListsArgs{SecurityNamespaceId: &ns, Token: converter.String(token), Descriptors: converter.String(descriptor), IncludeExtendedInfo: converter.Bool(true)}).Return(&[]security.AccessControlList{{Token: converter.String(token), AcesDictionary: &map[string]security.AccessControlEntry{
				descriptor: {Allow: &tc.allow, Deny: &tc.deny, ExtendedInfo: &security.AceExtendedInformation{EffectiveAllow: converter.Int(5), InheritedAllow: converter.Int(4)}},
			}}}, nil).AnyTimes()
			// No SetAccessControlEntries expectation. Import and refresh must be read-only.
			d := r.Data(nil)
			d.SetId(project + "/42/" + principal)
			imported, err := r.Importer.StateContext(t.Context(), d, clients)
			if !tc.valid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Len(t, imported, 1)
			require.Equal(t, token+"/"+principal, imported[0].Id())
			require.Equal(t, true, imported[0].Get("replace"))
			require.NoError(t, resourceBuildDefinitionPermissionsRead(imported[0], clients))
			require.Equal(t, map[string]interface{}{"ViewBuilds": "allow", "QueueBuilds": "deny"}, imported[0].Get("permissions"))

			// A create for the same principal still performs a merge, even when
			// all requested actions already match. Extra bits survive the write.
			sec.EXPECT().SetAccessControlEntries(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, args security.SetAccessControlEntriesArgs) (*[]security.AccessControlEntry, error) {
				var body struct {
					Token                string
					Merge                bool
					AccessControlEntries []security.AccessControlEntry
				}
				raw, err := json.Marshal(args.Container)
				require.NoError(t, err)
				require.NoError(t, json.Unmarshal(raw, &body))
				require.Equal(t, token, body.Token)
				require.True(t, body.Merge)
				require.Len(t, body.AccessControlEntries, 1)
				ace := body.AccessControlEntries[0]
				require.Equal(t, descriptor, *ace.Descriptor)
				require.Equal(t, 1|64, *ace.Allow)
				require.Equal(t, 2, *ace.Deny)
				require.Nil(t, ace.ExtendedInfo)
				return &body.AccessControlEntries, nil
			})
			fresh := r.Data(nil)
			for key, value := range map[string]interface{}{"project_id": project, "build_definition_id": "42", "principal": principal, "replace": false, "permissions": map[string]string{"ViewBuilds": "Allow"}} {
				require.NoError(t, fresh.Set(key, value))
			}
			require.NoError(t, resourceBuildDefinitionPermissionsCreateOrUpdate(fresh, clients))
			require.Equal(t, token+"/"+principal, fresh.Id())
			require.Equal(t, map[string]interface{}{"ViewBuilds": "allow"}, fresh.Get("permissions"))
		})
	}
}
