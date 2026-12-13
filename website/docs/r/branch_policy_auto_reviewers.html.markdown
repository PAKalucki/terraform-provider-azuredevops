---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_branch_policy_auto_reviewers"
description: |-
  Manages required reviewer policy branch policy within Azure DevOps project.
---

# azuredevops_branch_policy_auto_reviewers

Manages required reviewer policy branch policy within Azure DevOps.

## Example Usage

```hcl
resource "azuredevops_project" "example" {
  name = "Example Project"
}

resource "azuredevops_git_repository" "example" {
  project_id = azuredevops_project.example.id
  name       = "Example Repository"
  initialization {
    init_type = "Clean"
  }
}

data "azuredevops_group" "reviewers" {
  project_id = azuredevops_project.example.id
  name       = "Contributors"
}

resource "azuredevops_branch_policy_auto_reviewers" "example" {
  project_id = azuredevops_project.example.id

  enabled  = true
  blocking = true

  settings {
    auto_reviewer_ids  = [data.azuredevops_group.reviewers.group_id]
    submitter_can_vote = false
    message            = "Auto reviewer"
    path_filters       = ["*/src/*.ts"]

    scope {
      repository_id  = azuredevops_git_repository.example.id
      repository_ref = azuredevops_git_repository.example.default_branch
      match_type     = "Exact"
    }
  }
}
```

## Argument Reference

The following arguments are supported:

* `project_id` - (Required) The ID of the project in which the policy will be created.

* `settings` - (Required) A `settings` block as defined below. Configuration for the policy. This block must be defined exactly once.

---

* `enabled` - (Optional) A flag indicating if the policy should be enabled. Defaults to `true`.

* `blocking` - (Optional) A flag indicating if the policy should be blocking. This relates to the Azure DevOps terms "optional" and "required" reviewers. Defaults to `true`.


---

A `settings` block supports the following:

* `auto_reviewer_ids` - (Required) Azure DevOps identity UUIDs of required reviewers. Use `azuredevops_user_entitlement.example.id` for a user or the group’s `group_id` for a team or group. A Graph descriptor or an external directory object ID can refer to a different identifier.

* `path_filters` - (Optional) Filter path(s) on which the policy is applied. Supports absolute paths, wildcards and multiple paths. Example: /WebApp/Models/Data.cs, /WebApp/* or *.cs,/WebApp/Models/Data.cs;ClientApp/Models/Data.cs.

* `submitter_can_vote` - (Optional) Controls whether or not the submitter's vote counts. Defaults to `false`.

* `message` - (Optional) Activity feed message, Message will appear in the activity feed of pull requests with automatically added reviewers.

* `minimum_number_of_reviewers` - (Optional) Minimum number of required reviewers. Defaults to `1`.

-> **Note** Has to be greater than `0`. Can only be greater than `1` when attribute `auto_reviewer_ids` contains exactly one group! Only has an effect when attribute `blocking` is set to `true`.

* `scope` (Required) A `scope` block as defined below. Controls which repositories and branches the policy will be enabled for. This block must be defined at least once.

---

A `scope` block supports the following:

* `repository_id` - (Optional) The repository ID. Needed only if the scope of the policy will be limited to a single repository. If `match_type` is `DefaultBranch`, this should not be defined.

* `repository_ref` - (Optional) The ref pattern to use for the match when `match_type` other than `DefaultBranch`. If `match_type` is `Exact`, this should be a qualified ref such as `refs/heads/master`. If `match_type` is `Prefix`, this should be a ref path such as `refs/heads/releases`.

* `match_type` (Optional) The match type to use when applying the policy. Supported values are `Exact` (default), `Prefix` or `DefaultBranch`.

## Attributes Reference

In addition to all arguments above, the following attributes are exported:

* `id` - The ID of branch policy configuration.

## Relevant Links

- [Azure DevOps Service REST API 7.0 - Policy Configurations](https://docs.microsoft.com/en-us/rest/api/azure/devops/policy/configurations/create?view=azure-devops-rest-7.0)

## Timeouts

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 5 minutes) Used when creating the Auto Reviewers Branch Policy.
* `read` - (Defaults to 2 minute) Used when retrieving the Auto Reviewers Branch Policy.
* `update` - (Defaults to 5 minutes) Used when updating the Auto Reviewers Branch Policy.
* `delete` - (Defaults to 5 minutes) Used when deleting the Auto Reviewers Branch Policy.

## Import

Azure DevOps Branch Policies can be imported using the project ID and policy configuration ID:

```sh
terraform import azuredevops_branch_policy_auto_reviewers.example 00000000-0000-0000-0000-000000000000/10
```

Terraform tracks the policy by project and configuration ID. If someone recreates
it, verify the old ID is gone and check the new policy's ownership, type, scopes
and settings. Policies can share scopes. Back up state, remove only the stale
binding with `terraform state rm <address>` if still present, then import the
replacement ID and review `terraform plan` before applying.
