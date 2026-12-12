package acceptancetests

import (
	"fmt"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/acceptancetests/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccWorkitemtrackingprocessProcess_DataSource_Get(t *testing.T) {
	tfNode := "data.azuredevops_workitemtrackingprocess_process.agile"
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { testutils.PreCheck(t, nil) },
		ProviderFactories: testutils.GetProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: hclDataSourceAgileSystemProcess(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(tfNode, "id", agileSystemProcessTypeId),
				),
			},
		},
	})
}

func hclDataSourceAgileSystemProcess() string {
	return fmt.Sprintf(`
data "azuredevops_workitemtrackingprocess_process" "agile" {
  id = "%s"
}
`, agileSystemProcessTypeId)
}
