package workitemtracking

import (
	"errors"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/webapi"
	wit "github.com/microsoft/azure-devops-go-api/azuredevops/v7/workitemtracking"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestWorkItemRelation(t *testing.T) {
	for _, scenario := range []string{"create", "import", "already managed", "ambiguous", "reordered", "stale", "removed", "deleted source", "wrong source", "permission"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := t.Context()
			api := azdosdkmocks.NewMockWorkitemtrackingClient(gomock.NewController(t))
			const org = "https://dev.azure.com/test/"
			project := uuid.NewString()
			c := &client.AggregatedClient{Ctx: ctx, WorkItemTrackingClient: api, OrganizationURL: org}
			r := ResourceWorkItemRelation()
			cfg := map[string]any{"project_id": project, "source_id": 12, "target_id": 13, "relation_type": "successor"}
			d := schema.TestResourceDataRaw(t, r.Schema, cfg)
			identity := project + "/12/successor/13"
			if scenario != "create" && scenario != "already managed" {
				d.SetId(identity)
			}
			linked := wit.WorkItemRelation{Rel: converter.String("System.LinkTypes.Dependency-Forward"), Url: converter.String(org + project + "/_apis/wit/workItems/13")}
			other := wit.WorkItemRelation{Rel: converter.String("System.LinkTypes.Related"), Url: linked.Url}
			foreign := wit.WorkItemRelation{Rel: linked.Rel, Url: converter.String("https://dev.azure.com/different/_apis/wit/workitems/13")}
			src := 12
			read := func(rev int, links ...wit.WorkItemRelation) *gomock.Call {
				item := &wit.WorkItem{Id: &src, Rev: &rev, Relations: &links}
				if scenario == "wrong source" {
					item.Id = converter.Int(101)
				}
				return api.EXPECT().GetWorkItem(ctx, wit.GetWorkItemArgs{Project: &project, Id: &src, Expand: &wit.WorkItemExpandValues.Relations}).Return(item, nil)
			}
			write := func(rev int, change webapi.JsonPatchOperation, err error) *gomock.Call {
				ops := []webapi.JsonPatchOperation{{Op: &webapi.OperationValues.Test, Path: converter.String("/rev"), Value: rev}, change}
				return api.EXPECT().UpdateWorkItem(ctx, wit.UpdateWorkItemArgs{Project: &project, Id: &src, Document: &ops}).Return(nil, err)
			}
			switch scenario {
			case "create":
				gomock.InOrder(read(8, other), write(8, webapi.JsonPatchOperation{
					Op: &webapi.OperationValues.Add, Path: converter.String("/relations/-"),
					Value: map[string]string{"rel": *linked.Rel, "url": org + "_apis/wit/workItems/13"},
				}, nil), read(9, linked, other))
				require.Empty(t, r.CreateContext(ctx, d, c))
				require.Equal(t, identity, d.Id())
			case "import":
				d = r.Data(nil)
				d.SetId(identity)
				_, err := r.Importer.StateContext(ctx, d, c)
				require.NoError(t, err)
				read(10, linked)
				require.Empty(t, r.ReadContext(ctx, d, c))
				diff, err := r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), c)
				require.NoError(t, err)
				require.True(t, diff.Empty(), "%v", diff)
			case "already managed":
				read(8, linked)
				require.True(t, r.CreateContext(ctx, d, c).HasError())
				require.Empty(t, d.Id())
			case "ambiguous", "wrong source":
				read(8, linked, other, linked)
				require.True(t, r.DeleteContext(ctx, d, c).HasError())
				require.Equal(t, identity, d.Id())
			case "stale", "reordered":
				read(8, linked, other)
				require.Empty(t, r.ReadContext(ctx, d, c))
				var err error
				if scenario == "stale" {
					err = errors.New("stale revision")
				}
				gomock.InOrder(read(13, foreign, other, linked), write(13, webapi.JsonPatchOperation{
					Op: &webapi.OperationValues.Remove, Path: converter.String("/relations/2"),
				}, err))
				require.Equal(t, scenario == "stale", r.DeleteContext(ctx, d, c).HasError())
				if err != nil {
					require.Equal(t, identity, d.Id())
				}
			case "removed":
				read(8, other)
				require.Empty(t, r.ReadContext(ctx, d, c))
				require.Empty(t, d.Id())
			case "deleted source":
				api.EXPECT().GetWorkItem(ctx, gomock.Any()).Return(nil, &azuredevops.WrappedError{StatusCode: converter.Int(404)})
				require.Empty(t, r.DeleteContext(ctx, d, c))
			case "permission":
				api.EXPECT().GetWorkItem(ctx, gomock.Any()).Return(nil, errors.New("denied"))
				require.True(t, r.ReadContext(ctx, d, c).HasError())
				require.Equal(t, identity, d.Id())
			}
		})
	}
}

func TestWorkItemRelationRejectsHierarchy(t *testing.T) {
	r := ResourceWorkItemRelation()
	d := r.Data(nil)
	for _, raw := range []string{"1/2", uuid.NewString() + "/1/parent/2", uuid.NewString() + "/1/related/1", uuid.NewString() + "/1/successor/-1"} {
		d.SetId(raw)
		_, err := r.Importer.StateContext(t.Context(), d, nil)
		require.Error(t, err)
	}
}
