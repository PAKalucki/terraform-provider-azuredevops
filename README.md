# Community Terraform provider for Azure DevOps

An independently maintained fork by [PAKalucki](https://github.com/PAKalucki), derived from [Microsoft's Azure DevOps provider](https://github.com/microsoft/terraform-provider-azuredevops). This project is not affiliated with or endorsed by Microsoft or HashiCorp.

This provider supports **Azure DevOps Services**. On-premises Azure DevOps Server and TFS are out of scope.

Use a **managed identity** for automation and your **Azure CLI user** for interactive work. Provider personal access tokens (PATs) are deprecated. See [authentication and precedence](website/docs/index.html.markdown#authentication) and [migration from PATs](website/docs/guides/authenticating_using_the_personal_access_token.html.md).

## Fork features

- Native Azure DevOps workload-identity service connections using app registrations or managed identities (the author's upstream PR [#1622](https://github.com/microsoft/terraform-provider-azuredevops/pull/1622)).
- Service connection sharing and unsharing through `azuredevops_serviceendpoint_project_permissions`, addressing upstream issue [#1031](https://github.com/microsoft/terraform-provider-azuredevops/issues/1031).
- Opt-in write-only secret inputs with revision-based rotation. Secrets supplied this way are omitted from Terraform plan and state. Existing inputs remain supported.

## Installation and migration

The provider address for this fork is `pakalucki/azuredevops`. Signed archives are available from [GitHub Releases](https://github.com/PAKalucki/terraform-provider-azuredevops/releases). Terraform Registry onboarding is still pending. For local development, build the provider and use a development override as described in [contributing](docs/contributing.md).

See the [migration guide](docs/fork-migration.md) before switching an existing state. Resource names retain the `azuredevops_` prefix. Terraform 1.11 or later is required for write-only inputs; build requirements are specified in `go.mod`.

- [Provider configuration and authentication](website/docs/index.html.markdown)
- [Resources](website/docs/r/)
- [Data sources](website/docs/d/)
- [Write-only secrets and supported inputs](docs/write-only-secrets.md)
- [Sharing service connections](website/docs/r/serviceendpoint_project_permissions.html.markdown)
- [Contributing](docs/contributing.md) and [automated testing](docs/testing.md)
- [Work tracker and upstream defect verification](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/1)
- [Acceptance results and test limits](docs/acceptance-2026-12-12.md)
- [Release history](CHANGELOG.md)

## Ownership and licensing

The provider is MIT licensed. Microsoft's original copyright and permission notice are retained in [LICENSE](LICENSE). Fork authorship and upstream provenance are recorded in [NOTICE](NOTICE). Dependencies retain their original licenses; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

Azure DevOps is a Microsoft product. Terraform is a HashiCorp product. References identify interoperability and upstream provenance, not endorsement.
