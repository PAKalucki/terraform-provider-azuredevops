package build

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/pipelinepermissions"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/pipelineschecks"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func pipelineGrant(t *testing.T, kind, id string, pipeline int) *schema.ResourceData {
	t.Helper()
	attributes := map[string]interface{}{"project_id": "project", "resource_id": id, "type": kind}
	if pipeline != 0 {
		attributes["pipeline_id"] = pipeline
	}
	return schema.TestResourceDataRaw(t, ResourcePipelineAuthorization().Schema, attributes)
}

func TestPipelineAuthorizationTransientWriteAndDelayedVisibility(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		api := azdosdkmocks.NewMockPipelinepermissionsClient(gomock.NewController(t))
		clients := &client.AggregatedClient{Ctx: t.Context(), PipelinePermissionsClient: api}
		d := pipelineGrant(t, "queue", "5", 7)
		d.MarkNewResource()
		seen := &pipelinepermissions.ResourcePipelinePermissions{
			Pipelines: &[]pipelinepermissions.PipelinePermission{{Id: converter.Int(7), Authorized: converter.Bool(true)}},
		}
		args := pipelinepermissions.UpdatePipelinePermisionsForResourceArgs{
			Project:               converter.String("project"),
			ResourceType:          converter.String("queue"),
			ResourceId:            converter.String("5"),
			ResourceAuthorization: seen,
		}
		transient := azuredevops.WrappedError{
			Message:    converter.String("TF400898: An Internal Error Occurred"),
			StatusCode: converter.Int(http.StatusInternalServerError),
		}
		api.EXPECT().UpdatePipelinePermisionsForResource(gomock.Any(), args).Return(nil, transient)
		api.EXPECT().UpdatePipelinePermisionsForResource(gomock.Any(), args).Return(seen, nil)
		get := pipelinepermissions.GetPipelinePermissionsForResourceArgs{
			Project:      args.Project,
			ResourceType: args.ResourceType,
			ResourceId:   args.ResourceId,
		}
		stale := &pipelinepermissions.ResourcePipelinePermissions{
			Pipelines: &[]pipelinepermissions.PipelinePermission{{Id: converter.Int(7), Authorized: converter.Bool(false)}},
		}
		api.EXPECT().GetPipelinePermissionsForResource(gomock.Any(), get).Return(nil, azuredevops.WrappedError{StatusCode: converter.Int(http.StatusNotFound)})
		api.EXPECT().GetPipelinePermissionsForResource(gomock.Any(), get).Return(&pipelinepermissions.ResourcePipelinePermissions{}, nil)
		api.EXPECT().GetPipelinePermissionsForResource(gomock.Any(), get).Return(stale, nil)
		api.EXPECT().GetPipelinePermissionsForResource(gomock.Any(), get).Return(seen, nil)
		require.NoError(t, resourcePipelineAuthorizationCreateUpdate(d, clients))
		require.Equal(t, "project/queue/5;pipeline_id=7", d.Id())
	})
}

func TestPipelineAuthorizationDeadlineAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		target := authorizationTarget{"project", "queue", "5"}
		failure := errors.New("TF400898: An Internal Error Occurred")
		attempts := 0
		err := target.change(t.Context(), 2*time.Second, func(ctx context.Context) error {
			attempts++
			return failure
		}, nil)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.ErrorIs(t, err, failure)
		require.Equal(t, 3, attempts)

		release, err := target.acquire(t.Context())
		require.NoError(t, err)
		defer release()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		err = target.change(ctx, time.Minute, func(context.Context) error {
			t.Fatal("canceled writer reached API")
			return nil
		}, nil)
		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestPipelineAuthorizationPermanentFailures(t *testing.T) {
	for _, kind := range []string{"endpoint", "environment"} {
		t.Run(kind, func(t *testing.T) {
			api := azdosdkmocks.NewMockPipelinepermissionsClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), PipelinePermissionsClient: api}
			d := pipelineGrant(t, kind, "5", 0)
			denied := azuredevops.WrappedError{Message: converter.String("The user doesn't have admin permission for all resources of that type."), StatusCode: converter.Int(http.StatusForbidden)}
			api.EXPECT().UpdatePipelinePermisionsForResource(gomock.Any(), gomock.Any()).Return(nil, denied)
			require.ErrorIs(t, resourcePipelineAuthorizationCreateUpdate(d, clients), denied)
			require.Empty(t, d.Id())
		})
	}
}

