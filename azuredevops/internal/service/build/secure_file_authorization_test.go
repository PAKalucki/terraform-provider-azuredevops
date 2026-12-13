package build

import (
	"testing"
	"testing/synctest"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/pipelinepermissions"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestSecureFileAuthorization(t *testing.T) {
	const file = "11111111-2222-3333-4444-555555555555"
	for _, pipeline := range []int{0, 7} {
		synctest.Test(t, func(t *testing.T) {
			api := azdosdkmocks.NewMockPipelinepermissionsClient(gomock.NewController(t))
			c := &client.AggregatedClient{Ctx: t.Context(), PipelinePermissionsClient: api}
			d := pipelineGrant(t, "securefile", file, pipeline)
			get := pipelinepermissions.GetPipelinePermissionsForResourceArgs{ResourceType: converter.String("securefile"), Project: converter.String("project"), ResourceId: converter.String(file)}
			for _, allowed := range []bool{true, false} {
				payload := &pipelinepermissions.ResourcePipelinePermissions{}
				if pipeline == 0 {
					payload.AllPipelines = &pipelinepermissions.Permission{Authorized: &allowed}
				} else {
					payload.Pipelines = &[]pipelinepermissions.PipelinePermission{{Id: &pipeline, Authorized: &allowed}}
				}
				api.EXPECT().UpdatePipelinePermisionsForResource(gomock.Any(), pipelinepermissions.UpdatePipelinePermisionsForResourceArgs{Project: get.Project, ResourceType: get.ResourceType, ResourceId: get.ResourceId, ResourceAuthorization: payload}).Return(payload, nil)
				if allowed {
					api.EXPECT().GetPipelinePermissionsForResource(gomock.Any(), get).Return(payload, nil).MinTimes(1).MaxTimes(3)
					require.NoError(t, resourcePipelineAuthorizationCreateUpdate(d, c))
					r := ResourcePipelineAuthorization()
					imported := r.Data(nil)
					imported.SetId(d.Id())
					_, err := r.Importer.StateContext(t.Context(), imported, c)
					require.NoError(t, err)
					require.Equal(t, pipeline, imported.Get("pipeline_id"))
					d = imported
				} else {
					require.NoError(t, resourcePipelineAuthorizationDelete(d, c))
				}
			}
		})
	}
	for _, status := range []int{403, 404} {
		api := azdosdkmocks.NewMockPipelinepermissionsClient(gomock.NewController(t))
		c := &client.AggregatedClient{Ctx: t.Context(), PipelinePermissionsClient: api}
		d := pipelineGrant(t, "securefile", file, 1)
		d.SetId("existing")
		api.EXPECT().GetPipelinePermissionsForResource(gomock.Any(), gomock.Any()).Return(nil, azuredevops.WrappedError{StatusCode: &status})
		err := resourcePipelineAuthorizationRead(d, c)
		require.Equal(t, status == 403, err != nil)
		require.Equal(t, status == 404, d.Id() == "")
	}
	for _, bad := range []string{"name", file + ";pipeline_id=0", file + ";pipeline_project_id=other"} {
		_, err := parsePipelineAuthorizationId("project/securefile/" + bad)
		require.Error(t, err)
	}
}
