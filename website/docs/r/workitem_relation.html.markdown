---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_workitem_relation"
description: |-
  Manages a related or dependency link between two work items.
---

# azuredevops_workitem_relation

Manage each relationship once. Azure Boards adds the reverse link on the other work item. For parent and child relationships, use `parent_id` on `azuredevops_workitem`.

## Example Usage

Work item 102 follows work item 101. When creating the items with Terraform, use the `id` attributes of the two `azuredevops_workitem` resources in place of the numbers.

```hcl
variable "project_id" { type = string }

resource "azuredevops_workitem_relation" "delivery" {
  project_id    = var.project_id
  source_id     = 101
  relation_type = "successor"
  target_id     = 102
}
```

## Argument Reference

All four arguments are required. Changing any argument replaces the link.

* `project_id` is the GUID of the source project.
* `source_id` and `target_id` are distinct positive work item IDs within the organization.
* `relation_type` describes the target relative to the source.

| Type | Meaning | Reverse link |
| --- | --- | --- |
| `related` | The two items are related. | `related` |
| `successor` | The target follows the source. | `predecessor` |
| `predecessor` | The target precedes the source. | `successor` |

Terraform reads the current links and checks the source revision in the [work item update](https://learn.microsoft.com/en-us/rest/api/azure/devops/wit/work-items/update?view=azure-devops-rest-7.1). If another editor changes the revision, refresh and review a new plan. Removing this resource removes the relationship in both directions and keeps both work items.

## Import

Import an existing relationship by its `project_id/source_id/relation_type/target_id`. This ID stays the same when Azure Boards reorders the links.

```shell
terraform import azuredevops_workitem_relation.delivery 00000000-0000-0000-0000-000000000001/101/successor/102
```
