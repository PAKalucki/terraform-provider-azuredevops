---
layout: "azuredevops"
page_title: "Managed identity authentication"
description: |-
  Use a managed identity for Azure DevOps Services automation.
---

# Managed identity authentication

[Add the managed identity to your Azure DevOps organization](https://learn.microsoft.com/en-us/azure/devops/integrate/get-started/authentication/service-principal-managed-identity?view=azure-devops) and grant the permissions needed by the Terraform configuration. Use the principal object ID when adding the identity and the client ID when selecting it in Terraform.

## User-assigned managed identity on Azure

Attach the identity to the Azure compute running Terraform. Select it with `use_msi = true` and `client_id`.

```hcl
provider "azuredevops" {
  org_service_url = "https://dev.azure.com/my-org"
  use_msi         = true
  client_id       = "00000000-0000-0000-0000-000000000001"
}
```

The corresponding environment variables are `AZDO_ORG_SERVICE_URL`, `ARM_USE_MSI=true` and `ARM_CLIENT_ID`. Leave `use_oidc` disabled. Authentication stops if the host cannot supply a token for the selected identity.

## System-assigned managed identity

Enable the host's system-assigned identity and omit `client_id`. Also unset `ARM_CLIENT_ID`, `AZURE_CLIENT_ID` and `ARM_CLIENT_ID_FILE_PATH` so the provider does not request a specific user-assigned identity.

## Federated user-assigned managed identity

For CI runners with an OIDC issuer, configure a federated credential on a user-assigned managed identity. Follow the [OIDC guide](authenticating_service_principal_using_an_oidc_token.html) and set `use_oidc = true`. The runner does not need an attached Azure identity.
