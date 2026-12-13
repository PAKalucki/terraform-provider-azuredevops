# Testing

Use the Go version required by `go.mod`. Leave `TF_ACC` unset for local checks
that must not create remote resources.

## Local checks

```sh
make build
make test
make coverage
python3 -B -m unittest discover -s tests/e2e
python3 tests/e2e/run.py
make terrafmt-check
make lint
```

These commands match the build, test, formatting and lint jobs in CI. Install
the versions of `terrafmt` and `golangci-lint` pinned in `.github/workflows/`.
`make depscheck` verifies module and vendor consistency. `make ci` runs these
checks together; release packaging has its own workflow.

Many inherited tests use build tags. To select a resource, pass its tag to Go:

```sh
go test -tags resource_serviceendpoint_workload_identity ./...
```

Both `make test` and `make coverage` use the `all` tag with live tests skipped.
Coverage includes production packages under `azuredevops/`, excluding test
helpers, acceptance tests and website generation. GitHub Actions posts a summary
and retains only the merged profile for seven days. Inspect the profile locally
with `go tool cover -html=bin/provider.cover`. The [historical baseline](acceptance-2026-12-12.md)
predates the tagged test repairs. See the [December 13 acceptance results](acceptance-2026-12-13.md)
for approval phases, iterations, repository retention, branch locks, binary files,
pipeline settings and service connections.

With Terraform 1.11+ and Python 3.10+, the offline runner validates both the
[standalone example](../examples/fork-acceptance) and the [CI fixtures](../tests/e2e).
It loads the binary in `bin/` through a temporary development override and
checks the [write-only inventory](write-only-secrets.md) against the plugin schema.
Run `make build` first. The runner needs no cloud credentials or Registry install.

## Automated live tests

The [E2E workflow](../.github/workflows/e2e.yml) runs only on the fork's
`main` branch. The live job requests an OIDC token for a user-assigned managed
identity. Pull requests cannot trigger the live job. The provider requests its
own GitHub token. The Azure CLI signs in separately with the same identity for
readback and recovery. No PAT, client secret, Azure role or subscription login
is required for the job.

### One-time setup

1. Create a GitHub environment named `azdo-e2e` with a deployment policy permitting
   only the branch `main`. Check the repository's OIDC subject settings with
   `gh api repos/OWNER/REPOSITORY/actions/oidc/customization/sub`.
