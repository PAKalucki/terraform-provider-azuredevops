package servicehook

import (
	"fmt"
	"log"
	"maps"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/writeonly"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/servicehooks"
)

const (
	defaultWebhookResourceVersion = "latest"
	defaultWebhookDelivery        = "all"
)

func webhookSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"project_id": {
			Type:         schema.TypeString,
			Required:     true,
			ForceNew:     true,
			ValidateFunc: validation.IsUUID,
			Description:  "The ID of the project",
		},
		"url": {
			Type:         schema.TypeString,
			Required:     true,
			ValidateFunc: validation.IsURLWithHTTPorHTTPS,
			Description:  "The URL to send HTTP POST to",
		},
		"business_justification": {
			Type:     schema.TypeString,
			Optional: true,
			// Optional+Computed treats an explicit empty string as unset in SDKv2.
			// Suppress only omission so a deliberate clear still produces a diff.
			DiffSuppressFunc: func(key, old, new string, d *schema.ResourceData) bool {
				raw := d.GetRawConfig()
				return old != "" && new == "" && !raw.IsNull() && raw.IsKnown() && raw.GetAttr(key).IsNull()
			},
			Description: "Business justification for webhook delivery. Set an empty string to clear it.",
			ValidateFunc: func(v interface{}, key string) ([]string, []error) {
				if utf8.RuneCountInString(v.(string)) > 1024 {
					return nil, []error{fmt.Errorf("%s must be at most 1024 characters", key)}
				}
				return nil, nil
			},
		},
		"accept_untrusted_certs": {
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     false,
			Description: "Accept untrusted SSL certificates",
		},
		"basic_auth_username": {
			Type:        schema.TypeString,
			Optional:    true,
			Description: "Basic authentication username",
		},
		"basic_auth_password": {
			Type:        schema.TypeString,
			Optional:    true,
			Sensitive:   true,
			Description: "Basic authentication password",
		},
		"http_headers": {
			Type:        schema.TypeMap,
			Optional:    true,
			Elem:        &schema.Schema{Type: schema.TypeString},
			Description: "HTTP headers as key-value pairs",
		},
		"resource_details_to_send": {
			Type:         schema.TypeString,
			Optional:     true,
			Default:      defaultWebhookDelivery,
			ValidateFunc: validation.StringInSlice([]string{"all", "minimal", "none"}, false),
			Description:  "Resource details to send - all, minimal, or none",
		},
		"messages_to_send": {
			Type:         schema.TypeString,
			Optional:     true,
			Default:      defaultWebhookDelivery,
			ValidateFunc: validation.StringInSlice([]string{"all", "text", "html", "markdown", "none"}, false),
			Description:  "Resource details to send - all, text, html, markdown or none",
		},
		"detailed_messages_to_send": {
			Type:         schema.TypeString,
			Optional:     true,
			Default:      defaultWebhookDelivery,
			ValidateFunc: validation.StringInSlice([]string{"all", "text", "html", "markdown", "none"}, false),
			Description:  "Detailed messages to send - all, text, html, markdown or none",
		},
		"resource_version": {
			Type:        schema.TypeString,
			Optional:    true,
			Default:     defaultWebhookResourceVersion,
			Description: "The resource version for the webhook subscription",
		},
	}
}

func ResourceServicehookWebhookTfs() *schema.Resource {
	resourceSchema := webhookSchema()
	maps.Copy(resourceSchema, genTfsPublisherSchema())

	return &schema.Resource{
		Create: resourceServicehookWebhookTfsCreate,
		Read:   resourceServicehookWebhookTfsRead,
		Update: resourceServicehookWebhookTfsUpdate,
		Delete: resourceServicehookWebhookTfsDelete,
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(10 * time.Minute),
			Read:   schema.DefaultTimeout(5 * time.Minute),
			Update: schema.DefaultTimeout(10 * time.Minute),
			Delete: schema.DefaultTimeout(10 * time.Minute),
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: resourceSchema,
	}
}

func resourceServicehookWebhookTfsCreate(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	subscription := expandServicehookWebhookTfs(d)
	createdSubscription, err := createSubscription(d, clients, subscription)
	if err != nil {
		return err
	}

	d.SetId(createdSubscription.Id.String())
	return resourceServicehookWebhookTfsRead(d, m)
}

func resourceServicehookWebhookTfsRead(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	subscriptionId := converter.UUID(d.Id())
	subscription, err := getSubscription(clients, subscriptionId)
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			log.Printf("[INFO] Service hook subscription not found. ID: %s", d.Id())
			d.SetId("")
			return nil
		}
		return err
	}

	flattenServicehookWebhookTfs(d, subscription)
	return nil
}

