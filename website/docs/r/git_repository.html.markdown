---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_git_repository"
description: |-
  Manages a git repository within Azure DevOps organization.
---

# azuredevops_git_repository

Manages a git repository within Azure DevOps.


~>**NOTE** Importing an existing repository and running `terraform plan` will detect a difference on the `initialization` block. The `plan` and `apply` will then attempt to update the repository based on the `initialization` configurations. It may be necessary to ignore the `initialization` block from `plan` and `apply` to support configuring existing repositories imported into Terraform state.<br>

~>**NOTE** 1. `initialization.init_type` is `Uninitialized`: Changing `source_type` or `source_url` will not recreate the repository, but initialize the repository.   <br>2. `initialization.init_type` is not `Uninitialized`:
<br>&nbsp;&nbsp;&nbsp;&nbsp;1) Updating `init_type` will recreate the repository
<br>&nbsp;&nbsp;&nbsp;&nbsp;2) Updating `source_type` or `source_url` will recreate the repository


```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
}

resource "azuredevops_git_repository" "example" {
  project_id     = azuredevops_project.example.id
  name           = "Example Git Repository"
  default_branch = "refs/heads/main"
  initialization {
    init_type = "Clean"
  }
  lifecycle {
    ignore_changes = [
      # Ignore changes to initialization to support importing existing repositories
      # Given that a repo now exists, either imported into terraform state or created by terraform,
      # we don't care for the configuration of initialization against the existing resource
      initialization,
    ]
  }
}
```

## Example Usage

### Create Git repository

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
}

resource "azuredevops_git_repository" "example" {
  project_id = azuredevops_project.example.id
  name       = "Example Empty Git Repository"
  initialization {
    init_type = "Clean"
  }
}
```

### Initialize the empty repository created with a project

Azure DevOps creates a Git repository with the project name. After the project exists,
add this resource and import that repository before applying. Creating another repository
with the same name will fail.

```hcl
resource "azuredevops_git_repository" "initial" {
  project_id     = azuredevops_project.example.id
  name           = azuredevops_project.example.name
  default_branch = "refs/heads/main"

  initialization {
    init_type = "Clean"
  }
}
```

```sh
terraform import azuredevops_git_repository.initial "Example Project/Example Project"
terraform plan
```

Check that the plan updates the imported repository in place. Leave `initialization`
out of `ignore_changes` for this first apply. If the repository has no default branch
and its size is zero or absent, `Clean` creates the first commit with a README on
`refs/heads/main`. You can then manage files on that branch.

### Configure an existing populated Git repository imported into Terraform state

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
}

resource "azuredevops_git_repository" "example" {
  project_id     = azuredevops_project.example.id
  name           = "Example Git Repository"
  default_branch = "refs/heads/main"
  initialization {
    init_type = "Clean"
  }
  lifecycle {
    ignore_changes = [
      # Ignore changes to initialization to support importing existing repositories
      # Given that a repo now exists, either imported into terraform state or created by terraform,
      # we don't care for the configuration of initialization against the existing resource
      initialization,
    ]
  }
}
```

### Create Fork of another Azure DevOps Git repository

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
}

resource "azuredevops_git_repository" "example" {
  project_id     = azuredevops_project.example.id
  name           = "Example Git Repository"
  default_branch = "refs/heads/main"
  initialization {
    init_type = "Clean"
  }
}

resource "azuredevops_git_repository" "example-fork" {
  project_id           = azuredevops_project.example.id
  name                 = "Example Fork Repository"
  parent_repository_id = azuredevops_git_repository.example.id
  initialization {
    init_type = "Fork"
  }
}
```

### Create Import from another Git repository

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
}

resource "azuredevops_git_repository" "example" {
  project_id     = azuredevops_project.example.id
  name           = "Example Git Repository"
  default_branch = "refs/heads/main"
  initialization {
    init_type = "Clean"
  }
}

resource "azuredevops_git_repository" "example-import" {
  project_id = azuredevops_project.example.id
  name       = "Example Import Repository"
  initialization {
    init_type   = "Import"
    source_type = "Git"
    source_url  = "https://github.com/PAKalucki/terraform-provider-azuredevops.git"
  }
}
```

### Import from a Private Repository

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
}

resource "azuredevops_git_repository" "example" {
  project_id     = azuredevops_project.example.id
  name           = "Example Git Repository"
  default_branch = "refs/heads/main"
  initialization {
    init_type = "Clean"
  }
}

resource "azuredevops_serviceendpoint_generic_git" "example-serviceendpoint" {
  project_id            = azuredevops_project.example.id
  repository_url        = "https://dev.azure.com/org/project/_git/repository"
  username              = "username"
  password              = "<password>/<PAT>"
  service_endpoint_name = "Example Generic Git"
  description           = "Managed by Terraform"
}

# with service connection
resource "azuredevops_git_repository" "example-import" {
  project_id = azuredevops_project.example.id
  name       = "Example Import Existing Repository"
  initialization {
    init_type             = "Import"
    source_type           = "Git"
    source_url            = "https://dev.azure.com/example-org/private-repository.git"
    service_connection_id = azuredevops_serviceendpoint_generic_git.example-serviceendpoint.id
  }
}

