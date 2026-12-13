---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_project_pipeline_retention_settings"
description: |-
  Manages project-wide pipeline retention in Azure DevOps Services.
---

# azuredevops_project_pipeline_retention_settings

Manage one retention policy per project. Import the project first to review effective settings before changing them. Omitted values remain under service or administrator control. Removing the resource from Terraform keeps the current settings.

## Example Usage

```hcl
variable "project_id" {
  type = string
}

resource "azuredevops_project_pipeline_retention_settings" "example" {
  project_id                       = var.project_id
  purge_runs                       = 90
  purge_artifacts                  = 30
  purge_pull_request_runs          = 10
  retain_runs_per_protected_branch = 3
}
```

## Argument Reference

* `project_id` (required) is the project GUID.
* `purge_runs` (optional) is the number of days to retain runs.
* `purge_artifacts` (optional) is the number of days to retain artifacts. It cannot exceed `purge_runs`. Configure both when lowering run retention below the current artifact retention.
* `purge_pull_request_runs` (optional) is the number of days to retain pull request runs.
* `retain_runs_per_protected_branch` (optional) is the minimum number of recent runs to keep for each protected branch. Zero is explicit.

Azure DevOps supplies the current bounds for each setting. The provider checks them before sending a change. Only configured values that differ from the service are patched. Shorter retention periods can permanently remove builds or artifacts. Restoring an earlier value cannot recover purged data.

## Attributes Reference

`id` is the project GUID. The four settings expose their current effective values, including settings omitted in configuration.

## Import

```sh
terraform import azuredevops_project_pipeline_retention_settings.example 00000000-0000-0000-0000-000000000001
```

See the [Azure DevOps retention API](https://learn.microsoft.com/en-us/rest/api/azure/devops/build/retention/update?view=azure-devops-rest-7.1).
