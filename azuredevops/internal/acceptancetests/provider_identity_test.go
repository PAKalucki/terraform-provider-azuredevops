package acceptancetests

import (
	"os"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/acceptancetests/testutils"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
)

// TestAccProviderIdentityReads exercises the actual resource refresh paths.
// Never apply or destroy permissions or feature settings on this shared fixture.
func TestAccProviderIdentityReads(t *testing.T) {
	project := os.Getenv("AZDO_E2E_READ_PROJECT_ID")
	if os.Getenv("TF_ACC") != "1" || project == "" {
		t.Skip("requires a dedicated read-only test project")
	}
	require.NoError(t, uuid.Validate(project))
	require.True(t, os.Getenv("AZDO_PERSONAL_ACCESS_TOKEN") == "", "unset the provider PAT for this test")
	testutils.PreCheck(t, nil)
	p := azuredevops.Provider()
	diags := p.Configure(t.Context(), terraform.NewResourceConfigRaw(map[string]any{}))
	require.Empty(t, diags)

	t.Run("GitPermissions", func(t *testing.T) {
		group := p.DataSourcesMap["azuredevops_group"]
		readers := schema.TestResourceDataRaw(t, group.Schema, map[string]any{
			"name": "Readers", "project_id": project,
		})
		require.NoError(t, group.Read(readers, p.Meta())) //nolint:staticcheck // Legacy SDK callback.
		require.NotEmpty(t, readers.Get("descriptor"))

		git := p.ResourcesMap["azuredevops_git_permissions"]
		d := schema.TestResourceDataRaw(t, git.Schema, map[string]any{
			"project_id": project, "principal": readers.Get("descriptor"),
			// Start with a different value to prove the provider read the ACL.
			"permissions": map[string]any{"GenericRead": "notset"},
		})
		d.SetId("read-only")
		require.NoError(t, git.Read(d, p.Meta())) //nolint:staticcheck // Legacy SDK callback.
		require.NotEmpty(t, d.Id())
		require.Equal(t, "allow", d.Get("permissions.GenericRead"))
	})

	t.Run("ProjectFeatures", func(t *testing.T) {
		features := p.ResourcesMap["azuredevops_project_features"]
		d := schema.TestResourceDataRaw(t, features.Schema, nil)
		d.SetId(project)
		require.Empty(t, features.ReadContext(t.Context(), d, p.Meta()))
		require.Equal(t, project, d.Get("project_id"))
		states := d.Get("features").(map[string]any)
		for _, name := range []string{"boards", "repositories", "pipelines", "testplans", "artifacts"} {
			require.Contains(t, []string{"enabled", "disabled"}, states[name])
		}
		require.Empty(t, features.ReadContext(t.Context(), d, p.Meta()))
		require.Equal(t, states, d.Get("features"))
	})
}
