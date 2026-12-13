package git

import (
	"errors"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/validate"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/git"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/webapi"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func lockFixture(locked bool, owner string) git.GitRef {
	ref := git.GitRef{Name: converter.String(fileBranch), ObjectId: converter.String("commit"), IsLocked: &locked}
	if owner != "" {
		ref.IsLockedBy = &webapi.IdentityRef{Id: &owner}
	}
	return ref
}

func TestBranchLockLifecycle(t *testing.T) {
	r := ResourceGitRepositoryBranchLock()
	config := map[string]any{"repository_id": fileRepository, "branch": "feature/example"}
	d := schema.TestResourceDataRaw(t, r.Schema, config)
	api := azdosdkmocks.NewMockGitClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), GitReposClient: api}
	filter := converter.String("heads/feature/example")
	args := git.GetRefsArgs{RepositoryId: converter.String(fileRepository), Filter: filter}
	unlocked, locked := lockFixture(false, ""), lockFixture(true, "mine")
	neighbors := []git.GitRef{{Name: converter.String(fileBranch + "2")}, {Name: converter.String("refs/heads/Feature/example")}}
	list := func(ref git.GitRef) *git.GetRefsResponseValue {
		return &git.GetRefsResponseValue{Value: append(neighbors, ref)}
	}
	update := func(lock bool) git.UpdateRefArgs {
		return git.UpdateRefArgs{RepositoryId: args.RepositoryId, Filter: filter, NewRefInfo: &git.GitRefUpdate{IsLocked: &lock}}
	}
	gomock.InOrder(
		api.EXPECT().GetRefs(t.Context(), args).Return(list(unlocked), nil),
		api.EXPECT().UpdateRef(t.Context(), update(true)).Return(&locked, nil),
		api.EXPECT().GetRefs(t.Context(), args).Return(list(locked), nil),
		api.EXPECT().GetRefs(t.Context(), args).Return(list(locked), nil),
		api.EXPECT().GetRefs(t.Context(), args).Return(list(locked), nil),
		api.EXPECT().UpdateRef(t.Context(), update(false)).Return(&unlocked, nil),
		api.EXPECT().GetRefs(t.Context(), args).Return(list(unlocked), nil),
	)
	require.Empty(t, r.CreateContext(t.Context(), d, clients))
	require.Equal(t, "mine", d.Get("locked_by"))
	imported := r.Data(nil)
	imported.SetId(fileRepository + "/" + fileBranch)
	_, err := r.Importer.StateContext(t.Context(), imported, clients)
	require.NoError(t, err)
	require.Empty(t, r.ReadContext(t.Context(), imported, clients))
	require.Equal(t, d.Id(), imported.Id())
	diff, err := r.Diff(t.Context(), imported.State(), terraform.NewResourceConfigRaw(config), clients)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
	require.Empty(t, r.DeleteContext(t.Context(), d, clients))
	require.Empty(t, r.ReadContext(t.Context(), imported, clients))
	require.Empty(t, imported.Id())
}

func TestBranchLockGuards(t *testing.T) {
	for _, tc := range []string{"missing", "existing", "owner changed", "no owner", "permission", "denied unlock", "missing on delete", "changed tip"} {
		t.Run(tc, func(t *testing.T) {
			r := ResourceGitRepositoryBranchLock()
			api := azdosdkmocks.NewMockGitClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), GitReposClient: api}
			d := schema.TestResourceDataRaw(t, r.Schema, map[string]any{"repository_id": fileRepository, "branch": fileBranch})
			result := &git.GetRefsResponseValue{Value: []git.GitRef{lockFixture(true, "other")}}
			var err error
			switch tc {
			case "missing", "missing on delete":
				result.Value = []git.GitRef{{Name: converter.String(fileBranch + "-test")}}
			case "no owner":
				result.Value[0].IsLockedBy = nil
			case "permission":
				err = errors.New("forbidden")
			case "denied unlock", "changed tip":
				result.Value[0] = lockFixture(true, "mine")
				if tc == "denied unlock" {
					api.EXPECT().UpdateRef(t.Context(), gomock.Any()).Return(nil, errors.New("forbidden"))
				} else {
					branch := lockFixture(false, "")
					branch.ObjectId = converter.String("other")
					api.EXPECT().UpdateRef(t.Context(), gomock.Any()).Return(&branch, nil)
				}
			}
			api.EXPECT().GetRefs(t.Context(), gomock.Any()).Return(result, err)
			if tc == "missing" || tc == "existing" {
				require.True(t, r.CreateContext(t.Context(), d, clients).HasError())
				require.Empty(t, d.Id())
				return
			}
			d.SetId(fileRepository + "/feature/example")
			require.NoError(t, d.Set("locked_by", "mine"))
			diags := r.DeleteContext(t.Context(), d, clients)
			require.Equal(t, tc != "missing on delete", diags.HasError())
			if diags.HasError() {
				require.NotEmpty(t, d.Id())
			}
		})
	}
	for _, bad := range []string{"refs/tags/foo", "refs/heads/", "a//b", "a..b", "a.lock"} {
		_, errs := validate.BranchName(bad, "branch")
		require.NotEmpty(t, errs)
	}
}
