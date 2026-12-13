# Migrating to this fork

This fork targets Azure DevOps Services. Azure DevOps Server and TFS installations are outside its support scope.

## Choose a provider identity

For automation, use a user-assigned managed identity with OIDC federation or an identity attached to the Azure host. For local work, sign in with `az login` and set `use_cli = true`. Check the [authentication order](../website/docs/index.html.markdown#authentication), including `ARM_*` variables shared with other providers. A different caller may have different access to projects and resources.

Provider PATs are deprecated. Follow the [PAT migration guide](../website/docs/guides/authenticating_using_the_personal_access_token.html.md) and review a refreshed plan before making changes. Authentication changes alone require no state migration. If you also switch providers, verify each change separately.

## Switch the provider address

Use the fork's provider address `pakalucki/azuredevops`. Before changing an
existing workspace, take a state backup and record the upstream provider version.
Ensure the fork version is available through the Registry or your installation
mirror; development overrides are intended for local validation.

Update `required_providers` in the root module and any child modules that declare
the old provider source. Retain the local provider name `azuredevops` and resource
addresses. Then replace only the provider address in state:

```sh
terraform state pull > state-before-fork.json
terraform state replace-provider registry.terraform.io/microsoft/azuredevops registry.terraform.io/pakalucki/azuredevops
terraform init -upgrade
terraform plan -out=fork-migration.tfplan
```

State backups may contain legacy secrets. Protect them accordingly. Review the
plan; switching the provider address should not itself require recreating cloud
resources. Do not apply unexpected replacements. Refresh the dependency lock file
for the independently signed fork version.

To return upstream, first remove or migrate fork-only resource types and fields;
then reverse the provider-address replacement and select a compatible upstream
version. Upstream cannot read resource types it does not implement.

Write-only inputs require Terraform 1.11+. Set `<secret>_wo` and a positive
`<secret>_wo_version`, remove the legacy secret argument, and apply. Increment the
version when rotating a secret. Use `ephemeral = true` on input variables to keep
the variable value out of saved plans too. Previous snapshots/backups containing
legacy secrets are not erased by this migration.

Existing Azure Resource Manager `serviceprincipalkey_wo` configurations must use a
positive `serviceprincipalkey_wo_version` in this fork. If a configuration used
zero or a negative revision upstream, change it to `1` and review the resulting
credential update before applying.
