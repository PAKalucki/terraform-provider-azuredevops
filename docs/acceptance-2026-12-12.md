# Community fork acceptance — 2026-12-12

The fork includes upstream `36fbcd241f9d9274956b6251b5c620276893ae01` and the
workload-identity implementation from [PR #1622](https://github.com/microsoft/terraform-provider-azuredevops/pull/1622)
(`d1d6309b442db9014b4ac6e47d23a30cacc227f0`). The upstream PR branch was retained.
Implementation and validation were prepared with AI assistance.

## Local verification

Tested with Go 1.26.3, Terraform 1.14.7 and golangci-lint 2.12.0. Write-only
arguments require Terraform 1.11 or later.

| Check | Result |
| --- | --- |
| Provider build and schema validation | Passed |
| Default Go tests plus `resource_serviceendpoint_workload_identity` tagged tests | Passed |
| Sharing ownership, permission errors, partial failure recovery and rename tests | Passed |
| Write-only raw configuration, validation and state scrubbing tests | Passed |
| Pinned golangci-lint | Passed, zero issues |
| gofmt and repository terrafmt checks | Passed |
| `go mod tidy` and `go mod vendor` | No unexpected module, checksum or vendored changes |
| Release script syntax and workflow YAML parsing | Passed |
| Unsigned Linux AMD64 package | Built; checksums verified; provider notices and 72 dependency notice files included |

The provider schema exposes **70 secret write-only input paths across 43
resources**, including upstream Git-import and Azure Resource Manager write-only
inputs. Non-secret write-only control fields are excluded from this count.
See the [inventory](write-only-secrets.md).

The broader `all` build tag is **not green**. Running the same command against
unchanged upstream `36fbcd24` reproduced the graph/service-endpoint test compilation
errors, build-definition fixture mismatches and identity error-string mismatches:

```sh
go test -tags all ./azuredevops/internal/service/... ./azuredevops/internal/utils/... ./azuredevops
```

The passing targeted command, also configured in the fork's CI, is:

```sh
go test -tags resource_serviceendpoint_workload_identity ./...
```

## Live Azure DevOps checks

Tests used the maintainer's personal organization, delegated Azure CLI
authentication and four disposable private projects. No Azure infrastructure was
provisioned, no external service was called with test credentials, and no pipeline
was queued. The test pipeline definition had zero runs. The reusable configuration
is in [examples/fork-acceptance](../examples/fork-acceptance/).

| Scenario | Result |
| --- | --- |
| Add service connection shares to two target projects | Passed |
| Rename a shared connection | Passed |
| Remove one target while retaining the other | Passed |
| Preserve the owner and an independently created share during updates | Passed |
| Import into separate local state | Adopted all non-owner shares; subsequent plan empty |
| Delete a managed share outside Terraform, then plan/apply | Missing share restored; independently managed share retained |
| Delete only the sharing resource | Managed targets removed; owner connection and independently managed share retained |
| Create scalar and JSON credential service connections | Passed |
| Create group-level, standalone and pipeline secret variables | Passed; remote variables marked secret and values redacted |
| Change the ephemeral secret without changing its revision | Empty plan |
| Increment revisions on all five secret fixtures | Five in-place updates; no replacements |
| Plan after creation and after rotation | Empty plans |
| Scan current/backup state and decompressed saved plans | Three dummy secret revisions absent |

The sharing API accepts PATCH for new references, but rejected PATCH containing
an existing target. Renaming therefore uses PUT with the existing endpoint and
project-reference metadata preserved. Unit tests also cover keeping ownership
of old and requested targets after a partially failed update, allowing retry.
Mutations by this sharing resource are serialized within a provider process.

These checks verify Azure DevOps accepts credential updates and that Terraform
does not persist their values. They do not authenticate to every third-party
service supported by the 43 resources. Nested credential paths are covered by
local expansion and scrubbing tests, not by live third-party accounts.

The native workload-identity lifecycle had separate live acceptance on
2026-11-18 for PR #1622. That earlier run is not presented as a fresh live test
of this fork; its focused unit tests were rerun here. The documented app-only
federated-credential cleanup limitations still apply.

## Cleanup and publication

A reviewed saved plan removed the sharing resource first. A separate saved
destroy plan removed the remaining twelve Terraform objects, including all four
temporary projects. The state and organization inventory were verified after
cleanup; the pre-existing project was retained. Temporary local credential
caches and dummy secrets were removed after recording sanitized evidence.

The public source fork and release tooling are separate from release publication.
No version tag, signed GitHub release or Terraform Registry publication was made
as part of this acceptance run. The release workflow requires the maintainer's
own signing key and Registry onboarding.
