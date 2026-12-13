# Provider capability review, 13 December 2026

These decisions cover [the fork’s feasibility queue](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/46). A closed investigation records what the evidence supports. Some features remain outside the provider. See the [acceptance record](acceptance-2026-12-13.md) for what ran against Azure DevOps Services.

## 72. Repository defaults and policies

The test project exposed **two** Git settings policy types. A policy display name is insufficient to identify a writable field. [Repository settings](https://learn.microsoft.com/en-us/azure/devops/repos/git/repository-settings?view=azure-devops) describe UI controls. The [7.1 configuration API](https://learn.microsoft.com/en-us/rest/api/azure/devops/policy/configurations/update?view=azure-devops-rest-7.1) accepts a policy settings object without defining every control's schema.

| Setting | Scope and verified route | Recommendation |
| --- | --- | --- |
| Current default branch | One existing repository, [Git repositories update 7.1](https://learn.microsoft.com/en-us/rest/api/azure/devops/git/repositories/update?view=azure-devops-rest-7.1), `defaultBranch` | Use `azuredevops_git_repository.default_branch` and a full ref. This also selects the initial branch for explicit clean initialization. |
| Search branches | One repository, policy type `0517f88d-4ec5-4343-9d26-9930ebd53069`, `settings.searchBranches` | Use `azuredevops_repository_policy_searchable_branches`. Import by `projectGuid/configurationId`. This resource already owns the key. |
| Case enforcement | Repository or all repositories in a project, `7ed39669-655c-494e-b4a0-a08b4da0fcce`, `settings.enforceConsistentCase` | Use `azuredevops_repository_policy_case_enforcement` only on a dedicated policy. Its update constructs a new settings object. Avoid adopting a shared document. |
| Default branch for future repositories | Organization and project default | No verified public field or policy mapping. Configure through the organization or project UI. |
| [Branch creator permission management](https://learn.microsoft.com/en-us/azure/devops/repos/git/branch-permissions?view=azure-devops) | Project repository settings | No verified field for the default. Changing individual branch ACLs would affect existing grants. |
| [Auto-complete by default](https://learn.microsoft.com/en-us/azure/devops/release-notes/2026/repos/sprint-270-update) | New pull requests in a repository | No verified settings field. An individual PR's auto-completer is a different operation. |
| Forks, commit mention linking and work item resolution, transition preferences, strict voting and PR creation inheritance requested in [748](https://github.com/microsoft/terraform-provider-azuredevops/issues/748) | Requested project defaults or repository overrides | No verified public field, version or override removal contract for these controls. Do not copy UI labels into policy JSON. |

For a shared policy, read by ID, verify type and exact scope, retain the revision and change only owned keys. These are abbreviated synthetic `settings` snapshots for read, update and removing the local search override.

```json
[
  {"scope":[{"repositoryId":"REPO"}],"searchBranches":["stable"],"other":{"enabled":false}},
  {"scope":[{"repositoryId":"REPO"}],"searchBranches":["next"],"other":{"enabled":false}},
  {"scope":[{"repositoryId":"REPO"}],"other":{"enabled":false}}
]
```

[Search policy tests](../azuredevops/internal/service/policy/repository/searchable_branches_test.go) cover shared keys, scope metadata, multi-scope refusal, import and another repository. Require a documented settings contract and a disposable before/after/inherited round trip at both scopes before adding new fields. Extend the existing owner for shared documents. No private UI APIs are required.

## 73. Advanced Security

[Upstream 1611](https://github.com/microsoft/terraform-provider-azuredevops/pull/1611) targets 7.2-preview.3 and disables both products on destroy. That can remove existing protection. The [repository read](https://learn.microsoft.com/en-us/rest/api/azure/devops/advancedsecurity/repo-enablement/get?view=azure-devops-rest-7.2) with `includeAllProperties=true` and the [update](https://learn.microsoft.com/en-us/rest/api/azure/devops/advancedsecurity/repo-enablement/update?view=azure-devops-rest-7.2) expose separate `codeSecurityFeatures` and `secretProtectionFeatures`. The former contains `codeSecurityEnabled`, CodeQL, Autofix and dependency scanning settings. The latter includes `secretProtectionEnabled` and `blockPushes`. Discovery and management have different scopes, `vso.advsec` and `vso.advsec_manage`, and still require appropriate repository permissions.

[Project defaults for new repositories](https://learn.microsoft.com/en-us/rest/api/azure/devops/advancedsecurity/project-enablement/get?view=azure-devops-rest-7.2) are separate from current repository settings. Neither an old single enablement flag nor a missing product proves that a per-product override is disabled or inherited. [Billing](https://learn.microsoft.com/en-us/azure/devops/repos/security/github-advanced-security-billing) depends on active committers and can affect the linked Azure subscription.

Recommend a read-only lookup by project and repository GUID first. Report availability and observed values separately. No import or destroy operations are necessary for a lookup. Any future writer would need explicit opt-in per product, import by both GUIDs, and retention on removal. [Offline tests](../azuredevops/internal/service/git/advanced_security_contract_test.go) demonstrate sparse true and false changes, omitted values, unrelated settings, legacy and unavailable responses. No Advanced Security call or billing change was made.

## 74. Classic releases

[Proposal 178](https://github.com/microsoft/terraform-provider-azuredevops/pull/178) and [proposal 1590](https://github.com/microsoft/terraform-provider-azuredevops/pull/1590) both model large nested definitions. The newer proposal includes tasks and secret variables. The Go release client exposes [GET](https://learn.microsoft.com/en-us/rest/api/azure/devops/release/definitions/get?view=azure-devops-rest-7.1) and a [whole-definition PUT](https://learn.microsoft.com/en-us/rest/api/azure/devops/release/definitions/update?view=azure-devops-rest-7.1). Reconstructing that document from a subset risks dropping task inputs, masked variables, artifacts, approvals, schedules or triggers.

Shipped a [read-only definition lookup](../website/docs/d/release_definition.html.markdown). Existing definitions are selected by project GUID and numeric definition ID. No Terraform resource import or writer is registered. [Two sanitized snapshots](../azuredevops/internal/service/release/release_definition_test.go) yield identical state after revision changes, regenerated stage IDs and reversed wire ordering. Only rank and name identify stages in the projection. Folder management stays with `azuredevops_release_folder`. Definition owners retain all other settings and deletion. No deployment was queued.

## 75. Invoke Azure Function checks

The task catalog in the test organization returned AzureFunction versions 0.0.5, 1.284.0 and 2.282.0 with ID `537fdb7a-a601-4537-aa70-92645a2b5ce4`. The [v1 task](https://github.com/microsoft/azure-pipelines-tasks/blob/master/Tasks/AzureFunctionV1/task.json) accepts function, key, method, headers, query parameters, body, waitForCompletion and successCriteria. [Callback](https://learn.microsoft.com/en-us/azure/devops/pipelines/process/invoke-checks?view=azure-devops) waits for a decision. API response evaluation uses `waitForCompletion=false` and optional success criteria. The generic check helper supports endpoints, environments, queues, repositories, secure files and variable groups. Task availability on Server and ServerGate does not establish that every target accepts the same check definition.

The [test-only prototype](../azuredevops/internal/service/approvalsandchecks/function_contract_test.go) exercises add, masked read, import, keyed update and delete against the existing check client. Two synthetic write-only inputs are absent from serialized attributes. An unchanged version yields an empty diff. Import has no known rotation version. The REST check now rejects a different definition ID before flattening input data.

**Defer the writer.** The v1 manifest puts the key into the request query at execution time. A Terraform write-only field cannot guarantee redaction in the execution service or its logs. A test double also cannot establish that omitted keys survive an unrelated hosted update. Require a verified check-specific payload, permission boundaries and an identity-based or separately resolved secret reference before shipping. No Function app, key or live check was created.

## 76. JFrog Platform V2 OIDC

The [2.21.1 manifest](https://github.com/jfrog/jfrog-azure-devops-extension/blob/2.21.1/vss-extension.json) defines the non-confidential provider name under the None authentication scheme. The [task implementation](https://github.com/jfrog/jfrog-azure-devops-extension/blob/2.21.1/jfrog-tasks-utils/utils.js) obtains this parameter and negotiates the token at runtime. Compatibility was checked at this tag only. The sanitized endpoint fragment is

```json
{"type":"jfrogPlatformService","url":"https://example.invalid","authorization":{"scheme":"None","parameters":{"oidcProviderName":"devops"}}}
```

[JFrog’s integration guide](https://github.com/jfrog/jfrog-azure-devops-extension/tree/2.21.1#using-openid-connect-oidc-authentication) shows an organization GUID issuer and a subject based on organization, project and connection names. Verify the claims at runtime, especially after renaming. These are absent from the endpoint contract. The provider exports neither predicted claims nor exchanged tokens. [Tests](../azuredevops/internal/service/serviceendpoint/jfrog_platform_oidc_test.go) cover mutually exclusive auth, import, refresh, changing schemes and preserving project references and metadata. No extension was installed or external service contacted for acceptance.

## 77. User licensing

The [7.2 add model](https://learn.microsoft.com/en-us/rest/api/azure/devops/memberentitlementmanagement/user-entitlements/add?view=azure-devops-rest-7.2) pairs `account` with `accountLicenseType`, `msdn` with `msdnLicenseType` and `github` with `gitHubLicenseType` (Enterprise). The vendored licensing model has no GitHub-specific license field. It decodes a returned string source but cannot round-trip the GitHub type. [Automatic recognition](https://learn.microsoft.com/en-us/azure/devops/organizations/security/access-levels?view=azure-devops) can change effective access after sign-in.

The resource now exposes `status` and `assignment_source` on refresh and import. A disabled user remains in state. Only a deleted status or missing object removes it. Keep the existing credential-free import by identity GUID. Show observed drift, block unsafe access-level replacement and avoid inventing a paid account type when an external license omits it. [Offline tests](../azuredevops/internal/service/memberentitlementmanagement/effective_access_test.go) exercise disabled, inherited, recognized GitHub and Visual Studio licenses and unsupported versions. The existing create and delete operations still affect entitlement access.

Defer a source-specific 7.2 writer and reactivation. A future change should separate requested and effective license source and type, require explicit opt-in to a paid transition and verify the resulting charge, inherited access and rollback with separately authorized accounts.

## 78. Group project rules

The [7.1 add](https://learn.microsoft.com/en-us/rest/api/azure/devops/memberentitlementmanagement/group-entitlements/add?view=azure-devops-rest-7.1) and [patch examples](https://learn.microsoft.com/en-us/rest/api/azure/devops/memberentitlementmanagement/group-entitlements/update?view=azure-devops-rest-7.1) use `projectEntitlements` with `projectRef.id` and `group.groupType`. A license rule is separate. The read model includes `assignmentSource` and `projectPermissionInherited`. Use project GUIDs, avoiding display names and list indexes. Patch additions target `/projectEntitlements` and removals target `/projectEntitlements/PROJECT_GUID`.

Prefer a future association keyed and imported by `groupEntitlementGuid/projectGuid`. Reject ambiguous and inherited rows. [Offline patch tests](../azuredevops/internal/service/memberentitlementmanagement/project_rules_contract_test.go) keep omitted sets unmanaged. An explicit empty set removes only previously owned direct rules. An existing row requires import. No license, unrelated project or manual membership path enters the patch. Server-side seat allocation and membership reconciliation remain unverified. Keep grants and role transitions out of the provider until those effects are approved and measured.

## 79. Security role scopes

See the [scope matrix and import example](../website/docs/r/securityrole_assignment.html.markdown#role-scopes) and [Azure Pipelines security](https://learn.microsoft.com/en-us/azure/devops/pipelines/policies/permissions?view=azure-devops). Read-only role queries returned direct Administrator and Creator assignments at the project service connection scope. The individual connection returned direct and inherited Administrator rows. The environment reference returned one direct Administrator and inherited Readers. For an organization pool the numeric ID returned assigned Readers. The project queue scope returned direct assignments. No organization-wide service connection mapping was verified. No new role writer is needed.

[Import and removal tests](../azuredevops/internal/service/securityroles/convergence_test.go) use the exact scope, resource ID and identity GUID. The client prioritizes a direct assignment. Removal sends one identity at that scope. An inherited result alone clears state. Use the role resource for user rights, the DistributedTask ACL token `AgentPool/POOL_NUMBER` for explicit permission bits and pipeline authorization for pipeline grants. No live grants were changed.

## 80. Secure files

[Upstream 1380](https://github.com/microsoft/terraform-provider-azuredevops/pull/1380) combines pipeline grants, permissions and file management. Shipped the independent [pipeline grant](../website/docs/r/pipeline_authorization.html.markdown#authorize-a-secure-file). [Tests](../azuredevops/internal/service/build/secure_file_authorization_test.go) verify both scopes, import, narrow revocation, denial and missing files using the pipeline permissions client alone.

The [extension client](https://github.com/microsoft/azure-devops-extension-api/blob/master/src/TaskAgent/TaskAgentClient.ts) exposes 7.2-preview.1 under `distributedtask/securefiles`. Upload uses a binary POST with a name and optional authorization flag. Metadata GET accepts `includeDownloadTicket`, which must stay off. PATCH updates metadata. DELETE addresses a GUID. [Replacing contents requires deleting and uploading again](https://learn.microsoft.com/en-us/azure/devops/pipelines/library/secure-files?view=azure-devops). File authorizations and checks depend on that ID.

Defer file ownership. A future design needs ephemeral write-only bytes, an explicit rotation version and no content hash or download ticket in state. Never auto-authorize on upload or adopt by name. Verify staged replacement, rebinding checks and grants, conflict recovery and failed-upload cleanup before enabling any destructive rotation. No bytes were uploaded or downloaded.

## 81. Default Git repository

Use the [tested import workflow](../website/docs/r/git_repository.html.markdown#initialize-the-existing-project-repository). The existing resource already owns the repository. A second initializer could race the first push and create a second branch. A project-level flag would also couple the project to a repository that can be renamed, disabled or absent. Keep import explicit and protect against destruction. An empty initial push uses an all-zero previous object ID for its ref. That protects one ref only.

[Repository lifecycle tests](../azuredevops/internal/service/git/repository_lifecycle_test.go) cover import by project, absent or delayed repositories, renamed projects, conflicting creation, a partial response with nonzero size and existing history. Retry lookup when Git is still provisioning. Skip TFVC. The live test verified the existing repository ID, one README commit and a clean re-plan. Re-import after adding content made no new commit.

## 82. Request diagnostics

The Go SDK creates area-specific clients and negotiates routes in `Client.Send`. Its error path commonly returns a nil response and a wrapped status. There is no shared public transport hook in this integration that preserves all authentication and cancellation behavior. Keep the existing transport. Do not inspect the SDK’s global session ID.

The [notification adapter](../azuredevops/utils/sdk/notificationextras/subscriptions.go) demonstrates operation-level tracing with `TF_LOG_PROVIDER=TRACE`. It emits a fixed operation description, recognized HTTP method, elapsed milliseconds, numeric status when available and only a validated correlation GUID when the response is available. The [401, 429 and 502 tests](../azuredevops/utils/sdk/notificationextras/subscriptions_test.go) compare the complete field map and reject untrusted input. No URL, headers, body or error text is forwarded. This covers notification subscription failures only. Treat other Terraform, SDK and provider logs as sensitive.
