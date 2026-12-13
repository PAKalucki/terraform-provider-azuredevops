---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_pipeline_authorization"
description: |-
  Manages Pipeline Authorizations within Azure DevOps Project.
---

# azuredevops_pipeline_authorization

Manage which pipelines can use a protected resource. To let a group create pipelines, set `CreateBuildDefinition` on the relevant folder with `azuredevops_build_folder_permissions`.

~> **Note** This resource is a replacement for `azuredevops_resource_authorization`.  Pipeline authorizations managed by `azuredevops_resource_authorization` can also be managed by this resource.

~> **Note** If both "All Pipeline Authorization" and "Custom Pipeline Authorization" are configured, "All Pipeline Authorization" has higher priority.

If Azure DevOps reports a missing resource or insufficient administrator permissions, check the project, resource ID and the Terraform identity's permission to manage pipeline access to that resource. The provider returns the API error without changing role assignments.

## Example Usage

### Authorization for all pipelines

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
  description        = "Managed by Terraform"
}

resource "azuredevops_agent_pool" "example" {
  name           = "Example Pool"
  auto_provision = false
  auto_update    = false
}

resource "azuredevops_agent_queue" "example" {
  project_id    = azuredevops_project.example.id
  agent_pool_id = azuredevops_agent_pool.example.id
}

resource "azuredevops_pipeline_authorization" "example" {
  project_id  = azuredevops_project.example.id
  resource_id = azuredevops_agent_queue.example.id
  type        = "queue"
}
```

### Authorization for specific pipeline

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
  description        = "Managed by Terraform"
}

resource "azuredevops_agent_pool" "example" {
  name           = "Example Pool"
  auto_provision = false
  auto_update    = false
}

resource "azuredevops_agent_queue" "example" {
  project_id    = azuredevops_project.example.id
  agent_pool_id = azuredevops_agent_pool.example.id
}

data "azuredevops_git_repository" "example" {
  project_id = azuredevops_project.example.id
  name       = "Example Project"
}

resource "azuredevops_build_definition" "example" {
  project_id = azuredevops_project.example.id
  name       = "Example Pipeline"

  repository {
    repo_type = "TfsGit"
    repo_id   = data.azuredevops_git_repository.example.id
    yml_path  = "azure-pipelines.yml"
  }
}

resource "azuredevops_pipeline_authorization" "example" {
  project_id  = azuredevops_project.example.id
  resource_id = azuredevops_agent_queue.example.id
  type        = "queue"
  pipeline_id = azuredevops_build_definition.example.id
}
```

### Authorize a secure file

```hcl
resource "azuredevops_pipeline_authorization" "file" {
  project_id  = var.project_id
  type        = "securefile"
  resource_id = var.file_id
  pipeline_id = 42
}
```

Use the file GUID in the same project and omit `pipeline_project_id`. Omitting `pipeline_id` grants access to **all pipelines** in that project. Prefer a single pipeline. Destroy revokes only the configured grant. File contents, uploads, replacement and file deletion remain outside this resource.

Import a grant with `PROJECT_GUID/securefile/FILE_GUID;pipeline_id=42` or use `PROJECT_GUID/securefile/FILE_GUID` for an all-pipelines grant. Quote the full ID in your shell.

## Argument Reference

The following arguments are supported:

* `project_id` - (Required) The  ID of the project. Changing this forces a new resource to be created

* `resource_id` - (Required) The ID of the resource to authorize. Changing this forces a new resource to be created

* `type` - (Required) The type of the resource to authorize. Possible values are: `endpoint`, `queue`, `variablegroup`, `securefile`, `environment`, `repository`. Changing this forces a new resource to be created

~> **Note** `repository` is for AzureDevOps repository. To authorize repository other than 
    Azure DevOps like GitHub you need to use service connection(`endpoint`)  to connect and authorize.      
    Typical process for connecting to GitHub:    
    **Pipeline  <-----> Service Connection(`endpoint`) <-----> GitHub Repository**

---

* `pipeline_id` - (Optional) The ID of the pipeline. If not configured, all pipelines will be authorized. Changing this forces a new resource to be created.

* `pipeline_project_id` - (Optional) The ID of the project where the pipeline exists. Defaults to `project_id` if not specified. Changing this forces a new resource to be created

## Attributes Reference

No attributes are exported

## Timeouts

Within one provider process, changes to the same resource run one at a time. The timeout covers waiting for earlier changes, retrying transient `TF400898` errors and, on creation, waiting for Azure DevOps to return the requested grant. Once Azure DevOps accepts the write, the provider uses read requests to confirm it.

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 2 minutes) Used when creating the Pipeline Authorization.
* `read` - (Defaults to 1 minute) Used when retrieving the Pipeline Authorization.
* `update` - (Defaults to 2 minutes) Used when updating the Pipeline Authorization.
* `delete` - (Defaults to 2 minutes) Used when deleting the Pipeline Authorization.

## Relevant Links

- [Azure DevOps Service REST API 7.1 - Pipeline Permissions](https://learn.microsoft.com/en-us/rest/api/azure/devops/approvalsandchecks/pipeline-permissions?view=azure-devops-rest-7.1)
 
