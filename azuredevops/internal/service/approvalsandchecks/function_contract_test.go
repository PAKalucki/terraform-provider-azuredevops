package approvalsandchecks

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/writeonly"
	sdk "github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/utils/sdk/pipelineschecksextras"
	"github.com/google/uuid"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// Test-only probe of the common check lifecycle. The hosted task places the
// key in the execution URL, so this is deliberately absent from the provider.
func TestFunctionCheckContract(t *testing.T) {
	const task = "537FDB7A-A601-4537-AA70-92645A2B5CE4"
	const target = "7"
	project := uuid.NewString()
	api := azdosdkmocks.NewMockPipelineschecksextrasClient(gomock.NewController(t))
	c := &client.AggregatedClient{Ctx: t.Context(), PipelinesChecksClientExtras: api}
	flat := func(d *schema.ResourceData, check *sdk.CheckConfiguration, project string) error {
		if check.Settings.(map[string]any)["definitionRef"].(map[string]any)["id"] != task {
			return fmt.Errorf("unexpected check type")
		}
		return doBaseFlattening(d, check, project)
	}
	expand := func(d *schema.ResourceData) (*sdk.CheckConfiguration, string, error) {
		inputs := map[string]any{"function": "https://example.invalid/api/verify", "key": writeonly.Raw(d, "key_wo").AsString(), "waitForCompletion": "true"}
		return doBaseExpansion(d, approvalAndCheckType.TaskCheck, map[string]any{"definitionRef": map[string]any{"id": task, "version": "1.284.0"}, "inputs": inputs}, converter.Int(15))
	}
	r := genBaseCheckResource(flat, expand)
	r.Schema["key_wo"] = &schema.Schema{Type: schema.TypeString, Optional: true, Sensitive: true, WriteOnly: true}
	r.Schema["key_wo_version"] = &schema.Schema{Type: schema.TypeInt, Optional: true}
	cfg := map[string]any{"project_id": project, "target_resource_id": target, "target_resource_type": "environment", "key_wo_version": 1}
	var remote sdk.CheckConfiguration
	get := sdk.GetCheckConfigurationArgs{Id: converter.Int(42), Project: &project, Expand: converter.ToPtr(sdk.CheckConfigurationExpandParameterValues.Settings)}
	api.EXPECT().GetCheckConfiguration(t.Context(), get).Return(&remote, nil).Times(3)
	for version := 1; version <= 2; version++ {
		cfg["key_wo_version"] = version
		data := schema.TestResourceDataRaw(t, r.Schema, cfg)
		data.SetId("42")
		state := data.State()
		secret := fmt.Sprintf("synthetic-value-%d", version)
		state.RawConfig = cty.ObjectVal(map[string]cty.Value{"key_wo": cty.StringVal(secret)})
		d := r.Data(state)
		save := func(check *sdk.CheckConfiguration) (*sdk.CheckConfiguration, error) {
			remote = *check
			remote.Id = converter.Int(42)
			inputs := remote.Settings.(map[string]any)["inputs"].(map[string]any)
			require.Equal(t, secret, inputs["key"])
			require.NotContains(t, inputs["function"], secret)
			inputs["key"] = "***"
			return &remote, nil
		}
		if version == 1 {
			d.SetId("")
			api.EXPECT().AddCheckConfiguration(t.Context(), gomock.Any()).DoAndReturn(func(_ context.Context, a sdk.AddCheckConfigurationArgs) (*sdk.CheckConfiguration, error) {
				return save(a.Configuration)
			})
			require.NoError(t, genCheckCreateFunc(flat, expand)(d, c))
		} else {
			api.EXPECT().UpdateCheckConfiguration(t.Context(), gomock.Any()).DoAndReturn(func(_ context.Context, a sdk.UpdateCheckConfigurationArgs) (*sdk.CheckConfiguration, error) {
				require.Equal(t, 42, *a.Id)
				return save(a.Configuration)
			})
			require.NoError(t, genCheckUpdateFunc(flat, expand)(d, c))
		}
		raw, err := json.Marshal(d.State().Attributes)
		require.NoError(t, err)
		require.NotContains(t, string(raw), secret)
		require.NotContains(t, string(raw), "***")
		diff, err := r.Diff(t.Context(), d.State(), terraform.NewResourceConfigRaw(cfg), c)
		require.NoError(t, err)
		require.True(t, diff.Empty(), "%v", diff)
	}
	imported := r.Data(nil)
	imported.SetId(project + "/42")
	_, err := r.Importer.StateContext(t.Context(), imported, c)
	require.NoError(t, err)
	require.NoError(t, genCheckReadFunc(flat)(imported, c))
	require.Zero(t, imported.Get("key_wo_version"))
	require.Error(t, flattenRestAPI(ResourceCheckRestAPI().Data(nil), &remote, project))
	api.EXPECT().DeleteCheckConfiguration(t.Context(), sdk.DeleteCheckConfigurationArgs{Project: &project, Id: converter.Int(42)}).Return(nil)
	require.NoError(t, genCheckDeleteFunc()(imported, c))
}
