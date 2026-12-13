---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_variable_group"
description: |-
  Manages variable groups within Azure DevOps project.
---

# azuredevops_variable_group

Manages variable groups within Azure DevOps.

~> **Note**
If Variable Group is linked to a Key Vault, only top 500 secrets will be read by default. Key Vault does not support filter the secret by name, 
we can only read the secrets and do filter in Terraform.

## Example Usage

### Basic usage
```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  work_item_template = "Agile"
  version_control    = "Git"
  visibility         = "private"
  description        = "Managed by Terraform"
}

resource "azuredevops_variable_group" "example" {
  project_id   = azuredevops_project.example.id
  name         = "Example Variable Group"
  description  = "Example Variable Group Description"
  allow_access = true

  variable {
    name  = "key1"
    value = "val1"
  }

  variable {
    name         = "key2"
    secret_value = "val2"
    is_secret    = true
  }
}
```

### Link to AzureRM Key Vault

Azure DevOps lists secrets through the specified service connection. The provider passes the vault name and connection ID to Azure DevOps, which determines the cloud and performs token exchange. If Azure DevOps reports an OIDC token generation failure, check the calling identity's access to the connection and verify federation in Azure DevOps before troubleshooting secret names.

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  work_item_template = "Agile"
  version_control    = "Git"
  visibility         = "private"
  description        = "Managed by Terraform"
}

resource "azuredevops_serviceendpoint_azurerm" "example" {
  project_id            = azuredevops_project.example.id
  service_endpoint_name = "Example AzureRM"
  description           = "Managed by Terraform"
  credentials {
    serviceprincipalid  = "00000000-0000-0000-0000-000000000000"
    serviceprincipalkey = "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
  }
  azurerm_spn_tenantid      = "00000000-0000-0000-0000-000000000000"
  azurerm_subscription_id   = "00000000-0000-0000-0000-000000000000"
  azurerm_subscription_name = "Example Subscription Name"
}

resource "azuredevops_variable_group" "example" {
  project_id   = azuredevops_project.example.id
  name         = "Example Variable Group"
  description  = "Example Variable Group Description"
  allow_access = true

  key_vault {
    name                = "example-kv"
    service_endpoint_id = azuredevops_serviceendpoint_azurerm.example.id
  }

  variable {
    name = "key1"
  }

  variable {
    name = "key2"
  }
}
```

## Argument Reference

The following arguments are supported:

* `project_id` - (Required) The ID of the project.

* `name` - (Required) The name of the Variable Group.

* `allow_access` - (Optional) Allow all pipelines in the project to use the group. Defaults to `false`. Changing only this setting updates pipeline authorization without rewriting variables.

* `variable` - (Optional) A set of variables as documented below. Supply at least one `variable` or `variable_wo` block.

* `variable_wo` - (Optional) A list of write-only secrets. Each block requires a unique `name`, a `value_wo` and a positive `value_wo_version`. Increment the version to rotate the secret. Cannot be combined with `key_vault`.

---

* `description` - (Optional) The description of the Variable Group.

* `key_vault` -(Optional) A list of `key_vault` blocks as documented below.

---

A `variable` block supports the following:

For a plain variable, supply `value`. For a secret, supply both `is_secret = true`
and `secret_value`. Supplying `value` with `is_secret = true` fails during apply.
For a linked Key Vault, supply only the variable name.

* `name` - (Required) The key value used for the variable. Must be unique within the Variable Group.

* `value` - (Optional) The value of the variable. If omitted, it will default to empty string.

* `secret_value` - (Optional) Required with `is_secret = true`. Terraform stores this sensitive value in state. Use `variable_wo` for ephemeral inputs.

* `is_secret` - (Optional) A boolean flag describing if the variable value is sensitive. Defaults to `false`.

Azure DevOps masks secret values on read. Terraform cannot detect an external
rotation. Updating a different variable or the group description preserves
unchanged secrets. Renaming a secret creates a new entry with the supplied
value.

Terraform cannot address individual `variable` blocks by index because they
form a set. If another system manages all variables after creation, use
`lifecycle { ignore_changes = [variable] }`. This ignores additions and
removals as well as value changes. To manage selected variables independently,
see [azuredevops_variable_group_variable](https://github.com/PAKalucki/terraform-provider-azuredevops/blob/main/website/docs/r/variable_group_variable.html.markdown).

---

A `key_vault` block supports the following:

* `name` - (Required) The name of the Azure key vault to link secrets from as variables.

* `service_endpoint_id` - (Required) The id of the Azure subscription endpoint to access the key vault.

* `search_depth` - (Optional) Set the Azure Key Vault Secret search depth. Defaults to `20`. 

## Attributes Reference

In addition to all arguments above, the following attributes are exported:

* `id` - The ID of the Variable Group returned after creation in Azure DevOps.

## Relevant Links

- [Azure DevOps Service REST API 7.0 - Variable Groups](https://docs.microsoft.com/en-us/rest/api/azure/devops/distributedtask/variablegroups?view=azure-devops-rest-7.0)
- [Azure DevOps Service REST API 7.0 - Authorized Resources](https://docs.microsoft.com/en-us/rest/api/azure/devops/build/authorizedresources?view=azure-devops-rest-7.0)

## Timeouts

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 10 minutes) Used when creating the Variable Group.
* `read` - (Defaults to 5 minute) Used when retrieving the Variable Group.
* `update` - (Defaults to 10 minutes) Used when updating the Variable Group.
* `delete` - (Defaults to 10 minutes) Used when deleting the Variable Group.

## Import
Azure DevOps masks secret values. Import can read the group metadata, but cannot recover the secrets. Review your configuration and plan before applying changes.

Azure DevOps Variable groups can be imported using the project name/variable group ID or by the project Guid/variable group ID, e.g.

```sh
terraform import azuredevops_variable_group.example "Example Project/10"
```

or

```sh
terraform import azuredevops_variable_group.example 00000000-0000-0000-0000-000000000000/10
```

## Legacy PAT scopes (deprecated)

- The [variable group API](https://learn.microsoft.com/en-us/rest/api/azure/devops/distributedtask/variablegroups/add?view=azure-devops-rest-7.1) documents `vso.variablegroups_manage` for creation and management.
- Terraform also reads pipeline authorization and can change it through `allow_access`. The [project resource authorization API](https://learn.microsoft.com/en-us/rest/api/azure/devops/build/authorizedresources/authorize-project-resources?view=azure-devops-rest-7.1) lists `vso.build_execute` and `vso.pipelineresources_manage`.
- Import by project name requires access to look up that project. Key Vault integration also needs permission to use the service connection.

These are API requirements. The minimum combined set of PAT scopes for each configuration has not been verified.

## Write-only secret inputs

This fork supports Terraform 1.11+ write-only alternatives: `variable_wo.value_wo`.

For each `_wo` input, configure its positive `_wo_version` revision and increment
it when rotating the secret. A required legacy secret can instead be supplied
through its write-only alternative; do not set both. Write-only values are not
exported as state attributes. Use ephemeral input variables to keep the input
value out of saved plans. See the [complete guide](https://github.com/PAKalucki/terraform-provider-azuredevops/blob/main/docs/write-only-secrets.md)
for variable collections, JSON credential maps, migration and examples.
