---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_notification_subscription"
description: |-
  Manage a custom project notification for one Azure DevOps user.
---

# azuredevops_notification_subscription

Manage a custom project notification for one Azure DevOps user.

## Example Usage

```hcl
resource "azuredevops_notification_subscription" "work" {
  project_id    = var.project_id
  subscriber_id = var.subscriber_id
  description   = "Active work items"
  event_type    = "ms.vss-work.workitem-changed-event"

  clause {
    field_name = "System.State"
    operator   = "="
    value      = "Active"
  }
}
```

## Argument Reference

* `project_id`, `subscriber_id` and `event_type` are required and changing them replaces the subscription. Supply the project GUID, Azure DevOps user identity GUID and event type ID. Use a user with a default email destination.
* `description` is required. `channel` defaults to `EmailHtml`, the only supported value. Redacted email addresses stay out of state. Group delivery, custom destinations, built-in subscriptions, grouped expressions and service-disabled subscriptions are excluded.
* `enabled` defaults to `true`. The [create API](https://learn.microsoft.com/en-us/rest/api/azure/devops/notification/subscriptions/create?view=azure-devops-rest-7.1) creates an enabled subscription. Apply `false` only to an existing subscription. Creation may start sending mail immediately.
* `clause` is an ordered, optional filter. Each block requires `field_name`, `operator` and `value` supported by that event type. From the second block, `logical_operator` accepts `AND` (default) or `OR`. Omitting all clauses selects all matching project events. Use non-sensitive filter values.

Team routing is managed by `azuredevops_team_notification_delivery`. Use a service hook for outbound HTTP delivery.

## Import

Use the server-assigned numeric subscription ID. Verify project, user and event before applying. An unrelated subscription cannot be substituted on refresh or update.

```shell
terraform import azuredevops_notification_subscription.work 114711
```
