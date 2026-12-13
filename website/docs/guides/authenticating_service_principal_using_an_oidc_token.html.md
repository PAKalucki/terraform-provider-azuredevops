---
layout: "azuredevops"
page_title: "Workload identity federation with OIDC"
description: |-
  Use OIDC to authenticate a managed identity or service principal to Azure DevOps Services.
---

# Workload identity federation with OIDC

Use a user-assigned managed identity for automated Terraform runs. App registrations also work. Configure a federated credential on the identity with the exact issuer, subject and audience of the trusted job. [Add the identity to your Azure DevOps organization](https://learn.microsoft.com/en-us/azure/devops/integrate/get-started/authentication/service-principal-managed-identity?view=azure-devops) and grant the required project permissions.

## Provider configuration

```hcl
provider "azuredevops" {
  org_service_url = "https://dev.azure.com/my-org"
  use_oidc        = true
  client_id       = "00000000-0000-0000-0000-000000000001"
  tenant_id       = "00000000-0000-0000-0000-000000000002"
}
```

Alternatively set `AZDO_ORG_SERVICE_URL`, `ARM_USE_OIDC=true`, `ARM_CLIENT_ID` and `ARM_TENANT_ID`. The client ID selects the user-assigned identity or application. Keep `use_msi` disabled for federation.

Supply one assertion source. The provider checks `ARM_OIDC_TOKEN`, then `ARM_OIDC_TOKEN_FILE_PATH` or `AZURE_FEDERATED_TOKEN_FILE`, then a token request, then the HCP Terraform token. Prefer a request or a refreshed token file over a fixed short-lived token. The provider stops if the selected source fails.

## GitHub Actions

Allow `id-token: write` on the Terraform job. Restrict federated trust to the intended repository and environment or branch. The provider reads `ACTIONS_ID_TOKEN_REQUEST_URL` and `ACTIONS_ID_TOKEN_REQUEST_TOKEN` directly. The [fork workflow](https://github.com/PAKalucki/terraform-provider-azuredevops/blob/main/.github/workflows/e2e.yml) also signs in to Azure CLI for independent API checks. Provider sign-in uses its own OIDC request.

## Azure Pipelines

Use a workload identity service connection trusted by the target identity. Map the job token into the Terraform step and supply the service connection ID. The job token authorizes the assertion request.

```yaml
env:
  ARM_USE_OIDC: 'true'
  SYSTEM_ACCESSTOKEN: $(System.AccessToken)
  SYSTEM_OIDCREQUESTURI: $(System.OidcRequestUri)
  ARM_ADO_PIPELINE_SERVICE_CONNECTION_ID: $(SERVICE_CONNECTION_ID)
```

## HCP Terraform

For [manually generated workload identity tokens](https://developer.hashicorp.com/terraform/cloud-docs/dynamic-provider-credentials/manual-generation), set `TFC_WORKLOAD_IDENTITY_AUDIENCE` on the workspace to the audience trusted by the federated credential. Configure `tenant_id`, `client_id` and `use_oidc = true`. Leave the PAT and other OIDC sources unset. The provider reads the default `TFC_WORKLOAD_IDENTITY_TOKEN` from the run environment. Keep the token out of configuration and outputs.

For [Azure dynamic credentials](https://developer.hashicorp.com/terraform/cloud-docs/dynamic-provider-credentials/azure-configuration), use the supplied `client_id_file_path` and `oidc_token_file_path` for the intended identity. The token file takes precedence over the default HCP Terraform token.
