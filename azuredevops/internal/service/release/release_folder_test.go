package release

import (
	"errors"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/release"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestReleaseFolderLifecycle(t *testing.T) {
	ctx := t.Context()
	api := azdosdkmocks.NewMockReleaseClient(gomock.NewController(t))
	c := &client.AggregatedClient{Ctx: ctx, ReleaseClient: api}
	project := uuid.NewString()
	r := ResourceReleaseFolder()
	cfg := map[string]any{"project_id": project, "path": "//A/Build/", "description": "delivery"}
	folder := func(path string) release.Folder {
		return release.Folder{Path: &path, Description: converter.String("delivery")}
	}
	listing := []release.Folder{folder(`\`), folder(`\A`), folder(`\Other\Build`), folder(`\A\Builds`)}
	old := folder(`\A\Build`)
	next := folder(`\A\Release`)
	list := func(rows []release.Folder) *gomock.Call {
		return api.EXPECT().GetFolders(gomock.Any(), release.GetFoldersArgs{Project: &project}).Return(&rows, nil)
	}
	d := schema.TestResourceDataRaw(t, r.Schema, cfg)
	gomock.InOrder(list(listing), api.EXPECT().CreateFolder(gomock.Any(), release.CreateFolderArgs{Project: &project, Folder: &old}).Return(&old, nil), list(append(listing, old)))
	require.Empty(t, r.CreateContext(ctx, d, c))
	require.Equal(t, project+"/A/Build", d.Id())
	d = r.Data(nil)
	d.SetId(project + "/A/Build")
	_, err := r.Importer.StateContext(ctx, d, c)
	require.NoError(t, err)
	list(append(listing, old))
	require.Empty(t, r.ReadContext(ctx, d, c))
	diff, err := r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), c)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
	for _, path := range []string{"Other/Build", "TopLevel", "A/Build/Child"} {
		cfg["path"] = path
		_, err := r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), c)
		require.ErrorContains(t, err, "existing parent")
	}
	cfg["path"] = "A/Release"
	diff, err = r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), c)
	require.NoError(t, err)
	require.False(t, diff.RequiresNew())
	gomock.InOrder(list(append(listing, old)),
		api.EXPECT().GetReleaseDefinitions(gomock.Any(), release.GetReleaseDefinitionsArgs{Project: &project, Path: old.Path, Top: converter.Int(1)}).Return(&release.GetReleaseDefinitionsResponseValue{}, nil),
		api.EXPECT().UpdateFolder(gomock.Any(), release.UpdateFolderArgs{Project: &project, Path: old.Path, Folder: &next}).Return(&next, nil),
		list(append(listing, next)))
	state, diags := r.Apply(ctx, d.State(), diff, c)
	require.Empty(t, diags)
	require.Equal(t, project+"/A/Release", state.ID)
	require.Empty(t, r.DeleteContext(ctx, r.Data(state), c)) // opt-in required
	list(listing)
	require.Empty(t, r.ReadContext(ctx, d, c))
	require.Empty(t, d.Id())
}

func TestReleaseFolderGuards(t *testing.T) {
	for _, raw := range []string{"", "/", "//", "../a", "a/./b", "a/..", "a/ ", "a/*", "a/%2F"} {
		require.Error(t, checkPath(normalizePath(raw)))
	}
	for _, scenario := range []string{"root", "missing", "child", "definition", "denied", "incomplete", "empty", "collision"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := t.Context()
			api := azdosdkmocks.NewMockReleaseClient(gomock.NewController(t))
			c := &client.AggregatedClient{Ctx: ctx, ReleaseClient: api}
			p, path := uuid.NewString(), `\A`
			r := ResourceReleaseFolder()
			d := schema.TestResourceDataRaw(t, r.Schema, map[string]any{"project_id": p, "path": path, "delete_if_empty": true})
			if scenario == "root" {
				d.SetId(p + "/")
				require.True(t, r.DeleteContext(ctx, d, c).HasError())
				return
			}
			listing := []release.Folder{{Path: converter.String(`\A2\B`)}}
			if scenario != "missing" {
				listing = append(listing, release.Folder{Path: &path})
			}
			if scenario == "child" {
				listing = append(listing, release.Folder{Path: converter.String(`\a\Child`)})
			}
			api.EXPECT().GetFolders(gomock.Any(), release.GetFoldersArgs{Project: &p}).Return(&listing, nil)
			if scenario == "collision" {
				require.True(t, r.CreateContext(ctx, d, c).HasError())
				return
			}
			d.SetId(p + "/A")
			if scenario != "missing" && scenario != "child" {
				defs := &release.GetReleaseDefinitionsResponseValue{}
				var err error
				switch scenario {
				case "definition":
					defs.Value = []release.ReleaseDefinition{{Path: &path}}
				case "denied":
					err = errors.New("access denied")
				case "incomplete":
					defs.ContinuationToken = "more"
				case "empty":
					api.EXPECT().DeleteFolder(gomock.Any(), release.DeleteFolderArgs{Project: &p, Path: &path}).Return(nil)
				}
				api.EXPECT().GetReleaseDefinitions(gomock.Any(), release.GetReleaseDefinitionsArgs{Project: &p, Path: &path, Top: converter.Int(1)}).Return(defs, err)
			}
			require.Equal(t, scenario != "missing" && scenario != "empty", r.DeleteContext(ctx, d, c).HasError())
		})
	}
}