func resourceServicehookWebhookTfsUpdate(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	subscription := expandServicehookWebhookTfs(d)
	parsedID, err := uuid.Parse(d.Id())
	if err != nil {
		return err
	}
	subscription.Id = &parsedID

	_, err = updateSubscription(clients, subscription)
	if err != nil {
		return err
	}

	return resourceServicehookWebhookTfsRead(d, m)
}

func resourceServicehookWebhookTfsDelete(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	subscriptionID := converter.UUID(d.Id())

	return deleteSubscription(clients, subscriptionID)
}

func expandServicehookWebhookTfs(d *schema.ResourceData) *servicehooks.Subscription {
	publisherInputs, eventType := expandTfsEventConfig(d)

	return expandWebhook(d, "tfs", publisherInputs, eventType)
}

func expandWebhook(d *schema.ResourceData, publisher string, publisherInputs map[string]string, eventType string) *servicehooks.Subscription {
	// Construct consumer inputs
	consumerInputs := map[string]string{
		"url":                    writeonly.Get(d, "url").(string),
		"acceptUntrustedCerts":   strconv.FormatBool(writeonly.Get(d, "accept_untrusted_certs").(bool)),
		"resourceDetailsToSend":  writeonly.Get(d, "resource_details_to_send").(string),
		"messagesToSend":         writeonly.Get(d, "messages_to_send").(string),
		"detailedMessagesToSend": writeonly.Get(d, "detailed_messages_to_send").(string),
	}

	// Leave an absent field out of new subscriptions. On an update an
	// explicit empty string clears an existing justification.
	if value := d.Get("business_justification").(string); value != "" || d.HasChange("business_justification") {
		consumerInputs["businessJustification"] = value
	}

	// Add basic auth if provided
	if username := writeonly.Get(d, "basic_auth_username").(string); username != "" {
		consumerInputs["basicAuthUsername"] = username
	}
	if password := writeonly.Get(d, "basic_auth_password").(string); password != "" {
		consumerInputs["basicAuthPassword"] = password
	}

	// Add HTTP headers if provided
	if headersRaw, ok := writeonly.GetOk(d, "http_headers"); ok {
		headers := headersRaw.(map[string]interface{})
		var headerString string
		// Sort keys to ensure consistent ordering
		keys := make([]string, 0, len(headers))
		for key := range headers {
			keys = append(keys, key)
		}
		sort.Strings(keys)

		for _, key := range keys {
			if headerString != "" {
				headerString += "\n"
			}
			headerString += fmt.Sprintf("%s:%s", key, headers[key].(string))
		}
		if headerString != "" {
			consumerInputs["httpHeaders"] = headerString
		}
	}

	return &servicehooks.Subscription{
		ConsumerActionId: converter.String("httpRequest"),
		ConsumerId:       converter.String("webHooks"),
		ConsumerInputs:   &consumerInputs,
		EventType:        &eventType,
		PublisherId:      converter.String(publisher),
		PublisherInputs:  &publisherInputs,
		ResourceVersion:  converter.String(writeonly.Get(d, "resource_version").(string)),
	}
}

func flattenServicehookWebhookTfs(d *schema.ResourceData, subscription *servicehooks.Subscription) {
	eventType, eventConfig := flattenTfsEventConfig(subscription)
	d.Set(eventType, eventConfig)
	flattenWebhookMetadata(d, subscription)

	// Parse HTTP headers
	if headersString, exists := (*subscription.ConsumerInputs)["httpHeaders"]; exists && headersString != "" {
		headers := make(map[string]string)
		// Split by newlines and parse key:value pairs
		for _, line := range strings.Split(headersString, "\n") {
			if line != "" {
				parts := strings.SplitN(line, ":", 2)
				if len(parts) == 2 {
					headers[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
				}
			}
		}
		if len(headers) > 0 {
			d.Set("http_headers", headers)
		}
	}
}

func flattenWebhookMetadata(d *schema.ResourceData, subscription *servicehooks.Subscription) {
	d.Set("project_id", (*subscription.PublisherInputs)["projectId"])
	d.Set("url", (*subscription.ConsumerInputs)["url"])

	d.Set("resource_version", converter.ToString(subscription.ResourceVersion, defaultWebhookResourceVersion))

	// Azure DevOps omits default consumer settings on some subscriptions.
	inputs := *subscription.ConsumerInputs
	d.Set("business_justification", inputs["businessJustification"])
	accept, err := strconv.ParseBool(inputs["acceptUntrustedCerts"])
	d.Set("accept_untrusted_certs", err == nil && accept)
	for key, field := range map[string]string{
		"resourceDetailsToSend":  "resource_details_to_send",
		"messagesToSend":         "messages_to_send",
		"detailedMessagesToSend": "detailed_messages_to_send",
	} {
		value, ok := inputs[key]
		if !ok {
			value = defaultWebhookDelivery
		}
		d.Set(field, value)
	}
}