2. Configure [federation on a dedicated user-assigned identity](https://learn.microsoft.com/en-us/entra/workload-id/workload-identity-federation-create-trust-user-assigned-managed-identity).
   Use issuer `https://token.actions.githubusercontent.com`, audience
   `api://AzureADTokenExchange` and the repository's exact
   [subject prefix](https://docs.github.com/en/actions/reference/security/oidc#immutable-subject-claims)
   followed by `:environment:azdo-e2e`. Include immutable IDs when enabled.
3. Check that the isolated Azure DevOps organization has a free Basic seat.
   As its owner, copy [setup/main.tf](../tests/e2e/setup/main.tf) into a
   private directory outside the checkout. Use the [development override](contributing.md)
   and CLI authentication. Set `AZDO_ORG_SERVICE_URL` to the dedicated organization
   and `TF_VAR_principal_id` to the managed identity's **principal** ID. Review
   `terraform plan -out=setup.plan`, then `terraform apply setup.plan`.
   Keep the state private for maintenance and teardown. This creates a Basic
   entitlement, three private projects, project memberships and a repository
   with an inert pipeline file. Never run this bootstrap as part of the CI job.
4. Set the following GitHub environment variables. The workflow consumes no
   Azure secrets.

| Variable | Value |
| --- | --- |
| `ARM_CLIENT_ID` | Managed identity client ID |
| `ARM_TENANT_ID` | Directory tenant ID |
| `AZDO_ORG_SERVICE_URL` | Organization URL without a trailing slash |
| `E2E_PROJECTS` | Output of `terraform output -json projects` |
| `E2E_REPOSITORY` | Output of `terraform output -raw repository` |
| `E2E_IDENTITY` | Azure DevOps entitlement ID from `terraform output -raw identity` |

### Operation and cleanup

Run both commands from a trusted checkout. The workflow serializes live runs.

```sh
gh workflow run e2e.yml --ref main -f cleanup_check=true
gh workflow run e2e.yml --ref main -f cleanup_check=false
```

Both runs start with a read-only Go acceptance test, `TestAccProviderIdentityReads`.
The provider resolves the project's Readers group and verifies its Git read
permission, then reads all five project feature settings twice. The test only
invokes read callbacks. It never writes an ACL, toggles a service or requires
project administration. Both subtests must pass before the lifecycle begins.

The first run detaches one disposable variable group from state to exercise
recovery. The normal run checks an empty plan, changes the ephemeral input
without changing its revision, then rotates five write-only inputs in place.
It checks remote masking and the disabled pipeline. A separate paused definition
previews the fixture YAML with the managed identity. Independent API checks
require zero builds for both definitions. The test then imports a share
in isolated state, removes it to induce drift, restores and renames it, then
proves an independent share survives removal. Both runs scan Terraform output,
state, backups and decompressed plans for random test secrets. The owner
fixture also scans for the task name from the preview YAML.

After each apply, the runner immediately creates a fresh plan with refresh
enabled and the same inputs. A managed resource change, unexpected refresh drift,
output change or incomplete plan fails the test. The first refresh of the
parent variable group may show the secret added by its separate child resource.
The runner verifies the original variable is unchanged, the new value is
masked and the child belongs to that group at its initial revision.
The check also runs after repairing the deliberately removed share.
After teardown, the runner verifies
that a second destroy plan is empty and that no managed objects remain in state.

Enable the daily 03:37 UTC run with the **repository** variable
`E2E_NIGHTLY=true` after both runs pass. Delete the variable to disable it.
Runs remove shares before the owning endpoint and verify remote inventory.
Only a group with the exact run name and expected creator qualifies for fallback
removal. After runner loss, inspect the owner project for the exact
`tf-e2e-RUN_ID-ATTEMPT-` prefix and match IDs with the run log. Check target
references first, remove just the run's shares, then its endpoints, paused and disabled
definitions and groups. Verify the three projects and fixture repository remain.
Never upload plans, state or debug logs.

The pipeline webhook examples are planned with random, ephemeral password
and header values. CI scans the saved plan, JSON and console output for both
values. These subscriptions are never applied or used to send test events.

The draft plan also checks an atomic Git file set, an individual notification,
a secure file grant and JFrog Platform OIDC. These resources have no apply
step. The dedicated Git lifecycle used for acceptance is documented in the
[13 December notes](acceptance-2026-12-13.md).

The native workload identity service endpoint examples are plan-only in CI.
Azure DevOps manages those endpoints' federated credentials and app-only
deletion has failed in prior testing. Keep their live lifecycle supervised with
a delegated cleanup path. GitHub OIDC login alone does not test pipeline login.

## Acceptance tests

Acceptance tests in `azuredevops/internal/acceptancetests` create, update and
delete real resources when `TF_ACC=1`. Use a disposable organization and select
the test explicitly. Read its prerequisites and cleanup behavior first.
Set `AZDO_ORG_SERVICE_URL` and use the same [provider authentication](../website/docs/index.html.markdown#authentication)
as a normal Terraform run. For local work, use `az login` and `ARM_USE_CLI=true`.
The shared precheck requires no PAT. A test creating a credential-bearing service
connection may require its own separate token.

For example, the managed identity acceptance test requires the variables
listed in [its source](../azuredevops/internal/acceptancetests/resource_serviceendpoint_workload_identity_test.go),
an existing user-assigned managed identity and permissions to configure its federated
credential. After configuring those prerequisites:

```sh
make testacc \
  TESTTAGS=resource_serviceendpoint_workload_identity \
  TESTARGS='-run ^TestAccServiceEndpointWorkloadIdentity_managedIdentity$$ -count=1'
```

The doubled `$` passes a literal regex end anchor through Make.
`make testacc` loads an optional local `.env`, sets `TF_ACC=1` and uses a
120-minute timeout, configurable through `TESTTIMEOUT`. With no selectors it
targets the full inherited suite; prefer a resource tag and exact test name.
To compile the selected package without executing tests:

```sh
make test-compile TESTTAGS=resource_serviceendpoint_workload_identity
```

The [fork acceptance example](../examples/fork-acceptance/README.md) covers
sharing and write-only secrets. Record lifecycle, import, state/plan secret
exclusion and cleanup results. Unit tests alone do not establish live API
compatibility.

## Writing tests and generating mocks

Follow the nearby test files for package layout and build tags. Keep shared
helpers available to every test selection. Acceptance tests should use
`testutils.GenerateResourceName()` and verify import and destruction when the
resource supports them.

The SDK clients are mocked with [Uber GoMock](https://github.com/uber-go/mock).
Regenerate clients after changing SDK interfaces:

```sh
./scripts/generate-mocks.sh
```

The script uses the GoMock version in `go.mod` and writes `azdosdkmocks/`.
Inspect the diff and run affected tests before committing generated files.
