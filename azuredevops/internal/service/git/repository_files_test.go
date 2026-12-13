package git

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/git"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func batchFile(p, s string) map[string]interface{} {
	return map[string]interface{}{"path": p, "content": s, "content_encoding": "text"}
}

func TestAtomicFiles(t *testing.T) {
	for _, mode := range []string{"mixed", "moved", "unchanged", "unowned", "drift", "refresh"} {
		t.Run(mode, func(t *testing.T) {
			_, c, api := newRepositoryFile(t, false)
			prior := []interface{}{batchFile("b", "old"), batchFile("c", "remove")}
			next := []interface{}{batchFile("b", "new"), batchFile("a", "add")}
			if mode == "unchanged" {
				next = prior
			}
			d := schema.TestResourceDataRaw(t, ResourceGitRepositoryFiles().Schema, map[string]interface{}{"repository_id": fileRepository, "branch": fileBranch, "file": prior})
			d.SetId("existing")
			expectFileBranch(api, "tip")
			api.EXPECT().GetItemContent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a git.GetItemContentArgs) (io.ReadCloser, error) {
				require.Equal(t, "tip", *a.VersionDescriptor.Version)
				require.Equal(t, git.GitVersionTypeValues.Commit, *a.VersionDescriptor.VersionType)
				switch *a.Path {
				case "a":
					if mode != "unowned" {
						return nil, azuredevops.WrappedError{StatusCode: converter.Int(404)}
					}
				case "b":
					if mode != "drift" && mode != "refresh" {
						return io.NopCloser(strings.NewReader("old")), nil
					}
				case "c":
					return io.NopCloser(strings.NewReader("remove")), nil
				default:
					t.Fatal("read an unrelated path")
				}
				return io.NopCloser(strings.NewReader("external")), nil
			}).AnyTimes()
			if mode == "refresh" {
				require.Empty(t, readFiles(t.Context(), d, c))
				require.Equal(t, "external", d.Get("file.0.content"))
				require.Equal(t, "remove", d.Get("file.1.content"))
				return
			}
			if mode == "mixed" || mode == "moved" {
				api.EXPECT().CreatePush(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a git.CreatePushArgs) (*git.GitPush, error) {
					require.Len(t, *a.Push.Commits, 1)
					require.Equal(t, "tip", *(*a.Push.RefUpdates)[0].OldObjectId)
					changes := *(*a.Push.Commits)[0].Changes
					require.Len(t, changes, 3)
					for i, op := range []git.VersionControlChangeType{git.VersionControlChangeTypeValues.Add, git.VersionControlChangeTypeValues.Edit, git.VersionControlChangeTypeValues.Delete} {
						change := changes[i].(git.GitChange)
						require.Equal(t, op, *change.ChangeType)
						require.Equal(t, []string{"a", "b", "c"}[i], *change.Item.(git.GitItem).Path)
					}
					if mode == "moved" {
						return nil, errors.New("TF401028 concurrent write")
					}
					return &git.GitPush{}, nil
				})
			}
			result := pushFiles(t.Context(), d, api, prior, next)
			require.Equal(t, mode != "mixed" && mode != "unchanged", result.HasError(), result)
		})
	}
}

func TestFileSetImport(t *testing.T) {
	r := ResourceGitRepositoryFiles()
	for _, query := range []string{"", "file=text:/a", "file=text:a&file=base64:a", "file=text:../a", "file=text:a//b", "file=raw:a", "file=text:a&other=b"} {
		d := r.Data(nil)
		d.SetId(fileRepository + "/" + fileBranch + "?" + query)
		_, err := r.Importer.StateContext(t.Context(), d, nil)
		require.Error(t, err)
	}
	d := r.Data(nil)
	d.SetId(fileRepository + "/" + fileBranch + "?file=text:docs%2Fnotes&file=base64:icon")
	_, err := r.Importer.StateContext(t.Context(), d, nil)
	require.NoError(t, err)
	require.Equal(t, "docs/notes", d.Get("file.0.path"))
	require.Equal(t, "base64", d.Get("file.1.content_encoding"))
}

func TestFileSetEquivalentBranch(t *testing.T) {
	r := ResourceGitRepositoryFiles()
	cfg := map[string]interface{}{"repository_id": fileRepository, "branch": fileBranch, "file": []interface{}{batchFile("a.txt", "unchanged")}}
	d := schema.TestResourceDataRaw(t, r.Schema, cfg)
	d.SetId(fileRepository + "/feature/example")
	cfg["branch"] = "feature/example"
	diff, err := r.Diff(t.Context(), d.State(), terraform.NewResourceConfigRaw(cfg), nil)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
}
