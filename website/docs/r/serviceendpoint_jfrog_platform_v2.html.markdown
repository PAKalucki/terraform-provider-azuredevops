---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_serviceendpoint_jfrog_platform_v2"
description: |-
  Manages a JFrog Platform V2 service endpoint within an Azure DevOps organization.
---

# azuredevops_serviceendpoint_jfrog_platform_v2

Manages a JFrog Platform V2 service endpoint within an Azure DevOps organization.

~> **Note:** Using this service endpoint requires you to first install [JFrog Extension](https://marketplace.visualstudio.com/items?itemName=JFrog.jfrog-azure-devops-extension).

## Example Usage

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
  description        = "Managed by Terraform"
}

resource "azuredevops_serviceendpoint_jfrog_platform_v2" "example" {
  project_id            = azuredevops_project.example.id
  service_endpoint_name = "Example Artifactory"
  description           = "Managed by Terraform"
  url                   = "https://artifactory.my.com"
  authentication_token {
    token = "0000000000000000000000000000000000000000"
  }
}
```
Alternatively a username and password may be used.

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
  description        = "Managed by Terraform"
}

resource "azuredevops_serviceendpoint_jfrog_platform_v2" "example" {
  project_id            = azuredevops_project.example.id
  service_endpoint_name = "Example Artifactory"
  description           = "Managed by Terraform"
  url                   = "https://artifactory.my.com"
  authentication_basic {
    username = "username"
    password = "password"
  }
}
```

### OpenID Connect

```hcl
resource "azuredevops_serviceendpoint_jfrog_platform_v2" "oidc" {
  project_id            = var.project_id
  service_endpoint_name = "jfrog"
  url                   = "https://example.invalid"
  oidc_provider_name    = "devops"
}
```

Choose exactly one of `oidc_provider_name`, `authentication_token` or `authentication_basic`. For OIDC, set the provider name configured in JFrog. The [extension manifest at 2.21.1](https://github.com/jfrog/jfrog-azure-devops-extension/blob/2.21.1/vss-extension.json) uses the `None` endpoint scheme with `oidcProviderName`. The [extension task](https://github.com/jfrog/jfrog-azure-devops-extension/blob/2.21.1/jfrog-tasks-utils/utils.js) exchanges the token at runtime. Follow the [JFrog integration instructions](https://github.com/jfrog/jfrog-azure-devops-extension/tree/2.21.1#using-openid-connect-oidc-authentication) to match the issuer and subject. Terraform does not mint a token or infer those claims. Verified against extension source and offline fixtures only.

## Argument Reference

The following arguments are supported:

* `project_id` - (Required) The ID of the project.

* `service_endpoint_name` - (Required) The Service Endpoint name.

* `url` - (Required) URL of the Artifactory server to connect with.

   ~> **NOTE:** URL should not end in a slash character.

---

* `authentication_token` - (Optional) An `authentication_token` block as documented below.

* `authentication_basic` - (Optional) An `authentication_basic` block as documented below.

* `description` - (Optional) The Service Endpoint description.

---

An `authentication_token` block supports the following:

* `token` - (Required) Authentication Token generated through Artifactory.

---

An `authentication_basic` block supports the following:

* `username` - (Required) The Username of the  Artifactory.

* `password` - (Required) The Password of the Artifactory.

## Attributes Reference

The following attributes are exported:

* `id` - The ID of the service endpoint.
* `project_id` - The ID of the project.
* `service_endpoint_name` - The Service Endpoint name.

## Relevant Links
* [Azure DevOps Service Connections](https://docs.microsoft.com/en-us/azure/devops/pipelines/library/service-endpoints?view=azure-devops&tabs=yaml)
* [Artifactory User Token](https://docs.artifactory.org/latest/user-guide/user-token/)

## Timeouts

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 2 minutes) Used when creating the JFrog Platform V2 Service Endpoint.
* `read` - (Defaults to 1 minute) Used when retrieving the JFrog Platform V2 Service Endpoint.
* `update` - (Defaults to 2 minutes) Used when updating the JFrog Platform V2 Service Endpoint.
* `delete` - (Defaults to 2 minutes) Used when deleting the JFrog Platform V2 Service Endpoint.

## Import
Azure DevOps JFrog Platform V2 Service Endpoint can be imported using the **projectID/serviceEndpointID**, e.g.

```sh
terraform import azuredevops_serviceendpoint_jfrog_platform_v2.example 00000000-0000-0000-0000-000000000000/00000000-0000-0000-0000-000000000000
```

## Write-only secret inputs

This fork supports Terraform 1.11+ write-only alternatives: `authentication_basic.password_wo`, `authentication_basic.username_wo`, `authentication_token.token_wo`.

For each `_wo` input, configure its positive `_wo_version` revision and increment
it when rotating the secret. A required legacy secret can instead be supplied
through its write-only alternative; do not set both. Write-only values are not
exported as state attributes. Use ephemeral input variables to keep the input
value out of saved plans. See the [complete guide](https://github.com/PAKalucki/terraform-provider-azuredevops/blob/main/docs/write-only-secrets.md)
for variable collections, JSON credential maps, migration and examples.
