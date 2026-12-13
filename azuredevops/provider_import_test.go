package azuredevops_test

import (
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/core"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestNumericProjectResourceImport(t *testing.T) {
	provider := azuredevops.Provider()
	project := uuid.New()
	for _, name := range []string{"azuredevops_build_definition", "azuredevops_variable_group", "azuredevops_workitem"} {
		t.Run(name, func(t *testing.T) {
			info := &terraform.InstanceInfo{Type: name}
			api := azdosdkmocks.NewMockCoreClient(gomock.NewController(t))
			clients := &client.AggregatedClient{CoreClient: api, Ctx: t.Context()}
			provider.SetMeta(clients)
			for _, invalid := range []string{"1231", "Example Project/definition-name", project.String() + "/1/2", project.String() + "/0", project.String() + "/-1"} {
				_, err := provider.ImportState(t.Context(), info, invalid)
				require.ErrorContains(t, err, "<project name or ID>/<positive numeric resource ID>")
			}
			projectName := "Example Project"
			yes, no := true, false
			api.EXPECT().GetProject(clients.Ctx, core.GetProjectArgs{ProjectId: &projectName, IncludeCapabilities: &yes, IncludeHistory: &no}).Return(&core.TeamProject{Id: &project}, nil)
			for _, prefix := range []string{project.String(), projectName} {
				states, err := provider.ImportState(t.Context(), info, prefix+"/1231")
				require.NoError(t, err)
				require.Len(t, states, 1)
				require.Equal(t, "1231", states[0].ID)
				require.Equal(t, project.String(), states[0].Attributes["project_id"])
			}
		})
	}
}
