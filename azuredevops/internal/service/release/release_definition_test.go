package release

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/release"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestReleaseDefinitionProjection(t *testing.T) {
	r := DataReleaseDefinition()
	project := uuid.NewString()
	api := azdosdkmocks.NewMockReleaseClient(gomock.NewController(t))
	c := &client.AggregatedClient{Ctx: t.Context(), ReleaseClient: api}
	cfg := map[string]interface{}{"project_id": project, "definition_id": 17}
	var original map[string]string
	for _, fixture := range []string{
		`{"id":17,"revision":3,"name":"Delivery","path":"\\Apps","environments":[{"id":87,"name":"Production","rank":2},{"id":64,"name":"Test","rank":1}],"variables":{"key":{"isSecret":true,"value":"private"}}}`,
		`{"id":17,"revision":8,"name":"Delivery","path":"\\Apps","environments":[{"id":100,"name":"Test","rank":1},{"id":102,"name":"Production","rank":2,"variables":{"secret":{"value":"private"}}}]}`,
	} {
		var def release.ReleaseDefinition
		require.NoError(t, json.Unmarshal([]byte(fixture), &def))
		d := schema.TestResourceDataRaw(t, r.Schema, cfg)
		api.EXPECT().GetReleaseDefinition(t.Context(), release.GetReleaseDefinitionArgs{Project: &project, DefinitionId: converter.Int(17)}).Return(&def, nil)
		require.Empty(t, readReleaseDefinition(t.Context(), d, c))
		require.Equal(t, project+"/17", d.Id())
		require.Equal(t, "Test", d.Get("stages.0.name"))
		require.Equal(t, "Production", d.Get("stages.1.name"))
		raw, err := json.Marshal(d.State().Attributes)
		require.NoError(t, err)
		require.NotContains(t, string(raw), "private")
		if original != nil {
			require.Equal(t, original, d.State().Attributes)
		}
		original = d.State().Attributes
	}
	require.Nil(t, r.CreateContext)
	require.Nil(t, r.UpdateContext)
	require.Nil(t, r.DeleteContext)
	api.EXPECT().GetReleaseDefinition(t.Context(), gomock.Any()).Return(nil, errors.New("private"))
	result := readReleaseDefinition(t.Context(), schema.TestResourceDataRaw(t, r.Schema, cfg), c)
	require.True(t, result.HasError())
	require.NotContains(t, result[0].Summary, "private")
}
