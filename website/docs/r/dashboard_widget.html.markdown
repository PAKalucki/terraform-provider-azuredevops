---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_dashboard_widget"
description: |-
  Manages one Markdown widget on an Azure DevOps dashboard.
---

# azuredevops_dashboard_widget

Add a Markdown widget to an existing project or team dashboard. The provider uses [widget operations](https://learn.microsoft.com/en-us/rest/api/azure/devops/dashboard/widgets/update-widget?view=azure-devops-rest-7.1) and leaves neighboring widgets in place. Choose an unoccupied position.

## Example Usage

```hcl
variable "project_id" { type = string }
variable "team_id" { type = string }
variable "dashboard_id" { type = string }

resource "azuredevops_dashboard_widget" "notes" {
  project_id   = var.project_id
  dashboard_id = var.dashboard_id
  team_id      = var.team_id
  name         = "Release checklist"
  row          = 1
  column       = 4
  row_span     = 2
  column_span  = 2
  settings     = "## Release checklist\n- Review the deployment plan"
}
```

## Argument Reference

* `project_id` and `dashboard_id` (required) are GUIDs. Use `azuredevops_dashboard.example.id` when Terraform manages the dashboard.
* `team_id` (optional) identifies the team that owns a team dashboard. Omit it for a project dashboard. Changing the project, team or dashboard replaces the widget.
* `name` (required) is the display name.
* `row` and `column` (required) specify the upper-left cell. Both start at 1.
* `row_span` and `column_span` (required) are the height and width in grid cells. Both must be positive.
* `contribution_id` (optional) defaults to `ms.vss-dashboards-web.Microsoft.VisualStudioOnline.Dashboards.MarkdownWidget`. This built-in widget is the only supported contribution.
* `settings` (required) is literal Markdown stored in Terraform state. Whitespace is preserved even if the content looks like JSON. Keep secrets out of the content.
* `settings_version` (optional) is the widget settings version in `major.minor.patch` form. It defaults to `1.0.0`.

## Attributes Reference

* `id` is the widget GUID.
* `etag` is the widget version. The provider checks it before updating or removing the widget. Create and update send the current dashboard version as well. If the layout changes concurrently, refresh and review a new plan. The delete API does not provide an atomic version check.

## Import

Use `project_id/team_id/dashboard_id/widget_id` for a team dashboard. Omit the team segment for a project dashboard.

```shell
terraform import azuredevops_dashboard_widget.notes 00000000-0000-0000-0000-000000000001/00000000-0000-0000-0000-000000000002/00000000-0000-0000-0000-000000000003/00000000-0000-0000-0000-000000000004
```
