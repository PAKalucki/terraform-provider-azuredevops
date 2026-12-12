# Contributing to the community fork

Contributions are welcome through issues and pull requests in
[PAKalucki/terraform-provider-azuredevops](https://github.com/PAKalucki/terraform-provider-azuredevops).
Contributions are made under the repository's MIT license. Preserve upstream
attribution and dependency notices. Microsoft CLA, support and internal release
processes do not apply to this fork. Disclose AI assistance in contributions.

## Local development

Use the Go version required by `go.mod`; Terraform 1.11+ is needed for write-only
tests. Use writable Go caches in restricted environments.

```sh
go build -o ./bin/terraform-provider-azuredevops .
go test ./...
go test -tags resource_serviceendpoint_workload_identity ./...
make fmtcheck
make terrafmt-check
```

Run `golangci-lint run ./...` with the version pinned in CI.
The `all` build tag enables older upstream unit tests, some of which currently
fail or no longer compile on unchanged upstream. See the [acceptance evidence](acceptance-2026-12-12.md)
for baseline comparison; the focused command above exercises the new resource.
Live tests additionally require `TF_ACC=1`; leave it unset for ordinary checks.

For local Terraform execution, point `TF_CLI_CONFIG_FILE` to a file containing
an absolute path to the build directory:

```hcl
provider_installation {
  dev_overrides {
    "pakalucki/azuredevops" = "/absolute/path/to/terraform-provider-azuredevops/bin"
  }
  direct {}
}
```

Use a disposable organization/project for acceptance tests. Never run the full
live acceptance suite against an existing organization without reviewing its
scope. Record create, update, import, state/plan secret exclusion and cleanup
results. Mock tests do not establish live API compatibility.

## Releases

The release workflow packages tagged versions using `scripts/package-release.sh`.
It requires the maintainer's own `GPG_PRIVATE_KEY` and `GPG_PASSPHRASE` secrets.
Register the corresponding public key in the Terraform Registry before publishing
there. The workflow never reuses Microsoft's signing identity.

A release includes notices and links to matching vendored source. Publish a new
version instead of replacing existing release binaries/checksums. Registry
onboarding is separate from GitHub release creation.
