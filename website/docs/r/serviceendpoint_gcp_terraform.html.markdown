---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_serviceendpoint_gcp_terraform"
description: |-
  Manages a GCP for Terraform service endpoint within Azure DevOps organization.
---

# azuredevops_serviceendpoint_gcp_terraform

Manages a GCP for Terraform service endpoint for Terraform within Azure DevOps. Using this service endpoint requires you to first install the [Azure Terraform Extension for Azure DevOps from Microsoft DevLabs](https://marketplace.visualstudio.com/items?itemName=ms-devlabs.custom-terraform-tasks).

## Example Usage

```hcl
variable "service_account_key_json" {
  type      = string
  sensitive = true
}

locals {
  service_account = jsondecode(var.service_account_key_json)
}

resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
  description        = "Managed by Terraform"
}

resource "azuredevops_serviceendpoint_gcp_terraform" "example" {
  project_id            = azuredevops_project.example.id
  token_uri             = local.service_account.token_uri
  client_email          = local.service_account.client_email
  private_key           = local.service_account.private_key
  service_endpoint_name = "Example GCP Terraform extension"
  gcp_project_id        = local.service_account.project_id
  description           = "Managed by Terraform"
}
```

## Argument Reference

The following arguments are supported:

* `project_id` - (Required) The ID of the project.

* `service_endpoint_name` - (Required) The Service Endpoint name.

* `private_key` - (Required) The PEM string in the service account JSON file's `private_key` field. Pass only this field. The provider escapes line breaks for the [Terraform task's JSON credential file](https://github.com/microsoft/azure-pipelines-terraform/blob/main/Tasks/TerraformTask/TerraformTaskV5/src/gcp-terraform-command-handler.ts).

* `token_uri` - (Required) The token uri field in the JSON key file for creating the JSON Web Token.

* `gcp_project_id` - (Required) GCP project associated with the Service Connection.

---

* `client_email` - (Optional) The client email field in the JSON key file for creating the JSON Web Token.
 
* `scope` - (Optional) Scope to be provided.

* `description` - (Optional) The Service Endpoint description. Defaults to `Managed by Terraform`.

## Attributes Reference

The following attributes are exported:

* `id` - The ID of the service endpoint.
* `project_id` - The ID of the project.
* `service_endpoint_name` - The Service Endpoint name.

## Relevant Links
- [Azure DevOps Service REST API 7.1 - Service Endpoints](https://docs.microsoft.com/en-us/rest/api/azure/devops/serviceendpoint/endpoints?view=azure-devops-rest-7.1)

## Timeouts

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 2 minutes) Used when creating the GCP for Terraform Service Endpoint.
* `read` - (Defaults to 1 minute) Used when retrieving the GCP for Terraform Service Endpoint.
* `update` - (Defaults to 2 minutes) Used when updating the GCP for Terraform Service Endpoint.
* `delete` - (Defaults to 2 minutes) Used when deleting the GCP for Terraform Service Endpoint.

## Import
Azure DevOps GCP for Terraform Service Endpoint can be imported using **projectID/serviceEndpointID** or **projectName/serviceEndpointID**

```sh
 terraform import azuredevops_serviceendpoint_gcp_terraform.example 00000000-0000-0000-0000-000000000000/00000000-0000-0000-0000-000000000000
```

## Write-only secret inputs

This fork supports Terraform 1.11+ write-only alternatives: `private_key_wo`.

For each `_wo` input, configure its positive `_wo_version` revision and increment
it when rotating the secret. A required legacy secret can instead be supplied
through its write-only alternative; do not set both. Write-only values are not
exported as state attributes. Use ephemeral input variables to keep the input
value out of saved plans. See the [complete guide](https://github.com/PAKalucki/terraform-provider-azuredevops/blob/main/docs/write-only-secrets.md)
for variable collections, JSON credential maps, migration and examples.
