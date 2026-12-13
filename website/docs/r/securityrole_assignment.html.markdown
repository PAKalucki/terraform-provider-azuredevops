---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_securityrole_assignment"
description: |-
  Manages assignment of security roles to various resources within Azure DevOps organization.
---

# azuredevops_securityrole_assignment

Manages assignment of security roles to various resources within Azure DevOps organization.

## Example Usage

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
  description        = "Managed by Terraform"
}

resource "azuredevops_environment" "example" {
  project_id  = azuredevops_project.example.id
  name        = "Example Environment"
  description = "Example pipeline deployment environment"
}

resource "azuredevops_group" "example" {
  scope        = azuredevops_project.example.id
  display_name = "Example group"
  description  = "Description of example group"
}

resource "azuredevops_securityrole_assignment" "example" {
  scope       = "distributedtask.environmentreferencerole"
  resource_id = format("%s_%s", azuredevops_project.example.id, azuredevops_environment.example.id)
  identity_id = azuredevops_group.example.group_id
  role_name   = "Administrator"
}
```

### Role scopes

Use the identity storage GUID, including on import. The provider tracks direct assignments. An inherited role remaining after removal does not satisfy a direct assignment. Changing the scope replaces the assignment.

| Object | Scope | Resource ID |
| --- | --- | --- |
| All project service connections | `distributedtask.project.serviceendpointrole` | Project GUID |
| One service connection | `distributedtask.serviceendpointrole` | `PROJECT_GUID_ENDPOINT_GUID` |
| One environment | `distributedtask.environmentreferencerole` | `PROJECT_GUID_ENVIRONMENT_NUMBER` |
| One organization agent pool | `distributedtask.agentpoolrole` | Numeric pool ID |
| Project queues | `distributedtask.agentqueuerole` | Project GUID for project-level defaults |

For composite IDs, join the two components with one underscore. Choose a role offered by the service at that scope. For example, grant `Reader` for inspection or `User` for use where supported. The project connection scope also offers `Creator`. Organization-wide service connection grants are unverified and unsupported. Pipeline access uses `azuredevops_pipeline_authorization`. Use an ACL resource for individual permission bits only where a documented namespace and token exist.

## Argument Reference

The following arguments are supported:

* `scope` - (Required) The scope in which this assignment should exist.

* `resource_id` - (Required) The ID of the resource on which the role is to be assigned. Changing this forces a new resource to be created.

* `identity_id` - (Required) The internal identity ID (storage key) of the identity to authorize.

* `role_name` - (Required) Name of the role to assign.

## Attributes Reference

In addition to all arguments above, the following attributes are exported:

* `id` - The ID of the Security Role Assignment, in the format `scope/resource_id/identity_id`.

## Timeouts

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 10 minutes) Used when creating the Security Role Assignment.
* `read` - (Defaults to 5 minute) Used when retrieving the Security Role Assignment.
* `update` - (Defaults to 10 minutes) Used when updating the Security Role Assignment.
* `delete` - (Defaults to 10 minutes) Used when deleting the Security Role Assignment.

## Import

Azure DevOps Security Role Assignments can be imported using the composite ID `scope/resource_id/identity_id`, e.g.

```sh
terraform import azuredevops_securityrole_assignment.example distributedtask.environmentreferencerole/projectId_environmentId/00000000-0000-0000-0000-000000000000
```

## Relevant Links

- [Azure DevOps Service REST API 7.0 - Authorize Definition Resource](https://learn.microsoft.com/en-us/rest/api/azure/devops/securityroles/roleassignments/set-role-assignments?view=azure-devops-rest-7.0&tabs=HTTP)