# with username/password
resource "azuredevops_git_repository" "example-import2" {
  project_id = azuredevops_project.example.id
  name       = "Example Import Existing Repository"
  initialization {
    init_type   = "Import"
    source_type = "Git"
    source_url  = "https://dev.azure.com/example-org/private-repository.git"
    username    = "username"
    password    = "password"
  }
}
```

### Disable a Git repository

```hcl
resource "azuredevops_project" "example" {
  name               = "Example Project"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
}

resource "azuredevops_git_repository" "example" {
  project_id = azuredevops_project.example.id
  name       = "Example Empty Git Repository"
  disabled   = true
  initialization {
    init_type = "Clean"
  }
}
```

### Initialize the existing project repository

Wait for the Git project to expose its default repository. Verify the repository GUID and actual name, especially after renaming a project. TFVC projects have no default Git repository to initialize. Import the repository before the first apply.

```hcl
resource "azuredevops_git_repository" "default" {
  project_id = var.project_id
  name       = var.repository_name

  initialization {
    init_type = "Uninitialized"
  }

  lifecycle {
    prevent_destroy = true
  }
}
```

```shell
terraform import azuredevops_git_repository.default PROJECT_GUID/REPOSITORY_GUID
```

Review an in-place plan, apply it and confirm the next plan is empty. On an empty repository change `init_type` to `Clean`, optionally set `default_branch` to a full ref such as `refs/heads/main`, and review the plan again. Without an explicit branch the initializer uses `refs/heads/master`. It adds a README and requires that the first ref is absent. If the push conflicts, refresh and inspect existing history before retrying. Avoid running multiple initializers.

Import transfers **repository ownership** to Terraform. Keep the lifecycle guard in configuration. To relinquish ownership without deleting the repository use a Terraform `removed` block with `destroy = false`. Removing the resource block also removes its lifecycle guard.

## Argument Reference

The following arguments are supported:

* `project_id` - (Required) The project ID or project name.

* `name` - (Required) The name of the git repository.

* `initialization` - (Required) A `initialization` block as documented below.

---

* `parent_repository_id` - (Optional) The source repository ID. Required for `Fork`. For compatibility, `Uninitialized` with a parent also creates a fork. Omit the parent for `Clean`, `Import`, or an empty repository. This setting only applies during creation. It cannot turn an existing repository into a fork or change its parent. Check `is_fork` on repositories created with older provider versions.

* `disable_on_destroy` - (Optional) Set to `true` to disable the repository and retain its history when Terraform removes or replaces this resource. Defaults to `false` (delete). Apply this setting before removing the resource. Changing the setting alone does not update the remote repository.

  Terraform verifies the disabled status before releasing the repository from state. A failed disable never falls back to deletion. Retained repositories still occupy their names, so replacement or recreation under the same name can fail. To resume management, import by project and repository ID, set `disabled = true` to keep it disabled, then change `disabled` to `false` to re-enable it. Reapply `disable_on_destroy` after import. Retention does not protect against removal of the entire project or destruction of separately managed files or branches.

* `disabled` - (Optional) The ability to disable or enable the repository. Defaults to `false`.

---

A `initialization` - block supports the following:

* `init_type` - (Required) The type of repository to create. Valid values are `Uninitialized`, `Clean`, `Fork` and `Import`.

* `source_type` - (Optional) Type of the source repository. Used if the `init_type` is `Import`. Valid values: `Git`.

* `source_url` - (Optional) The URL of the source repository. Used if the `init_type` is `Import`.

* `service_connection_id` (Optional) The ID of service connection used to authenticate to a private repository for import initialization. Conflicts with `username` and `password`.

* `username` (Optional) The username used to authenticate to a private repository for import initialization. Conflicts with `service_connection_id`.

* `password` (Optional) The password used to authenticate to a private repository for import initialization. Conflicts with `service_connection_id`. Note: This is a write-only attribute, which allows ephemeral resources to be used.

    ~>**Note** At least `service_connection_id` or `username/password` needs to be set to import private repository.

## Attributes Reference

In addition to all arguments above, except `initialization`, the following attributes are exported:

* `id` - The ID of the Git repository.
* `default_branch` - The ref of the default branch. Will be used as the branch name for initialized repositories.
* `is_fork` - True if the repository was created as a fork.
* `remote_url` - Git HTTPS URL of the repository
* `size` - Size in bytes.
* `ssh_url` - Git SSH URL of the repository.
* `url` - REST API URL of the repository.
* `web_url` - Web link to the repository.

## Relevant Links

- [Azure DevOps Service REST API 7.0 - Git Repositories](https://docs.microsoft.com/en-us/rest/api/azure/devops/git/repositories?view=azure-devops-rest-7.0)

## Timeouts

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 10 minutes) Used when creating the Git Repository.
* `read` - (Defaults to 5 minute) Used when retrieving the Git Repository.
* `update` - (Defaults to 10 minutes) Used when updating the Git Repository.
* `delete` - (Defaults to 10 minutes) Used when deleting the Git Repository.

## Import

Azure DevOps Repositories can be imported using the repo name or by the repo Guid e.g.

```sh
terraform import azuredevops_git_repository.example projectName/repoName
```

or

```sh
terraform import azuredevops_git_repository.example projectName/00000000-0000-0000-0000-000000000000
```

## Legacy PAT scopes (deprecated)
- **Code**: Read, Create, & Manage.
