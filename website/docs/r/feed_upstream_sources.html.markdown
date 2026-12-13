---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_feed_upstream_sources"
description: |-
  Manages the ordered list of upstream sources for an Azure Artifacts feed.
---

# azuredevops_feed_upstream_sources

Use one resource per feed. Azure Artifacts searches sources in the order shown. Adding the resource replaces the full list, including any sources omitted from the configuration. Import an existing list before applying changes to review which sources Terraform will remove.

The example checks an internal feed view first and then NuGet.org. The caller needs access to the upstream view. See [setting up upstream sources](https://learn.microsoft.com/en-us/azure/devops/artifacts/how-to/set-up-upstream-sources?view=azure-devops).

## Example Usage

```hcl
variable "project_id" { type = string }
variable "feed_id" { type = string }
variable "collection_id" { type = string }
variable "shared_project_id" { type = string }
variable "shared_feed_id" { type = string }
variable "shared_view_id" { type = string }

resource "azuredevops_feed_upstream_sources" "packages" {
  project_id = var.project_id
  feed_id    = var.feed_id

  source {
    name          = "Shared packages"
    type          = "internal"
    protocol      = "nuget"
    collection_id = var.collection_id
    project_id    = var.shared_project_id
    feed_id       = var.shared_feed_id
    view_id       = var.shared_view_id
  }

  source {
    name     = "NuGet"
    type     = "public"
    protocol = "nuget"
    location = "https://api.nuget.org/v3/index.json"
  }
}
```

## Argument Reference

* `feed_id` (required) is the target feed GUID.
* `project_id` (optional) identifies the target project. Omit it for an organization-scoped feed.
* `source` is an ordered, repeatable block. Configuring sources enables upstreams. Changing the project or feed leaves the previous list in place.
* `clear` defaults to `false`. To intentionally remove every source, set `clear = true` and remove all `source` blocks. Omitting both is invalid. Removing the resource from configuration leaves the feed and its upstream list intact.

Each `source` requires a unique `name`, the package `protocol` such as `nuget` or `npm` and a `type` of `public` or `internal`.

* Public sources require an HTTPS `location` without user info, query or fragment. Keep secrets out of the URL. If the source needs authentication, reference its service connection with both `service_endpoint_id` and `service_endpoint_project_id`.
* Internal sources require the source organization GUID in `collection_id`, the source `feed_id` and `view_id`. Supply the source `project_id` for a project-scoped feed. Azure DevOps constructs the internal location.

## Attributes Reference

* `source_ids` maps source names to Azure DevOps GUIDs. Reordering unchanged sources retains their identity.
* `id` is the feed GUID prefixed by the project GUID and a slash for project-scoped feeds.

## Import

```shell
terraform import azuredevops_feed_upstream_sources.packages 00000000-0000-0000-0000-000000000001/00000000-0000-0000-0000-000000000002
```

For an organization-scoped feed use the feed GUID alone. This resource uses [Update Feed](https://learn.microsoft.com/en-us/rest/api/azure/devops/artifacts/feed-management/update-feed?view=azure-devops-rest-7.1) and performs no package operations.
