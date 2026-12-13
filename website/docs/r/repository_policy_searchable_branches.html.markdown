---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_repository_policy_searchable_branches"
description: |-
  Selects additional branches for Code Search in a Git repository.
---

# azuredevops_repository_policy_searchable_branches

Configure the additional branches to index for one Azure Repos Git repository. Enable [Code Search](https://learn.microsoft.com/en-us/azure/devops/repos/git/repository-settings?view=azure-devops) in the organization and use existing branches. The default branch is already included. Terraform checks the stored policy. Indexing runs separately.

## Example Usage

```hcl
variable "project_id" { type = string }
variable "repository_id" { type = string }

resource "azuredevops_repository_policy_searchable_branches" "release" {
  project_id          = var.project_id
  repository_ids      = [var.repository_id]
  searchable_branches = ["release/stable", "Release/Next"]
}
```

## Argument Reference

* `project_id` (required) is the project ID.
* `repository_ids` (required) is a list containing a single repository GUID. A change to the project or repository replaces the policy.
* `searchable_branches` (required) is a set of one to five additional branch names. Case matters and order is ignored. Prefer short names. The policy API also stores `refs/heads/` prefixes verbatim. Keep the existing spelling when importing.
* `enabled` and `blocking` (optional) are the policy-wide flags. Both default to `true`.

## Attributes Reference

* `id` is the numeric policy configuration ID.

## Import

Use the project GUID and policy configuration ID. The configuration must contain `searchBranches` with a single repository scope.

```shell
terraform import azuredevops_repository_policy_searchable_branches.release 00000000-0000-0000-0000-000000000001/71
```

Creation stops if a Git repository settings policy already covers that repository. Match the existing flags when importing a policy shared with other settings. Terraform preserves those settings and refuses changes to shared flags. Removing this resource clears the branch list from a shared policy or deletes a policy dedicated to searchable branches.
