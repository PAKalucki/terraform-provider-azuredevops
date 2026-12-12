package acceptancetests

import (
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/acceptancetests/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccWorkitemtrackingprocessProcesses_DataSource_AllProcesses(t *testing.T) {
	tfNode := "data.azuredevops_workitemtrackingprocess_processes.all"
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { testutils.PreCheck(t, nil) },
		ProviderFactories: testutils.GetProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: hclDataSourceAllProcesses(),
				Check:  testutils.TestCheckAttrGreaterThan(tfNode, "processes.#", 0),
			},
		},
	})
}

func hclDataSourceAllProcesses() string {
	return `
data "azuredevops_workitemtrackingprocess_processes" "all" {
}
`
}
