---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_serviceendpoint_azure_service_bus"
description: |-
  Manages a Azure Service Bus service endpoint within Azure DevOps organization.
---

# azuredevops_serviceendpoint_azure_service_bus

Manages an Azure Service Bus service endpoint within Azure DevOps.

## Example Usage

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
  description        = "Managed by Terraform"
}

resource "azuredevops_serviceendpoint_azure_service_bus" "example" {
  project_id            = azuredevops_project.example.id
  service_endpoint_name = "Example Azure Service Bus"
  queue_name            = "queue"
  connection_string     = "connection string"
  description           = "Managed by Terraform"
}
```

## Argument Reference

The following arguments are supported:

* `project_id` - (Required) The ID of the project.

* `service_endpoint_name` - (Required) The Service Endpoint name.

* `queue_name` - (Required) The Azure Service Bus Queue Name.

* `connection_string` - (Required) The  Azure Service Bus Connection string.

---

* `description` - (Optional) The Service Endpoint description. Defaults to `Managed by Terraform`.

## Attributes Reference

The following attributes are exported:

* `id` - The ID of the service endpoint.

* `project_id` - The ID of the project.

* `service_endpoint_name` - The Service Endpoint name.

## Relevant Links

- [Azure DevOps Service REST API 7.0 - Endpoints](https://docs.microsoft.com/en-us/rest/api/azure/devops/serviceendpoint/endpoints?view=azure-devops-rest-7.0)

## Timeouts

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 2 minutes) Used when creating the Service Bus Service Endpoint.
* `read` - (Defaults to 1 minute) Used when retrieving the Service Bus Service Endpoint.
* `update` - (Defaults to 2 minutes) Used when updating the Service Bus Service Endpoint.
* `delete` - (Defaults to 2 minutes) Used when deleting the Service Bus Service Endpoint.

## Import

Azure DevOps Azure Service Bus Service Endpoint can be imported using **projectID/serviceEndpointID** or **projectName/serviceEndpointID**

```sh
terraform import azuredevops_serviceendpoint_azure_service_bus.example 00000000-0000-0000-0000-000000000000/00000000-0000-0000-0000-000000000000
```

## Write-only secret inputs

This fork supports Terraform 1.11+ write-only alternatives: `connection_string_wo`.

For each `_wo` input, configure its positive `_wo_version` revision and increment
it when rotating the secret. A required legacy secret can instead be supplied
through its write-only alternative; do not set both. Write-only values are not
exported as state attributes. Use ephemeral input variables to keep the input
value out of saved plans. See the [complete guide](https://github.com/PAKalucki/terraform-provider-azuredevops/blob/main/docs/write-only-secrets.md)
for variable collections, JSON credential maps, migration and examples.
