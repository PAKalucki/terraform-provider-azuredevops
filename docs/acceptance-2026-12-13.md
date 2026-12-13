# Community fork acceptance — 2026-12-13

These checks used Go 1.26.3 and Terraform 1.14.7. The local Terraform runs used a development override, temporary local state, reviewed saved plans and an Azure CLI user in a dedicated Azure DevOps Services test project. The implementation and validation were prepared with AI assistance.

## Live checks

| Change | Evidence |
| --- | --- |
| [Approval phases](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/50) | Created a standard environment approval, changed it to a pre-check and added a post-check on the same environment. Verified the definition IDs, imported the checks in a second state and obtained an empty plan. Removed the post-check and restored the original approval in place. Its ID stayed the same. |
| [Repository retention](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/52) | Applied `disable_on_destroy = true` to a temporary initialized repository. Removing it from configuration retained its ID and disabled it. Imported it while disabled, recorded the initialization settings, confirmed an empty plan and re-enabled the same ID. Disabled retention before final cleanup. |
| [ACR managed identity](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/53) | Created an Azure DevOps connection with synthetic registry identifiers. The API returned `ManagedServiceIdentity`, `tenantid`, `loginServer` and `scope`. Verified generic metadata lookup by expected type, import in a second state, an in-place description update and empty refreshed plans. |

The final inventory confirmed removal of the temporary checks, environment, repository and service connection. The ACR check exercised connection management only. No registry, agent, Azure role assignment or image pull was required.

## Regression tests

- [Webhook justification](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/51) uses a mocked subscription to verify import, Unicode length limits, preservation on unrelated updates, explicit clearing, masked credentials, headers and empty re-plans. No notifications were sent.
- [Generic endpoint metadata](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/68) uses synthetic credentials for generic and four JFrog endpoint types. Tests inspect serialized state and cover ambiguous names, missing project references and incomplete responses. The [live fixture](../tests/e2e/main.tf) checks the generic lookup on a credential-bearing endpoint. No JFrog extension was installed.
- [Issuer conversion](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/71) uses simulated before and after responses in both creation modes. Refresh verifies the endpoint, share, pipeline authorization and approval using read calls only. No real issuer or Entra credential was changed. See the [operator guide](../website/docs/guides/convert_azurerm_issuer.html.md).

Run `make coverage` for the offline Go suite. Run `make build` followed by `python3 tests/e2e/run.py` to validate the [feature examples](../tests/e2e/features/main.tf) without Azure credentials. See [testing](testing.md) for the separate live workflow and its cleanup checks.
