package graph

import (
	"context"
	"fmt"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/graph"
)

func DataStorageKey() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataSourceDataStorageKeyRead,
		Timeouts: &schema.ResourceTimeout{
			Read: schema.DefaultTimeout(2 * time.Minute),
		},
		Schema: map[string]*schema.Schema{
			"descriptor": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.StringIsNotEmpty,
			},
			"storage_key": {
				Type:     schema.TypeString,
				Computed: true,
			},
		},
	}
}

func dataSourceDataStorageKeyRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	clients := m.(*client.AggregatedClient)

	descriptor := d.Get("descriptor").(string)
	key, err := readStorageKey(ctx, clients, descriptor)
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			return diag.Errorf("The specified descriptor %s does not exist.", descriptor)
		}
		return diag.FromErr(fmt.Errorf("reading storage key for descriptor %s: %w", descriptor, err))
	}
	d.SetId(key)
	return diag.FromErr(d.Set("storage_key", key))
}

func readStorageKey(ctx context.Context, clients *client.AggregatedClient, descriptor string) (string, error) {
	storageKey, err := clients.GraphClient.GetStorageKey(ctx, graph.GetStorageKeyArgs{
		SubjectDescriptor: &descriptor,
	})
	if err != nil {
		return "", err
	}
	if storageKey == nil || storageKey.Value == nil {
		return "", fmt.Errorf("missing storage key for descriptor %s", descriptor)
	}
	return storageKey.Value.String(), nil
}
