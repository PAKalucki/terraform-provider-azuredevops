terraform {
  required_version = ">= 1.11"
  required_providers { azuredevops = { source = "pakalucki/azuredevops" } }
}
variable "owner" { type = string }
variable "org" { type = string }

# Only plan these examples. Endpoint-managed federated credentials need supervised cleanup.
resource "azuredevops_serviceendpoint_workload_identity" "smoke" {
  for_each               = toset(["Application", "ManagedIdentity"])
  project_id             = var.owner
  service_endpoint_name  = "plan-only-${each.key}"
  org_url                = var.org
  tenant_id              = "00000000-0000-0000-0000-000000000001"
  service_principal_id   = "00000000-0000-0000-0000-000000000002"
  object_id              = "00000000-0000-0000-0000-000000000003"
  service_principal_type = each.key
  draft                  = true
}

# Plan with ephemeral credentials. Never activate the test receivers.
variable "hook_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

variable "hook_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "azuredevops_servicehook_webhook_pipelines" "failed" {
  project_id             = var.owner
  url                    = "https://example.invalid/hooks"
  business_justification = "Notify the release team about failed runs."

  basic_auth_username            = "pipeline"
  basic_auth_password_wo         = var.hook_password
  basic_auth_password_wo_version = 1
  http_headers_wo                = jsonencode({ "X-Hook-Key" = var.hook_key })
  http_headers_wo_version        = 1

  run_state_changed_event {
    pipeline_id       = "42"
    run_state_filter  = "Completed"
    run_result_filter = "Failed"
  }
}

resource "azuredevops_servicehook_webhook_pipelines" "deployed" {
  project_id = var.owner
  url        = "https://example.invalid/stages"

  stage_state_changed_event {
    pipeline_id         = "42"
    stage_name          = "Deploy"
    stage_state_filter  = "Completed"
    stage_result_filter = "Succeeded"
  }
}
