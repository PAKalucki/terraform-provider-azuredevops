// Package buildextras extends the SDK model with the two independent
// classic pipeline controls exposed by Azure DevOps Services.
package buildextras

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
)

type GeneralSettings struct {
	build.PipelineGeneralSettings
	DisableClassicBuildPipelineCreation   *bool `json:"disableClassicBuildPipelineCreation,omitempty"`
	DisableClassicReleasePipelineCreation *bool `json:"disableClassicReleasePipelineCreation,omitempty"`
}

type Client interface {
	Get(context.Context, string) (*GeneralSettings, error)
	Update(context.Context, string, GeneralSettings) error
}

type settingsClient struct{ api *azuredevops.Client }

func NewClient(ctx context.Context, conn *azuredevops.Connection) (Client, error) {
	api, err := conn.GetClientByResourceAreaId(ctx, build.ResourceAreaId)
	if err != nil {
		return nil, err
	}
	return &settingsClient{api}, nil
}

func (c *settingsClient) Get(ctx context.Context, project string) (*GeneralSettings, error) {
	return c.send(ctx, project, http.MethodGet, nil)
}

func (c *settingsClient) Update(ctx context.Context, project string, settings GeneralSettings) error {
	body, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	_, err = c.send(ctx, project, http.MethodPatch, bytes.NewReader(body))
	return err
}

func (c *settingsClient) send(ctx context.Context, project, method string, body io.Reader) (*GeneralSettings, error) {
	if uuid.Validate(project) != nil {
		return nil, fmt.Errorf("pipeline settings require a project ID")
	}
	// Reuse the SDK route, authentication and response handling.
	location := uuid.MustParse("c4aefd19-30ff-405b-80ad-aca021e7242a")
	res, err := c.api.Send(ctx, method, location, "7.1", map[string]string{"project": project}, nil, body, "application/json", "application/json", nil)
	if err != nil {
		return nil, err
	}
	var out GeneralSettings
	if err := c.api.UnmarshalBody(res, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
