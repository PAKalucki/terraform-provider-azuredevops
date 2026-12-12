# Run once as the organization owner. Never apply this configuration in CI.
terraform {
  required_providers {
    azuredevops = { source = "pakalucki/azuredevops" }
  }
}

variable "principal_id" {
  description = "Object (principal) ID of the user-assigned managed identity."
  type        = string
}

resource "azuredevops_service_principal_entitlement" "ci" {
  origin_id            = var.principal_id
  account_license_type = "express"
}

resource "azuredevops_project" "lab" {
  for_each           = toset(["owner", "target", "independent"])
  name               = "tf-azdo-e2e-${each.key}"
  description        = "Private test fixture for terraform-provider-azuredevops"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
}

data "azuredevops_group" "role" {
  for_each   = azuredevops_project.lab
  project_id = each.value.id
  name       = "Contributors"
}

resource "azuredevops_group_membership" "ci" {
  for_each = data.azuredevops_group.role
  group    = each.value.descriptor
  members  = [azuredevops_service_principal_entitlement.ci.descriptor]
  mode     = "add"
}

resource "azuredevops_git_repository" "fixture" {
  project_id     = azuredevops_project.lab["owner"].id
  name           = "tf-azdo-e2e"
  default_branch = "refs/heads/main"
  initialization { init_type = "Clean" }
}

resource "azuredevops_git_repository_file" "fixture" {
  repository_id  = azuredevops_git_repository.fixture.id
  file           = "azure-pipelines.yml"
  branch         = azuredevops_git_repository.fixture.default_branch
  commit_message = "Add inert pipeline definition for provider acceptance"
  content        = <<-YAML
    trigger: none
    pr: none
    jobs:
    - job: validation
      pool: server
      steps:
      - task: ManualValidation@1
        inputs:
          notifyUsers: ''
  YAML
}

output "projects" {
  value = { for key, project in azuredevops_project.lab : key => project.id }
}

output "repository" {
  value = azuredevops_git_repository.fixture.id
}

output "identity" {
  value = azuredevops_service_principal_entitlement.ci.id
}
