# Contributing to the community fork

Contributions are welcome through issues and pull requests in
[PAKalucki/terraform-provider-azuredevops](https://github.com/PAKalucki/terraform-provider-azuredevops).
Contributions are made under the repository's MIT license. Preserve upstream
attribution and dependency notices. Disclose AI assistance in contributions.

This fork targets Azure DevOps Services. Prioritize managed identities and
signed-in users. Keep PAT compatibility during deprecation and preserve tests
for shared code. Azure DevOps Server, TFS and PAT-specific investigations are
outside the support scope.

## Local development

Use the Go version required by `go.mod`; Terraform 1.11+ is needed for write-only
tests. Use writable Go caches in restricted environments.

```sh
make build
make test
make coverage
python3 tests/e2e/run.py
make terrafmt-check
```

Run `golangci-lint run ./...` with the version pinned in CI.
Both unit targets enable all build tags and skip test names beginning with
`TestAcc`. Keep `TF_ACC` unset. Python 3 and Terraform 1.11+ are needed for
the offline fixture checks. See the [tracking issue](https://github.com/PAKalucki/terraform-provider-azuredevops/issues/1)
for independent work items and their verification criteria.
See [testing](testing.md) for focused acceptance commands and mock generation,
and [debugging](debugging.md) for the provider's debugger mode.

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

The [release workflow](../.github/workflows/release.yml) uses GoReleaser and GPG.
Pushing a semantic version tag such as `v2.0.1` runs the full tagged unit suite, imports
the signing key and publishes a GitHub release with platform ZIPs, a Registry
manifest, SHA256 checksums and a detached checksum signature.

Configure these repository Actions secrets before pushing a release tag:

- `GPG_PRIVATE_KEY`: the maintainer's ASCII-armored private signing key.
- `PASSPHRASE`: that key's passphrase.

GitHub provides `GITHUB_TOKEN` automatically. Repository secrets cannot be read
back through GitHub's API. Add the key in this repository's Actions settings or with
`gh secret set`; never commit it. The imported key's fingerprint selects the
signer, so the workflow does not depend on a runner's default GPG key.

Register the corresponding public key and `pakalucki/azuredevops` provider in the
Terraform Registry. After onboarding, the Registry uses tagged GitHub releases
to discover new versions; this workflow does not need a Registry API token.
See the [Registry publishing requirements](https://developer.hashicorp.com/terraform/registry/providers/publishing).

The [GoReleaser configuration](../.goreleaser.yml) builds Linux, macOS, Windows
and FreeBSD targets. It embeds `version.ProviderVersion` and declares plugin
protocol 5.0, matching this SDKv2 provider. Every ZIP contains the original
license, fork notice and vendored dependency notices.

On pull requests and pushes to `main`, the workflow validates the configuration
and builds unsigned snapshot archives with publishing and signing disabled.
Terraform loads the Linux AMD64 provider from the ZIP and validates the same
fixtures and sensitive write-only schema as the unit job.
These checks do not need signing credentials. To run the same checks locally
with the GoReleaser version pinned in the workflow:

```sh
goreleaser check
goreleaser release --snapshot --clean --skip=publish,sign --parallelism=2
```

Snapshots and generated dependency notices are ignored by Git.

A release includes notices and links to matching vendored source. Publish a new
version instead of replacing existing release binaries/checksums. Registry
onboarding is separate from GitHub release creation.
