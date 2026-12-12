terraform {
  required_version = ">= 1.11"
  required_providers { azuredevops = { source = "pakalucki/azuredevops" } }
}
provider "azuredevops" { use_cli = true }
variable "secret" {
  type      = string
  sensitive = true
  ephemeral = true
}
variable "revision" { default = 1 }
variable "share_name" { default = "shared-connection" }
variable "targets" { default = ["target"] }
variable "prefix" {
  type        = string
  description = "Unique prefix for disposable acceptance projects."
}
resource "azuredevops_project" "lab" {
  for_each           = toset(["owner", "target", "target2", "unmanaged"])
  name               = "${var.prefix}-${each.key}"
  visibility         = "private"
  version_control    = "Git"
  work_item_template = "Agile"
}
resource "azuredevops_serviceendpoint_generic" "test" {
  project_id            = azuredevops_project.lab["owner"].id
  service_endpoint_name = "fork-write-only-sharing-test"
  server_url            = "https://example.invalid/"
  username              = "acceptance-only"
  password_wo           = var.secret
  password_wo_version   = var.revision
}
resource "azuredevops_serviceendpoint_project_permissions" "test" {
  project_id         = azuredevops_project.lab["owner"].id
  serviceendpoint_id = azuredevops_serviceendpoint_generic.test.id
  dynamic "project_reference" {
    for_each = var.targets
    content {
      project_id            = azuredevops_project.lab[project_reference.value].id
      service_endpoint_name = var.share_name
      description           = "Temporary fork acceptance share"
    }
  }
}
resource "azuredevops_variable_group" "test" {
  project_id = azuredevops_project.lab["owner"].id
  name       = "fork-write-only-variable-group"
  variable_wo {
    name             = "private_value"
    value_wo         = var.secret
    value_wo_version = var.revision
  }
}
output "projects" { value = { for key, p in azuredevops_project.lab : key => p.id } }
output "endpoint" { value = azuredevops_serviceendpoint_generic.test.id }
output "variable_group" { value = azuredevops_variable_group.test.id }
resource "azuredevops_serviceendpoint_generic_v2" "test" {
  project_id                          = azuredevops_project.lab["owner"].id
  name                                = "fork-write-only-map-test"
  type                                = "generic"
  server_url                          = "https://example.invalid/"
  authorization_scheme                = "UsernamePassword"
  authorization_parameters_wo         = jsonencode({ username = "acceptance-only", password = var.secret })
  authorization_parameters_wo_version = var.revision
}
resource "azuredevops_variable_group" "individual" {
  project_id = azuredevops_project.lab["owner"].id
  name       = "fork-individual-variable-test"
  variable {
    name  = "anchor"
    value = "retained"
  }
  lifecycle { ignore_changes = [variable] }
}
resource "azuredevops_variable_group_variable" "test" {
  project_id              = azuredevops_project.lab["owner"].id
  variable_group_id       = azuredevops_variable_group.individual.id
  name                    = "individual_secret"
  secret_value_wo         = var.secret
  secret_value_wo_version = var.revision
}
resource "azuredevops_git_repository" "test" {
  project_id = azuredevops_project.lab["owner"].id
  name       = "fork-pipeline-test"
  initialization { init_type = "Clean" }
}
resource "azuredevops_git_repository_file" "test" {
  repository_id  = azuredevops_git_repository.test.id
  file           = "azure-pipelines.yml"
  branch         = azuredevops_git_repository.test.default_branch
  content        = "trigger: none\npr: none\njobs:\n- job: validation\n  pool: server\n  steps:\n  - task: ManualValidation@1\n    inputs:\n      notifyUsers: ''\n"
  commit_message = "Add temporary agentless acceptance pipeline"
}
resource "azuredevops_build_definition" "test" {
  project_id = azuredevops_project.lab["owner"].id
  name       = "fork-write-only-pipeline-test"
  repository {
    repo_type   = "TfsGit"
    repo_id     = azuredevops_git_repository.test.id
    branch_name = azuredevops_git_repository.test.default_branch
    yml_path    = "azure-pipelines.yml"
  }
  variable_wo {
    name             = "pipeline_secret"
    value_wo         = var.secret
    value_wo_version = var.revision
  }
  depends_on = [azuredevops_git_repository_file.test]
}
