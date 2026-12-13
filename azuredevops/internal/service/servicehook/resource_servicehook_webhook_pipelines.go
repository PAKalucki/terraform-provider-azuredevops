package servicehook

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/validate"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/writeonly"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/servicehooks"
)

func ResourceServicehookWebhookPipelines() *schema.Resource {
	fields := webhookSchema()
	fields["resource_version"].Default = "5.1-preview.1"
	fields["http_headers"].Sensitive = true
	fields["url"].ValidateFunc = validate.PublicHTTPS
	events := genPipelinesPublisherSchema()
	for _, s := range events {
		s.AtLeastOneOf = nil
		s.ConflictsWith = nil
		s.ExactlyOneOf = []string{"run_state_changed_event", "stage_state_changed_event"}
	}
	maps.Copy(fields, events)
	return &schema.Resource{
		CreateContext: applyPipelineWebhook,
		UpdateContext: applyPipelineWebhook,
		ReadContext:   readPipelineWebhook,
		DeleteContext: deletePipelineWebhook,
		Importer:      &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
		Schema:        fields,
	}
}

func pipelineSubscription(ctx context.Context, d *schema.ResourceData, c *client.AggregatedClient) (*servicehooks.Subscription, error) {
	id, err := uuid.Parse(d.Id())
	if err != nil || id == uuid.Nil {
		return nil, fmt.Errorf("expected a pipeline webhook subscription GUID")
	}
	sub, err := c.ServiceHooksClient.GetSubscription(ctx, servicehooks.GetSubscriptionArgs{SubscriptionId: &id})
	if utils.ResponseWasNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading pipeline webhook failed, check subscription access")
	}
	if sub == nil || sub.Id == nil || *sub.Id != id || sub.PublisherInputs == nil || sub.ConsumerInputs == nil ||
		converter.ToString(sub.PublisherId, "") != "pipelines" ||
		converter.ToString(sub.ConsumerId, "") != "webHooks" ||
		converter.ToString(sub.ConsumerActionId, "") != "httpRequest" ||
		apiType2ResourceBlock[converter.ToString(sub.EventType, "")] == "" {
		return nil, fmt.Errorf("expected a pipeline run or stage webhook subscription")
	}
	project := (*sub.PublisherInputs)["projectId"]
	if uuid.Validate(project) != nil || d.Get("project_id") != "" && !strings.EqualFold(d.Get("project_id").(string), project) {
		return nil, fmt.Errorf("pipeline webhook project mismatch")
	}
	return sub, nil
}

func readPipelineWebhook(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sub, err := pipelineSubscription(ctx, d, m.(*client.AggregatedClient))
	if err != nil {
		return diag.FromErr(err)
	}
	if sub == nil {
		d.SetId("")
		return nil
	}
	if !validate.PublicHTTPSURL((*sub.ConsumerInputs)["url"]) {
		return diag.Errorf("webhook URL missing or contains unsupported components")
	}
	block, values := flattenPipelinesEventConfig(sub)
	for k := range resourceBlock2ApiType {
		if k != block {
			d.Set(k, nil)
		}
	}
	if err := d.Set(block, values); err != nil {
		return diag.FromErr(err)
	}
	// Never copy echoed or masked passwords or HTTP headers into state.
	flattenWebhookMetadata(d, sub)
	if sub.ResourceVersion == nil {
		d.Set("resource_version", "5.1-preview.1")
	}
	d.Set("basic_auth_username", (*sub.ConsumerInputs)["basicAuthUsername"])
	return nil
}

func applyPipelineWebhook(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	c := m.(*client.AggregatedClient)
	inputs, event := expandPipelinesEventConfig(d)
	if event == "" {
		return diag.Errorf("expected a pipeline run or stage event")
	}
	if headers, ok := writeonly.GetOk(d, "http_headers"); ok {
		for k, v := range headers.(map[string]interface{}) {
			value, ok := v.(string)
			if !ok || strings.TrimSpace(k) == "" || strings.ContainsAny(k, ":\r\n") || strings.ContainsAny(value, "\r\n") {
				return diag.Errorf("invalid pipeline webhook header name or value")
			}
		}
	}
	sub := expandWebhook(d, "pipelines", inputs, event)
	// Service errors can contain the entire request, including credentials.
	if d.Id() == "" {
		created, err := c.ServiceHooksClient.CreateSubscription(ctx, servicehooks.CreateSubscriptionArgs{Subscription: sub})
		if err != nil || created == nil || created.Id == nil || *created.Id == uuid.Nil {
			return diag.Errorf("creating pipeline webhook failed, check pipeline filters, destination and subscription permissions")
		}
		d.SetId(created.Id.String())
	} else {
		current, err := pipelineSubscription(ctx, d, c)
		if err != nil {
			return diag.FromErr(err)
		}
		if current == nil {
			return diag.Errorf("pipeline webhook disappeared before update")
		}
		sub.Id = current.Id
		sub.Status = current.Status
		_, err = c.ServiceHooksClient.ReplaceSubscription(ctx, servicehooks.ReplaceSubscriptionArgs{SubscriptionId: sub.Id, Subscription: sub})
		if err != nil {
			return diag.Errorf("updating pipeline webhook failed, check pipeline filters, destination and subscription permissions")
		}
	}
	return readPipelineWebhook(ctx, d, c)
}

func deletePipelineWebhook(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	c := m.(*client.AggregatedClient)
	sub, err := pipelineSubscription(ctx, d, c)
	if err != nil {
		return diag.FromErr(err)
	}
	if sub == nil {
		return nil
	}
	err = c.ServiceHooksClient.DeleteSubscription(ctx, servicehooks.DeleteSubscriptionArgs{SubscriptionId: sub.Id})
	if err != nil && !utils.ResponseWasNotFound(err) {
		return diag.Errorf("deleting pipeline webhook failed, check subscription permissions")
	}
	return nil
}
