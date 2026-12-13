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

## Iterations, repository files, branch locks and pipeline settings

The second batch used the same tool versions and the Azure CLI user in a separate, disposable private project. The project had no build definitions or runs. Local Terraform applied reviewed saved plans, re-planned with refresh and checked for unexpected remote drift as well as planned writes. A second local state imported all three iterations, the branch lock, binary file and both settings resources and produced a clean plan.

| Issue | Live observations |
| --- | --- |
| [#47](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/47) | Created two undated parents and a dated child. Moved and renamed the child and cleared both dates in one update. The ID and GUID stayed stable. The iteration data source returned the same GUID. Deleted the child before its parents. |
| [#48](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/48) | Raised run retention from 30 to 31 days. A stale initial read caused refresh drift, so the provider now waits for the requested value. The next increase to 32 days converged without drift. The other three controls were unchanged. Reductions were tested only with fixtures. |
| [#49](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/49) | Locked a nested branch with a similarly named neighbor. Verified the owner and both original commit IDs. Terraform restored the lock after a manual unlock. Removing the resource unlocked the branch and preserved both tips. |
| [#54](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/54) | Checked raw bytes including zero and invalid UTF-8. Updated the file, verified that a no-op apply made no commit, wrote an empty file and repaired a remote edit. Removal deleted the file. |
| [#55](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/55) | The hosted API returned independent build and release flags on 7.0 and 7.1. A project request to allow classic build creation had no effect and the provider reported the mismatch. Matching the effective settings converged. The full remote settings object stayed unchanged. Successful independent changes in both directions are covered by fixtures. |

Removing the two settings resources preserved the effective project settings. After cleanup the managed state was empty. Verified the remaining repository and test commits, the default iteration list and the absence of work items and builds before deleting the project. Its ID was absent from the active project inventory. No organization policy was edited.

The checked-in [feature fixture](../tests/e2e/features/main.tf) is validated offline. These project-level live checks ran separately from the automated managed identity workflow.
