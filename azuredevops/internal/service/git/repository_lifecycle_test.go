package git

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/core"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/git"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestRepositoryForkCreation(t *testing.T) {
	for _, initType := range []string{"Uninitialized", "Fork"} {
		t.Run(initType, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				api := azdosdkmocks.NewMockGitClient(gomock.NewController(t))
				clients := &client.AggregatedClient{Ctx: context.Background(), GitReposClient: api}
				parent := &git.GitRepository{
					Id: converter.ToPtr(uuid.New()), Name: converter.String("source"),
					Project: &core.TeamProjectReference{Id: converter.ToPtr(uuid.New())},
				}
				fork := &git.GitRepository{
					Id: converter.ToPtr(uuid.New()), Name: converter.String("fork"),
					Project: &core.TeamProjectReference{Id: converter.ToPtr(uuid.New())},
					IsFork:  converter.Bool(true), DefaultBranch: converter.String("refs/heads/main"),
				}
				d := schema.TestResourceDataRaw(t, ResourceGitRepository().Schema, map[string]interface{}{
					"name": *fork.Name, "project_id": fork.Project.Id.String(), "parent_repository_id": parent.Id.String(),
					"initialization": []interface{}{map[string]interface{}{"init_type": initType}},
				})
				api.EXPECT().GetRepository(clients.Ctx, git.GetRepositoryArgs{
					RepositoryId: converter.String(parent.Id.String()), Project: converter.String(""),
				}).Return(parent, nil)
				api.EXPECT().CreateRepository(clients.Ctx, git.CreateRepositoryArgs{
					GitRepositoryToCreate: &git.GitRepositoryCreateOptions{
						Name: fork.Name, Project: fork.Project,
						ParentRepository: &git.GitRepositoryRef{Id: parent.Id, Name: parent.Name, Project: parent.Project},
					},
				}).Return(fork, nil)
				api.EXPECT().GetRepository(clients.Ctx, gomock.Any()).Return(fork, nil).Times(2)
				require.NoError(t, resourceGitRepositoryCreate(d, clients))
				require.Equal(t, fork.Id.String(), d.Id())
				require.Equal(t, true, d.Get("is_fork"))
				require.Equal(t, initType, d.Get("initialization.0.init_type"))
			})
		})
	}
}

func TestRepositoryInvalidForkConfiguration(t *testing.T) {
	for _, initType := range []string{"Fork", "Clean", "Import"} {
		t.Run(initType, func(t *testing.T) {
			config := map[string]interface{}{
				"project_id": uuid.NewString(), "name": "example",
				"initialization": []interface{}{map[string]interface{}{"init_type": initType}},
			}
			if initType != "Fork" {
				config["parent_repository_id"] = uuid.NewString()
			}
			_, err := ResourceGitRepository().Diff(context.Background(), nil, terraform.NewResourceConfigRaw(config), nil)
			require.ErrorContains(t, err, "parent_repository_id")
		})
	}
}

func TestRepositoryBranchImport(t *testing.T) {
	repoID, branch := uuid.NewString(), "feature/api+(v2"
	for _, tc := range []struct {
		name            string
		stats           *git.GitBranchStats
		err             error
		missing, failed bool
	}{
		{name: "present", stats: &git.GitBranchStats{Commit: &git.GitCommitRef{CommitId: converter.String("tip")}}},
		{name: "deleted", err: azuredevops.WrappedError{Message: converter.String(fmt.Sprintf("Branch %q does not exist in the %s repository.", branch, repoID))}, missing: true},
		{name: "unrelated error", err: azuredevops.WrappedError{Message: converter.String("access denied")}, failed: true},
		{name: "empty response", failed: true},
		{name: "missing commit", stats: &git.GitBranchStats{}, failed: true},
		{name: "missing commit id", stats: &git.GitBranchStats{Commit: &git.GitCommitRef{}}, failed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := azdosdkmocks.NewMockGitClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: context.Background(), GitReposClient: api}
			r := ResourceGitRepositoryBranch()
			d := schema.TestResourceDataRaw(t, r.Schema, nil)
			d.SetId(repoID + ":" + branch)
			imported, err := r.Importer.StateContext(clients.Ctx, d, clients)
			require.NoError(t, err)
			api.EXPECT().GetBranch(clients.Ctx, git.GetBranchArgs{RepositoryId: &repoID, Name: &branch}).Return(tc.stats, tc.err)
			diags := r.ReadContext(clients.Ctx, imported[0], clients)
			require.Equal(t, tc.failed, diags.HasError(), "%v", diags)
			if tc.missing {
				require.Empty(t, d.Id())
				return
			}
			require.Equal(t, repoID+":"+branch, d.Id())
			if !tc.failed {
				require.Equal(t, branch, d.Get("name"))
				require.Equal(t, repoID, d.Get("repository_id"))
				require.Equal(t, "tip", d.Get("last_commit_id"))
			}
		})
	}
}

