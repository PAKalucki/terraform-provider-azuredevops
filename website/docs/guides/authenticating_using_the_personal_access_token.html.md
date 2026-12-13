---
layout: "azuredevops"
page_title: "Migrating from provider personal access tokens"
description: |-
  Replace a deprecated Azure DevOps provider PAT with a managed identity or a signed-in Azure CLI user.
---

# Migrate from a provider personal access token

Both `personal_access_token` and `AZDO_PERSONAL_ACCESS_TOKEN` are deprecated for provider authentication. PAT-only configurations continue to work with a warning. Removal would require a future major release. The fork does not investigate PAT-specific scopes or authentication failures.

1. Choose a caller. Use a [federated user-assigned managed identity](authenticating_service_principal_using_an_oidc_token.html) in CI, an [attached managed identity](authenticating_managed_identity.html) on Azure compute, or your signed-in Azure CLI user locally.
2. Check that the caller has access to the Azure DevOps organization, projects and resources. A managed identity has its own permissions. Changing the caller can change which resources it can see.
3. Remove `personal_access_token` from provider blocks. Check inherited `ARM_USE_OIDC`, `ARM_USE_MSI` and `ARM_USE_CLI` variables. An enabled selector conflicts with an explicit PAT argument. The provider ignores an environment PAT when a selector or service principal credentials are configured.
4. Remove `AZDO_PERSONAL_ACCESS_TOKEN` from the provider environment. Check whether service connections such as `azuredevops_serviceendpoint_runpipeline` or `azuredevops_serviceendpoint_externaltfs` also use it before removing a shared variable. Provider authentication and credentials stored on an endpoint are separate.
5. Run `terraform plan` with refresh enabled. Investigate missing resources, replacements or permission errors before applying anything. No state move is needed for an authentication change. Once all consumers have migrated, revoke the old token and remove its stored copies.

For a local user, sign in with `az login --tenant <tenant-id> --allow-no-subscriptions` and select Azure CLI in the provider.

```hcl
provider "azuredevops" {
  org_service_url = "https://dev.azure.com/my-org"
  use_cli         = true
}
```

Keep credentials out of HCL. Terraform diagnostics can quote source lines, including a one-line provider block. If a token appeared in logs or source control, revoke it. During migration, supply a legacy PAT through a protected environment variable only where it is still needed. Never include a token in a bug report.
