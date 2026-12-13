package core

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// A successful PATCH can be followed by a stale GET. Poll the read path
// without replaying the update or accepting a different effective value.
func confirmProjectSettings(ctx context.Context, d *schema.ResourceData, m interface{}, read schema.ReadContextFunc, keys []string) diag.Diagnostics {
	expected := map[string]interface{}{}
	raw := d.GetRawConfig().AsValueMap()
	for _, key := range keys {
		if val, ok := raw[key]; ok && !val.IsNull() {
			expected[key] = d.Get(key)
		}
	}
	var diags diag.Diagnostics
	err := retry.RetryContext(ctx, 30*time.Second, func() *retry.RetryError {
		diags = read(ctx, d, m)
		if diags.HasError() {
			return retry.NonRetryableError(fmt.Errorf("could not read back project settings"))
		}
		if d.Id() == "" {
			return retry.NonRetryableError(fmt.Errorf("project missing after settings update"))
		}
		for key, value := range expected {
			if d.Get(key) != value {
				return retry.RetryableError(fmt.Errorf("%s did not take effect, check organization-level pipeline settings", key))
			}
		}
		return nil
	})
	if diags.HasError() {
		return diags
	}
	if err != nil {
		return diag.FromErr(err)
	}
	return nil
}
