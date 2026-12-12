---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_serviceendpoint_octopusdeploy"
description: |-
  Manages an Octopus Deploy service endpoint within Azure DevOps organization.
---

# azuredevops_serviceendpoint_octopusdeploy

Manages an Octopus Deploy service endpoint within Azure DevOps. Using this service endpoint requires you to install [Octopus Deploy](https://marketplace.visualstudio.com/items?itemName=octopusdeploy.octopus-deploy-build-release-tasks).

## Example Usage

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
  description        = "Managed by Terraform"
}

resource "azuredevops_serviceendpoint_octopusdeploy" "example" {
  project_id            = azuredevops_project.example.id
  url                   = "https://octopus.com"
  api_key               = "000000000000000000000000000000000000"
  service_endpoint_name = "Example Octopus Deploy"
  description           = "Managed by Terraform"
}
```

## Argument Reference

The following arguments are supported:

* `project_id` - (Required) The ID of the project.

* `service_endpoint_name` - (Required) The Service Endpoint name.

* `url` - (Required) Octopus Server url.

* `api_key` - (Required) API key to connect to Octopus Deploy.

---

* `ignore_ssl_error` - (Optional) Whether to ignore SSL errors when connecting to the Octopus server from the agent. Default to `false`.

* `description` - (Optional) The Service Endpoint description. Defaults to `Managed by Terraform`.

## Attributes Reference

The following attributes are exported:

* `id` - The ID of the service endpoint.
* `project_id` - The ID of the project.
* `service_endpoint_name` - The Service Endpoint name.

## Relevant Links

- [Azure DevOps Service REST API 7.0 - Agent Pools](https://docs.microsoft.com/en-us/rest/api/azure/devops/serviceendpoint/endpoints?view=azure-devops-rest-7.0)

## Timeouts

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 2 minutes) Used when creating the Octopus Deploy Service Endpoint.
* `read` - (Defaults to 1 minute) Used when retrieving the Octopus Deploy Service Endpoint.
* `update` - (Defaults to 2 minutes) Used when updating the Octopus Deploy Service Endpoint.
* `delete` - (Defaults to 2 minutes) Used when deleting the Octopus Deploy Service Endpoint.

## Import

Azure DevOps Octopus Deploy Service Endpoint can be imported using **projectID/serviceEndpointID** or **projectName/serviceEndpointID**

```sh
terraform import azuredevops_serviceendpoint_octopusdeploy.example 00000000-0000-0000-0000-000000000000/00000000-0000-0000-0000-000000000000
```

## Write-only secret inputs

This fork supports Terraform 1.11+ write-only alternatives: `api_key_wo`.

For each `_wo` input, configure its positive `_wo_version` revision and increment
it when rotating the secret. A required legacy secret can instead be supplied
through its write-only alternative; do not set both. Write-only values are not
exported as state attributes. Use ephemeral input variables to keep the input
value out of saved plans. See the [complete guide](https://github.com/PAKalucki/terraform-provider-azuredevops/blob/main/docs/write-only-secrets.md)
for variable collections, JSON credential maps, migration and examples.
