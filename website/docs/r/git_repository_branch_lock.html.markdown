---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_git_repository_branch_lock"
description: |-
  Manages a lock on an existing Azure Repos Git branch.
---

# azuredevops_git_repository_branch_lock

Lock an existing branch without managing its commits or lifetime. Removing this resource unlocks the branch. The provider sends only the lock bit and checks that the returned commit matches the original tip.

## Example Usage

```hcl
variable "repository_id" {
  type = string
}

resource "azuredevops_git_repository_branch_lock" "release" {
  repository_id = var.repository_id
  branch        = "release/stable"
}
```

## Argument Reference

* `repository_id` (required) is the repository GUID.
* `branch` (required) is the case-sensitive short name or the full `refs/heads/` name. `release/stable` and `refs/heads/release/stable` identify the same branch.

Changing the target replaces the lock. A manual unlock removes the lock from state on refresh. Terraform then proposes to lock the branch again if the resource remains configured. It cannot recreate a deleted branch.

## Attributes Reference

* `id` combines the repository GUID and short branch name.
* `locked_by` is the Azure DevOps identity ID of the lock owner. A change of owner stops refresh and unlock operations. Resolve ownership before continuing. Azure DevOps does not expose a unique lock generation. Avoid concurrent lock changes during apply.

## Permissions and import

The caller needs read access and **Contribute** on the branch to lock it. Unlocking another user's lock also requires **Remove others' locks**. See [Git permissions](https://learn.microsoft.com/en-us/azure/devops/organizations/security/permissions?view=azure-devops).

Creation refuses an existing lock, including one held by the caller. Import explicitly adopts it and authorizes Terraform to unlock it on removal. To give up management while retaining the lock, remove it from state without destroying it.

```sh
terraform import azuredevops_git_repository_branch_lock.release 00000000-0000-0000-0000-000000000001/release/stable
```
