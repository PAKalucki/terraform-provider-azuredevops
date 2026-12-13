---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_git_repository_file"
description: |-
  Manage files within an Azure DevOps Git repository.
---

# azuredevops_git_repository_file

Manage files within an Azure DevOps Git repository.

## Example Usage

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
}

resource "azuredevops_git_repository" "example" {
  project_id = azuredevops_project.example.id
  name       = "Example Git Repository"
  initialization {
    init_type = "Clean"
  }
}

resource "azuredevops_git_repository_file" "example" {
  repository_id       = azuredevops_git_repository.example.id
  file                = ".gitignore"
  content             = "**/*.tfstate"
  branch              = "refs/heads/master"
  commit_message      = "First commit"
  overwrite_on_create = false
}
```

### Binary content

```hcl
variable "repository_id" {
  type = string
}

resource "azuredevops_git_repository_file" "icon" {
  repository_id    = var.repository_id
  branch           = "refs/heads/main"
  file             = "assets/icon.png"
  content_encoding = "base64"
  content          = filebase64("${path.module}/icon.png")
}
```

### Author Email Pattern
```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
}

resource "azuredevops_git_repository" "example" {
  project_id = azuredevops_project.example.id
  name       = "Example Git Repository"
  initialization {
    init_type = "Clean"
  }
}

resource "azuredevops_repository_policy_author_email_pattern" "example" {
  project_id            = azuredevops_project.example.id
  enabled               = true
  blocking              = true
  author_email_patterns = ["auhtor@test.com"]
  repository_ids        = [azuredevops_git_repository.example.id]
}


resource "azuredevops_git_repository_file" "example" {
  repository_id       = azuredevops_git_repository.example.id
  file                = ".gitignore"
  content             = "**/*.tfstate"
  branch              = "refs/heads/master"
  commit_message      = "First commit"
  overwrite_on_create = false
  author_name         = "authorname"
  author_email        = "auhtor@test.com"
  depends_on          = [azuredevops_repository_policy_author_email_pattern.example]
}
```

## Argument Reference

The following arguments are supported:

* `repository_id` - (Required) The ID of the Git repository.

* `file` - (Required) The path of the file to manage.
 
* `content` - (Required) The file content.
* `content_encoding` (optional) defaults to `text`. Use `base64` for small binary files with standard padding and no line breaks. Refresh reads raw bytes at the selected commit and stores canonical base64. A remote edit appears as a change on the next plan. The usual `overwrite_on_create` and deletion rules apply.

Base64 increases state size by roughly one third and provides no secrecy. Keep confidential files out of configuration, Git and Terraform state.

---

* `branch` - (Optional) Git branch (defaults to `refs/heads/master`). The branch must already exist, it will not be created if it does not already exist.

* `commit_message` - (Optional) Commit message when adding or updating the managed file.

* `delete_commit_message` - (Optional) Commit message used on destroy. Defaults to `Delete <file>`, including after import. Changing this alone makes no commit. Include a pipeline skip directive here separately if needed.

* `overwrite_on_create` - (Optional) Enable overwriting an existing file on the selected branch (defaults to `false`). Terraform rechecks the file on each retry if the branch changes concurrently.

* `author_name` - (Optional) The name of the author.

* `author_email` - (Optional) The email of the author.

* `committer_name` - (Optional) The name of the committer.

* `committer_email` - (Optional) The email of the committer.

## Attributes Reference

The following attributes are exported:

* `id` - The ID of the git repository file in format of `repository ID/file`

* `commit_message` - Message of the latest commit that changed this file on the selected branch. The author and committer fields also come from that commit.

* `author_name` - The name of the author.

* `author_email` - The email of the author.

* `committer_name` - The name of the committer.

* `committer_email` - The email of the committer.

## Timeouts

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 10 minutes) Used when creating the Git Repository File.
* `read` - (Defaults to 5 minute) Used when retrieving the Git Repository File.
* `update` - (Defaults to 10 minutes) Used when updating the Git Repository File.
* `delete` - (Defaults to 10 minutes) Used when deleting the Git Repository File.

## Import

Repository files can be imported using a combination of the `repository ID` and `file`, e.g.

```sh
terraform import azuredevops_git_repository_file.example 00000000-0000-0000-0000-000000000000/.gitignore
```

To import a file from a branch other than `master`, append `:` and the branch name, e.g.

```sh
terraform import azuredevops_git_repository_file.example 00000000-0000-0000-0000-000000000000/.gitignore:refs/heads/master
```

Prefix the import ID with `base64:` to read bytes from the first refresh. Match `content_encoding = "base64"` in configuration. Existing import IDs retain text mode.

```sh
terraform import azuredevops_git_repository_file.icon base64:00000000-0000-0000-0000-000000000001/assets/icon.png:refs/heads/main
```

## Relevant Links

- [Azure DevOps Service REST API 7.0 - Git API](https://docs.microsoft.com/en-us/rest/api/azure/devops/git/?view=azure-devops-rest-7.0)
