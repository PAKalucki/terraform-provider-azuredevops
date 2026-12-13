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

func TestRepositoryDisableOnDestroy(t *testing.T) {
	id, project := uuid.New(), uuid.NewString()
	missing := azuredevops.WrappedError{StatusCode: converter.Int(404)}
	denied := azuredevops.WrappedError{StatusCode: converter.Int(403)}
	active := &git.GitRepository{Id: &id, IsDisabled: converter.Bool(false)}
	disabled := &git.GitRepository{Id: &id, IsDisabled: converter.Bool(true)}
	byID := git.GetRepositoryArgs{RepositoryId: converter.String(id.String()), Project: &project}
	includeHidden := git.GetRepositoriesArgs{Project: &project, IncludeHidden: converter.Bool(true)}
	patch := git.UpdateRepositoryArgs{RepositoryId: &id, Project: &project, NewRepositoryInfo: &git.GitRepository{IsDisabled: converter.Bool(true)}}
	for _, tc := range []struct {
		name string
		fail bool
	}{
		{"disabled", false},
		{"already disabled", false},
		{"missing", false},
		{"default delete", false},
		{"denied", true},
		{"patch failed", true},
		{"still enabled", true},
		{"verification denied", true},
		{"empty response", true},
		{"incomplete response", true},
		{"mismatched id", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := azdosdkmocks.NewMockGitClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), GitReposClient: api}
			cfg := map[string]any{"project_id": project}
			if tc.name != "default delete" {
				cfg["disable_on_destroy"] = true
			}
			d := schema.TestResourceDataRaw(t, ResourceGitRepository().Schema, cfg)
			d.SetId(id.String())
			// No DeleteRepository expectation in any retention scenario.
			first := api.EXPECT().GetRepository(t.Context(), byID)
			switch tc.name {
			case "default delete":
				first.Return(active, nil)
				api.EXPECT().DeleteRepository(t.Context(), git.DeleteRepositoryArgs{RepositoryId: &id}).Return(nil)
			case "already disabled":
				first.Return(disabled, nil)
			case "missing":
				first.Return(nil, missing)
				api.EXPECT().GetRepositories(t.Context(), includeHidden).Return(&[]git.GitRepository{
					{Id: converter.ToPtr(uuid.New()), Name: converter.String(id.String())},
				}, nil)
			case "denied":
				first.Return(nil, denied)
			case "empty response":
				first.Return(nil, nil)
			case "incomplete response":
				first.Return(&git.GitRepository{Id: &id}, nil)
			case "mismatched id":
				first.Return(&git.GitRepository{Id: converter.ToPtr(uuid.New()), IsDisabled: converter.Bool(false)}, nil)
			default:
				first.Return(active, nil)
				change := api.EXPECT().UpdateRepository(t.Context(), patch).After(first)
				if tc.name == "patch failed" {
					change.Return(nil, denied)
				} else {
					change.Return(disabled, nil)
					verify := api.EXPECT().GetRepository(t.Context(), byID).After(change)
					switch tc.name {
					case "still enabled":
						verify.Return(active, nil)
					case "verification denied":
						verify.Return(nil, denied)
					default:
						verify.Return(nil, missing)
						api.EXPECT().GetRepositories(t.Context(), includeHidden).Return(&[]git.GitRepository{*disabled}, nil)
					}
				}
			}
			err := resourceGitRepositoryDelete(d, clients)
			if tc.fail {
				require.Error(t, err)
				require.Equal(t, id.String(), d.Id())
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestRepositoryRetentionStateOnlyUpdate(t *testing.T) {
	api := azdosdkmocks.NewMockGitClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), GitReposClient: api}
	r := ResourceGitRepository()
	id, project := uuid.New(), uuid.New()
	cfg := map[string]any{
		"project_id": project.String(), "name": "retained", "disabled": true,
		"initialization": []any{map[string]any{"init_type": "Clean"}},
	}
	d := schema.TestResourceDataRaw(t, r.Schema, cfg)
	d.SetId(id.String())
	cfg["disable_on_destroy"] = true
	config := terraform.NewResourceConfigRaw(cfg)
	diff, err := r.Diff(t.Context(), d.State(), config, clients)
	require.NoError(t, err)
	require.False(t, diff.Empty())
	state, diags := r.Apply(t.Context(), d.State(), diff, clients)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, "true", state.Attributes["disable_on_destroy"])
	diff, err = r.Diff(t.Context(), state, config, clients)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
}

