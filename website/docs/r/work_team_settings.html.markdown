---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_work_team_settings"
description: |-
  Manages the Azure Boards settings of an existing team.
---

# azuredevops_work_team_settings

Use one resource per team. Terraform updates only the configured settings and backlog categories. Omitting a setting or removing the resource leaves its current value on the team. Team members, area paths and the list of selected iterations are managed separately.

## Example Usage

Select the sprint for the team under **Project settings → Boards → Team configuration → Iterations** before referencing it as a team's default sprint. You can check the [team's selected iterations](https://learn.microsoft.com/en-us/rest/api/azure/devops/work/iterations/list?view=azure-devops-rest-7.1) through the Work API.

```hcl
variable "project_id" { type = string }
variable "team_id" { type = string }

data "azuredevops_iteration" "sprint" {
  project_id     = var.project_id
  path           = "Release 1/Sprint 1"
  fetch_children = false
}

resource "azuredevops_work_team_settings" "delivery" {
  project_id           = var.project_id
  team_id              = var.team_id
  default_iteration_id = data.azuredevops_iteration.sprint.id
  bugs_behavior        = "asTasks"
  working_days         = ["monday", "tuesday", "wednesday", "thursday", "friday"]
  backlog_visibilities = {
    "Microsoft.EpicCategory" = true
  }
}
```

## Argument Reference

* `project_id` and `team_id` (required) are the project and team GUIDs. Changing either moves management to a different team and leaves the original settings in place.
* `backlog_iteration_id` (optional) is the iteration GUID for the team's backlog.
* `default_iteration_id` (optional) is the iteration GUID used by default for new work items. Use the `id` of the iteration data source or `identifier` of the iteration resource. The resource's numeric `node_id` cannot be used here.
* `default_iteration_macro` (optional) accepts `"@currentIteration"` and conflicts with `default_iteration_id`. When the macro is active Terraform tracks it and omits the resolved sprint GUID so that sprint changes do not cause drift.
* `bugs_behavior` (optional) accepts `off`, `asTasks` or `asRequirements`.
* `working_days` (optional) is a nonempty set of lowercase weekday names from `monday` through `sunday`. Supplying the set replaces the team's working week.
* `backlog_visibilities` (optional) maps category reference names to booleans. Use the names supported by the team's process. Refresh reports all returned categories.

See the [team settings API](https://learn.microsoft.com/en-us/rest/api/azure/devops/work/teamsettings/update?view=azure-devops-rest-7.1) for the available settings.

## Import

The ID consists of the project and team GUIDs separated by a slash.

```shell
terraform import azuredevops_work_team_settings.delivery 00000000-0000-0000-0000-000000000001/00000000-0000-0000-0000-000000000002
```
