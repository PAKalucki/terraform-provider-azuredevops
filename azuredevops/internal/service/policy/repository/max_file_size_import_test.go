package repository

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/policy"
	"github.com/stretchr/testify/require"
)

func TestImportCustomMaximumFileSize(t *testing.T) {
	r := ResourceRepositoryMaxFileSize()
	validate := r.Schema["max_file_size"].ValidateFunc
	for _, size := range []int{-1, 0, 1, 25, 200} {
		_, errs := validate(size, "max_file_size")
		require.Equal(t, size < 1, len(errs) > 0, "size %d", size)
	}
	d := schema.TestResourceDataRaw(t, r.Schema, nil)
	const bytes = 25 * 1024 * 1024
	config := &policy.PolicyConfiguration{Settings: map[string]interface{}{"maximumGitBlobSizeInBytes": float64(bytes)}}
	require.NoError(t, fileSizeFlattenFunc(d, config, nil))
	require.Equal(t, 25, d.Get("max_file_size"))
	result, _, err := fileSizeExpandFunc(d, uuid.Nil)
	require.NoError(t, err)
	require.Equal(t, bytes, result.Settings.(map[string]interface{})["maximumGitBlobSizeInBytes"])
}
