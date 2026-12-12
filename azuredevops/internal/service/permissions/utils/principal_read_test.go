package utils

import (
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/identity"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/security"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestPrincipalReadIncompleteResponses(t *testing.T) {
	active := identity.Identity{Descriptor: converter.String("id"), SubjectDescriptor: converter.String("subject")}
	other := security.AccessControlList{AcesDictionary: &map[string]security.AccessControlEntry{"other": {Allow: converter.Int(0), Deny: converter.Int(0)}}}
	for _, tc := range []struct {
		name       string
		identities *[]identity.Identity
		acl        *security.AccessControlList
		missing    bool
	}{
		{"nil", nil, nil, false},
		{"empty", &[]identity.Identity{}, nil, true},
		{"deleted", &[]identity.Identity{{}}, nil, true},
		{"inactive", &[]identity.Identity{{IsActive: converter.Bool(false)}}, nil, true},
		{"missingDescriptor", &[]identity.Identity{{SubjectDescriptor: converter.String("subject")}}, nil, false},
		{"missingACEs", &[]identity.Identity{active}, &security.AccessControlList{}, false},
		{"incompleteACE", &[]identity.Identity{active}, &security.AccessControlList{AcesDictionary: &map[string]security.AccessControlEntry{"id": {}}}, false},
		{"unknownIdentity", &[]identity.Identity{active}, &other, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			ids := azdosdkmocks.NewMockIdentityClient(ctrl)
			sec := azdosdkmocks.NewMockSecurityClient(ctrl)
			sn := SecurityNamespace{identityClient: ids, securityClient: sec, context: t.Context(), actions: &map[string]security.ActionDefinition{"Read": {Bit: converter.Int(1)}}}
			ids.EXPECT().ReadIdentities(sn.context, identity.ReadIdentitiesArgs{SubjectDescriptors: converter.String("subject")}).Return(tc.identities, nil)
			if tc.acl != nil {
				sec.EXPECT().QueryAccessControlLists(sn.context, gomock.Any()).Return(&[]security.AccessControlList{*tc.acl}, nil)
			}
			if tc.acl == &other {
				ids.EXPECT().ReadIdentities(sn.context, identity.ReadIdentitiesArgs{Descriptors: converter.String("other")}).Return(&[]identity.Identity{}, nil)
			}
			permissions, err := sn.GetPrincipalPermissions(&[]string{"subject"})
			require.Nil(t, permissions)
			if tc.missing {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
		})
	}
}
