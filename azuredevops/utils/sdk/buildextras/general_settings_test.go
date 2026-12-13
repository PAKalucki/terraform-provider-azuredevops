package buildextras

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectSettingsWireFormat(t *testing.T) {
	project := uuid.NewString()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodOptions {
			fmt.Fprint(w, `{"count":1,"value":[{"id":"c4aefd19-30ff-405b-80ad-aca021e7242a","area":"build","resourceName":"generalsettings","routeTemplate":"{project}/_apis/{area}/{resource}","minVersion":"2.0","maxVersion":"7.1","releasedVersion":"7.1","resourceVersion":1}]}`)
			return
		}
		assert.Equal(t, "/"+project+"/_apis/build/generalsettings", r.URL.Path)
		assert.Contains(t, r.Header.Get("Accept"), "api-version=7.1")
		switch r.Method {
		case http.MethodGet:
			fmt.Fprint(w, `{"disableClassicPipelineCreation":false,"disableClassicReleasePipelineCreation":true,"disableClassicBuildPipelineCreation":false,"enforceJobAuthScope":true}`)
		case http.MethodPatch:
			body, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			assert.JSONEq(t, `{"disableClassicReleasePipelineCreation":false}`, string(body))
			fmt.Fprint(w, `{"disableClassicReleasePipelineCreation":false}`)
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
	}))
	defer server.Close()
	c := &settingsClient{azuredevops.NewAnonymousConnection(server.URL).GetClientByUrl(server.URL)}
	got, err := c.Get(t.Context(), project)
	require.NoError(t, err)
	require.True(t, *got.DisableClassicReleasePipelineCreation)
	require.False(t, *got.DisableClassicBuildPipelineCreation)
	require.True(t, *got.EnforceJobAuthScope)
	no := false
	patch := GeneralSettings{DisableClassicReleasePipelineCreation: &no}
	require.NoError(t, c.Update(t.Context(), project, patch))
	require.Error(t, c.Update(t.Context(), "", patch))
}
