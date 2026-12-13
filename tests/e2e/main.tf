terraform {
  required_version = ">= 1.11"
  required_providers { azuredevops = { source = "pakalucki/azuredevops" } }
}
variable "prefix" { type = string }
variable "projects" { type = map(string) }
variable "repository" { type = string }
variable "revision" { type = number }
variable "secret" {
  type      = string
  sensitive = true
  ephemeral = true
}

data "azuredevops_project" "owner" {
  project_id = var.projects.owner
  lifecycle {
    postcondition {
      condition     = self.name == "tf-azdo-e2e-owner"
      error_message = "Expected a dedicated E2E project."
    }
  }
}

resource "azuredevops_serviceendpoint_generic" "test" {
  project_id            = var.projects.owner
  service_endpoint_name = "${var.prefix}-write-only-sharing-test"
  server_url            = "https://example.invalid/"
  username              = "acceptance-only"
  password_wo           = var.secret
  password_wo_version   = var.revision
}

resource "azuredevops_variable_group" "test" {
  project_id = var.projects.owner
  name       = "${var.prefix}-write-only-variable-group"
  variable_wo {
    name             = "private_value"
    value_wo         = var.secret
    value_wo_version = var.revision
  }
}

resource "azuredevops_serviceendpoint_generic_v2" "test" {
  project_id                          = var.projects.owner
  name                                = "${var.prefix}-write-only-map-test"
  type                                = "generic"
  server_url                          = "https://example.invalid/"
  authorization_scheme                = "UsernamePassword"
  authorization_parameters_wo         = jsonencode({ username = "acceptance-only", password = var.secret })
  authorization_parameters_wo_version = var.revision
}

resource "azuredevops_variable_group" "individual" {
  project_id = var.projects.owner
  name       = "${var.prefix}-individual-variable-test"
  variable {
    name  = "anchor"
    value = "retained"
  }
  lifecycle { ignore_changes = [variable] }
}

resource "azuredevops_variable_group_variable" "test" {
  project_id              = var.projects.owner
  variable_group_id       = azuredevops_variable_group.individual.id
  name                    = "individual_secret"
  secret_value_wo         = var.secret
  secret_value_wo_version = var.revision
}

resource "azuredevops_build_definition" "test" {
  project_id = var.projects.owner
  name       = "${var.prefix}-write-only-pipeline-test"
  repository {
    repo_type   = "TfsGit"
    repo_id     = var.repository
    branch_name = "refs/heads/main"
    yml_path    = "azure-pipelines.yml"
  }
  variable_wo {
    name             = "pipeline_secret"
    value_wo         = var.secret
    value_wo_version = var.revision
  }
  queue_status = "disabled"
  features { skip_first_run = true }
}

# Read the credential-bearing connection via the public metadata data source.
data "azuredevops_serviceendpoint_generic_v2" "metadata" {
  project_id    = var.projects.owner
  id            = azuredevops_serviceendpoint_generic_v2.test.id
  expected_type = "generic"
  lifecycle {
    postcondition {
      condition     = self.authorization_scheme == "UsernamePassword" && length(self.authorization_parameters) == 0
      error_message = "The endpoint lookup must return the scheme without credentials."
    }
  }
}
