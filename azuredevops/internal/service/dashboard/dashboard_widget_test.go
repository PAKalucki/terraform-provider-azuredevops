package dashboard

import (
	"context"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/dashboard"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestDashboardWidgetLifecycle(t *testing.T) {
	for _, scope := range []string{"team", "project"} {
		t.Run(scope, func(t *testing.T) {
			ctx := t.Context()
			api := azdosdkmocks.NewMockDashboardClient(gomock.NewController(t))
			c := &client.AggregatedClient{Ctx: ctx, DashboardClient: api}
			project, team, dash, id := uuid.NewString(), uuid.New(), uuid.New(), uuid.New()
			neighbor := dashboard.Widget{Id: &team, Name: converter.String("preserve")}
			board := &dashboard.Dashboard{DashboardScope: &dashboard.DashboardScopeValues.Project, Id: &dash, ETag: converter.String("4"), Widgets: &[]dashboard.Widget{neighbor}}
			address := dashboard.GetDashboardArgs{Project: &project, DashboardId: &dash}
			cfg := map[string]any{"project_id": project, "dashboard_id": dash.String(), "row": 1, "column": 3, "row_span": 2, "column_span": 2, "settings": `{ "text" : 42 }`, "name": "Notes"}
			prefix := project + "/"
			if scope == "team" {
				address.Team = converter.String(team.String())
				cfg["team_id"] = *address.Team
				prefix += *address.Team + "/"
				board.DashboardScope = &dashboard.DashboardScopeValues.Project_Team
				board.GroupId = &team
			}
			api.EXPECT().GetDashboard(gomock.Any(), address).Return(board, nil).AnyTimes()
			fetch := dashboard.GetWidgetArgs{Project: &project, Team: address.Team, DashboardId: &dash, WidgetId: &id}
			var stored dashboard.Widget
			api.EXPECT().CreateWidget(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a dashboard.CreateWidgetArgs) (*dashboard.Widget, error) {
				require.Equal(t, address.Team, a.Team)
				require.Equal(t, &dash, a.DashboardId)
				require.Equal(t, "4", *a.Widget.Dashboard.ETag)
				require.Nil(t, a.Widget.Dashboard.Widgets)
				require.Equal(t, markdownContribution, *a.Widget.ContributionId)
				require.Equal(t, cfg["settings"], *a.Widget.Settings)
				stored = *a.Widget
				stored.Id = &id
				stored.ETag = converter.String("1")
				return &stored, nil
			})
			api.EXPECT().GetWidget(gomock.Any(), fetch).Return(&stored, nil).AnyTimes()
			r := ResourceDashboardWidget()
			d := schema.TestResourceDataRaw(t, r.Schema, cfg)
			require.Empty(t, r.CreateContext(ctx, d, c))
			require.Equal(t, id.String(), d.Id())
			d = r.Data(nil)
			d.SetId(prefix + dash.String() + "/" + id.String())
			_, err := r.Importer.StateContext(ctx, d, c)
			require.NoError(t, err)
			require.Empty(t, r.ReadContext(ctx, d, c))
			diff, err := r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), c)
			require.NoError(t, err)
			require.True(t, diff.Empty(), "%v", diff)
			cfg["column"] = 5
			diff, err = r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), c)
			require.NoError(t, err)
			require.False(t, diff.RequiresNew())
			api.EXPECT().UpdateWidget(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a dashboard.UpdateWidgetArgs) (*dashboard.Widget, error) {
				require.Equal(t, &id, a.WidgetId)
				require.Equal(t, address.Team, a.Team)
				require.Equal(t, "1", *a.Widget.ETag)
				require.Equal(t, "4", *a.Widget.Dashboard.ETag)
				require.Nil(t, a.Widget.Dashboard.Widgets)
				require.Equal(t, 5, *a.Widget.Position.Column)
				stored = *a.Widget
				stored.Id = &id
				stored.ETag = converter.String("2")
				// Only a subsequent read exposes the normalized position.
				stored.Position.Row = converter.Int(3)
				return &dashboard.Widget{}, nil
			})
			next, diags := r.Apply(ctx, d.State(), diff, c)
			require.Empty(t, diags)
			require.Equal(t, "3", next.Attributes["row"])
			require.Equal(t, "2", next.Attributes["etag"])
			require.True(t, r.DeleteContext(ctx, d, c).HasError(), "stale widget")
			board.ETag = converter.String("5")
			require.True(t, r.UpdateContext(ctx, r.Data(next), c).HasError(), "concurrent layout change")
			stored.Dashboard.ETag = board.ETag
			api.EXPECT().DeleteWidget(gomock.Any(), dashboard.DeleteWidgetArgs{Project: &project, Team: address.Team, DashboardId: &dash, WidgetId: &id}).Return(board, nil)
			require.Empty(t, r.DeleteContext(ctx, r.Data(next), c))
			require.Equal(t, []dashboard.Widget{neighbor}, *board.Widgets)
			stored.ContributionId = converter.String("other")
			require.True(t, r.ReadContext(ctx, d, c).HasError())
			if scope == "team" {
				board.GroupId = nil
			} else {
				board.DashboardScope = &dashboard.DashboardScopeValues.Project_Team
			}
			require.True(t, r.ReadContext(ctx, d, c).HasError())
		})
	}
}
