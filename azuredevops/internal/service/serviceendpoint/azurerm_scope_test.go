package serviceendpoint

import (
	"context"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/writeonly"
	"github.com/google/uuid"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestAzureRMScopePlan(t *testing.T) {
	r := writeonly.Resource(ResourceServiceEndpointAzureRM())
	for _, tc := range []struct {
		name                   string
		sub, mg, envSub, envMG bool
		wantSub, wantMG        string
		invalid                bool
	}{
		{"explicit management group", false, true, true, true, "", "mg", false},
		{"explicit subscription", true, false, true, true, "sub", "", false},
		{"environment subscription", false, false, true, false, "env-sub", "", false},
		{"environment management group", false, false, false, true, "", "env-mg", false},
		{"conflicting environment", false, false, true, true, "", "", true},
		{"conflicting config", true, true, false, false, "", "", true},
		{"no scope", false, false, false, false, "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, name := range []string{"ARM_SUBSCRIPTION_ID", "ARM_SUBSCRIPTION_NAME", "ARM_MGMT_GROUP_ID", "ARM_MGMT_GROUP_NAME"} {
				t.Setenv(name, "")
			}
			if tc.envSub {
				t.Setenv("ARM_SUBSCRIPTION_ID", "env-sub")
				t.Setenv("ARM_SUBSCRIPTION_NAME", "env-sub-name")
			}
			if tc.envMG {
				t.Setenv("ARM_MGMT_GROUP_ID", "env-mg")
				t.Setenv("ARM_MGMT_GROUP_NAME", "env-mg-name")
			}
			config := map[string]interface{}{"project_id": uuid.NewString(), "service_endpoint_name": "test", "azurerm_spn_tenantid": "tenant"}
			if tc.sub {
				config["azurerm_subscription_id"], config["azurerm_subscription_name"] = "sub", "sub-name"
			}
			if tc.mg {
				config["azurerm_management_group_id"], config["azurerm_management_group_name"] = "mg", "mg-name"
			}
			raw := terraform.NewResourceConfigRaw(config)
			diff, err := r.Diff(t.Context(), nil, raw, nil)
			if tc.invalid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.False(t, r.Validate(raw).HasError())
			state := &terraform.InstanceState{ID: uuid.NewString(), Attributes: map[string]string{}}
			for k, attr := range diff.Attributes {
				if !attr.NewComputed && !attr.NewRemoved {
					state.Attributes[k] = attr.New
				}
			}
			d := r.Data(state)
			require.Equal(t, tc.wantSub, d.Get("azurerm_subscription_id"))
			require.Equal(t, tc.wantMG, d.Get("azurerm_management_group_id"))
			ep, err := expandServiceEndpointAzureRM(d)
			require.NoError(t, err)
			require.Equal(t, tc.wantSub, (*ep.Data)["subscriptionId"])
			require.Equal(t, tc.wantMG, (*ep.Data)["managementGroupId"])
			flattenServiceEndpointAzureRM(d, ep)
			after, err := r.Diff(t.Context(), d.State(), raw, nil)
			require.NoError(t, err)
			require.True(t, after.Empty(), "%v", after)
		})
	}
}

func TestAzureRMCredentialsUpdate(t *testing.T) {
	for _, rotate := range []bool{false, true} {
		r := ResourceServiceEndpointAzureRM()
		credentials := map[string]interface{}{"serviceprincipalid": "principal", "serviceprincipalkey": "old"}
		config := map[string]interface{}{
			"project_id": uuid.NewString(), "service_endpoint_name": "test", "azurerm_spn_tenantid": "tenant",
			"azurerm_subscription_id": "sub", "azurerm_subscription_name": "demo", "description": "before",
			"credentials": []interface{}{credentials},
		}
		prior := schema.TestResourceDataRaw(t, r.Schema, config)
		prior.SetId(uuid.NewString())
		state := prior.State()
		config["description"] = "after"
		if rotate {
			credentials["serviceprincipalkey"] = "rotated"
		}
		next := terraform.NewResourceConfigRaw(config)
		diff, err := r.Diff(t.Context(), state, next, nil)
		require.NoError(t, err)
		api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
		clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
		var updated *serviceendpoint.ServiceEndpoint
		api.EXPECT().UpdateServiceEndpoint(clients.Ctx, gomock.Any()).DoAndReturn(func(_ context.Context, args serviceendpoint.UpdateServiceEndpointArgs) (*serviceendpoint.ServiceEndpoint, error) {
			updated = args.Endpoint
			params := *updated.Authorization.Parameters
			require.Equal(t, "principal", params["serviceprincipalid"])
			if rotate {
				require.Equal(t, "rotated", params["serviceprincipalkey"])
			} else {
				require.Contains(t, params, "serviceprincipalkey")
				require.Empty(t, params["serviceprincipalkey"])
			}
			delete(params, "serviceprincipalkey")
			return updated, nil
		})
		api.EXPECT().GetServiceEndpointDetails(clients.Ctx, gomock.Any()).DoAndReturn(func(context.Context, serviceendpoint.GetServiceEndpointDetailsArgs) (*serviceendpoint.ServiceEndpoint, error) {
			return updated, nil
		})
		saved, diags := r.Apply(t.Context(), state, diff, clients)
		require.False(t, diags.HasError(), "%v", diags)
		after, err := r.Diff(t.Context(), saved, next, nil)
		require.NoError(t, err)
		require.True(t, after.Empty())
	}
}

