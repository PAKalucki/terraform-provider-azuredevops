# Write-only secret inputs

Terraform **1.11+** is required. The provider reads write-only arguments directly
from configuration for API requests. Their values are not stored in plans or
state. Existing sensitive arguments remain available for compatibility.

For scalar secrets, replace `password` (or another secret argument) with
`password_wo` and set `password_wo_version = 1`. Increment the positive version
when changing the secret; changing only the secret does not create a plan diff.
Supply the secret on every apply that changes the resource, including metadata
updates, because APIs may require a complete credential payload. Refresh and
destroy do not require retrieving the secret. Never set both alternatives.

```hcl
variable "connection_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "azuredevops_serviceendpoint_generic" "example" {
  project_id            = azuredevops_project.example.id
  service_endpoint_name = "Example service"
  server_url            = "https://example.com"
  username              = "automation"
  password_wo           = var.connection_password
  password_wo_version   = 1
}
```

Use ephemeral input variables to avoid persisting their values elsewhere in the
plan. Write-only arguments do not erase secrets from historical state versions,
backups, earlier plans or external logs. Provider authentication inputs are not
resource state; use environment variables/OIDC for those.

## Variable groups and pipelines

The existing `variable` blocks are sets; Terraform's SDK prohibits write-only
arguments inside sets. Use the separate `variable_wo` list on
`azuredevops_variable_group` and `azuredevops_build_definition`:

```hcl
variable_wo {
  name             = "API_TOKEN"
  value_wo         = var.api_token
  value_wo_version = 1
}
```

Each name must be unique across both variable collections. Write-only variables
are always secret. `allow_override` defaults to false (used by build definitions).
Key Vault variable groups resolve secrets remotely and cannot use `variable_wo`.
The standalone `azuredevops_variable_group_variable` supports `secret_value_wo`
and `secret_value_wo_version` instead.

For `azuredevops_serviceendpoint_generic_v2`, use
`authorization_parameters_wo = jsonencode({ password = var.password })` and
`authorization_parameters_wo_version`. This is a JSON string because SDKv2 does
not allow write-only map attributes. Include all required authentication keys.

Existing write-only Git import passwords retain their upstream name and behavior;
no rotation field is added for a one-time repository import.

## Supported resource inputs

This inventory covers 44 resources and 72 secret input paths, including existing
Git import and Azure Resource Manager write-only credentials. It is generated
from the provider schema. Non-secret write-only control fields are excluded. New scalar alternatives
also have a corresponding `_wo_version` field. Nested paths represent fields
inside the named block.

| Resource | Write-only inputs |
| --- | --- |
| `azuredevops_build_definition` | `variable_wo.value_wo` |
| `azuredevops_git_repository` | `initialization.password` |
| `azuredevops_serviceendpoint_argocd` | `authentication_basic.password_wo`, `authentication_basic.username_wo`, `authentication_token.token_wo` |
| `azuredevops_serviceendpoint_artifactory` | `authentication_basic.password_wo`, `authentication_basic.username_wo`, `authentication_token.token_wo` |
| `azuredevops_serviceendpoint_aws` | `secret_access_key_wo`, `session_token_wo` |
| `azuredevops_serviceendpoint_azure_service_bus` | `connection_string_wo` |
| `azuredevops_serviceendpoint_azuredevops` | `personal_access_token_wo` |
| `azuredevops_serviceendpoint_azurerm` | `credentials.serviceprincipalcertificate_wo`, `credentials.serviceprincipalkey_wo` |
| `azuredevops_serviceendpoint_bitbucket` | `api_token_wo`, `password_wo` |
| `azuredevops_serviceendpoint_black_duck` | `api_token_wo` |
| `azuredevops_serviceendpoint_checkmarx_one` | `api_key_wo`, `client_secret_wo` |
| `azuredevops_serviceendpoint_checkmarx_sast` | `password_wo` |
| `azuredevops_serviceendpoint_checkmarx_sca` | `password_wo` |
| `azuredevops_serviceendpoint_dockerregistry` | `docker_password_wo` |
| `azuredevops_serviceendpoint_dynamics_lifecycle_services` | `password_wo` |
| `azuredevops_serviceendpoint_gcp_terraform` | `private_key_wo` |
| `azuredevops_serviceendpoint_generic` | `password_wo` |
| `azuredevops_serviceendpoint_generic_git` | `password_wo` |
| `azuredevops_serviceendpoint_generic_v2` | `authorization_parameters_wo` |
| `azuredevops_serviceendpoint_gitlab` | `api_token_wo` |
| `azuredevops_serviceendpoint_incomingwebhook` | `secret_wo` |
| `azuredevops_serviceendpoint_jenkins` | `password_wo` |
| `azuredevops_serviceendpoint_jfrog_artifactory_v2` | `authentication_basic.password_wo`, `authentication_basic.username_wo`, `authentication_token.token_wo` |
| `azuredevops_serviceendpoint_jfrog_distribution_v2` | `authentication_basic.password_wo`, `authentication_basic.username_wo`, `authentication_token.token_wo` |
| `azuredevops_serviceendpoint_jfrog_platform_v2` | `authentication_basic.password_wo`, `authentication_basic.username_wo`, `authentication_token.token_wo` |
| `azuredevops_serviceendpoint_jfrog_xray_v2` | `authentication_basic.password_wo`, `authentication_basic.username_wo`, `authentication_token.token_wo` |
| `azuredevops_serviceendpoint_kubernetes` | `kubeconfig.kube_config_wo`, `service_account.ca_cert_wo`, `service_account.token_wo` |
| `azuredevops_serviceendpoint_maven` | `authentication_basic.password_wo`, `authentication_token.token_wo` |
| `azuredevops_serviceendpoint_nexus` | `password_wo` |
| `azuredevops_serviceendpoint_npm` | `access_token_wo` |
| `azuredevops_serviceendpoint_nuget` | `api_key_wo`, `password_wo`, `personal_access_token_wo` |
| `azuredevops_serviceendpoint_octopusdeploy` | `api_key_wo` |
| `azuredevops_serviceendpoint_openshift` | `auth_basic.password_wo`, `auth_basic.username_wo`, `auth_token.token_wo` |
| `azuredevops_serviceendpoint_servicefabric` | `azure_active_directory.password_wo`, `certificate.client_certificate_password_wo`, `certificate.client_certificate_wo` |
| `azuredevops_serviceendpoint_snyk` | `api_token_wo` |
| `azuredevops_serviceendpoint_sonarcloud` | `token_wo` |
| `azuredevops_serviceendpoint_sonarqube` | `token_wo` |
| `azuredevops_serviceendpoint_ssh` | `password_wo`, `private_key_wo` |
| `azuredevops_serviceendpoint_visualstudiomarketplace` | `authentication_basic.password_wo`, `authentication_token.token_wo` |
| `azuredevops_servicehook_storage_queue_pipelines` | `account_key_wo` |
| `azuredevops_servicehook_webhook_pipelines` | `basic_auth_password_wo`, `http_headers_wo` |
| `azuredevops_servicehook_webhook_tfs` | `basic_auth_password_wo` |
| `azuredevops_variable_group` | `variable_wo.value_wo` |
| `azuredevops_variable_group_variable` | `secret_value_wo` |
