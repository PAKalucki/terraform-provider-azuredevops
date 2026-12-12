package taskagent

import (
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/taskagent"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestKeyVaultIncompleteGroup(t *testing.T) {
	d := schema.TestResourceDataRaw(t, ResourceVariableGroup().Schema, nil)
	d.SetId("10")
	group := &taskagent.VariableGroup{Id: converter.Int(10), Name: converter.String("test"), Type: converter.String(azureKeyVaultType)}
	require.ErrorContains(t, flattenVariableGroup(d, group, converter.String("project")), "variables")
	group.Variables = &map[string]interface{}{}
	require.ErrorContains(t, flattenVariableGroup(d, group, converter.String("project")), "service endpoint")
	require.Equal(t, "10", d.Id())
}

func TestKeyVaultProxy(t *testing.T) {
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
	request := func(name string, params map[string]string) serviceendpoint.ExecuteServiceEndpointRequestArgs {
		return serviceendpoint.ExecuteServiceEndpointRequestArgs{
			Project: converter.String("project"), EndpointId: converter.String("connection"),
			ServiceEndpointRequest: &serviceendpoint.ServiceEndpointRequest{
				DataSourceDetails: &serviceendpoint.DataSourceDetails{
					DataSourceName: converter.String(name), Parameters: &params,
				},
				ResultTransformationDetails: &serviceendpoint.ResultTransformationDetails{},
			},
		}
	}
	first := request("AzureKeyVaultSecrets", map[string]string{"KeyVaultName": "demo"})
	next := request("AzureKeyVaultSecretsWithSkipToken", map[string]string{"KeyVaultName": "demo", "SkipToken": "token+"})
	vars := []interface{}{map[string]interface{}{"name": "sample"}}
	api.EXPECT().ExecuteServiceEndpointRequest(clients.Ctx, first).Return(&serviceendpoint.ServiceEndpointRequestResult{
		StatusCode: converter.String("ok"),
		Result:     []interface{}{`{"value":[],"nextLink":"https://demo.vault.azure.cn/secrets?$skiptoken=token%2B"}`},
	}, nil)
	api.EXPECT().ExecuteServiceEndpointRequest(clients.Ctx, next).Return(&serviceendpoint.ServiceEndpointRequestResult{
		StatusCode: converter.String("ok"),
		Result:     []interface{}{`{"value":[{"id":"https://demo.vault.azure.cn/secrets/sample","attributes":{"enabled":true}}]}`},
	}, nil)
	values, missing, err := searchAzureKVSecrets(clients, "project", "demo", "connection", vars, 1)
	require.NoError(t, err)
	require.Empty(t, missing)
	require.Contains(t, values, "sample")

	// Azure DevOps performs token generation for the stored endpoint.
	api.EXPECT().ExecuteServiceEndpointRequest(clients.Ctx, first).Return(&serviceendpoint.ServiceEndpointRequestResult{
		StatusCode: converter.String("badRequest"), ErrorMessage: converter.String("Failed to generate an OIDC token for service principal"),
	}, nil)
	_, _, err = searchAzureKVSecrets(clients, "project", "demo", "connection", vars, 1)
	require.ErrorContains(t, err, "Failed to generate an OIDC token")
}

func TestKeyVaultIncompleteProxyResponse(t *testing.T) {
	ok := converter.String("ok")
	for _, response := range []*serviceendpoint.ServiceEndpointRequestResult{
		nil,
		{},
		{StatusCode: converter.String("badRequest")},
		{StatusCode: ok},
		{StatusCode: ok, Result: []interface{}{}},
		{StatusCode: ok, Result: []interface{}{nil}},
		{StatusCode: ok, Result: []interface{}{`{"sensitive":"private-marker"}`}},
		{StatusCode: ok, Result: []interface{}{`{"value":[{}]}`}},
		{StatusCode: ok, Result: []interface{}{`{"value":[{"id":"test"}]}`}},
		{StatusCode: ok, Result: []interface{}{`{"invalid":"private-marker"`}},
	} {
		_, _, err := parseKVSecretResp(response)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "private-marker")
	}
}

func TestKeyVaultDataSourceRefresh(t *testing.T) {
	const project = "00000000-0000-0000-0000-000000000001"
	group := &taskagent.VariableGroup{
		Id: converter.Int(10), Name: converter.String("test"), Type: converter.String(azureKeyVaultType),
		ProviderData: map[string]interface{}{"vault": "sample", "serviceEndpointId": project},
		Variables:    &map[string]interface{}{"demo": map[string]interface{}{"enabled": true}},
	}
	d := schema.TestResourceDataRaw(t, DataVariableGroup().Schema, nil)
	for range 2 {
		require.NoError(t, flattenVariableGroup(d, group, converter.String(project)))
		require.Equal(t, "sample", d.Get("key_vault.0.name"))
	}
}
