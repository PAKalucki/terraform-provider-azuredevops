package workitemtrackingprocess

import (
	"fmt"
	"strings"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func convertColorToApi(d *schema.ResourceData) *string {
	return converter.String(
		strings.ReplaceAll(d.Get("color").(string), "#", ""))
}

func convertColorToResource(apiFormattedColor string) string {
	return fmt.Sprintf("#%s", apiFormattedColor)
}
