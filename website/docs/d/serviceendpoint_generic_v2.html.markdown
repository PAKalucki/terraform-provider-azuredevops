---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_serviceendpoint_generic_v2"
description: |-
  Reads public metadata for an Azure DevOps service connection.
---

# Data Source: azuredevops_serviceendpoint_generic_v2

Look up service connection metadata by ID or exact name. For extension endpoints, specify `expected_type` to avoid treating a different kind of connection as the intended endpoint. The lookup never exports the raw authorization or extension maps.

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
  project_id    = var.project_id
  name          = "Example Generic Service Endpoint"
  expected_type = "generic"
}

data "azuredevops_serviceendpoint_generic_v2" "platform" {
  project_id    = var.project_id
  name          = "JFrog Platform"
  expected_type = "jfrogPlatformService"
}
```

## Argument Reference

The following arguments are supported:

* `project_id` - (Required) The ID of the project to which the service endpoint belongs.
* `id` - (Optional) The ID of the service endpoint to retrieve. Specify exactly one of `id` or `name`.
* `name` - (Optional) The exact name of the service endpoint to retrieve. Use `id` if multiple endpoints have this name. Specify exactly one of `id` or `name`.
* `expected_type` - (Optional) Fail if the returned endpoint type differs, ignoring case. Supported examples include `generic`, `jfrogArtifactoryService`, `jfrogDistributionService`, `jfrogPlatformService` and `jfrogXrayService`. An ambiguous name still requires an ID.

## Attributes Reference

In addition to the arguments listed above, the following attributes are exported:

* `shared_project_ids` - The list of project IDs where the service endpoint is shared.
* `id` - The ID of the service endpoint.
* `type` - The type of the service endpoint.
* `description` - The description of the service endpoint.
* `server_url` - The HTTP or HTTPS URL with user information, query and fragment removed. Other schemes and malformed URLs produce an empty string. Keep endpoint names, descriptions and URL paths free of secrets.
* `authorization_scheme` - The authorization type of the service endpoint.
* `authorization_parameters` - Only UUID values for `tenantid`, `serviceprincipalid` and `clientid` are retained.
* `data` - Only UUID values for `subscriptionId`, `appObjectId` and `spnObjectId`, the creation modes `Manual` and `Automatic`, and recognized Azure cloud names in `environment` are retained. The original key casing is preserved in both maps.

## Upgrading from 2.0.0

Review references to these maps before upgrading. Unknown fields, usernames and credentials disappear on refresh. Use a typed data source for additional metadata, or pass non-secret configuration separately. For optional identifiers, use `lookup(map, key, null)`. Supply credentials at their point of use through a secret manager and a write-only input where supported.

Refresh cannot erase previous state versions, saved plans or logs. Restrict access to those artifacts and rotate any credentials that were exposed. This change only applies to the data source. The managed resource has separate write-only inputs.
