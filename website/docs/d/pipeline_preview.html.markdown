---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_pipeline_preview"
description: |-
  Checks whether Azure Pipelines can expand an existing YAML pipeline at a branch or tag.
---

# Data Source: azuredevops_pipeline_preview

Use the [Preview API](https://learn.microsoft.com/en-us/rest/api/azure/devops/pipelines/preview/preview?view=azure-devops-rest-7.1) to check template expansion against a specific Git ref without queuing a run. A successful preview does not guarantee that agents, permissions or runtime resources will be available during execution.

## Example Usage

```hcl
variable "project_id" { type = string }
variable "pipeline_id" { type = number }

data "azuredevops_pipeline_preview" "release" {
  project_id  = var.project_id
  pipeline_id = var.pipeline_id
  ref_name    = "refs/heads/release/stable"
}
```

## Argument Reference

* `project_id` (required) is the project GUID.
* `pipeline_id` (required) is the positive numeric ID of an existing YAML pipeline. A paused pipeline supports preview. Azure DevOps rejects disabled definitions.
* `ref_name` (required) is a fully qualified `refs/heads/` or `refs/tags/` ref for the pipeline's `self` repository.

The caller needs access to the pipeline and its repositories. The data source relies on pipeline defaults and accepts no YAML overrides, variables or template parameter values.

## Attributes Reference

* `valid` is `true` when Azure DevOps returns nonempty expanded YAML. A failed preview produces a Terraform error. The provider discards the expanded YAML and omits raw service error text from diagnostics.
* `id` combines the project ID, pipeline ID and full ref.
