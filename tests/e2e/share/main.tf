terraform {
  required_version = ">= 1.11"
  required_providers { azuredevops = { source = "pakalucki/azuredevops" } }
}
variable "prefix" { type = string }
variable "projects" { type = map(string) }
variable "endpoint" { type = string }
variable "target" { type = string }
variable "suffix" { type = string }

resource "azuredevops_serviceendpoint_project_permissions" "test" {
  project_id         = var.projects.owner
  serviceendpoint_id = var.endpoint
  project_reference {
    project_id            = var.projects[var.target]
    service_endpoint_name = "${var.prefix}-${var.target}-${var.suffix}"
    description           = "Temporary project share"
  }
}
