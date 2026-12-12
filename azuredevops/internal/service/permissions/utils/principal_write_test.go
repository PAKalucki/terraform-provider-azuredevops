package utils

import (
	"testing"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/identity"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/security"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestPrincipalWriteRejectsIncompleteResponses(t *testing.T) {
	valid := identity.Identity{SubjectDescriptor: converter.String("subject"), Descriptor: converter.String("id")}
	for _, tc := range []struct {
		name      string
		principal identity.Identity
		acl       *security.AccessControlList
		bit       *int
	}{
		{"no descriptor", identity.Identity{SubjectDescriptor: valid.SubjectDescriptor}, nil, nil},
		{"no subject", identity.Identity{Descriptor: valid.Descriptor}, nil, nil},
		{"no entries", valid, &security.AccessControlList{}, converter.Int(1)},
		{"missing deny", valid, &security.AccessControlList{AcesDictionary: &map[string]security.AccessControlEntry{"id": {Allow: converter.Int(1)}}}, converter.Int(1)},
		{"wrong descriptor", valid, &security.AccessControlList{AcesDictionary: &map[string]security.AccessControlEntry{"other": {Allow: converter.Int(1), Deny: converter.Int(2)}}}, converter.Int(1)},
		{"no bit", valid, &security.AccessControlList{AcesDictionary: &map[string]security.AccessControlEntry{}}, nil},
		{"multiple bits", valid, &security.AccessControlList{AcesDictionary: &map[string]security.AccessControlEntry{}}, converter.Int(3)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			ids := azdosdkmocks.NewMockIdentityClient(ctrl)
			sec := azdosdkmocks.NewMockSecurityClient(ctrl)
			sn := SecurityNamespace{context: t.Context(), identityClient: ids, securityClient: sec, actions: &map[string]security.ActionDefinition{"Use": {Bit: tc.bit}}}
			ids.EXPECT().ReadIdentities(t.Context(), identity.ReadIdentitiesArgs{SubjectDescriptors: valid.SubjectDescriptor}).Return(&[]identity.Identity{tc.principal}, nil)
			if tc.acl != nil {
				sec.EXPECT().QueryAccessControlLists(t.Context(), gomock.Any()).Return(&[]security.AccessControlList{*tc.acl}, nil)
			}
			err := sn.SetPrincipalPermissions(&[]SetPrincipalPermission{{Replace: true, PrincipalPermission: PrincipalPermission{SubjectDescriptor: "subject", Permissions: map[ActionName]PermissionType{"Use": "allow"}}}})
			require.Error(t, err)
		})
	}
}

func TestPrincipalWriteMissingReadback(t *testing.T) {
	for _, tc := range []struct {
		name   string
		forced *PermissionType
	}{
		{"allow needs confirmation", nil},
		{"cleared last bit", &PermissionTypeValues.NotSet},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			ids := azdosdkmocks.NewMockIdentityClient(ctrl)
			sec := azdosdkmocks.NewMockSecurityClient(ctrl)
			sn := SecurityNamespace{context: t.Context(), identityClient: ids, securityClient: sec, actions: &map[string]security.ActionDefinition{"Use": {Bit: converter.Int(1)}}}
			ids.EXPECT().ReadIdentities(gomock.Any(), identity.ReadIdentitiesArgs{SubjectDescriptors: converter.String("subject")}).Return(&[]identity.Identity{{SubjectDescriptor: converter.String("subject"), Descriptor: converter.String("id")}}, nil).AnyTimes()
			sec.EXPECT().QueryAccessControlLists(gomock.Any(), gomock.Any()).Return(&[]security.AccessControlList{}, nil).AnyTimes()
			sec.EXPECT().SetAccessControlEntries(gomock.Any(), gomock.Any()).Return(&[]security.AccessControlEntry{}, nil)
			r := &schema.Resource{Schema: CreatePermissionResourceSchema(map[string]*schema.Schema{}), Timeouts: &schema.ResourceTimeout{Create: schema.DefaultTimeout(100 * time.Millisecond)}}
			d := r.Data(nil)
			require.NoError(t, d.Set("principal", "subject"))
			require.NoError(t, d.Set("permissions", map[string]string{"Use": "allow"}))
			require.NoError(t, d.Set("replace", true))
			err := SetPrincipalPermissions(d, &sn, tc.forced, true)
			if tc.forced == nil {
				require.ErrorContains(t, err, "waiting for permission update")
				require.Empty(t, d.Id())
			} else {
				require.NoError(t, err)
			}
		})
	}
}
