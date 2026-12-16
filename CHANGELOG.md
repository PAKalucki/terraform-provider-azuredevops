# Changelog

## Unreleased

- [#85](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/85) Fix import, refresh and draft recovery for `azuredevops_serviceendpoint_workload_identity` when Azure DevOps omits `data.objectId`. A missing ID alone no longer triggers replacement. See the [import guidance](website/docs/r/serviceendpoint_workload_identity.html.markdown#import).

## 2.1.0 (2026-12-16)

This update adds 13 resources and 3 data sources. Review authentication,
service connection lookups and access changes before your first apply.

### Upgrading from 2.0.0

- **Provider PAT authentication is [deprecated](website/docs/guides/authenticating_using_the_personal_access_token.html.md).** Configurations using only `personal_access_token` or `AZDO_PERSONAL_ACCESS_TOKEN` still work with warnings. An explicit PAT argument conflicts with any enabled identity selector.
- **Check which identity Terraform will use.** The provider [checks selectors in order](website/docs/index.html.markdown#how-the-provider-selects-credentials), starting with `use_oidc`, then `use_msi`, then `use_cli`. To use your Azure CLI account on an Azure VM, set `use_cli = true` and disable any inherited OIDC or managed identity selectors. Selected identities and configured service principal credentials take precedence over an environment PAT. Failed authentication stops the run.
- **[Review service connection map references](website/docs/d/serviceendpoint_generic_v2.html.markdown#upgrading-from-200).** The `azuredevops_serviceendpoint_generic_v2` data source now returns only recognized public metadata in `authorization_parameters` and `data`. Refresh strips credentials, queries and fragments from `server_url`. Older state and plans may still contain secrets. Use `expected_type` to check the connection type.
- **Check access changes in the plan.** `azuredevops_securityrole_assignment` tracks direct grants separately from inherited roles. Changing the scope replaces the assignment. `azuredevops_user_entitlement` reports `status` and `assignment_source`. It blocks license changes for disabled users, group-based licenses and GitHub licenses, as well as moves away from Visual Studio licenses.
- **Destroying an external `azuredevops_group` leaves the shared directory identity in Azure DevOps.** Manage individual project assignments with `azuredevops_group_membership` in `add` mode.
- This fork supports **Azure DevOps Services**. Azure DevOps Server and TFS are outside its support and test scope.

### New resources

| Resource | What it manages |
| --- | --- |
| [`azuredevops_git_repository_files`](website/docs/r/git_repository_files.html.markdown) | Multiple text or binary files in one atomic Git commit. |
| [`azuredevops_git_repository_branch_lock`](website/docs/r/git_repository_branch_lock.html.markdown) | A lock on an existing branch without changing its tip. |
| [`azuredevops_repository_policy_searchable_branches`](website/docs/r/repository_policy_searchable_branches.html.markdown) | Additional branches for Code Search. |
| [`azuredevops_iteration`](website/docs/r/iteration.html.markdown) | Azure Boards iterations, sprint dates and moves. |
| [`azuredevops_work_team_settings`](website/docs/r/work_team_settings.html.markdown) | Team iteration defaults, working days, bug behavior and backlog visibility. |
| [`azuredevops_workitem_relation`](website/docs/r/workitem_relation.html.markdown) | Related and dependency links between work items. |
| [`azuredevops_dashboard_widget`](website/docs/r/dashboard_widget.html.markdown) | Individual Markdown widgets on project and team dashboards. |
| [`azuredevops_project_pipeline_retention_settings`](website/docs/r/project_pipeline_retention_settings.html.markdown) | Project pipeline retention settings. Omitted controls keep their current values. |
| [`azuredevops_release_folder`](website/docs/r/release_folder.html.markdown) | Classic release folders. Terraform retains folders by default on destroy. |
| [`azuredevops_feed_upstream_sources`](website/docs/r/feed_upstream_sources.html.markdown) | Ordered Azure Artifacts upstreams. Use `clear = true` to remove the entire list. |
| [`azuredevops_servicehook_webhook_pipelines`](website/docs/r/servicehook_webhook_pipelines.html.markdown) | HTTPS webhooks for pipeline run and stage events with write-only passwords and headers. |
| [`azuredevops_notification_subscription`](website/docs/r/notification_subscription.html.markdown) | Project email subscriptions for individual users. New subscriptions are enabled immediately. |
| [`azuredevops_team_notification_delivery`](website/docs/r/team_notification_delivery.html.markdown) | Team notification delivery preferences. |

### New data sources

- [`azuredevops_pipeline_preview`](website/docs/d/pipeline_preview.html.markdown) checks YAML template expansion for an existing pipeline at a branch or tag without queuing a run.
- [`azuredevops_feed_packages`](website/docs/d/feed_packages.html.markdown) lists package and version metadata from an Azure Artifacts feed.
- [`azuredevops_release_definition`](website/docs/d/release_definition.html.markdown) reads a classic release definition's name, folder and ordered stages.

### Enhancements

- Keep a disabled Git repository on destroy with `disable_on_destroy`. Set `content_encoding = "base64"` for binary files and `delete_commit_message` for single-file or batch removal.
- Control classic build and release pipeline creation independently with `azuredevops_project_pipeline_settings`. Set `approval_kind` to choose pre-check or post-check approvals.
- Grant pipelines access to an existing `securefile` by GUID. Resolve classic release project and folder permission tokens with `azuredevops_security_namespace_token` using the release namespace ID.
- Use `ManagedServiceIdentity` for Azure Container Registry connections, `oidc_provider_name` for JFrog Platform V2 connections and `business_justification` for webhooks. See the [in-place issuer conversion guide](website/docs/guides/convert_azurerm_issuer.html.md) for AzureRM workload identity connections.
- Reuse Azure CLI tokens per provider instance. Speed up exact `principal_name` lookups for Entra members in `azuredevops_users`, with a paginated fallback for incomplete or ambiguous results.

### Fixes

- Restore HCP Terraform workload identity token discovery and improve diagnostics for organization discovery and authentication failures.
- Preserve masked pipeline and variable group secrets on unrelated edits. Validate secret arguments and send write-only values only when added or rotated. Avoid spurious changes for omitted build and service connection collections.
- Register scheduled pipelines before enabling their queues. Preserve schedule weekdays, omit null triggers and refresh removed schedules correctly.
- Serialize pipeline authorization changes and verify the requested grant. Clear removed service connection permissions, support build definition permission imports and match build folder paths exactly.
- Preserve permission state on identity lookup failures and handle incomplete Graph and ACL responses. Wait for team and role changes to take effect. Normalize Basic licenses and retry service principal entitlement creation when Azure DevOps reports a directory replication delay.
- Respect repository fork parents, import literal branch names and read Git history by file path. Recheck overwrite protection on push retries. Switching between equivalent short and full branch names no longer replaces `azuredevops_git_repository_files`.
- Correct imports for build repositories, maximum file size policies, GitHub Enterprise and Kubernetes connections, webhooks, variable groups and project features. Reject mismatched REST API checks and validate branch policy scopes and project-qualified numeric IDs.
- Respect explicit AzureRM scopes, avoid resending credentials on metadata edits and select registry endpoints for the configured Azure cloud. Handle multiline GCP credentials, incomplete Kubernetes inputs and paginated Key Vault secrets.
- Recognize empty and wrapped 404 responses during refresh and cleanup. Handle missing sharing references and reject ambiguous service connection names.
- Reconcile inline work item controls individually, honor explicit false values in reviewer policies and keep release job scope independent of project badges.

### Testing and maintenance

- Run Terraform end-to-end checks with a federated user-assigned managed identity. Check for drift with a refreshed plan after each apply, scan for secret leakage and verify remote cleanup. Go acceptance tests can also use identity-based authentication.
- Restore tagged unit tests, extend Dependabot coverage to Go modules and simplify contributor tooling. See the [testing instructions](docs/testing.md).
- The [acceptance report](docs/acceptance-2026-12-13.md) distinguishes live changes from offline checks. Terraform validated plans for user email subscriptions, pipeline webhooks, JFrog OIDC connections and secure file grants without applying them.

## 2.0.0 (2026-12-12)

First independent release under `pakalucki/azuredevops`, based on upstream 1.16.0.

- Add `azuredevops_serviceendpoint_workload_identity` for native app-registration and managed-identity service connections.
- Add `azuredevops_serviceendpoint_project_permissions` for sharing connections across projects.
- Add opt-in write-only secret inputs and revision-based rotation across supported resources.
- Publish signed platform archives, checksums and a Registry manifest with GoReleaser.

See the [migration guide](docs/fork-migration.md) for the provider address change
and write-only revision requirements, and [acceptance evidence](docs/acceptance-2026-12-12.md)
for validation and limitations.

Earlier versions belong to the upstream project. Its original release history
is preserved in [the upstream changelog](docs/upstream-changelog.md); issue and
pull-request numbers there refer to
[microsoft/terraform-provider-azuredevops](https://github.com/microsoft/terraform-provider-azuredevops).
