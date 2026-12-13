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
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/identity"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/security"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const (
	releaseProject = "55555555-5555-5555-5555-555555555555"
	releaseNS      = "c788c23e-1b46-4162-8f5e-d7585343b5de"
)

func TestReleaseTokens(t *testing.T) {
	c := &client.AggregatedClient{Ctx: t.Context()}
	r := DataSecurityNamespaceToken()
	ids := map[string]interface{}{"project_id": releaseProject}
	read := func() (*schema.ResourceData, error) {
		d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"namespace_id": releaseNS, "identifiers": ids})
		return d, dataSecurityNamespaceTokenRead(d, c)
	}
	d, err := read()
	require.NoError(t, err)
	require.Equal(t, releaseProject, d.Get("token"))
	for _, p := range []string{"Access/Nested", `\Access\Nested`} {
		ids["path"] = p
		d, err = read()
		require.NoError(t, err)
		require.Equal(t, releaseProject+"/Access/Nested", d.Get("token"))
	}
	for _, p := range []string{"", "/", " ", "//path", "a/../b", "./path", `\a/b`, "a//b", "a/", "a/12"} {
		ids["path"] = p
		_, err = read()
		require.Error(t, err, p)
	}
	delete(ids, "path")
	ids["folder"] = "typo"
	_, err = read()
	require.Error(t, err)
	d = schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"namespace_name": "ReleaseManagement"})
	require.ErrorContains(t, dataSecurityNamespaceTokenRead(d, c), "ambiguous")
}

func TestReleaseRemoveOnlyManagedBit(t *testing.T) {
	const token = releaseProject + "/Access/Nested"
	for _, actual := range []string{token, releaseProject, releaseProject + "/Access/Sibling", "denied"} {
		ctrl := gomock.NewController(t)
		ids := azdosdkmocks.NewMockIdentityClient(ctrl)
		sec := azdosdkmocks.NewMockSecurityClient(ctrl)
		c := &client.AggregatedClient{Ctx: t.Context(), IdentityClient: ids, SecurityClient: sec}
		d := schema.TestResourceDataRaw(t, ResourceGenericPermissions().Schema, map[string]interface{}{"namespace_id": releaseNS, "token": token, "principal": "aad.test", "permissions": map[string]interface{}{"ViewReleaseDefinition": "Allow"}, "replace": false})
		ids.EXPECT().ReadIdentities(t.Context(), gomock.Any()).Return(&[]identity.Identity{{SubjectDescriptor: converter.String("aad.test"), Descriptor: converter.String("Identity;test")}}, nil)
		ns := uuid.MustParse(releaseNS)
		sec.EXPECT().QuerySecurityNamespaces(t.Context(), security.QuerySecurityNamespacesArgs{SecurityNamespaceId: &ns}).Return(&[]security.SecurityNamespaceDescription{{Actions: &[]security.ActionDefinition{{Name: converter.String("ViewReleaseDefinition"), Bit: converter.Int(1)}}}}, nil)
		query := security.QueryAccessControlListsArgs{SecurityNamespaceId: &ns, Token: converter.String(token), Descriptors: converter.String("Identity;test"), IncludeExtendedInfo: converter.Bool(true)}
		var err error
		if actual == "denied" {
			err = errors.New("403")
		}
		sec.EXPECT().QueryAccessControlLists(t.Context(), query).Return(&[]security.AccessControlList{{Token: &actual, AcesDictionary: &map[string]security.AccessControlEntry{"Identity;test": {Allow: converter.Int(5), Deny: converter.Int(2)}}}}, err)
		if actual != token {
			require.Error(t, resourceGenericPermissionsDelete(d, c))
			continue
		}
		sec.EXPECT().SetAccessControlEntries(t.Context(), gomock.Any()).DoAndReturn(func(_ context.Context, a security.SetAccessControlEntriesArgs) (*[]security.AccessControlEntry, error) {
			var payload struct {
				Token                string
				AccessControlEntries []security.AccessControlEntry
			}
			b, e := json.Marshal(a.Container)
			require.NoError(t, e)
			require.NoError(t, json.Unmarshal(b, &payload))
			require.Equal(t, token, payload.Token)
			require.Len(t, payload.AccessControlEntries, 1)
			require.Equal(t, 4, *payload.AccessControlEntries[0].Allow)
			require.Equal(t, 2, *payload.AccessControlEntries[0].Deny)
			return nil, nil
		})
		sec.EXPECT().QueryAccessControlLists(t.Context(), query).Return(&[]security.AccessControlList{}, nil)
		require.NoError(t, resourceGenericPermissionsDelete(d, c))
	}
}
