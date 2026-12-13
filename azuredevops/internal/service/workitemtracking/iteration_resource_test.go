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
	wit "github.com/microsoft/azure-devops-go-api/azuredevops/v7/workitemtracking"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func iterationFixture(id int, name, path string) wit.WorkItemClassificationNode {
	return wit.WorkItemClassificationNode{Id: &id, Identifier: converter.ToPtr(uuid.New()), Name: &name, StructureType: &wit.TreeNodeStructureTypeValues.Iteration, Path: converter.String(`\Project\Iteration` + path), HasChildren: converter.Bool(false)}
}

func TestIterationResourceDates(t *testing.T) {
	for _, days := range [][2]string{{"2026-02-29", "2026-03-01"}, {"2026-04-04", "2026-04-01"}, {"", "2026-01-01"}, {"2026-01-01", ""}} {
		_, err := iterationDates(days[0], days[1])
		require.Error(t, err)
	}
	attrs, err := iterationDates("2028-02-29", "2028-02-29")
	require.NoError(t, err)
	require.Equal(t, "2028-02-29T00:00:00Z", (*attrs)["finishDate"])
	attrs, err = iterationDates("", "")
	require.NoError(t, err)
	require.Nil(t, attrs)
}

func TestIterationResourceMove(t *testing.T) {
	ctx := t.Context()
	api := azdosdkmocks.NewMockWorkitemtrackingClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: ctx, WorkItemTrackingClient: api}
	project := uuid.NewString()
	r := ResourceIteration()
	imported := r.Data(nil)
	imported.SetId(project + "/17")
	_, err := r.Importer.StateContext(ctx, imported, clients)
	require.NoError(t, err)
	old := iterationFixture(17, "Sprint", `\Sprint`)
	old.Attributes = &map[string]any{"startDate": "2027-01-01T22:00:00-02:00", "finishDate": "2027-01-06T00:00:00Z"}
	parent := iterationFixture(18, "Parent", `\Parent`)
	moved := iterationFixture(17, "Sprint", `\Parent\Sprint`)
	moved.Identifier = old.Identifier
	next := iterationFixture(17, "Next", `\Parent\Next`)
	next.Identifier = old.Identifier
	nodes := func(n wit.WorkItemClassificationNode) *gomock.Call {
		return api.EXPECT().GetClassificationNodes(gomock.Any(), wit.GetClassificationNodesArgs{Project: &project, Ids: &[]int{*n.Id}, ErrorPolicy: &wit.ClassificationNodesErrorPolicyValues.Omit}).Return(&[]wit.WorkItemClassificationNode{n}, nil)
	}
	group := &wit.TreeStructureGroupValues.Iterations
	gomock.InOrder(
		nodes(old), nodes(old), nodes(parent),
		api.EXPECT().CreateOrUpdateClassificationNode(gomock.Any(), wit.CreateOrUpdateClassificationNodeArgs{Project: &project, StructureGroup: group, Path: converter.String("Parent"), PostedNode: &wit.WorkItemClassificationNode{Id: old.Id}}).Return(&moved, nil),
		api.EXPECT().UpdateClassificationNode(gomock.Any(), wit.UpdateClassificationNodeArgs{Project: &project, StructureGroup: group, Path: converter.String("Parent/Sprint"), PostedNode: &wit.WorkItemClassificationNode{Name: next.Name, Attributes: &map[string]any{"startDate": nil, "finishDate": nil}}}).Return(&next, nil),
		nodes(next),
		api.EXPECT().GetClassificationNode(gomock.Any(), wit.GetClassificationNodeArgs{Project: &project, StructureGroup: group, Path: converter.String("Parent")}).Return(&parent, nil),
	)
	require.Empty(t, r.ReadContext(ctx, imported, clients))
	require.Equal(t, "2027-01-02", imported.Get("start_date"))
	require.Equal(t, old.Identifier.String(), imported.Get("identifier"))
	cfg := terraform.NewResourceConfigRaw(map[string]any{"project_id": project, "parent_iteration_id": 18, "name": "Next"})
	diff, err := r.Diff(ctx, imported.State(), cfg, clients)
	require.NoError(t, err)
	require.False(t, diff.RequiresNew())
	state, diags := r.Apply(ctx, imported.State(), diff, clients)
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, "17", state.ID)
	require.Equal(t, "Parent/Next", state.Attributes["path"])
	require.Empty(t, state.Attributes["finish_date"])
	diff, err = r.Diff(ctx, state, cfg, clients)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
}

