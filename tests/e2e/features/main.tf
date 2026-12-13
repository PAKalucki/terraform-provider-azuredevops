# Schema validation only. The offline runner never plans or applies this fixture.
terraform {
  required_version = ">= 1.11"
  required_providers { azuredevops = { source = "pakalucki/azuredevops" } }
}

variable "project_id" { type = string }
variable "tenant_id" { type = string }
variable "subscription_id" { type = string }
variable "environment_id" { type = string }
variable "approver_id" { type = string }

data "azuredevops_serviceendpoint_generic_v2" "by_name" {
  for_each = toset([
    "generic", "jfrogArtifactoryService", "jfrogDistributionService",
    "jfrogPlatformService", "jfrogXrayService",
  ])
  project_id    = var.project_id
  name          = "example-${each.key}"
  expected_type = each.key
}

resource "azuredevops_serviceendpoint_azurecr" "agent" {
  project_id                             = var.project_id
  service_endpoint_name                  = "Agent registry"
  service_endpoint_authentication_scheme = "ManagedServiceIdentity"
  azurecr_spn_tenantid                   = var.tenant_id
  azurecr_subscription_id                = var.subscription_id
  azurecr_subscription_name              = "Example"
  resource_group                         = "rg-images"
  azurecr_name                           = "exampleimages"
}

resource "azuredevops_check_approval" "phase" {
  for_each             = toset(["pre_check", "post_check"])
  project_id           = var.project_id
  target_resource_id   = var.environment_id
  target_resource_type = "environment"
  approval_kind        = each.key
  approvers            = [var.approver_id]
}

resource "azuredevops_git_repository" "archive" {
  project_id         = var.project_id
  name               = "archive"
  disable_on_destroy = true
  initialization { init_type = "Clean" }
}

resource "azuredevops_servicehook_webhook_tfs" "audit" {
  project_id             = var.project_id
  url                    = "https://example.invalid/"
  business_justification = "Record push events for the release audit."
  git_push { branch = "main" }
}
