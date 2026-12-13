---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_build_definition_permissions"
description: |-
  Manages permissions for a AzureDevOps Build Definition
---

# azuredevops_build_definition_permissions

Manages explicit permissions for a build definition.

Creating this resource writes to the access control entry for the selected definition and principal, even when that entry already exists. This also applies with `replace = false`. If the configured actions already match, Terraform can adopt them without changing the permission bits. Destroy clears the managed actions. Use import to read existing permissions without writing to Azure DevOps.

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

resource "azuredevops_git_repository" "example" {
  project_id = azuredevops_project.example.id
  name       = "Example Repository"
  initialization {
    init_type = "Clean"
  }
}

resource "azuredevops_build_definition" "example" {
  project_id = azuredevops_project.example.id
  name       = "Example Build Definition"
  path       = "\\ExampleFolder"

  ci_trigger {
    use_yaml = true
  }

  repository {
    repo_type   = "TfsGit"
    repo_id     = azuredevops_git_repository.example.id
    branch_name = azuredevops_git_repository.example.default_branch
    yml_path    = "azure-pipelines.yml"
  }
}

resource "azuredevops_build_definition_permissions" "example" {
  project_id = azuredevops_project.example.id
  principal  = data.azuredevops_group.example-readers.id

  build_definition_id = azuredevops_build_definition.example.id

  permissions = {
    ViewBuilds       = "Allow"
    EditBuildQuality = "Deny"
    DeleteBuilds     = "Deny"
    StopBuilds       = "Allow"
  }
}
```

## Argument Reference

The following arguments are supported:

* `project_id` - (Required) The ID of the project to assign the permissions.

* `principal` - (Required) The subject descriptor of a user, service identity or group. Use `data.azuredevops_group.example.descriptor` or `data.azuredevops_identity_group.example.subject_descriptor`. A group UUID or legacy identity descriptor cannot be used here.

* `build_definition_id` - (Required) The id of the build definition to assign the permissions.

* `permissions` - (Required) the permissions to assign. The following permissions are available.

    | Permission                               | Description                           |
    |------------------------------------------|---------------------------------------|
    | ViewBuilds                               | View builds                           |
    | EditBuildQuality                         | Edit build quality                    |
    | RetainIndefinitely                       | Retain indefinitely                   |
    | DeleteBuilds                             | Delete builds                         |
    | ManageBuildQualities                     | Manage build qualities                |
    | DestroyBuilds                            | Destroy builds                        |
    | UpdateBuildInformation                   | Update build information              |
    | QueueBuilds                              | Queue builds                          |
    | ManageBuildQueue                         | Manage build queue                    |
    | StopBuilds                               | Stop builds                           |
    | ViewBuildDefinition                      | View build pipeline                   |
    | EditBuildDefinition                      | Edit build pipeline                   |
    | DeleteBuildDefinition                    | Delete build pipeline                 |
    | OverrideBuildCheckInValidation           | Override check-in validation by build |
    | AdministerBuildPermissions               | Administer build permissions          |
    | CreateBuildDefinition                    | Create build pipeline                 |
    | EditPipelineQueueConfigurationPermission | Edit queue build configuration        |

---

* `replace` - (Optional) With the default `true`, the provider reads the current entry and writes it back with the configured actions updated. Other bits are preserved. Set to `false` to request server-side merge. Use `replace = true` and `NotSet` to clear an explicit permission.

## Relevant Links

* [Azure DevOps Service REST API 7.0 - Security](https://docs.microsoft.com/en-us/rest/api/azure/devops/security/?view=azure-devops-rest-7.0)

## Timeouts

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 10 minutes) Used when creating the Build Definition Permission.
* `read` - (Defaults to 5 minute) Used when retrieving the Build Definition Permission.
* `update` - (Defaults to 10 minutes) Used when updating the Build Definition Permission.
* `delete` - (Defaults to 10 minutes) Used when deleting the Build Definition Permission.

## Import

Import an existing entry with `<project UUID>/<build definition ID>/<principal subject descriptor>`. The provider looks up the definition's folder automatically.

```sh
terraform import azuredevops_build_definition_permissions.example '00000000-0000-0000-0000-000000000001/42/vssgp.EXAMPLE'
```

Import reads the principal's recognized explicit `Allow` and `Deny` actions and sets `replace` to its default of `true`. Inherited permissions and unknown bits stay outside Terraform management. An entry with no recognized explicit actions cannot be imported. Review the imported actions before applying changes or destroying the resource.

## Legacy PAT scopes (deprecated)

- **Project & Team**: vso.security_manage - Grants the ability to read, write, and manage security permissions.
