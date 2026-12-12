# Disposable live acceptance fixture

This fixture covers generic and JSON service connection credentials, variable-group
secrets, individual secret variables, pipeline variables and connection sharing.
It creates four private projects, two connections, two variable groups, a Git
repository and a pipeline definition. It does not queue a pipeline or create
Azure infrastructure. Use a disposable organization where you have permission to
create and remove these objects. All projects use the supplied unique `prefix`.

Build this fork and configure the development override described in
[contributing](../../docs/contributing.md). Authenticate with Azure CLI and set
`AZDO_ORG_SERVICE_URL`, `ARM_TENANT_ID`, `TF_VAR_prefix` and `TF_VAR_secret`.
Use a random dummy secret. The input variable is ephemeral, so its value must be
available again when applying a saved plan. Do not enable HTTP/debug logging.

```sh
terraform plan -out=create.tfplan
terraform apply create.tfplan
terraform plan -detailed-exitcode
```

The follow-up plan should exit with zero. Change `TF_VAR_secret` without changing
`revision`: the plan should still be empty. Set `revision = 2` in a local variable
file to request five in-place credential updates, then plan and apply again.
Inspect the state and decompressed saved plans to confirm none of the dummy
secret values are present. Azure DevOps should report the three variable types
as secret, with redacted values.

Change `share_name`, add `target2` to `targets`, then remove `target` to exercise
rename, add and unshare. For an independence check, separately share the same
connection to the fixture's `unmanaged` project using Azure DevOps, and verify
that Terraform operations retain it. Import the permissions resource into a
separate local state to verify that import adopts all non-owner references;
discard that import-only state afterward, without applying or destroying it.
Do not manage the same project share from both states.

Remove only the sharing resource from the configuration, plan and apply, and
verify the original connection and independently managed share still exist.
Finally, review and apply a saved destroy plan for the disposable fixture:

```sh
terraform plan -destroy -out=cleanup.tfplan
terraform show cleanup.tfplan
terraform apply cleanup.tfplan
```

Verify the state is empty and the four temporary projects are absent from the
organization. Remove local secret variables, state, saved plans and credential
caches after recording sanitized evidence. See the [acceptance record](../../docs/acceptance-2026-12-12.md)
for the tested versions, results and limits of these checks.
