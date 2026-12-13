package git

import (
	"bytes"
	"encoding/base64"
	"io"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/git"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestBinaryFileRoundTrip(t *testing.T) {
	for _, data := range [][]byte{{0, 255, 128, 0}, {}, []byte("first\r\nsecond\n")} {
		r := ResourceGitRepositoryFile()
		content := base64.StdEncoding.EncodeToString(data)
		cfg := map[string]any{"repository_id": fileRepository, "file": filePath, "branch": fileBranch, "content": content, "content_encoding": "base64"}
		d := schema.TestResourceDataRaw(t, r.Schema, cfg)
		args := gitRepositoryPushArgs(d, "base", git.VersionControlChangeTypeValues.Add)
		change := (*(*args.Push.Commits)[0].Changes)[0].(git.GitChange)
		require.Equal(t, git.ItemContentTypeValues.Base64Encoded, *change.NewContent.ContentType)
		require.Equal(t, content, *change.NewContent.Content)
		_, clients, api := newRepositoryFile(t, false)
		imported := r.Data(nil)
		imported.SetId("base64:" + fileRepository + "/" + filePath + ":" + fileBranch)
		api.EXPECT().GetItem(gomock.Any(), gomock.Any()).Return(&git.GitItem{}, nil)
		_, err := r.Importer.State(imported, clients) //nolint:staticcheck // Legacy SDK importer.
		require.NoError(t, err)
		api.EXPECT().GetRepository(gomock.Any(), gomock.Any()).Return(&git.GitRepository{}, nil)
		expectFileBranch(api, "tip")
		api.EXPECT().GetItem(gomock.Any(), git.GetItemArgs{
			RepositoryId: converter.String(fileRepository), Path: converter.String(filePath), IncludeContent: converter.Bool(false),
			VersionDescriptor: &git.GitVersionDescriptor{Version: converter.String("feature/example"), VersionType: &git.GitVersionTypeValues.Branch},
		}).Return(&git.GitItem{CommitId: converter.String("snapshot")}, nil)
		api.EXPECT().GetCommits(gomock.Any(), gomock.Any()).Return(&[]git.GitCommitRef{{CommitId: converter.String("history")}}, nil)
		api.EXPECT().GetItemContent(gomock.Any(), git.GetItemContentArgs{
			RepositoryId: converter.String(fileRepository), Path: converter.String(filePath),
			VersionDescriptor: &git.GitVersionDescriptor{Version: converter.String("snapshot"), VersionType: &git.GitVersionTypeValues.Commit},
		}).Return(io.NopCloser(bytes.NewReader(data)), nil)
		require.NoError(t, resourceGitRepositoryFileRead(imported, clients))
		require.Equal(t, content, imported.Get("content"))
		diff, err := r.Diff(t.Context(), imported.State(), terraform.NewResourceConfigRaw(cfg), clients)
		require.NoError(t, err)
		require.True(t, diff.Empty(), "%v", diff)
	}
}

func TestBinaryFileValidation(t *testing.T) {
	r := ResourceGitRepositoryFile()
	for _, bad := range []string{"abc", "AB==", "A===\n", "AA==\n", "not base64"} {
		cfg := map[string]any{"repository_id": fileRepository, "file": filePath, "content_encoding": "base64", "content": bad}
		_, err := r.Diff(t.Context(), nil, terraform.NewResourceConfigRaw(cfg), nil)
		require.ErrorContains(t, err, "base64")
		d := schema.TestResourceDataRaw(t, r.Schema, cfg)
		require.ErrorContains(t, resourceGitRepositoryFileCreate(d, nil), "base64")
		require.ErrorContains(t, resourceGitRepositoryFileUpdate(d, nil), "base64")
	}
	d, clients, api := newRepositoryFile(t, false)
	require.NoError(t, d.Set("content", "a\r\nb\n"))
	args := gitRepositoryPushArgs(d, "base", git.VersionControlChangeTypeValues.Edit)
	change := (*(*args.Push.Commits)[0].Changes)[0].(git.GitChange)
	require.Equal(t, git.ItemContentTypeValues.RawText, *change.NewContent.ContentType)
	require.Equal(t, "a\r\nb\n", *change.NewContent.Content)
	require.NoError(t, d.Set("content_encoding", "base64"))
	require.NoError(t, d.Set("content", "AA=="))
	expectFileBranch(api, "tip")
	api.EXPECT().GetItem(gomock.Any(), gomock.Any()).Return(&git.GitItem{}, nil)
	require.ErrorContains(t, resourceGitRepositoryFileCreate(d, clients), "Refusing to overwrite")
}
