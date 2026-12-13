---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_iteration"
description: |-
  Manages an Azure Boards iteration or sprint.
---

# azuredevops_iteration

Create an iteration under the project root or another iteration. The numeric node ID remains stable when you rename or move the iteration. The GUID identifies it in team settings. Adding an iteration here does not select it for a team.

## Example Usage

```hcl
variable "project_id" {
  type = string
}

resource "azuredevops_iteration" "release" {
  project_id = var.project_id
  name       = "Release 1"
}

resource "azuredevops_iteration" "sprint" {
  project_id          = var.project_id
  parent_iteration_id = azuredevops_iteration.release.node_id
  name                = "Sprint 1"
  start_date          = "2027-01-04"
  finish_date         = "2027-01-15"
}

data "azuredevops_iteration" "sprint" {
  project_id     = var.project_id
  path           = azuredevops_iteration.sprint.path
  fetch_children = false
}
```

## Argument Reference

* `project_id` (required) is the project GUID. Changing projects replaces the resource.
* `name` (required) is a single path component.
* `parent_iteration_id` (optional) is the numeric node ID of an existing parent in this project. Omit it for a top-level iteration. Changing it moves the iteration, including its descendants.
* `start_date` and `finish_date` (optional) use `YYYY-MM-DD` in UTC. Set both or omit both. The finish date must be on or after the start date. Removing both clears the dates.

## Attributes Reference

* `id` is the numeric node ID as a string. `node_id` is the same ID as a number.
* `identifier` is the iteration GUID, also returned as `id` by the iteration data source.
* `path` is the slash-separated path relative to the project iteration root, such as `Release 1/Sprint 1`.

## Import

Use the project GUID followed by the numeric node ID. Match the parent and dates in configuration before applying changes.

```sh
terraform import azuredevops_iteration.sprint 00000000-0000-0000-0000-000000000001/123
```

The provider refuses to manage the project root or delete an iteration with children. Review work item assignments and team selections before deleting a leaf. Move or reassign work first. Use Azure DevOps permissions that allow the requested node operations.
