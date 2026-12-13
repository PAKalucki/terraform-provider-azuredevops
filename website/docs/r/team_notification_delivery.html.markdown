---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_team_notification_delivery"
description: |-
  Manages the notification delivery preference for a team.
---

# azuredevops_team_notification_delivery

Use one resource per team. The provider checks that the subscriber is a team in the selected project. It updates only the team's [delivery preference](https://learn.microsoft.com/en-us/rest/api/azure/devops/notification/subscribers/update?view=azure-devops-rest-7.1) and leaves the email address, members and subscriptions intact.

## Example Usage

```hcl
variable "project_id" { type = string }
variable "team_id" { type = string }

resource "azuredevops_team_notification_delivery" "delivery" {
  project_id          = var.project_id
  team_id             = var.team_id
  delivery_preference = "useDefault"
}
```

## Argument Reference

* `project_id` and `team_id` (required) are the project and team GUIDs. Changing either leaves the previous team's settings intact.
* `delivery_preference` (required) selects one of the following options.

| Value | Behavior |
| --- | --- |
| `useDefault` | Inherit the organization default for groups. |
| `noDelivery` | Disable default delivery. Custom subscriptions can still send notifications. |
| `eachMember` | Deliver to each team member. |
| `preferredEmailAddress` | Use the team's existing preferred address. Configure the address in Azure DevOps first. |

The team must support the requested delivery mode and allow changes. Removing the resource stops management and leaves the current preference in place. To restore inheritance, apply `useDefault` before removal.

## Attributes Reference

* `effective_delivery_preference` reports the value returned by Azure DevOps. The service can resolve `useDefault` to a concrete delivery mode. Terraform keeps the inheritance request in state. It cannot reliably distinguish inheritance from a manual override while tracking `useDefault`.
* `id` combines the project and team GUIDs.

## Import

Import reads the effective preference. If the team should inherit the default, configure `useDefault` and apply it once after import.

```shell
terraform import azuredevops_team_notification_delivery.delivery 00000000-0000-0000-0000-000000000001/00000000-0000-0000-0000-000000000002
```
