package serviceendpoint

import (
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
	"github.com/stretchr/testify/require"
)

func TestImportGitHubEnterpriseOAuth(t *testing.T) {
	r := ResourceServiceEndpointGitHubEnterprise()
	const project = "00000000-0000-0000-0000-000000000001"
	initial := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"project_id": project, "auth_oauth": []interface{}{map[string]interface{}{"oauth_configuration_id": "sample"}}})
	ep := expandServiceEndpointGitHubEnterprise(initial)
	require.Equal(t, "OAuth2", *ep.Authorization.Scheme)
	for _, name := range []string{"OAuth2", "oAuth"} {
		ep.Authorization.Scheme = converter.String(name)
		d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"project_id": project})
		flattenServiceEndpointGitHubEnterprise(d, ep)
		require.Equal(t, initial.Get("auth_oauth").(*schema.Set).List(), d.Get("auth_oauth").(*schema.Set).List())
	}
	for _, auth := range []*serviceendpoint.EndpointAuthorization{nil, {}, {Scheme: converter.String("OAuth2")}, {Scheme: converter.String("OAuth"), Parameters: &map[string]string{}}} {
		ep.Authorization = auth
		d := schema.TestResourceDataRaw(t, r.Schema, nil)
		flattenServiceEndpointGitHubEnterprise(d, ep)
		require.Empty(t, d.Get("auth_oauth").(*schema.Set).List())
	}
}
