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

## Searchable branches, team settings, work item links, pipeline preview and Graph

The third batch used a disposable private project and the same CLI tool versions. A second local state imported all three new resources and produced a clean refreshed plan. The main state had no unexpected drift after the final apply.

| Issue | Live observations | Regression coverage |
| --- | --- | --- |
| [#56](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/56) | Changed the branch set, disabled and re-enabled the policy, and verified the exact repository and branch names. The API stored short names and full branch refs verbatim. Code Search was absent, so indexing was unverified. | [Policy tests](../azuredevops/internal/service/policy/repository/searchable_branches_test.go) cover reordering, import, conflicting scopes, missing policies, shared flags and retention of unrelated settings. |
| [#57](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/57) | Switched between a sprint GUID and `@currentIteration`, changed working days, bug behavior and the epic category, and verified the other backlog categories stayed visible. The first read after a write could be stale. | [Team tests](../azuredevops/internal/service/core/work_team_settings_test.go) simulate a stale read, verify a single sparse update, distinguish the macro from its resolved GUID and check the next plan. |
| [#60](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/60) | Added a successor and checked its reverse link and an existing related link. Azure DevOps qualified the target URL with a project GUID. After external removal Terraform restored the managed link and the next plan was clean. | [Relation tests](../azuredevops/internal/service/workitemtracking/workitem_relation_test.go) check revision guards, reordering, ambiguity and missing links or work items. |
| [#61](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/61) | Azure DevOps rejected a disabled definition and an unknown ref. Preview succeeded for the main branch on a paused pipeline. The task name was absent from state and the project had zero builds. | [Preview tests](../azuredevops/internal/service/build/pipeline_preview_test.go) forbid run and queue calls and check for sensitive text in diagnostics and state. The [live workflow fixture](../tests/e2e/main.tf) uses a separate paused definition and checks for zero builds after creation and secret rotation. |
| [#62](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/62) | The exact principal query for an Entra member matched the descriptor from the user list. | [Graph tests](../azuredevops/internal/service/graph/principal_lookup_test.go) simulate 5,000 users across ten pages. One exact member takes a subject query, user read and storage key read with no listing. Ambiguity, partial hits, guests, truncation and lookup failures exercise the fallback. |

Removal left both work items, their unrelated neighbor link and the team's effective settings intact. The policy and preview definition were gone, the managed state was empty and the project had no builds. Verified the disposable repository, refs, commit and three work items before deleting the project and confirming it was absent from the active inventory. No extension was installed or organization setting changed.

All five documentation examples passed `terraform validate`. The checked-in fixtures run offline in CI. Of these five changes, pipeline preview also runs in the managed identity lifecycle. The other live observations above used the Azure CLI user.

## Feed upstreams, pipeline webhooks, team delivery, dashboard widgets and release folders

This batch used the Azure CLI user in a separate private project. Terraform applied reviewed local plans with refresh enabled. A second state imported the feed list, team preference, both widgets and both folders. The import plan was empty with the default folder retention setting. Opting in to deletion is a local choice and cannot be inferred from the API.

| Issue | Live observations and limits | Regression tests |
| --- | --- | --- |
| [#58](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/58) | Applied NuGet and npm upstreams, reversed their order with both source IDs intact, explicitly cleared the list and added a source back. Terraform repaired an external list removal and re-planned cleanly. The hosted service rejected a private internal source as missing or inaccessible. No package was published or downloaded. | [Feed fixtures](../azuredevops/internal/service/feed/feed_upstream_sources_test.go) cover mixed public and internal sources, view and endpoint references, stale reads, reordering, import and clearing. |
| [#59](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/59) | Confirmed run and stage events and the resource version from the hosted publisher. Planned both subscriptions with synthetic ephemeral credentials. Neither the extracted plan nor its JSON contained the password or header value. No subscription was activated and no event was sent. | [Subscription fixtures](../azuredevops/internal/service/servicehook/pipeline_webhook_test.go) cover creation, import, drift, changing event filters, write-only updates, errors and removal. The [managed identity fixture](../tests/e2e/draft/main.tf) checks plans only. |
| [#63](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/63) | Verified the team subscriber ID and changed default delivery to `noDelivery`, `useDefault` and `eachMember`. The service returned `eachMember` for inheritance. The resource retained the request and exposed the effective value separately. No test email was sent. | [Delivery fixtures](../azuredevops/internal/service/core/team_notification_delivery_test.go) cover preferred email, missing subscribers, identity mismatches, forbidden changes and import. |
| [#65](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/65) | Created, renamed, moved and removed Markdown widgets on project and team dashboards. Checked literal JSON-looking text and multiline Markdown. Repaired an external edit to one widget. Both pre-existing neighbor widgets retained their IDs and content. | [Widget fixtures](../azuredevops/internal/service/dashboard/dashboard_widget_test.go) cover scopes, version conflicts, server normalization and individual deletion. |
| [#66](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/66) | Created nested folders and renamed empty top-level and nested folders. Azure DevOps rejected moves to the root and between existing parents. The provider now catches those moves at plan time. Empty-folder deletion was enabled explicitly. Cleanup left only the root. | [Folder fixtures](../azuredevops/internal/service/release/release_folder_test.go) cover full-path matching, default retention, rename, child folders, release definitions, incomplete results and denied access. |

After the final apply, Terraform state was empty. Verified that the feed upstream and team setting remained in place, the project had zero builds, release definitions and packages, and the repository had no refs. Removed the two temporary feeds and project and confirmed their absence from active inventory. All five documentation examples passed `terraform validate`.