func TestPipelineAuthorizationConfirmationFailure(t *testing.T) {
	api := azdosdkmocks.NewMockPipelinepermissionsClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), PipelinePermissionsClient: api}
	d := pipelineGrant(t, "endpoint", "abc", 0)
	args := pipelinepermissions.UpdatePipelinePermisionsForResourceArgs{
		Project:      converter.String("project"),
		ResourceType: converter.String("endpoint"),
		ResourceId:   converter.String("abc"),
		ResourceAuthorization: &pipelinepermissions.ResourcePipelinePermissions{
			AllPipelines: &pipelinepermissions.Permission{Authorized: converter.Bool(true)},
		},
	}
	api.EXPECT().UpdatePipelinePermisionsForResource(gomock.Any(), args).Return(nil, nil)
	denied := errors.New("access denied")
	api.EXPECT().GetPipelinePermissionsForResource(gomock.Any(), gomock.Any()).Return(nil, denied)
	require.ErrorIs(t, resourcePipelineAuthorizationCreateUpdate(d, clients), denied)
	require.Equal(t, "project/endpoint/abc", d.Id())
}

func TestPipelineAuthorizationReadHonorsGrantScope(t *testing.T) {
	for _, tc := range []struct {
		name        string
		pipeline    int
		all, active bool
		pipelines   *[]pipelinepermissions.PipelinePermission
	}{
		{"open", 0, true, true, nil},
		{"revoked", 0, false, false, &[]pipelinepermissions.PipelinePermission{{Id: converter.Int(7), Authorized: converter.Bool(true)}}},
		{"missing", 7, false, false, &[]pipelinepermissions.PipelinePermission{{Id: converter.Int(8), Authorized: converter.Bool(true)}}},
		{"denied", 7, false, false, &[]pipelinepermissions.PipelinePermission{{Id: converter.Int(7), Authorized: converter.Bool(false)}}},
		{"empty", 7, false, false, &[]pipelinepermissions.PipelinePermission{}},
		{"active", 7, false, true, &[]pipelinepermissions.PipelinePermission{{}, {Id: converter.Int(7), Authorized: converter.Bool(true)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := azdosdkmocks.NewMockPipelinepermissionsClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), PipelinePermissionsClient: api}
			d := pipelineGrant(t, "repository", "repo", tc.pipeline)
			require.NoError(t, d.Set("pipeline_project_id", "other"))
			d.SetId("existing")
			response := &pipelinepermissions.ResourcePipelinePermissions{
				Resource:     &pipelineschecks.Resource{Type: converter.String("repository"), Id: converter.String("project.repo")},
				AllPipelines: &pipelinepermissions.Permission{Authorized: converter.Bool(tc.all)},
				Pipelines:    tc.pipelines,
			}
			api.EXPECT().GetPipelinePermissionsForResource(gomock.Any(), pipelinepermissions.GetPipelinePermissionsForResourceArgs{
				Project: converter.String("other"), ResourceType: converter.String("repository"), ResourceId: converter.String("project.repo"),
			}).Return(response, nil)
			require.NoError(t, resourcePipelineAuthorizationRead(d, clients))
			require.Equal(t, tc.active, d.Id() != "")
			require.Equal(t, tc.pipeline, d.Get("pipeline_id"))
			require.Equal(t, "repo", d.Get("resource_id"))
		})
	}
}

func TestPipelineAuthorizationSerializesOnlyMatchingResource(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		api := azdosdkmocks.NewMockPipelinepermissionsClient(gomock.NewController(t))
		clients := &client.AggregatedClient{Ctx: t.Context(), PipelinePermissionsClient: api}
		release := make(chan struct{})
		entered := make(chan int, 3)
		results := make(chan error, 3)
		api.EXPECT().UpdatePipelinePermisionsForResource(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, args pipelinepermissions.UpdatePipelinePermisionsForResourceArgs) (*pipelinepermissions.ResourcePipelinePermissions, error) {
				grant := (*args.ResourceAuthorization.Pipelines)[0]
				if *grant.Authorized {
					return nil, errors.New("delete unexpectedly requested authorization")
				}
				entered <- *grant.Id
				<-release
				return nil, nil
			}).Times(3)
		remove := func(id string, pipeline int) {
			d := pipelineGrant(t, "queue", id, pipeline)
			go func() { results <- resourcePipelineAuthorizationDelete(d, clients) }()
		}
		remove("5", 1)
		require.Equal(t, 1, <-entered)
		remove("5", 2)
		remove("6", 3)
		synctest.Wait()
		count := len(entered)
		close(release)
		for range 3 {
			require.NoError(t, <-results)
		}
		require.Equal(t, 1, count)
		require.Equal(t, 3, <-entered)
		require.Equal(t, 2, <-entered)
	})
}

