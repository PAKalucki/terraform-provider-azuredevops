---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_serviceendpoint_project_permissions"
description: |-
  Shares an existing service connection with other Azure DevOps projects.
---

# azuredevops_serviceendpoint_project_permissions

Manages project shares of an existing service connection, addressing upstream
[issue #1031](https://github.com/microsoft/terraform-provider-azuredevops/issues/1031).
Removing a reference unshares only that target project. Destroying this resource
unshares its managed targets; it does not delete the owning service connection,
backing identity, or shares managed elsewhere.

## Example Usage

```hcl
resource "azuredevops_serviceendpoint_project_permissions" "example" {
  project_id         = azuredevops_project.owner.id
  serviceendpoint_id = azuredevops_serviceendpoint_generic.example.id

  project_reference {
    project_id            = azuredevops_project.target.id
    service_endpoint_name = "Shared connection"
    description           = "Connection shared from the owning project"
  }
}
```

## Argument Reference

* `project_id` - (Required) UUID of the project that owns the connection. Changing this forces a new resource. Supply the actual owning project, not another target project.
* `serviceendpoint_id` - (Required) UUID of the existing connection. Changing this forces a new resource.
* `project_reference` - (Required) One or more target project blocks. Each project must be unique and must differ from the owning project.

Each `project_reference` supports:

* `project_id` - (Required) UUID of a target project in the same organization.
* `service_endpoint_name` - (Optional) Name in the target project. Initially defaults to the owning connection's name.
* `description` - (Optional) Description in the target project. Initially defaults to the owning connection's description.

The caller needs permission to manage/share the connection and access the target
projects. Sharing is not pipeline authorization; manage pipeline permissions
separately. Do not have multiple resources own the same endpoint/project pair,
or also manage these targets through `generic_v2.shared_project_ids`.

## Import

Import adopts all current non-owner references. Review the resulting plan and
configuration before removing references:

```sh
terraform import azuredevops_serviceendpoint_project_permissions.example ownerProjectID/serviceEndpointID
```

The resource ID is `ownerProjectID/serviceEndpointID`. API permission errors are
reported instead of being treated as an absent endpoint. Unsharing explicitly
uses `deep=false`.
