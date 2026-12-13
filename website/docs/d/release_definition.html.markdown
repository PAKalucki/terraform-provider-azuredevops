---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_release_definition"
description: |-
  Read the name, folder and ordered stage names of a classic release definition.
---

# Data Source: azuredevops_release_definition

Read the name, folder and ordered stage names of a classic release definition.

## Example Usage

```hcl
data "azuredevops_release_definition" "delivery" {
  project_id    = var.project_id
  definition_id = 17
}
```

## Argument Reference

Supply the project GUID in `project_id` and a positive integer in `definition_id`. Both are required.

## Attributes Reference

The lookup returns `id` as `project_id/definition_id`, `name`, `path` and `stages`. Each stage has `name` and `rank` in ascending rank order. Variables, tasks, approvals, schedules, generated stage IDs and revisions stay out of state. This lookup never modifies a definition or queues a release. Use `azuredevops_release_folder` to manage the folder.
