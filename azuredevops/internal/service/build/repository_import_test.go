package build

import (
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"

	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
	"github.com/stretchr/testify/require"
)

func TestImportRepositoryWithoutDefaultBranch(t *testing.T) {
	repo := &build.BuildRepository{Id: converter.String("repo"), Type: converter.String("TfsGit"), Url: converter.String("https://example.invalid/repo")}
	definition := &build.BuildDefinition{Repository: repo}
	for _, test := range []struct {
		branch *string
		want   string
	}{{nil, "master"}, {converter.String("refs/heads/topic/branch"), "topic/branch"}, {converter.String("main"), "main"}} {
		repo.DefaultBranch = test.branch
		got, err := flattenRepository(definition)
		require.NoError(t, err)
		fields := got.([]map[string]interface{})[0]
		require.Equal(t, test.want, fields["branch_name"])
		require.Equal(t, "repo", fields["repo_id"])
	}
	definition.Repository = nil
	_, err := flattenRepository(definition)
	require.Error(t, err)
}
