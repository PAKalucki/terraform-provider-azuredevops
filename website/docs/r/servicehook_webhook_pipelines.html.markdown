---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_servicehook_webhook_pipelines"
description: |-
  Sends pipeline run or stage state events to an HTTPS webhook.
---

# azuredevops_servicehook_webhook_pipelines

Configure one event block per subscription. The examples use reserved example addresses. Replace them with public HTTPS URLs for receivers you control. The provider creates [service hook subscriptions](https://learn.microsoft.com/en-us/rest/api/azure/devops/hooks/subscriptions/create?view=azure-devops-rest-7.1) without sending test events. Azure DevOps delivers matching events after creation.

## Example Usage

```hcl
variable "project_id" { type = string }

variable "hook_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

variable "hook_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "azuredevops_servicehook_webhook_pipelines" "failed" {
  project_id             = var.project_id
  url                    = "https://example.invalid/hooks"
  business_justification = "Notify the release team about failed runs."

  basic_auth_username            = "pipeline"
  basic_auth_password_wo         = var.hook_password
  basic_auth_password_wo_version = 1
  http_headers_wo                = jsonencode({ "X-Hook-Key" = var.hook_key })
  http_headers_wo_version        = 1

  run_state_changed_event {
    pipeline_id       = "42"
    run_state_filter  = "Completed"
    run_result_filter = "Failed"
  }
}

resource "azuredevops_servicehook_webhook_pipelines" "deployed" {
  project_id = var.project_id
  url        = "https://example.invalid/stages"

  stage_state_changed_event {
    pipeline_id         = "42"
    stage_name          = "Deploy"
    stage_state_filter  = "Completed"
    stage_result_filter = "Succeeded"
  }
}
```

## Argument Reference

* `project_id` (required) is the project GUID. Changing it replaces the subscription.
* `url` (required) is the HTTPS destination without user info, query or fragment. Keep secrets out of the URL and business justification.
* `run_state_changed_event` accepts `pipeline_id`, `run_state_filter` (`InProgress`, `Canceling` or `Completed`) and `run_result_filter` (`Canceled`, `Failed` or `Succeeded`).
* `stage_state_changed_event` accepts `pipeline_id`, `stage_name`, `stage_state_filter` (`NotStarted`, `Waiting`, `Running` or `Completed`) and `stage_result_filter` (`Canceled`, `Failed`, `Rejected`, `Skipped` or `Succeeded`).
* Choose exactly one event block. All filters within it are optional. Omitting `pipeline_id` includes all pipelines in the project.
* `business_justification` accepts up to 1024 characters. Set it to `""` to clear it.
* `resource_version` defaults to `5.1-preview.1`. `accept_untrusted_certs` defaults to `false`.
* `resource_details_to_send` accepts `all`, `minimal` or `none`. `messages_to_send` and `detailed_messages_to_send` accept `all`, `text`, `html`, `markdown` or `none`. All three default to `all`.

## Credentials and headers

Use Terraform 1.11 or later with `basic_auth_password_wo` and `http_headers_wo`. Encode the header map as a JSON string. Set the corresponding `_wo_version` to a positive integer and increase it to rotate the value. Supply the values on every apply. `basic_auth_username` is optional and stored in state.

The alternative `basic_auth_password` string and `http_headers` map are sensitive but stored in state. API responses cannot be used to recover these values or detect their drift. The provider discards returned headers and passwords.

## Import

Use the subscription GUID. Restore any credentials and headers in configuration before updating an imported subscription. Azure DevOps replaces the consumer settings on update.

```shell
terraform import azuredevops_servicehook_webhook_pipelines.failed 00000000-0000-0000-0000-000000000001
```
