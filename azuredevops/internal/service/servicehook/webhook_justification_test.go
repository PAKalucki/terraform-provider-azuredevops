package servicehook

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/google/uuid"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/servicehooks"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestWebhookBusinessJustification(t *testing.T) {
	r := ResourceServicehookWebhookTfs()
	field := r.Schema["business_justification"]
	for _, v := range []string{"", "first\nsecond", strings.Repeat("é", 1024)} {
		_, errs := field.ValidateFunc(v, "business_justification")
		require.Empty(t, errs)
	}
	_, errs := field.ValidateFunc(strings.Repeat("x", 1025), "business_justification")
	require.NotEmpty(t, errs)
	config := map[string]any{
		"project_id": uuid.NewString(), "url": "https://example.invalid/",
		"git_push": []any{map[string]any{"branch": "main"}},
	}
	d := schema.TestResourceDataRaw(t, r.Schema, config)
	require.NotContains(t, *expandServicehookWebhookTfs(d).ConsumerInputs, "businessJustification")
	const message = "Audit events\nInclude deployment changes"
	config["business_justification"] = message
	sub := expandServicehookWebhookTfs(schema.TestResourceDataRaw(t, r.Schema, config))
	require.Equal(t, message, (*sub.ConsumerInputs)["businessJustification"])
	imported := r.Data(nil)
	imported.SetId(uuid.NewString())
	flattenServicehookWebhookTfs(imported, sub)
	require.Equal(t, message, imported.Get("business_justification"))
	for _, omit := range []bool{false, true} {
		if omit {
			delete(config, "business_justification")
		}
		state := imported.State()
		if omit {
			state.RawConfig = cty.ObjectVal(map[string]cty.Value{"business_justification": cty.NullVal(cty.String)})
		}
		diff, err := r.Diff(t.Context(), state, terraform.NewResourceConfigRaw(config), nil)
		require.NoError(t, err)
		require.True(t, diff.Empty(), "%v", diff)
	}
	delete(*sub.ConsumerInputs, "businessJustification")
	flattenServicehookWebhookTfs(imported, sub)
	require.Empty(t, imported.Get("business_justification"))
}

func TestWebhookJustificationUpdateAndClear(t *testing.T) {
	api := azdosdkmocks.NewMockServicehooksClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), ServiceHooksClient: api}
	r := ResourceServicehookWebhookTfs()
	id := uuid.New()
	config := map[string]any{
		"project_id": uuid.NewString(), "url": "https://example.invalid/",
		"git_push":            []any{map[string]any{"branch": "main"}},
		"basic_auth_username": "fixture", "basic_auth_password": "synthetic",
		"http_headers": map[string]any{"X-Test": "present"}, "business_justification": "initial",
	}
	d := schema.TestResourceDataRaw(t, r.Schema, config)
	d.SetId(id.String())
	state := d.State()
	for i, value := range []string{"initial", "changed", ""} {
		config["accept_untrusted_certs"] = true
		if i == 0 {
			delete(config, "business_justification")
			state.RawConfig = cty.ObjectVal(map[string]cty.Value{"business_justification": cty.NullVal(cty.String)})
		} else {
			config["business_justification"] = value
			state.RawConfig = cty.ObjectVal(map[string]cty.Value{"business_justification": cty.StringVal(value)})
		}
		cfg := terraform.NewResourceConfigRaw(config)
		diff, err := r.Diff(t.Context(), state, cfg, clients)
		require.NoError(t, err)
		require.False(t, diff.Empty(), "expected an update for %q", value)
		require.False(t, diff.RequiresNew())
		var saved servicehooks.Subscription
		api.EXPECT().ReplaceSubscription(t.Context(), gomock.Any()).DoAndReturn(func(_ context.Context, args servicehooks.ReplaceSubscriptionArgs) (*servicehooks.Subscription, error) {
			saved = *args.Subscription
			inputs := maps.Clone(*saved.ConsumerInputs)
			require.Contains(t, inputs, "businessJustification")
			require.Equal(t, value, inputs["businessJustification"])
			require.Equal(t, "synthetic", inputs["basicAuthPassword"])
			require.Equal(t, "X-Test:present", inputs["httpHeaders"])
			inputs["basicAuthPassword"] = "***"
			if value == "" {
				delete(inputs, "businessJustification")
			}
			saved.ConsumerInputs = &inputs
			return &saved, nil
		})
		api.EXPECT().GetSubscription(t.Context(), servicehooks.GetSubscriptionArgs{SubscriptionId: &id}).Return(&saved, nil)
		next, diags := r.Apply(t.Context(), state, diff, clients)
		require.False(t, diags.HasError(), "%v", diags)
		// Terraform supplies the original configuration for each new plan.
		next.RawConfig = state.RawConfig
		state = next
		require.Equal(t, "synthetic", state.Attributes["basic_auth_password"])
		diff, err = r.Diff(t.Context(), state, cfg, clients)
		require.NoError(t, err)
		require.True(t, diff.Empty(), "%v", diff)
	}
}
