package git

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/git"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestDeleteMessageAfterImport(t *testing.T) {
	for _, custom := range []bool{false, true} {
		_, c, api := newRepositoryFile(t, false)
		r := ResourceGitRepositoryFile()
		d := r.Data(nil)
		d.SetId(fileRepository + "/" + filePath + ":" + fileBranch)
		api.EXPECT().GetItem(gomock.Any(), gomock.Any()).Return(&git.GitItem{}, nil)
		_, err := r.Importer.State(d, c) //nolint:staticcheck // Legacy SDK importer.
		require.NoError(t, err)
		expectFileRead(api, &[]git.GitCommitRef{{CommitId: converter.String("history"), Comment: converter.String("Add a file")}})
		require.NoError(t, resourceGitRepositoryFileRead(d, c))
		want := "Delete " + filePath
		if custom {
			want = "Retire file [skip ci]"
			require.NoError(t, d.Set("delete_commit_message", want))
		}
		api.EXPECT().GetCommits(gomock.Any(), gomock.Any()).Return(&[]git.GitCommitRef{{CommitId: converter.String("tip")}}, nil)
		api.EXPECT().CreatePush(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a git.CreatePushArgs) (*git.GitPush, error) {
			require.Equal(t, want, *(*a.Push.Commits)[0].Comment)
			return nil, nil
		})
		require.NoError(t, resourceGitRepositoryFileDelete(d, c))
	}
}

func TestDeleteMessageOnlyUpdate(t *testing.T) {
	r := ResourceGitRepositoryFile()
	d, c, _ := newRepositoryFile(t, false)
	d.SetId(fileRepository + "/" + filePath)
	cfg := terraform.NewResourceConfigRaw(map[string]interface{}{"repository_id": fileRepository, "file": filePath, "branch": fileBranch, "content": "pending", "delete_commit_message": "Retire"})
	diff, err := r.Diff(t.Context(), d.State(), cfg, c)
	require.NoError(t, err)
	state, diags := r.Apply(t.Context(), d.State(), diff, c)
	require.Empty(t, diags)
	require.Equal(t, "Retire", state.Attributes["delete_commit_message"])
}

func TestDeleteFileMissingTip(t *testing.T) {
	d, c, api := newRepositoryFile(t, false)
	api.EXPECT().GetCommits(gomock.Any(), gomock.Any()).Return(&[]git.GitCommitRef{}, nil)
	require.ErrorContains(t, resourceGitRepositoryFileDelete(d, c), "missing branch tip")
}
