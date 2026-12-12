package git

import (
	"context"
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/git"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const (
	fileRepository = "00000000-0000-0000-0000-000000000001"
	fileBranch     = "refs/heads/feature/example"
	filePath       = "docs/nested/example.md"
)

func newRepositoryFile(t *testing.T, overwrite bool) (*schema.ResourceData, *client.AggregatedClient, *azdosdkmocks.MockGitClient) {
	t.Helper()
	api := azdosdkmocks.NewMockGitClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: context.Background(), GitReposClient: api}
	d := schema.TestResourceDataRaw(t, ResourceGitRepositoryFile().Schema, map[string]interface{}{
		"repository_id": fileRepository, "file": filePath, "branch": fileBranch, "content": "pending", "overwrite_on_create": overwrite,
	})
	return d, clients, api
}

func expectFileBranch(api *azdosdkmocks.MockGitClient, commit string) {
	api.EXPECT().GetRefs(gomock.Any(), git.GetRefsArgs{
		RepositoryId: converter.String(fileRepository),
		Filter:       converter.String("heads/feature/example"),
	}).Return(&git.GetRefsResponseValue{Value: []git.GitRef{
		{Name: converter.String(fileBranch), ObjectId: &commit},
	}}, nil)
}

func expectFileRead(api *azdosdkmocks.MockGitClient, history *[]git.GitCommitRef) {
	api.EXPECT().GetRepository(gomock.Any(), git.GetRepositoryArgs{RepositoryId: converter.String(fileRepository)}).Return(&git.GitRepository{}, nil)
	expectFileBranch(api, "tip")
	api.EXPECT().GetItem(gomock.Any(), git.GetItemArgs{
		RepositoryId:   converter.String(fileRepository),
		Path:           converter.String(filePath),
		IncludeContent: converter.Bool(true),
		VersionDescriptor: &git.GitVersionDescriptor{
			Version: converter.String("feature/example"), VersionType: &git.GitVersionTypeValues.Branch,
		},
	}).Return(&git.GitItem{CommitId: converter.String("snapshot"), Content: converter.String("text")}, nil)
	api.EXPECT().GetCommits(gomock.Any(), git.GetCommitsArgs{
		RepositoryId: converter.String(fileRepository), Top: converter.Int(1),
		SearchCriteria: &git.GitQueryCommitsCriteria{
			ItemPath: converter.String("/" + filePath),
			ItemVersion: &git.GitVersionDescriptor{
				Version: converter.String("snapshot"), VersionType: &git.GitVersionTypeValues.Commit,
			},
		},
	}).Return(history, nil)
}

func TestRepositoryFileReadsPathHistoryAtItemVersion(t *testing.T) {
	d, clients, api := newRepositoryFile(t, false)
	d.SetId(fileRepository + "/" + filePath)
	expectFileRead(api, &[]git.GitCommitRef{{
		CommitId:         converter.String("file-change"),
		Comment:          converter.String("file"),
		CommentTruncated: converter.Bool(true),
		Author:           &git.GitUserDate{Name: converter.String("author"), Email: converter.String("author@example.invalid")},
	}})
	api.EXPECT().GetCommit(clients.Ctx, git.GetCommitArgs{
		RepositoryId: converter.String(fileRepository),
		CommitId:     converter.String("file-change"),
	}).Return(&git.GitCommit{Comment: converter.String("file change, full message")}, nil)
	require.NoError(t, resourceGitRepositoryFileRead(d, clients))
	require.Equal(t, "file change, full message", d.Get("commit_message"))
	require.Equal(t, "author@example.invalid", d.Get("author_email"))
	require.Equal(t, "text", d.Get("content"))
}

func TestRepositoryFileIncompleteHistoryPreservesState(t *testing.T) {
	for _, history := range []*[]git.GitCommitRef{nil, {}, {{}}} {
		d, clients, api := newRepositoryFile(t, false)
		d.SetId(fileRepository + "/" + filePath)
		require.NoError(t, d.Set("commit_message", "prior"))
		expectFileRead(api, history)
		require.Error(t, resourceGitRepositoryFileRead(d, clients))
		require.Equal(t, fileRepository+"/"+filePath, d.Id())
		require.Equal(t, "pending", d.Get("content"))
		require.Equal(t, "prior", d.Get("commit_message"))
	}
}

