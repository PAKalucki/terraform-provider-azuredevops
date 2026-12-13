---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_release_folder"
description: |-
  Manages a folder for classic release definitions in Azure DevOps.
---

# azuredevops_release_folder

Release folders and build folders occupy separate namespaces. Create parents first. Referencing the parent's `path` lets Terraform order the operations.

## Example Usage

```hcl
variable "project_id" { type = string }

resource "azuredevops_release_folder" "delivery" {
  project_id  = var.project_id
  path        = "/Delivery"
  description = "Classic releases"
}

resource "azuredevops_release_folder" "stable" {
  project_id = var.project_id
  path       = "${azuredevops_release_folder.delivery.path}/Stable"
}
```

## Argument Reference

* `project_id` (required) is the project GUID. Changing projects replaces the resource.
* `path` (required) is the full folder path. Use forward slashes or escaped backslashes. Terraform normalizes separators to backslashes. The root and relative components such as `..` are invalid.
* `description` (optional) defaults to an empty string.
* `delete_if_empty` (optional) defaults to `false`. Terraform leaves the folder in Azure DevOps when the resource is removed. To enable deletion, apply `delete_if_empty = true` before removing the resource.

## Renaming and removal

An empty folder can be renamed within its current parent. The hosted [Update Folder API](https://learn.microsoft.com/en-us/rest/api/azure/devops/release/folders/update?view=azure-devops-rest-7.1) rejected moves between parents during testing. Create a separate destination and migrate consumers before retiring the original folder.

[Delete Folder](https://learn.microsoft.com/en-us/rest/api/azure/devops/release/folders/delete?view=azure-devops-rest-7.1) also deletes contained definitions. The provider refuses to rename or delete when it finds a child folder or a release definition, or cannot complete the checks. The checks and deletion are separate requests. Enable deletion only with full visibility of the folder contents and prevent concurrent writers during cleanup.

## Attributes Reference

* `id` combines the project GUID and slash-separated path. Renaming changes this ID.
* `path` is the normalized path to pass to tooling that resolves release folder permissions. If using `azuredevops_security_permissions`, supply a verified ReleaseManagement namespace ID and token for that project and path. A path alone is insufficient as a permission token. See [the token resolution issue](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/67).

## Import

Use the project GUID followed by the full folder path. Imported folders default to retention.

```shell
terraform import azuredevops_release_folder.stable 00000000-0000-0000-0000-000000000001/Delivery/Stable
```
