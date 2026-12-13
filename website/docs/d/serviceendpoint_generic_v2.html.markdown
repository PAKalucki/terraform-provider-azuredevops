---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_serviceendpoint_generic_v2"
description: |-
  Gets information about a Generic Service Endpoint (v2) within Azure DevOps.
---

# Data Source: azuredevops_serviceendpoint_generic_v2

Use this data source to access information about an existing Generic Service Endpoint (v2) within Azure DevOps.

## Example Usage

```hcl
variable "project_id" {
  type = string
}

# Get service endpoint by ID
data "azuredevops_serviceendpoint_generic_v2" "by_id" {
  project_id = var.project_id
  id         = "00000000-0000-0000-0000-000000000000"
}

# Get service endpoint by name
data "azuredevops_serviceendpoint_generic_v2" "by_name" {
  project_id = var.project_id
  name       = "Example Generic Service Endpoint"
}
```

## Argument Reference

The following arguments are supported:

* `project_id` - (Required) The ID of the project to which the service endpoint belongs.
* `id` - (Optional) The ID of the service endpoint to retrieve. Specify exactly one of `id` or `name`.
* `name` - (Optional) The exact name of the service endpoint to retrieve. Use `id` if multiple endpoints have this name. Specify exactly one of `id` or `name`.

## Attributes Reference

In addition to the arguments listed above, the following attributes are exported:

* `shared_project_ids` - The list of project IDs where the service endpoint is shared.
* `id` - The ID of the service endpoint.
* `type` - The type of the service endpoint.
* `description` - The description of the service endpoint.
* `server_url` - The URL of the server associated with the service endpoint.
* `authorization_scheme` - The authorization type of the service endpoint.
* `authorization_parameters` - The authorization parameters returned by the service. These values enter Terraform state and may contain sensitive data. Protect access to state and avoid printing the map.
* `data` - Additional data of the service endpoint.