func expectFileCheck(api *azdosdkmocks.MockGitClient, tip string, item *git.GitItem, err error) {
	expectFileBranch(api, tip)
	api.EXPECT().GetItem(gomock.Any(), git.GetItemArgs{
		RepositoryId: converter.String(fileRepository),
		Path:         converter.String(filePath),
		VersionDescriptor: &git.GitVersionDescriptor{
			Version: &tip, VersionType: &git.GitVersionTypeValues.Commit,
		},
	}).Return(item, err)
}

func TestRepositoryFileCreateRechecksOverwrite(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		concurrent, overwrite bool
	}{
		{"existing protected", false, false},
		{"existing editable", false, true},
		{"appears during retry protected", true, false},
		{"appears during retry editable", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d, clients, api := newRepositoryFile(t, tc.overwrite)
				var pushes []*git.GitPush
				expectPush := func(err error) {
					api.EXPECT().CreatePush(clients.Ctx, gomock.Any()).DoAndReturn(func(_ context.Context, args git.CreatePushArgs) (*git.GitPush, error) {
						pushes = append(pushes, args.Push)
						return &git.GitPush{}, err
					})
				}
				if tc.concurrent {
					expectFileCheck(api, "before", nil, azuredevops.WrappedError{StatusCode: converter.Int(http.StatusNotFound)})
					expectPush(azuredevops.WrappedError{Message: converter.String("has already been updated by another client")})
				}
				expectFileCheck(api, "exists", &git.GitItem{Path: converter.String(filePath)}, nil)
				if tc.overwrite {
					expectPush(nil)
					expectFileRead(api, &[]git.GitCommitRef{{CommitId: converter.String("edited"), Comment: converter.String("edited file")}})
				}
				err := resourceGitRepositoryFileCreate(d, clients)
				if tc.overwrite {
					require.NoError(t, err)
					require.Equal(t, fileRepository+"/"+filePath, d.Id())
				} else {
					require.ErrorContains(t, err, "Refusing to overwrite")
					require.Empty(t, d.Id())
				}
				if tc.concurrent {
					require.NotEmpty(t, pushes)
					checkFilePush(t, pushes[0], "before", git.VersionControlChangeTypeValues.Add)
					pushes = pushes[1:]
				}
				if tc.overwrite {
					require.Len(t, pushes, 1)
					checkFilePush(t, pushes[0], "exists", git.VersionControlChangeTypeValues.Edit)
				} else {
					require.Empty(t, pushes)
				}
			})
		})
	}
}

func checkFilePush(t *testing.T, push *git.GitPush, base string, changeType git.VersionControlChangeType) {
	t.Helper()
	ref := (*push.RefUpdates)[0]
	require.Equal(t, base, *ref.OldObjectId)
	require.Equal(t, fileBranch, *ref.Name)
	change := (*(*push.Commits)[0].Changes)[0].(git.GitChange)
	require.Equal(t, changeType, *change.ChangeType)
	require.Equal(t, filePath, *change.Item.(git.GitItem).Path)
}

func TestRepositoryFileCreateRejectsUnknownFileStatus(t *testing.T) {
	for _, err := range []error{nil, azuredevops.WrappedError{StatusCode: converter.Int(http.StatusForbidden)}} {
		d, clients, api := newRepositoryFile(t, true)
		expectFileCheck(api, "tip", nil, err)
		require.Error(t, resourceGitRepositoryFileCreate(d, clients))
		require.Empty(t, d.Id())
	}
}

func TestRepositoryFileDeleteDoesNotReplayFileHistory(t *testing.T) {
	d, clients, api := newRepositoryFile(t, false)
	require.NoError(t, d.Set("commit_message", "Message of imported commit"))
	api.EXPECT().GetCommits(clients.Ctx, gomock.Any()).Return(&[]git.GitCommitRef{{CommitId: converter.String("head")}}, nil)
	var actual *git.GitPush
	api.EXPECT().CreatePush(clients.Ctx, gomock.Any()).DoAndReturn(func(_ context.Context, args git.CreatePushArgs) (*git.GitPush, error) {
		actual = args.Push
		return &git.GitPush{}, nil
	})
	require.NoError(t, resourceGitRepositoryFileDelete(d, clients))
	require.Equal(t, "Delete "+filePath, *(*actual.Commits)[0].Comment)
	require.Equal(t, "head", *(*actual.RefUpdates)[0].OldObjectId)
}