func TestIterationResourceDeleteGuard(t *testing.T) {
	for _, scenario := range []string{"root", "area", "wrong id", "children", "unknown", "missing", "permission", "leaf"} {
		t.Run(scenario, func(t *testing.T) {
			project := uuid.NewString()
			r := ResourceIteration()
			d := schema.TestResourceDataRaw(t, r.Schema, map[string]any{"project_id": project, "name": "stale"})
			d.SetId("17")
			n := iterationFixture(17, "Renamed", `\Parent\Renamed`)
			api := azdosdkmocks.NewMockWorkitemtrackingClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), WorkItemTrackingClient: api}
			var err error
			switch scenario {
			case "root":
				n.Path = converter.String(`\Project\Iteration`)
			case "area":
				n.StructureType = &wit.TreeNodeStructureTypeValues.Area
			case "wrong id":
				n.Id = converter.Int(19)
			case "children":
				n.HasChildren = converter.Bool(true)
			case "unknown":
				n.HasChildren = nil
			case "missing":
				n = wit.WorkItemClassificationNode{}
			case "permission":
				err = errors.New("denied")
			case "leaf":
				api.EXPECT().DeleteClassificationNode(t.Context(), wit.DeleteClassificationNodeArgs{Project: &project, StructureGroup: &wit.TreeStructureGroupValues.Iterations, Path: converter.String("Parent/Renamed")}).Return(nil)
			}
			api.EXPECT().GetClassificationNodes(t.Context(), gomock.Any()).Return(&[]wit.WorkItemClassificationNode{n}, err)
			diags := r.DeleteContext(t.Context(), d, clients)
			require.Equal(t, scenario != "leaf" && scenario != "missing", diags.HasError())
			if scenario == "missing" {
				api.EXPECT().GetClassificationNodes(t.Context(), gomock.Any()).Return(&[]wit.WorkItemClassificationNode{n}, nil)
				require.Empty(t, r.ReadContext(t.Context(), d, clients))
				require.Empty(t, d.Id())
			}
		})
	}
}

func TestIterationResourceCreate(t *testing.T) {
	r := ResourceIteration()
	project := uuid.NewString()
	api := azdosdkmocks.NewMockWorkitemtrackingClient(gomock.NewController(t))
	clients := &client.AggregatedClient{Ctx: t.Context(), WorkItemTrackingClient: api}
	cfg := map[string]any{"project_id": project, "name": "Sprint", "start_date": "2027-01-03", "finish_date": "2027-01-02"}
	_, err := r.Diff(t.Context(), nil, terraform.NewResourceConfigRaw(cfg), clients)
	require.ErrorContains(t, err, "finish_date")
	cfg["finish_date"] = "2027-01-09"
	d := schema.TestResourceDataRaw(t, r.Schema, cfg)
	node := iterationFixture(15, "Sprint", `\Sprint`)
	node.Attributes = &map[string]any{"startDate": "2027-01-03T00:00:00Z", "finishDate": "2027-01-09T00:00:00Z"}
	api.EXPECT().CreateOrUpdateClassificationNode(t.Context(), wit.CreateOrUpdateClassificationNodeArgs{
		Project: &project, StructureGroup: &wit.TreeStructureGroupValues.Iterations, Path: converter.String(""),
		PostedNode: &wit.WorkItemClassificationNode{Name: node.Name, Attributes: node.Attributes},
	}).Return(&node, nil)
	api.EXPECT().GetClassificationNodes(t.Context(), gomock.Any()).Return(&[]wit.WorkItemClassificationNode{node}, nil)
	require.Empty(t, r.CreateContext(t.Context(), d, clients))
	require.Equal(t, "15", d.Id())
	require.Equal(t, 15, d.Get("node_id"))
	diff, err := r.Diff(t.Context(), d.State(), terraform.NewResourceConfigRaw(cfg), clients)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)

	cfg["parent_iteration_id"] = 88
	d = schema.TestResourceDataRaw(t, r.Schema, cfg)
	api.EXPECT().GetClassificationNodes(t.Context(), gomock.Any()).Return(&[]wit.WorkItemClassificationNode{}, nil)
	require.True(t, r.CreateContext(t.Context(), d, clients).HasError())
	require.Empty(t, d.Id())
}
