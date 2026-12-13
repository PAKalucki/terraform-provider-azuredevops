package servicehook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/writeonly"
	"github.com/google/uuid"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/servicehooks"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestPipelineWebhookLifecycle(t *testing.T) {
	ctx := t.Context()
	api := azdosdkmocks.NewMockServicehooksClient(gomock.NewController(t))
	c := &client.AggregatedClient{Ctx: ctx, ServiceHooksClient: api}
	r := writeonly.Resource(ResourceServicehookWebhookPipelines())
	project, id := uuid.NewString(), uuid.New()
	cfg := map[string]any{
		"project_id": project, "url": "https://example.invalid/hooks", "business_justification": "initial",
		"resource_details_to_send": "minimal", "messages_to_send": "none", "detailed_messages_to_send": "markdown",
		"run_state_changed_event": []any{map[string]any{"pipeline_id": "42", "run_state_filter": "Completed", "run_result_filter": "Failed"}},
	}
	d := schema.TestResourceDataRaw(t, r.Schema, cfg)
	var saved servicehooks.Subscription
	get := servicehooks.GetSubscriptionArgs{SubscriptionId: &id}
	api.EXPECT().CreateSubscription(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, a servicehooks.CreateSubscriptionArgs) (*servicehooks.Subscription, error) {
		saved = *a.Subscription
		saved.Id = &id
		require.Equal(t, "pipelines", *saved.PublisherId)
		require.Equal(t, "ms.vss-pipelines.run-state-changed-event", *saved.EventType)
		require.Equal(t, "webHooks", *saved.ConsumerId)
		require.Equal(t, "httpRequest", *saved.ConsumerActionId)
		require.Equal(t, "5.1-preview.1", *saved.ResourceVersion)
		require.Equal(t, map[string]string{"projectId": project, "pipelineId": "42", "runStateId": "Completed", "runResultId": "Failed"}, *saved.PublisherInputs)
		return &saved, nil
	})
	api.EXPECT().GetSubscription(gomock.Any(), get).Return(&saved, nil).AnyTimes()
	require.Empty(t, r.CreateContext(ctx, d, c))
	require.Equal(t, id.String(), d.Id())
	d = r.Data(nil)
	d.SetId(id.String())
	_, err := r.Importer.StateContext(ctx, d, c)
	require.NoError(t, err)
	(*saved.ConsumerInputs)["httpHeaders"] = "Authorization:private-canary"
	(*saved.ConsumerInputs)["basicAuthPassword"] = "private-canary"
	require.Empty(t, r.ReadContext(ctx, d, c))
	serialized, err := json.Marshal(d.State())
	require.NoError(t, err)
	require.NotContains(t, string(serialized), "private-canary")
	diff, err := r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), c)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
	(*saved.PublisherInputs)["pipelineId"] = "43"
	require.Empty(t, r.ReadContext(ctx, d, c))
	diff, err = r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), c)
	require.NoError(t, err)
	require.False(t, diff.Empty())
	delete(cfg, "run_state_changed_event")
	cfg["stage_state_changed_event"] = []any{map[string]any{"pipeline_id": "42", "stage_name": "Publish", "stage_state_filter": "Completed", "stage_result_filter": "Succeeded"}}
	cfg["business_justification"] = "updated"
	diff, err = r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), c)
	require.NoError(t, err)
	require.False(t, diff.RequiresNew())
	api.EXPECT().ReplaceSubscription(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a servicehooks.ReplaceSubscriptionArgs) (*servicehooks.Subscription, error) {
		require.Equal(t, &id, a.SubscriptionId)
		saved = *a.Subscription
		require.Equal(t, "ms.vss-pipelines.stage-state-changed-event", *saved.EventType)
		require.Equal(t, map[string]string{"projectId": project, "pipelineId": "42", "stageNameId": "Publish", "stageStateId": "Completed", "stageResultId": "Succeeded"}, *saved.PublisherInputs)
		require.Equal(t, "updated", (*saved.ConsumerInputs)["businessJustification"])
		return &saved, nil
	})
	after, diags := r.Apply(ctx, d.State(), diff, c)
	require.Empty(t, diags)
	diff, err = r.Diff(ctx, after, terraform.NewResourceConfigRaw(cfg), c)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
	saved.PublisherId = converter.String("tfs")
	require.True(t, r.DeleteContext(ctx, r.Data(after), c).HasError())
	saved.PublisherId = converter.String("pipelines")
	api.EXPECT().DeleteSubscription(ctx, servicehooks.DeleteSubscriptionArgs{SubscriptionId: &id}).Return(nil)
	require.Empty(t, r.DeleteContext(ctx, r.Data(after), c))
}

func TestPipelineWebhookWriteOnly(t *testing.T) {
	ctx := t.Context()
	api := azdosdkmocks.NewMockServicehooksClient(gomock.NewController(t))
	c := &client.AggregatedClient{Ctx: ctx, ServiceHooksClient: api}
	r := writeonly.Resource(ResourceServicehookWebhookPipelines())
	project, id := uuid.NewString(), uuid.New()
	var saved servicehooks.Subscription
	api.EXPECT().GetSubscription(ctx, servicehooks.GetSubscriptionArgs{SubscriptionId: &id}).Return(&saved, nil).AnyTimes()
	for rev := 1; rev <= 3; rev++ {
		cfg := map[string]any{"project_id": project, "url": "https://example.invalid/hooks", "basic_auth_username": "fixture", "basic_auth_password_wo_version": rev, "http_headers_wo_version": rev, "run_state_changed_event": []any{map[string]any{}}}
		data := schema.TestResourceDataRaw(t, r.Schema, cfg)
		data.SetId(id.String())
		state := data.State()
		secret := fmt.Sprintf("private-canary-%d", rev)
		state.RawConfig = cty.ObjectVal(map[string]cty.Value{
			"basic_auth_password_wo": cty.StringVal(secret),
			"http_headers_wo":        cty.StringVal(`{"Authorization":"` + secret + `"}`),
		})
		d := r.Data(state)
		verify := func(s *servicehooks.Subscription) (*servicehooks.Subscription, error) {
			saved = *s
			saved.Id = &id
			require.Equal(t, secret, (*saved.ConsumerInputs)["basicAuthPassword"])
			require.Equal(t, "Authorization:"+secret, (*saved.ConsumerInputs)["httpHeaders"])
			if rev == 3 {
				return nil, errors.New(secret)
			}
			return &saved, nil
		}
		if rev == 1 {
			d.SetId("")
			api.EXPECT().CreateSubscription(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, a servicehooks.CreateSubscriptionArgs) (*servicehooks.Subscription, error) {
				return verify(a.Subscription)
			})
			require.Empty(t, r.CreateContext(ctx, d, c))
		} else {
			api.EXPECT().ReplaceSubscription(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, a servicehooks.ReplaceSubscriptionArgs) (*servicehooks.Subscription, error) {
				return verify(a.Subscription)
			})
			diags := r.UpdateContext(ctx, d, c)
			require.Equal(t, rev == 3, diags.HasError())
			require.NotContains(t, fmt.Sprint(diags), "private-canary")
		}
		require.Empty(t, d.Get("basic_auth_password"))
		require.Empty(t, d.Get("http_headers"))
		require.NotContains(t, fmt.Sprint(d.State().Attributes), "private-canary")
		require.Equal(t, rev, d.Get("http_headers_wo_version"))
	}
}
