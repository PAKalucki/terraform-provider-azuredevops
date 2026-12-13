package dashboard

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/dashboard"
)

const markdownContribution = "ms.vss-dashboards-web.Microsoft.VisualStudioOnline.Dashboards.MarkdownWidget"

func ResourceDashboardWidget() *schema.Resource {
	r := &schema.Resource{
		CreateContext: saveWidget,
		ReadContext:   readWidget,
		UpdateContext: saveWidget,
		DeleteContext: deleteWidget,
		Importer:      &schema.ResourceImporter{StateContext: importWidget},
		Schema: map[string]*schema.Schema{
			"project_id":      {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"team_id":         {Type: schema.TypeString, Optional: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"dashboard_id":    {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"contribution_id": {Type: schema.TypeString, Optional: true, Default: markdownContribution, ForceNew: true, ValidateFunc: validation.StringInSlice([]string{markdownContribution}, false)},
			"name":            {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringIsNotWhiteSpace},
			"settings":        {Type: schema.TypeString, Required: true, Description: "Plain Markdown content."},
			"settings_version": {
				Type: schema.TypeString, Optional: true, Default: "1.0.0",
				ValidateFunc: validation.StringMatch(regexp.MustCompile(`^(0|[1-9][0-9]{0,8})(\.(0|[1-9][0-9]{0,8})){2}$`), "use a numeric major.minor.patch version"),
			},
			"etag": {Type: schema.TypeString, Computed: true},
		},
	}
	for _, key := range []string{"row", "column", "row_span", "column_span"} {
		r.Schema[key] = &schema.Schema{Type: schema.TypeInt, Required: true, ValidateFunc: validation.IntAtLeast(1)}
	}
	return r
}

func importWidget(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	parts := strings.Split(d.Id(), "/")
	if len(parts) != 3 && len(parts) != 4 {
		return nil, fmt.Errorf("expected project_id/[team_id/]dashboard_id/widget_id")
	}
	for _, p := range parts {
		if uuid.Validate(p) != nil || p == uuid.Nil.String() {
			return nil, fmt.Errorf("expected non-empty widget scope GUIDs")
		}
	}
	d.Set("project_id", parts[0])
	if len(parts) == 4 {
		d.Set("team_id", parts[1])
	}
	d.Set("dashboard_id", parts[len(parts)-2])
	d.SetId(parts[len(parts)-1])
	return []*schema.ResourceData{d}, nil
}

func widgetScope(ctx context.Context, d *schema.ResourceData, api dashboard.Client) (*dashboard.GetDashboardArgs, *dashboard.Dashboard, error) {
	id, err := uuid.Parse(d.Get("dashboard_id").(string))
	if err != nil || id == uuid.Nil {
		return nil, nil, fmt.Errorf("invalid dashboard ID")
	}
	args := &dashboard.GetDashboardArgs{Project: converter.String(d.Get("project_id").(string)), DashboardId: &id}
	if v, ok := d.GetOk("team_id"); ok {
		args.Team = converter.String(v.(string))
	}
	board, err := api.GetDashboard(ctx, *args)
	if err != nil {
		return nil, nil, err
	}
	if board == nil || board.Id == nil || *board.Id != id || board.DashboardScope == nil || converter.ToString(board.ETag, "") == "" {
		return nil, nil, fmt.Errorf("dashboard identity or ETag unavailable")
	}
	if args.Team != nil {
		if *board.DashboardScope != dashboard.DashboardScopeValues.Project_Team || board.GroupId == nil || !strings.EqualFold(*args.Team, board.GroupId.String()) {
			return nil, nil, fmt.Errorf("dashboard does not belong to the requested team")
		}
	} else if *board.DashboardScope != dashboard.DashboardScopeValues.Project {
		return nil, nil, fmt.Errorf("team dashboard requires team_id")
	}
	return args, board, nil
}

func fetchWidget(ctx context.Context, d *schema.ResourceData, api dashboard.Client, a *dashboard.GetDashboardArgs) (*dashboard.Widget, error) {
	id, err := uuid.Parse(d.Id())
	if err != nil || id == uuid.Nil {
		return nil, fmt.Errorf("invalid widget ID")
	}
	w, err := api.GetWidget(ctx, dashboard.GetWidgetArgs{Project: a.Project, Team: a.Team, DashboardId: a.DashboardId, WidgetId: &id})
	if err != nil {
		return nil, err
	}
	if w == nil || w.Id == nil || *w.Id != id || converter.ToString(w.ContributionId, "") != markdownContribution || converter.ToString(w.ETag, "") == "" || converter.ToBool(w.AreSettingsBlockedForUser, false) {
		return nil, fmt.Errorf("expected a readable Markdown widget with its ID and ETag")
	}
	return w, nil
}

func readWidget(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).DashboardClient
	scope, _, err := widgetScope(ctx, d, api)
	var w *dashboard.Widget
	if err == nil {
		w, err = fetchWidget(ctx, d, api, scope)
	}
	if utils.ResponseWasNotFound(err) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return diag.FromErr(err)
	}
	v := w.SettingsVersion
	if w.Position == nil || w.Position.Row == nil || w.Position.Column == nil || w.Size == nil || w.Size.RowSpan == nil || w.Size.ColumnSpan == nil || w.Name == nil || v == nil || v.Major == nil || v.Minor == nil || v.Patch == nil {
		return diag.Errorf("incomplete Markdown widget layout or settings version")
	}
	d.Set("name", *w.Name)
	d.Set("contribution_id", *w.ContributionId)
	d.Set("row", *w.Position.Row)
	d.Set("column", *w.Position.Column)
	d.Set("row_span", *w.Size.RowSpan)
	d.Set("column_span", *w.Size.ColumnSpan)
	// Markdown is plain text, including when it happens to contain valid JSON.
	d.Set("settings", converter.ToString(w.Settings, ""))
	d.Set("settings_version", fmt.Sprintf("%d.%d.%d", *v.Major, *v.Minor, *v.Patch))
	d.Set("etag", *w.ETag)
	return nil
}

// Only the individual widget ETag belongs in state. The dashboard ETag
// changes on edits to unrelated widgets, so obtain it at write time.
func checkedWidget(ctx context.Context, d *schema.ResourceData, api dashboard.Client, a *dashboard.GetDashboardArgs, board *dashboard.Dashboard) (*dashboard.Widget, error) {
	current, err := fetchWidget(ctx, d, api, a)
	if err != nil {
		return nil, err
	}
	if d.Get("etag") != *current.ETag || current.Dashboard != nil && current.Dashboard.ETag != nil && *current.Dashboard.ETag != *board.ETag {
		return nil, fmt.Errorf("widget or dashboard changed concurrently, refresh and review a new plan")
	}
	return current, nil
}

func saveWidget(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).DashboardClient
	a, board, err := widgetScope(ctx, d, api)
	if err != nil {
		return diag.FromErr(err)
	}
	parts := strings.Split(d.Get("settings_version").(string), ".")
	if len(parts) != 3 {
		return diag.Errorf("invalid settings version")
	}
	var v [3]int
	for i, s := range parts {
		v[i], err = strconv.Atoi(s)
		if err != nil {
			return diag.Errorf("invalid settings version")
		}
	}
	w := &dashboard.Widget{
		Dashboard: &dashboard.Dashboard{ETag: board.ETag},
		Name:      converter.String(d.Get("name").(string)), ContributionId: converter.String(markdownContribution),
		Position:        &dashboard.WidgetPosition{Row: converter.Int(d.Get("row").(int)), Column: converter.Int(d.Get("column").(int))},
		Size:            &dashboard.WidgetSize{RowSpan: converter.Int(d.Get("row_span").(int)), ColumnSpan: converter.Int(d.Get("column_span").(int))},
		Settings:        converter.String(d.Get("settings").(string)),
		SettingsVersion: &dashboard.SemanticVersion{Major: &v[0], Minor: &v[1], Patch: &v[2]},
	}
	if d.Id() == "" {
		result, e := api.CreateWidget(ctx, dashboard.CreateWidgetArgs{Project: a.Project, Team: a.Team, DashboardId: a.DashboardId, Widget: w})
		if e != nil {
			return diag.FromErr(e)
		}
		if result == nil || result.Id == nil || *result.Id == uuid.Nil {
			return diag.Errorf("missing widget ID after create")
		}
		d.SetId(result.Id.String())
	} else {
		current, e := checkedWidget(ctx, d, api, a, board)
		if e != nil {
			return diag.FromErr(e)
		}
		w.ETag = current.ETag
		_, err = api.UpdateWidget(ctx, dashboard.UpdateWidgetArgs{Project: a.Project, Team: a.Team, DashboardId: a.DashboardId, WidgetId: current.Id, Widget: w})
		if err != nil {
			return diag.FromErr(err)
		}
	}
	return readWidget(ctx, d, m)
}

func deleteWidget(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).DashboardClient
	a, board, err := widgetScope(ctx, d, api)
	var current *dashboard.Widget
	if err == nil {
		current, err = checkedWidget(ctx, d, api, a, board)
	}
	if utils.ResponseWasNotFound(err) {
		return nil
	}
	if err != nil {
		return diag.FromErr(err)
	}
	_, err = api.DeleteWidget(ctx, dashboard.DeleteWidgetArgs{Project: a.Project, Team: a.Team, DashboardId: a.DashboardId, WidgetId: current.Id})
	if err != nil && !utils.ResponseWasNotFound(err) {
		return diag.FromErr(err)
	}
	return nil
}
