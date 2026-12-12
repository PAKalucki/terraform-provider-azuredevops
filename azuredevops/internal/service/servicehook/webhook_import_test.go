package servicehook

import (
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/servicehooks"
	"github.com/stretchr/testify/require"
)

func TestImportWebhookDefaults(t *testing.T) {
	r := ResourceServicehookWebhookTfs()
	d := schema.TestResourceDataRaw(t, r.Schema, nil)
	sub := &servicehooks.Subscription{
		EventType:       converter.String("git.push"),
		PublisherInputs: &map[string]string{"projectId": "00000000-0000-0000-0000-000000000001"},
		ConsumerInputs:  &map[string]string{"url": "https://example.invalid", "acceptUntrustedCerts": "true", "resourceDetailsToSend": "minimal", "messagesToSend": "markdown", "detailedMessagesToSend": "none"},
	}
	flattenServicehookWebhookTfs(d, sub)
	require.Equal(t, true, d.Get("accept_untrusted_certs"))
	require.Equal(t, "minimal", d.Get("resource_details_to_send"))
	require.Equal(t, "markdown", d.Get("messages_to_send"))
	require.Equal(t, "none", d.Get("detailed_messages_to_send"))
	sub.ConsumerInputs = &map[string]string{"url": "https://example.invalid"}
	for _, data := range []*schema.ResourceData{d, r.Data(nil)} {
		flattenServicehookWebhookTfs(data, sub)
		for _, key := range []string{"accept_untrusted_certs", "resource_details_to_send", "messages_to_send", "detailed_messages_to_send", "resource_version"} {
			got, exists := data.GetOkExists(key) //nolint:staticcheck // Distinguish an explicit false from a missing import value.
			require.True(t, exists, key)
			require.Equal(t, r.Schema[key].Default, got, key)
		}
	}
}
