---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_feed_packages"
description: |-
  List package and version metadata from a single Azure Artifacts feed.
---

# Data Source: azuredevops_feed_packages

List package and version metadata from a single Azure Artifacts feed.

## Example Usage

```hcl
data "azuredevops_feed_packages" "example" {
  project_id  = var.project_id
  feed_id     = var.feed_id
  protocol    = "NuGet"
  name        = "Example"
  latest_only = true
}
```

## Argument Reference

* `feed_id` (required) is the feed GUID. Include `project_id` for a project-scoped feed. Omit it for an organization-scoped feed.
* `protocol` and `name` are optional case-insensitive exact filters. The same package name can exist in several protocols.
* `latest_only` defaults to `false`. Set it to `true` to keep only versions marked latest by Azure Artifacts. A package without that flag has an empty version list. Protocol-specific listing and release defaults still apply.

## Attributes Reference

`packages` is a list of `id`, `name`, `protocol` and `versions`. Each version exposes `id`, `version` and `is_latest`. Results sort by protocol, name and ID. Versions sort lexically by version and ID. Use `is_latest` for selection. Empty results return an empty list. This [feed query](https://learn.microsoft.com/en-us/rest/api/azure/devops/artifacts/artifact-details/get-packages?view=azure-devops-rest-7.1) excludes deleted versions and does not download binaries or list pipeline build artifacts.