func TestAzureRMScopeSwitch(t *testing.T) {
	r := writeonly.Resource(ResourceServiceEndpointAzureRM())
	t.Setenv("ARM_SUBSCRIPTION_ID", "env-sub")
	t.Setenv("ARM_SUBSCRIPTION_NAME", "env-sub-name")
	config := map[string]interface{}{
		"project_id": uuid.NewString(), "service_endpoint_name": "test", "azurerm_spn_tenantid": "tenant",
		"azurerm_subscription_id": "old-sub", "azurerm_subscription_name": "old-name",
	}
	prior := schema.TestResourceDataRaw(t, r.Schema, config)
	prior.SetId(uuid.NewString())
	state := prior.State()
	// The SDK retains computed values from state in its proposed plan.
	// Only the management group is present in the new configuration.
	delete(config, "azurerm_subscription_id")
	delete(config, "azurerm_subscription_name")
	config["azurerm_management_group_id"] = "group"
	config["azurerm_management_group_name"] = "group-name"
	state.RawConfig = cty.ObjectVal(map[string]cty.Value{
		"azurerm_management_group_id":   cty.StringVal("group"),
		"azurerm_management_group_name": cty.StringVal("group-name"),
		"azurerm_subscription_id":       cty.NullVal(cty.String),
		"azurerm_subscription_name":     cty.NullVal(cty.String),
	})
	diff, err := r.Diff(t.Context(), state, terraform.NewResourceConfigRaw(config), nil)
	require.NoError(t, err)
	for _, key := range []string{"azurerm_subscription_id", "azurerm_subscription_name"} {
		require.Contains(t, diff.Attributes, key)
		require.Empty(t, diff.Attributes[key].New)
	}
	require.Equal(t, "group", diff.Attributes["azurerm_management_group_id"].New)
	api := azdosdkmocks.NewMockServiceendpointClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), ServiceEndpointClient: api}
	var updated *serviceendpoint.ServiceEndpoint
	api.EXPECT().UpdateServiceEndpoint(clients.Ctx, gomock.Any()).DoAndReturn(func(_ context.Context, args serviceendpoint.UpdateServiceEndpointArgs) (*serviceendpoint.ServiceEndpoint, error) {
		updated = args.Endpoint
		require.Equal(t, "group", (*updated.Data)["managementGroupId"])
		require.NotContains(t, *updated.Data, "subscriptionId")
		return updated, nil
	})
	api.EXPECT().GetServiceEndpointDetails(clients.Ctx, gomock.Any()).DoAndReturn(func(context.Context, serviceendpoint.GetServiceEndpointDetailsArgs) (*serviceendpoint.ServiceEndpoint, error) {
		return updated, nil
	})
	saved, diags := r.Apply(t.Context(), state, diff, clients)
	require.False(t, diags.HasError(), "%v", diags)
	require.Empty(t, saved.Attributes["azurerm_subscription_id"])
	require.Empty(t, saved.Attributes["azurerm_subscription_name"])
	saved.RawConfig = state.RawConfig
	after, err := r.Diff(t.Context(), saved, terraform.NewResourceConfigRaw(config), nil)
	require.NoError(t, err)
	require.True(t, after.Empty(), "%v", after)
}

func TestAzureRMSubscriptionIDOnly(t *testing.T) {
	r := writeonly.Resource(ResourceServiceEndpointAzureRM())
	t.Setenv("ARM_SUBSCRIPTION_NAME", "")
	t.Setenv("ARM_SUBSCRIPTION_ID", "")
	t.Setenv("ARM_MGMT_GROUP_ID", "ignored")
	config := map[string]interface{}{
		"project_id": uuid.NewString(), "service_endpoint_name": "test", "azurerm_spn_tenantid": "tenant",
		"azurerm_subscription_id": "sub",
	}
	diff, err := r.Diff(t.Context(), nil, terraform.NewResourceConfigRaw(config), nil)
	require.NoError(t, err)
	require.Equal(t, "sub", diff.Attributes["azurerm_subscription_id"].New)
	d := schema.TestResourceDataRaw(t, r.Schema, config)
	ep, err := expandServiceEndpointAzureRM(d)
	require.NoError(t, err)
	require.Equal(t, "sub", (*ep.Data)["subscriptionId"])
	require.NotContains(t, *ep.Data, "managementGroupId")
	delete(config, "azurerm_subscription_id")
	config["azurerm_subscription_name"] = "name-only"
	_, err = r.Diff(t.Context(), nil, terraform.NewResourceConfigRaw(config), nil)
	require.ErrorContains(t, err, "azurerm_subscription_id")
}
