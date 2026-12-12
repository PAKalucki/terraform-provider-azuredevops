# Migrating to this fork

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
