# Changelog

## Unreleased

- Commit multiple Git files atomically with `azuredevops_git_repository_files`. Use `delete_commit_message` for single-file or batch removal.
- Manage custom project email subscriptions for individual users with `azuredevops_notification_subscription`.
- Query package versions using `azuredevops_feed_packages` and classic stage metadata using `azuredevops_release_definition`.
- Add release project and folder tokens to `azuredevops_security_namespace_token` and support `securefile` pipeline grants by GUID.
- Use `oidc_provider_name` on JFrog Platform V2 service connections.
- Track direct security role grants separately from inherited roles. Changing assignment scope now requires replacement.
- Report user entitlement status and assignment source. Refuse license updates that would overwrite inherited, disabled or protected external access.
- Reject other task check types when importing a REST API check.

- Configure ordered Azure Artifacts upstreams with `azuredevops_feed_upstream_sources`. Apply `clear = true` to remove the entire list.
- Subscribe HTTPS webhooks to pipeline run and stage events with `azuredevops_servicehook_webhook_pipelines`, including write-only passwords and headers.
- Manage team delivery preferences with `azuredevops_team_notification_delivery`.
- Manage individual Markdown widgets on project and team dashboards with `azuredevops_dashboard_widget`.
- Create, import and rename classic release folders with `azuredevops_release_folder`. Folders are retained by default.
- Select additional branches for Code Search with `azuredevops_repository_policy_searchable_branches`.
- Manage team iteration defaults, working days, bug behavior and backlog visibility with `azuredevops_work_team_settings`.
- Manage related and dependency links between work items with `azuredevops_workitem_relation`.
- Validate YAML template expansion for an existing pipeline at a branch or tag with `azuredevops_pipeline_preview`.
- Speed up exact `principal_name` queries on `azuredevops_users` for Microsoft Entra members. Fall back to the paginated list on ambiguous or incomplete results.
- Manage Azure Boards iterations, sprint dates and moves with `azuredevops_iteration`.
- Manage pipeline retention with `azuredevops_project_pipeline_retention_settings` and control classic build and release pipeline creation independently on `azuredevops_project_pipeline_settings`.
- Lock an existing branch with `azuredevops_git_repository_branch_lock` and manage binary repository files with `content_encoding = "base64"`.
- Restrict `azuredevops_serviceendpoint_generic_v2` data source maps to public identifiers and recognized metadata. [Review map references before upgrading](website/docs/d/serviceendpoint_generic_v2.html.markdown#upgrading-from-200). Add `expected_type` and remove URL credentials, queries and fragments.
- Support `ManagedServiceIdentity` on Azure Container Registry service connections.
- Add `disable_on_destroy` for Git repositories and `approval_kind` for pre-check and post-check approvals.
- Support `business_justification` on webhook subscriptions.
- Document [in-place issuer conversion](website/docs/guides/convert_azurerm_issuer.html.md) for AzureRM workload identity service connections and test refresh of dependent resources.
- Support Azure DevOps Services only. Azure DevOps Server and TFS are outside the fork's test and support scope.
- Deprecate provider `personal_access_token` and `AZDO_PERSONAL_ACCESS_TOKEN`. Existing PAT-only configurations still work with warnings. See [migration steps](website/docs/guides/authenticating_using_the_personal_access_token.html.md) before upgrading.
- Prefer explicitly selected OIDC, managed identity or Azure CLI over environment PATs. Combining a PAT argument with an enabled identity selector now fails. Service principal credentials take precedence over an environment PAT, and failed credentials no longer fall back to an implicit Azure CLI session.
- Remove the blanket PAT requirement for Go acceptance tests. Check Git permissions and project features using the existing federated identity.
- Recognize empty and wrapped Azure DevOps 404 responses during refresh and cleanup.
- Handle absent project references on generic endpoint lookup and reject ambiguous endpoint names.
- Validate project-qualified numeric imports before lookup and clarify reviewer and approver group IDs.
- Handle incomplete Graph group and storage key responses without panicking.
- Reuse Azure CLI tokens per provider instance and improve discovery and authentication errors.
- Restore HCP Terraform workload identity tokens. With `use_oidc = true`, failed OIDC authentication stops instead of falling back to another identity.
- Remove obsolete development presets, build/install scripts, CI examples and the unused OIDC workflow.
- Consolidate development commands and update contributor, testing and debugging guidance.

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