func TestRepositoryRetentionImportDisabled(t *testing.T) {
	api := azdosdkmocks.NewMockGitClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), GitReposClient: api}
	r := ResourceGitRepository()
	id, project := uuid.New(), uuid.New()
	repo := &git.GitRepository{
		Id: &id, Name: converter.String("retained"), Project: &core.TeamProjectReference{Id: &project},
		DefaultBranch: converter.String("refs/heads/main"), IsDisabled: converter.Bool(true),
	}
	d := r.Data(nil)
	d.SetId(id.String())
	require.NoError(t, flattenGitRepository(d, repo))
	require.Equal(t, "false", d.State().Attributes["disable_on_destroy"])
	config := terraform.NewResourceConfigRaw(map[string]any{
		"project_id": project.String(), "name": "retained", "disabled": true, "disable_on_destroy": true,
		"initialization": []any{map[string]any{"init_type": "Clean"}},
	})
	diff, err := r.Diff(t.Context(), d.State(), config, clients)
	require.NoError(t, err)
	require.False(t, diff.Empty())
	require.False(t, diff.RequiresNew())
	api.EXPECT().GetRepository(t.Context(), git.GetRepositoryArgs{
		RepositoryId: converter.String(id.String()), Project: converter.String(project.String()),
	}).Return(repo, nil)
	state, diags := r.Apply(t.Context(), d.State(), diff, clients)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, id.String(), state.ID)
	diff, err = r.Diff(t.Context(), state, config, clients)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
}

func TestRepositoryFirstPushRaces(t *testing.T) {
	for _, scenario := range []string{"TFVC", "delayed", "concurrent", "partial", "populated"} {
		t.Run(scenario, func(t *testing.T) {
			api := azdosdkmocks.NewMockGitClient(gomock.NewController(t))
			c := &client.AggregatedClient{Ctx: t.Context(), GitReposClient: api}
			project := &core.TeamProjectReference{Id: converter.ToPtr(uuid.New()), Name: converter.String("renamed-project")}
			repo := &git.GitRepository{Id: converter.ToPtr(uuid.New()), Name: converter.String("original-repo"), Project: project, IsDisabled: converter.Bool(false)}
			args := git.GetRepositoryArgs{RepositoryId: converter.String(repo.Id.String()), Project: converter.String(project.Id.String())}
			d := schema.TestResourceDataRaw(t, ResourceGitRepository().Schema, map[string]interface{}{"name": *repo.Name, "project_id": project.Id.String(), "initialization": []interface{}{map[string]interface{}{"init_type": "Clean"}}})
			d.SetId(repo.Id.String())
			if scenario == "TFVC" || scenario == "delayed" {
				api.EXPECT().GetRepository(t.Context(), args).Return(nil, azuredevops.WrappedError{StatusCode: converter.Int(404)})
				api.EXPECT().GetRepositories(t.Context(), gomock.Any()).Return(&[]git.GitRepository{}, nil)
				require.NoError(t, resourceGitRepositoryRead(d, c))
				require.Empty(t, d.Id())
				if scenario == "TFVC" {
					return
				}
				d.SetId(repo.Id.String())
				api.EXPECT().GetRepository(t.Context(), args).Return(repo, nil)
				require.NoError(t, resourceGitRepositoryRead(d, c))
				require.Equal(t, repo.Id.String(), d.Id())
				return
			}
			if scenario == "concurrent" || scenario == "partial" {
				api.EXPECT().GetRepository(t.Context(), args).Return(repo, nil)
				api.EXPECT().CreatePush(t.Context(), gomock.Any()).DoAndReturn(func(_ context.Context, a git.CreatePushArgs) (*git.GitPush, error) {
					require.Equal(t, "0000000000000000000000000000000000000000", *(*a.Push.RefUpdates)[0].OldObjectId)
					require.Equal(t, "renamed-project", *a.Project)
					require.Equal(t, "original-repo", *a.RepositoryId)
					return nil, fmt.Errorf("conflicting push or lost response")
				})
				require.Error(t, resourceGitRepositoryUpdate(d, c))
			}
			if scenario == "partial" {
				repo.Size = converter.ToPtr(uint64(42))
			} else {
				repo.DefaultBranch = converter.String("refs/heads/master")
			}
			api.EXPECT().GetRepository(t.Context(), args).Return(repo, nil).Times(2)
			api.EXPECT().UpdateRepository(t.Context(), gomock.Any()).Return(repo, nil)
			require.NoError(t, resourceGitRepositoryUpdate(d, c))
		})
	}
}
