---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_git_repository_files"
description: |-
  Commit a group of text or binary files together on one existing branch.
---

# azuredevops_git_repository_files

Commit a group of text or binary files together on one existing branch.

## Example Usage

```hcl
resource "azuredevops_git_repository_files" "batch" {
  repository_id = var.repository_id
  branch        = "refs/heads/main"

  file {
    path    = "docs/overview.md"
    content = "Overview\n"
  }
  file {
    path             = "assets/data.bin"
    content_encoding = "base64"
    content          = "/wA="
  }
}
```

## Argument Reference

* `repository_id` and `branch` (required) select the repository GUID and branch. Use a short name or `refs/heads/...`. Changing either replaces the resource.
* `file` (required, repeated) specifies a unique repository-relative `path` and string `content`. Use forward slashes with no leading slash, dot segments or empty segments. Set `content_encoding` to `text` (the default, UTF-8) or `base64` (standard padded encoding without line breaks). Use `filebase64` for binaries. Terraform stores these values in state. Keep secrets out.
* `commit_message` defaults to `Update managed files`. Removing a block deletes that path in the update commit. `delete_commit_message` defaults to `Delete managed files` and applies when destroying the whole resource.

Use one set per branch. Give each path a single owner, including across states and `azuredevops_git_repository_file`. The provider refuses to adopt existing files on create. Reordering blocks or changing only a message makes no commit. The provider reads the current branch tip, checks managed bytes against the refreshed plan and submits one [Git push](https://learn.microsoft.com/en-us/rest/api/azure/devops/git/pushes/create?view=azure-devops-rest-7.1) with that expected tip. If another writer wins, review a refreshed plan before retrying. Unrelated paths and the branch survive deletion.

## Import

Use the repository GUID and branch followed by a query with one `file=encoding:path` entry per path in configuration order. URL-encode reserved characters in paths. Import reads only the listed files. The ID in state is `repository_id/short_branch`. Custom messages are local settings and a subsequent apply can record them without a push.

```shell
terraform import azuredevops_git_repository_files.batch '00000000-0000-0000-0000-000000000005/refs/heads/main?file=text:docs/overview.md&file=base64:assets/data.bin'
```
