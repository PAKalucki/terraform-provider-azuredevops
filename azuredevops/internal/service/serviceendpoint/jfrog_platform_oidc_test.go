package serviceendpoint

import (
	"encoding/json"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestJFrogPlatformOIDC(t *testing.T) {
	project, id := uuid.New(), uuid.New()
	cfg := map[string]interface{}{"project_id": project.String(), "service_endpoint_name": "build", "url": "https://example.invalid", "oidc_provider_name": "devops"}
	r := ResourceServiceEndpointJFrogPlatformV2()
	d := schema.TestResourceDataRaw(t, r.Schema, cfg)
	d.SetId(id.String())
	ep, err := expandServiceEndpointJFrogPlatformV2(d)
	require.NoError(t, err)
	wire, err := json.Marshal(ep.Authorization)
	require.NoError(t, err)
	require.JSONEq(t, `{"scheme":"None","parameters":{"oidcProviderName":"devops"}}`, string(wire))
	require.Equal(t, "jfrogPlatformService", *ep.Type)
	ep.Data = &map[string]string{"unrelated": "keep"}
	*ep.ServiceEndpointProjectReferences = append(*ep.ServiceEndpointProjectReferences, serviceendpoint.ServiceEndpointProjectReference{ProjectReference: &serviceendpoint.ProjectReference{Id: converter.ToPtr(uuid.New())}})
	(*ep.Authorization.Parameters)["token"] = "transient-private"
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	c := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
	p := schema.Provider{ResourcesMap: map[string]*schema.Resource{"azuredevops_serviceendpoint_jfrog_platform_v2": r}}
	states, err := p.ImportState(t.Context(), &terraform.InstanceInfo{Type: "azuredevops_serviceendpoint_jfrog_platform_v2"}, project.String()+"/"+id.String())
	require.NoError(t, err)
	imported := r.Data(states[0])
	api.EXPECT().GetServiceEndpointDetails(t.Context(), gomock.Any()).Return(ep, nil)
	require.NoError(t, resourceServiceEndpointJFrogPlatformV2Read(imported, c))
	require.Equal(t, "devops", imported.Get("oidc_provider_name"))
	raw, err := json.Marshal(imported.State().Attributes)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "transient-private")
	diff, err := r.Diff(t.Context(), imported.State(), terraform.NewResourceConfigRaw(cfg), c)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
	cfg["authentication_token"] = []interface{}{map[string]interface{}{"token": "test"}}
	require.True(t, r.Validate(terraform.NewResourceConfigRaw(cfg)).HasError())
	delete(cfg, "oidc_provider_name")
	next := schema.TestResourceDataRaw(t, r.Schema, cfg)
	next.SetId(id.String())
	updated, err := expandServiceEndpointJFrogPlatformV2(next)
	require.NoError(t, err)
	require.NoError(t, preserveJFrogSettings(updated, ep))
	require.Equal(t, "keep", (*updated.Data)["unrelated"])
	require.Len(t, *updated.ServiceEndpointProjectReferences, 2)
	require.Equal(t, "Token", *updated.Authorization.Scheme)
	require.NotContains(t, *updated.Authorization.Parameters, "oidcProviderName")
	require.NoError(t, flattenJFrogPlatform(imported, updated))
	require.Empty(t, imported.Get("oidc_provider_name"))
	require.NoError(t, flattenJFrogPlatform(imported, ep))
	require.Empty(t, imported.Get("authentication_token"))
	ep.Authorization.Parameters = nil
	require.Error(t, flattenJFrogPlatform(imported, ep))
	ep.Authorization.Scheme = converter.String("unknown")
	require.Error(t, flattenJFrogPlatform(imported, ep))
}
