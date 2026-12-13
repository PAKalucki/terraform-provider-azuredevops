---
layout: "azuredevops"
page_title: "Provider: Azure DevOps"
description: |-
  The Azure DevOps provider is used to interact with Azure DevOps organization resources.
---

# Azure DevOps provider

Use this provider to manage organizations, projects and resources in **Azure DevOps Services**. On-premises Azure DevOps Server and TFS are outside the fork's support and test scope.

Use the navigation to the left to read about the available resources.

Interested in the provider's latest features, or want to make sure you're up to date? Check out the [changelog](https://github.com/PAKalucki/terraform-provider-azuredevops/blob/main/CHANGELOG.md) for version information and release notes.

## Example Usage

For local use, sign in to the organization's tenant with `az login --tenant <tenant-id> --allow-no-subscriptions`. Choose the [authentication](#authentication) method appropriate for each environment.

```hcl
terraform {
  required_providers {
    azuredevops = {
      source  = "pakalucki/azuredevops"
      version = ">= 0.1.0"
    }
  }
}

provider "azuredevops" {
  org_service_url = "https://dev.azure.com/my-org"
  use_cli         = true
}

resource "azuredevops_project" "project" {
  name        = "Project Name"
  description = "Project Description"
}
```

## Import existing resources

Check the Import section on the resource page for its ID format. For build definitions, variable groups and work items, combine the project name or project UUID with the numeric ID of the object. For example, to import definition 1231 into an existing resource block, run

```sh
terraform import azuredevops_build_definition.example "Example Project/1231"
```

Check the resulting plan before applying. A pipeline name or run ID cannot identify a build definition. Other resources, including Git repositories and groups, use different identifiers.

## Authentication

Use a managed identity for automation or your signed-in Azure CLI user for interactive work. The caller needs access to the Azure DevOps organization and permissions for the resources it manages. [Add the managed identity to the organization](https://learn.microsoft.com/en-us/azure/devops/integrate/get-started/authentication/service-principal-managed-identity?view=azure-devops) before using it. Some operations need a delegated user, including [service connection cleanup in some configurations](r/serviceendpoint_workload_identity.html).

| Where Terraform runs | Preferred authentication | Configuration |
| --- | --- | --- |
| GitHub Actions, Azure Pipelines or another OIDC issuer | [Federated user-assigned managed identity](guides/authenticating_service_principal_using_an_oidc_token.html) | `use_oidc = true`, `client_id`, `tenant_id` and an assertion source |
| Azure compute with an attached identity | [Managed identity](guides/authenticating_managed_identity.html) | `use_msi = true` and `client_id` for a user-assigned identity. Omit the client ID for a system-assigned identity. |
| Local terminal | Azure CLI user | `az login` and `use_cli = true` |

### How the provider selects credentials

Set one selector per provider instance. Check inherited `ARM_USE_*` values, especially when using other Azure providers. Explicit provider settings override their corresponding environment variables. If multiple selectors are enabled, the first enabled method wins in this order.

1. `use_oidc` or `ARM_USE_OIDC`. Assertion sources in priority order are a supplied token, a token file, a complete token request (GitHub Actions or Azure Pipelines), and `TFC_WORKLOAD_IDENTITY_TOKEN` in HCP Terraform.
2. `use_msi` or `ARM_USE_MSI` for an identity attached to the Azure host.
3. Explicit `use_cli = true` or `ARM_USE_CLI=true` for the current Azure CLI login.

Failure of a selected method stops authentication. A deprecated `personal_access_token` argument conflicts with any enabled selector. A leftover `AZDO_PERSONAL_ACCESS_TOKEN` is ignored with a warning when a selector is enabled.

With no enabled selector, the provider checks the deprecated PAT argument, configured service principal credentials (client secret then certificate), the deprecated environment PAT, then Azure CLI unless `use_cli = false`. The provider does not retry failed service principal credentials with a PAT or CLI user. [Client certificates](guides/authenticating_service_principal_using_a_client_certificate.html) remain supported. Avoid [client secrets](guides/authenticating_service_principal_using_a_client_secret.html) for new deployments.

For Azure CLI authentication the provider reuses a token in memory per instance. It refreshes within two minutes of expiration or at an earlier refresh time. Each CLI request has a 30-second limit and respects earlier cancellation.

**Provider PAT authentication is deprecated.** See [migration steps](guides/authenticating_using_the_personal_access_token.html). Legacy PAT scope lists on resource pages only apply to PAT callers. Service connection credentials have their own lifecycle.

## Argument Reference

The following arguments are supported in the `provider` block:

- `org_service_url` - (Required) This is the Azure DevOps organization url. It can also be
  sourced from the `AZDO_ORG_SERVICE_URL` environment variable.

- `personal_access_token` - (Deprecated, sensitive) Legacy provider PAT. Environment fallback is `AZDO_PERSONAL_ACCESS_TOKEN`. Remove the argument before enabling an identity selector.

- `client_id` - Client ID of the managed identity or service principal. Use the application (client) ID here. The principal object ID is used when adding the identity to the organization. Can also be set via `ARM_CLIENT_ID` or `AZURE_CLIENT_ID`.

- `client_id_file_path` - The path to a file containing a client id to authenticate. It can also be sourced from the `ARM_CLIENT_ID_FILE_PATH` environment variable.

- `tenant_id` - The tenant id used when authenticating to a service principal.
It can also be sourced from the `ARM_TENANT_ID` or `AZURE_TENANT_ID` environment variable.

- `auxiliary_tenant_ids` - List of auxiliary Tenant IDs required for multi-tenancy and cross-tenant scenarios. This can also be sourced from the `ARM_AUXILIARY_TENANT_IDS` environment variable.

- `client_secret` - The client secret used to authenticate to a service principal.
It can also be sourced from the `ARM_CLIENT_SECRET` or `AZURE_CLIENT_SECRET` environment variable.

- `client_secret_path` - The path to a file containing a client secret to authenticate to a service principal.
It can also be sourced from the `ARM_CLIENT_SECRET_PATH` or `ARM_CLIENT_SECRET_FILE_PATH` environment variable.

- `client_certificate_path` - The path to a file containing a certificate to authenticate to a service
principal, typically a .pfx file.
It can also be sourced from the `ARM_CLIENT_CERTIFICATE_PATH` environment variable.

- `client_certificate` - A base64 encoded certificate to authenticate to a service principal.
It can also be sourced from the `ARM_CLIENT_CERTIFICATE` environment variable.

- `client_certificate_password` - This is the password associated with a certificate provided
by `client_certificate_path` or `client_certificate`. It can also be sourced
from the `ARM_CLIENT_CERTIFICATE_PASSWORD` environment variable.

- `oidc_token` - An OIDC token to authenticate to a service principal.
It can also be sourced from `ARM_OIDC_TOKEN`. HCP Terraform runs can use the default workload identity token as described above.

- `oidc_token_file_path` - The path to a file containing an OIDC token to authenticate to a service principal.
It can also be sourced from the `ARM_OIDC_TOKEN_FILE_PATH` or `AZURE_FEDERATED_TOKEN_FILE` environment variable.

- `oidc_request_token` - The bearer token for the request to the OIDC provider. For use when authenticating as a Service Principal using OpenID Connect.
It can also be sourced from the `ARM_OIDC_REQUEST_TOKEN`, `ACTIONS_ID_TOKEN_REQUEST_TOKEN`, `SYSTEM_ACCESSTOKEN` environment variables.

- `oidc_request_url` - The URL for the OIDC provider from which to request an ID token. For use when authenticating as a Service Principal using OpenID Connect.
It can also be sourced from the `ARM_OIDC_REQUEST_URL`, `ACTIONS_ID_TOKEN_REQUEST_URL` or `SYSTEM_OIDCREQUESTURI` environment variables.

- `oidc_azure_service_connection_id` - The Azure Pipelines Service Connection ID to use for authentication. This can also be sourced from the `ARM_ADO_PIPELINE_SERVICE_CONNECTION_ID`, `ARM_OIDC_AZURE_SERVICE_CONNECTION_ID`, or `AZURESUBSCRIPTION_SERVICE_CONNECTION_ID` environment variables.

- `use_oidc` - Boolean, enables OIDC auth methods. It can also be sourced from the `ARM_USE_OIDC` environment variable.

- `use_msi` - Boolean, enables authentication with a Managed Service Identity in Azure. It can also be sourced from the `ARM_USE_MSI` environment variable.

- `use_cli` - Select the current Azure CLI session. Can also be set via `ARM_USE_CLI`. When omitted, CLI authentication is enabled only if no other credential is configured.