func TestResourceAuthorizationWaitsForRequestedResource(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		api := azdosdkmocks.NewMockBuildClient(gomock.NewController(t))
		clients := &client.AggregatedClient{Ctx: t.Context(), BuildClient: api}
		d := schema.TestResourceDataRaw(t, ResourceResourceAuthorization().Schema, map[string]interface{}{"project_id": "p", "resource_id": "abc", "authorized": true})
		expected := build.DefinitionResourceReference{Id: converter.String("abc"), Type: converter.String("endpoint"), Authorized: converter.Bool(true)}
		api.EXPECT().AuthorizeProjectResources(gomock.Any(), gomock.Any()).Return(&[]build.DefinitionResourceReference{expected}, nil)
		api.EXPECT().GetProjectResources(gomock.Any(), gomock.Any()).Return(&[]build.DefinitionResourceReference{}, nil)
		api.EXPECT().GetProjectResources(gomock.Any(), gomock.Any()).Return(&[]build.DefinitionResourceReference{expected}, nil)
		require.NoError(t, resourceResourceAuthorizationCreate(d, clients))
		require.Equal(t, "abc", d.Id())
		api.EXPECT().GetProjectResources(gomock.Any(), gomock.Any()).Return(&[]build.DefinitionResourceReference{}, nil)
		require.NoError(t, resourceResourceAuthorizationRead(d, clients))
		require.Empty(t, d.Id())
	})
}

func TestResourceAuthorizationTargetChangeRevokesOldGrant(t *testing.T) {
	r := ResourceResourceAuthorization()
	base := map[string]interface{}{
		"project_id": "project", "resource_id": "5", "type": "variablegroup",
		"definition_id": 7, "authorized": true,
	}
	d := schema.TestResourceDataRaw(t, r.Schema, base)
	d.SetId("5")
	for field, value := range map[string]interface{}{
		"project_id": "other", "resource_id": "6", "type": "queue",
		"definition_id": 8, "authorized": false,
	} {
		t.Run(field, func(t *testing.T) {
			config := maps.Clone(base)
			config[field] = value
			diff, err := r.Diff(t.Context(), d.State(), terraform.NewResourceConfigRaw(config), nil)
			require.NoError(t, err)
			require.False(t, diff.Empty())
			require.Equal(t, field != "authorized", diff.RequiresNew())
		})
	}
}

func TestResourceAuthorizationExplicitRevocation(t *testing.T) {
	api := azdosdkmocks.NewMockBuildClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), BuildClient: api}
	d := schema.TestResourceDataRaw(t, ResourceResourceAuthorization().Schema, map[string]interface{}{
		"project_id":  "p",
		"resource_id": "abc",
		"authorized":  false,
	})
	api.EXPECT().AuthorizeProjectResources(gomock.Any(), build.AuthorizeProjectResourcesArgs{
		Project: converter.String("p"),
		Resources: &[]build.DefinitionResourceReference{{
			Id:         converter.String("abc"),
			Type:       converter.String("endpoint"),
			Authorized: converter.Bool(false),
		}},
	}).Return(nil, nil)
	require.NoError(t, resourceResourceAuthorizationUpdate(d, clients))
	api.EXPECT().GetProjectResources(gomock.Any(), gomock.Any()).Return(&[]build.DefinitionResourceReference{}, nil)
	require.NoError(t, resourceResourceAuthorizationRead(d, clients))
	require.Equal(t, "abc", d.Id())
	require.Equal(t, false, d.Get("authorized"))
}

func TestResourceAuthorizationMatchesDefinitionByValueAndType(t *testing.T) {
	api := azdosdkmocks.NewMockBuildClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), BuildClient: api}
	d := schema.TestResourceDataRaw(t, ResourceResourceAuthorization().Schema, map[string]interface{}{"project_id": "p", "resource_id": "123", "type": "queue", "definition_id": 3, "authorized": true})
	d.SetId("123")
	api.EXPECT().GetDefinitionResources(gomock.Any(), gomock.Any()).Return(&[]build.DefinitionResourceReference{
		{Id: converter.String("123"), Type: converter.String("variablegroup"), Authorized: converter.Bool(true)},
		{Id: converter.String("123"), Type: converter.String("queue"), Authorized: converter.Bool(false)},
	}, nil)
	require.NoError(t, resourceResourceAuthorizationRead(d, clients))
	require.Equal(t, "123", d.Id())
	require.Equal(t, false, d.Get("authorized"))
}