func TestRepositoryInitializeImportedProjectRepository(t *testing.T) {
	api := azdosdkmocks.NewMockGitClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: context.Background(), GitReposClient: api}
	r := ResourceGitRepository()
	project := &core.TeamProjectReference{Id: converter.ToPtr(uuid.New()), Name: converter.String("example")}
	empty := &git.GitRepository{
		Id: converter.ToPtr(uuid.New()), Name: project.Name, Project: project, IsDisabled: converter.Bool(false),
	}
	p := schema.Provider{ResourcesMap: map[string]*schema.Resource{"azuredevops_git_repository": r}}
	imported, err := p.ImportState(clients.Ctx, &terraform.InstanceInfo{Type: "azuredevops_git_repository"}, project.Id.String()+"/"+*project.Name)
	require.NoError(t, err)
	d := r.Data(imported[0])
	api.EXPECT().GetRepository(clients.Ctx, git.GetRepositoryArgs{
		Project: converter.String(project.Id.String()), RepositoryId: project.Name,
	}).Return(empty, nil)
	require.NoError(t, resourceGitRepositoryRead(d, clients))
	require.Equal(t, empty.Id.String(), d.Id())
	config := terraform.NewResourceConfigRaw(map[string]interface{}{
		"name": *project.Name, "project_id": project.Id.String(), "default_branch": "refs/heads/main",
		"initialization": []interface{}{map[string]interface{}{"init_type": "Clean"}},
	})
	diff, err := r.Diff(clients.Ctx, d.State(), config, clients)
	require.NoError(t, err)
	require.False(t, diff.RequiresNew())
	initialized := *empty
	initialized.DefaultBranch = converter.String("refs/heads/main")
	byID := git.GetRepositoryArgs{RepositoryId: converter.String(empty.Id.String()), Project: converter.String(project.Id.String())}
	gomock.InOrder(
		api.EXPECT().GetRepository(clients.Ctx, byID).Return(empty, nil),
		api.EXPECT().CreatePush(clients.Ctx, gomock.Any()).DoAndReturn(func(_ context.Context, args git.CreatePushArgs) (*git.GitPush, error) {
			require.Equal(t, *project.Name, *args.RepositoryId)
			require.Equal(t, *initialized.DefaultBranch, *(*args.Push.RefUpdates)[0].Name)
			change := (*(*args.Push.Commits)[0].Changes)[0].(git.Change)
			require.Equal(t, "/README.md", *change.Item.(git.GitItem).Path)
			return &git.GitPush{}, nil
		}),
		api.EXPECT().UpdateRepository(clients.Ctx, gomock.Any()).Return(&initialized, nil),
		api.EXPECT().GetRepository(clients.Ctx, byID).Return(&initialized, nil),
	)
	state, diags := r.Apply(clients.Ctx, d.State(), diff, clients)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, empty.Id.String(), state.ID)
	diff, err = r.Diff(clients.Ctx, state, config, clients)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
}

func TestRepositoryForkUnresolvedParent(t *testing.T) {
	api := azdosdkmocks.NewMockGitClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: context.Background(), GitReposClient: api}
	d := schema.TestResourceDataRaw(t, ResourceGitRepository().Schema, map[string]interface{}{
		"name": "fork", "project_id": uuid.NewString(), "parent_repository_id": uuid.NewString(),
		"initialization": []interface{}{map[string]interface{}{"init_type": "Uninitialized"}},
	})
	api.EXPECT().GetRepository(clients.Ctx, gomock.Any()).Return(nil, nil)
	require.ErrorContains(t, resourceGitRepositoryCreate(d, clients), "parent repository")
	require.Empty(t, d.Id())
}

func TestRepositoryBranchIncompleteResponses(t *testing.T) {
	api := azdosdkmocks.NewMockGitClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: context.Background(), GitReposClient: api}
	r := ResourceGitRepositoryBranch()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"repository_id": uuid.NewString(), "name": "work", "ref_branch": "main",
	})
	api.EXPECT().GetRefs(clients.Ctx, gomock.Any()).Return(nil, nil)
	require.True(t, r.CreateContext(clients.Ctx, d, clients).HasError())
	require.Empty(t, d.Id())
	d.SetId(d.Get("repository_id").(string) + ":work")
	api.EXPECT().GetBranch(clients.Ctx, gomock.Any()).Return(nil, nil)
	require.True(t, r.DeleteContext(clients.Ctx, d, clients).HasError())
	for _, result := range []*[]git.GitRefUpdateResult{nil, {}, {{}}, {{Success: converter.Bool(false)}}} {
		api.EXPECT().UpdateRefs(clients.Ctx, gomock.Any()).Return(result, nil)
		require.Error(t, updateRefs(clients, git.UpdateRefsArgs{}))
	}
}
