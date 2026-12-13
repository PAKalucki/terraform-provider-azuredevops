package build

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/pipelines"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestPipelinePreviewOnly(t *testing.T) {
	const canary = "private-value-in-expanded-yaml"
	responseError := func(code int) error {
		return &azuredevops.WrappedError{StatusCode: &code, Message: converter.String(canary)}
	}
	serviceError := func(key string) error {
		return &azuredevops.WrappedError{StatusCode: converter.Int(500), TypeKey: &key, Message: converter.String(canary)}
	}
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"success", nil, ""},
		{"empty", nil, "no expanded YAML"},
		{"missing", nil, "no expanded YAML"},
		{"template", responseError(400), "YAML"},
		{"disabled", serviceError("DefinitionDisabledException"), "disabled definition"},
		{"bad ref", serviceError("PipelineValidationException"), "requested ref"},
		{"bad YAML", serviceError("YamlValidationException"), "YAML"},
		{"permission", responseError(403), "access denied"},
		{"unknown pipeline", responseError(404), "could not find"},
		{"transport", errors.New(canary), "connectivity"},
		{"timeout", context.DeadlineExceeded, "timed out"},
		{"service", responseError(503), "HTTP 503"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			api := azdosdkmocks.NewMockPipelinesClient(ctrl)
			builds := azdosdkmocks.NewMockBuildClient(ctrl)
			api.EXPECT().RunPipeline(gomock.Any(), gomock.Any()).Times(0)
			builds.EXPECT().QueueBuild(gomock.Any(), gomock.Any()).Times(0)
			clients := &client.AggregatedClient{Ctx: t.Context(), PipelinesClient: api, BuildClient: builds}
			project, ref, id := uuid.NewString(), "refs/heads/topic/nested", 23
			req := pipelines.PreviewArgs{Project: &project, PipelineId: &id, RunParameters: &pipelines.RunPipelineParameters{
				PreviewRun: converter.Bool(true), Resources: &pipelines.RunResourcesParameters{
					Repositories: &map[string]pipelines.RepositoryResourceParameters{"self": {RefName: &ref}},
				},
			}}
			response := &pipelines.PreviewRun{FinalYaml: converter.String("variables: " + canary)}
			if tc.name == "empty" {
				response.FinalYaml = converter.String(" ")
			}
			if tc.name == "missing" {
				response = nil
			}
			api.EXPECT().Preview(t.Context(), req).Return(response, tc.err).Times(2)
			r := DataPipelinePreview()
			d := schema.TestResourceDataRaw(t, r.Schema, map[string]any{"project_id": project, "ref_name": ref, "pipeline_id": id})
			for range 2 {
				diags := r.ReadContext(t.Context(), d, clients)
				require.NotContains(t, fmt.Sprint(diags), canary)
				if tc.want != "" {
					require.True(t, diags.HasError())
					require.Contains(t, diags[0].Summary, tc.want)
					require.Empty(t, d.Id())
				} else {
					require.Empty(t, diags)
					require.Equal(t, project+"/23/"+ref, d.Id())
					require.Equal(t, true, d.Get("valid"))
				}
				raw, err := json.Marshal(d.State())
				require.NoError(t, err)
				require.NotContains(t, string(raw), canary)
			}
		})
	}
}
