# Debugging

For ordinary local development, use the build and Terraform development
override in [contributing](contributing.md). You can debug a focused Go test
directly in your editor; enable `TF_ACC=1` only when intentionally running a
live acceptance test.

## Provider debugger

The provider already supports `-debug`. With Delve installed, build without
compiler optimizations and start an interactive debugging session:

```sh
go build -gcflags='all=-N -l' -o ./bin/terraform-provider-azuredevops .
dlv exec ./bin/terraform-provider-azuredevops -- -debug
```

Set breakpoints, then run `continue` in Delve. The provider prints a
`TF_REATTACH_PROVIDERS` assignment for
`registry.terraform.io/pakalucki/azuredevops`.

In a second terminal, export that exact assignment and run Terraform against
your development configuration. The PID and socket are specific to the running
debug session; copy fresh output each time. Unset `TF_REATTACH_PROVIDERS` when
finished. See HashiCorp's [provider debugging guide](https://developer.hashicorp.com/terraform/plugin/debugging)
for editor configurations and alternative Delve setups.

## Logging

Enable provider logs for a single command when diagnosing API behavior:

```sh
TF_LOG_PROVIDER=DEBUG terraform plan
```

Logs can contain credentials and request or response data, including values
excluded from Terraform state. Redact logs before sharing them and follow
[SECURITY.md](../SECURITY.md) for vulnerability reports.

## Notification request tracing

Set `TF_LOG_PROVIDER=TRACE` temporarily for a local reproduction. The subscription
adapter records failed operations with a method, duration and available status.
A correlation ID is included only when present and parseable as a GUID. The SDK
usually discards the response on failure. The [coverage notes](provider-feasibility-2026-12-13.md#82-request-diagnostics)
explain the limits. Treat the full trace as sensitive, disable tracing after
reproduction and avoid posting raw logs.
