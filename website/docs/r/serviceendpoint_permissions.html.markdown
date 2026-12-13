---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_serviceendpoint_permissions"
description: |-
  Manages permissions for a AzureDevOps Service Endpoint
---

# azuredevops_serviceendpoint_permissions

Manages permissions for a Service Endpoint

## Permission levels

Permission for Service Endpoints within Azure DevOps can be applied on two different levels.
Those levels are reflected by specifying (or omitting) values for the arguments `project_id` and `serviceendpoint_id`.

## Example Usage

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  work_item_template = "Agile"
  version_control    = "Git"
  visibility         = "private"
  description        = "Managed by Terraform"
}

data "azuredevops_group" "example-readers" {
  project_id = azuredevops_project.example.id
  name       = "Readers"
}

resource "azuredevops_serviceendpoint_permissions" "example-root-permissions" {
  project_id = azuredevops_project.example.id
  principal  = data.azuredevops_group.example-readers.id
  permissions = {
    Use               = "allow"
    Administer        = "allow"
    Create            = "allow"
    ViewAuthorization = "allow"
    ViewEndpoint      = "allow"
  }
}

resource "azuredevops_serviceendpoint_dockerregistry" "example" {
  project_id            = azuredevops_project.example.id
  service_endpoint_name = "Example Docker Hub"
  docker_username       = "username"
  docker_email          = "email@example.com"
  docker_password       = "password"
  registry_type         = "DockerHub"
}

resource "azuredevops_serviceendpoint_permissions" "example-permissions" {
  project_id         = azuredevops_project.example.id
  principal          = data.azuredevops_group.example-readers.id
  serviceendpoint_id = azuredevops_serviceendpoint_dockerregistry.example.id
  permissions = {
    Use               = "allow"
    Administer        = "deny"
    Create            = "deny"
    ViewAuthorization = "allow"
    ViewEndpoint      = "allow"
  }
}
```

## Argument Reference

The following arguments are supported:

* `project_id` - (Required) The ID of the project.

* `principal` - (Required) The subject descriptor of a user, service identity or group. Use `data.azuredevops_group.example.descriptor` or `data.azuredevops_identity_group.example.subject_descriptor`. A group UUID or legacy identity descriptor cannot be used here.

* `permissions` - (Required) Map of actions to `Allow`, `Deny` or `NotSet`. Values are case-insensitive. Removing an action from a previously applied map clears its explicit permission, allowing inheritance. Other actions and principals are preserved.

    | Permission        | Description                         |
    |-------------------|-------------------------------------|
    | Use               | Use service endpoint                |
    | Administer        | Full control over service endpoints |
    | Create            | Create service endpoints            |
    | ViewAuthorization | View authorizations                 |
    | ViewEndpoint      | View service endpoint properties    |

---

* `serviceendpoint_id` - (Optional) The id of the service endpoint to assign the permissions.

* `replace` - (Optional) With the default `true`, the provider updates the configured actions in the existing entry. Set to `false` to request server-side merge. Removing actions requires writing the updated entry in either mode because a merge cannot clear bits.

## Relevant Links

* [Azure DevOps Service REST API 7.0 - Security](https://docs.microsoft.com/en-us/rest/api/azure/devops/security/?view=azure-devops-rest-7.0)

## Timeouts

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 2 minutes) Used when creating the Service Endpoint Permissions.
* `read` - (Defaults to 1 minute) Used when retrieving the Service Endpoint Permissions.
* `update` - (Defaults to 2 minutes) Used when updating the Service Endpoint Permissions.
* `delete` - (Defaults to 2 minutes) Used when deleting the Service Endpoint Permissions.

## Import

The resource does not support import.

## Legacy PAT scopes (deprecated)

- **Project & Team**: vso.security_manage - Grants the ability to read, write, and manage security permissions.
