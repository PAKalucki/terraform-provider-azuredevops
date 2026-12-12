# Testing

Use the Go version required by `go.mod`. Leave `TF_ACC` unset for local checks
that must not create remote resources.

## Local checks

```sh
make build
make test
make test-workload-identity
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

The `all` tag enables older upstream tests, including known failures and compile
errors. See the [baseline comparison](acceptance-2026-12-12.md). Passing the
default and focused suites does not mean the entire inherited suite passes.

## Acceptance tests

Acceptance tests in `azuredevops/internal/acceptancetests` create, update and
delete real resources when `TF_ACC=1`. Use a disposable organization and select
the test explicitly. Read its prerequisites and cleanup behavior first.
Authentication requirements vary by test; see the
[provider authentication documentation](../website/docs/index.html.markdown).

For example, the workload-identity application test requires the variables
listed in [its source](../azuredevops/internal/acceptancetests/resource_serviceendpoint_workload_identity_test.go),
an existing app registration and permissions to configure its federated
credential. After configuring those prerequisites:

```sh
make testacc \
  TESTTAGS=resource_serviceendpoint_workload_identity \
  TESTARGS='-run ^TestAccServiceEndpointWorkloadIdentity_application$$ -count=1'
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
