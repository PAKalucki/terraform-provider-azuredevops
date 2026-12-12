package serviceendpoint

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/writeonly"
	"github.com/google/uuid"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestGCPPrivateKeyTaskJSON(t *testing.T) {
	const pem = "-----BEGIN PRIVATE KEY-----\nU1lOVEhFVElD\n-----END PRIVATE KEY-----\n"
	for _, key := range []string{pem, strings.ReplaceAll(pem, "\n", "\r\n"), strings.ReplaceAll(pem, "\n", `\n`)} {
		d := schema.TestResourceDataRaw(t, ResourceServiceEndpointGcp().Schema, map[string]interface{}{
			"project_id": uuid.NewString(), "private_key": key,
		})
		ep := expandServiceEndpointGcp(d)
		// TerraformTask v4 and v5 interpolate PrivateKey into a JSON string literal.
		payload := `{"private_key":"` + (*ep.Authorization.Parameters)["PrivateKey"] + `"}`
		var credentials map[string]string
		require.NoError(t, json.Unmarshal([]byte(payload), &credentials))
		require.Equal(t, pem, credentials["private_key"])
		require.Equal(t, key, d.Get("private_key"))
	}
}

func TestGCPInvalidCredential(t *testing.T) {
	for _, key := range []string{" ", `{"private_key":"private-marker"}`, `private-marker\q`} {
		diags := ResourceServiceEndpointGcp().Validate(terraform.NewResourceConfigRaw(map[string]interface{}{
			"project_id": uuid.NewString(), "private_key": key, "service_endpoint_name": "demo",
			"gcp_project_id": "project", "token_uri": "https://example.test/token",
		}))
		require.True(t, diags.HasError())
		for _, d := range diags {
			require.NotContains(t, d.Detail+d.Summary, "private-marker")
		}
	}
}

func TestKubernetesMissingConfiguration(t *testing.T) {
	for _, authorization := range []string{"AzureSubscription", "Kubeconfig", "ServiceAccount"} {
		d := schema.TestResourceDataRaw(t, ResourceServiceEndpointKubernetes().Schema, map[string]interface{}{
			"project_id": uuid.NewString(), "authorization_type": authorization,
		})
		_, err := expandServiceEndpointKubernetes(d)
		require.ErrorContains(t, err, authorization)
	}
}

func TestKubernetesMissingServiceAccountSecret(t *testing.T) {
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
	const message = "Could not find any secrets associated with this service account"
	api.EXPECT().GetServiceEndpointDetails(clients.Ctx, gomock.Any()).Return(&serviceendpoint.ServiceEndpoint{
		IsReady: converter.Bool(false), OperationStatus: map[string]interface{}{"state": "Failed", "statusMessage": message},
	}, nil)
	id, project := uuid.New(), uuid.New()
	_, status, err := getServiceEndpoint(clients, &id, &project)()
	require.Equal(t, opState.Failed, status)
	require.ErrorContains(t, err, message)
}

func TestGCPPrivateKeyWriteOnly(t *testing.T) {
	r := writeonly.Resource(ResourceServiceEndpointGcp())
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{"project_id": uuid.NewString(), "private_key_wo_version": 1})
	d.SetId(uuid.NewString())
	state := d.State()
	state.RawConfig = cty.ObjectVal(map[string]cty.Value{"private_key_wo": cty.StringVal("line1\nline2")})
	d = r.Data(state)
	ep := expandServiceEndpointGcp(d)
	require.Equal(t, `line1\nline2`, (*ep.Authorization.Parameters)["PrivateKey"])
	require.Empty(t, d.Get("private_key"))
	require.NotContains(t, d.State().Attributes, "private_key_wo")
}

func TestKubernetesInvalidContext(t *testing.T) {
	d := schema.TestResourceDataRaw(t, ResourceServiceEndpointKubernetes().Schema, map[string]interface{}{
		"project_id": uuid.NewString(), "authorization_type": "Kubeconfig",
		"kubeconfig": []interface{}{map[string]interface{}{"kube_config": "contexts: [invalid]"}},
	})
	_, err := expandServiceEndpointKubernetes(d)
	require.ErrorContains(t, err, "context")
}
