---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_resource_authorization"
description: |-
  Manages authorization of resources within Azure DevOps organization.
---

# azuredevops_resource_authorization

Manages pipeline access to service connections, agent queues and variable groups.

~> **Deprecated** Use `azuredevops_pipeline_authorization` for new configurations.

## Example Usage

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
  description        = "Managed by Terraform"
}

resource "azuredevops_serviceendpoint_bitbucket" "example" {
  project_id            = azuredevops_project.example.id
  username              = "username"
  password              = "password"
  service_endpoint_name = "example-bitbucket"
  description           = "Managed by Terraform"
}

resource "azuredevops_resource_authorization" "example" {
  project_id  = azuredevops_project.example.id
  resource_id = azuredevops_serviceendpoint_bitbucket.example.id
  authorized  = true
}
```

## Argument Reference

The following arguments are supported:

Changing `project_id`, `resource_id`, `type` or `definition_id` replaces the authorization so Terraform can revoke the previous grant. Changing only `authorized` updates access in place.

* `authorized` - (Required) Set to `true` to grant access or `false` to revoke it.

* `project_id` - (Required) The project ID or project name.

* `resource_id` - (Required) The ID of the resource to authorize.

---

* `definition_id` - (Optional) The ID of the build definition to authorize. Omit it to manage access for all pipelines in the project.

* `type` - (Optional) The type of the resource to authorize. Possible values: `endpoint`, `queue`, `variablegroup`. Defaults to value: `endpoint`.

## Attributes Reference

No attributes are exported

## Timeouts

The `create`, `update` and `delete` timeouts each default to 2 minutes. When granting access, the provider waits for Azure DevOps to return the requested authorization. A later refresh will detect if someone has removed the grant.

## Relevant Links

- [Azure DevOps Service REST API 7.0 - Authorize Definition Resource](https://docs.microsoft.com/en-us/rest/api/azure/devops/build/resources/authorize%20definition%20resources?view=azure-devops-rest-7.0)
