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

# Only plan these. Never subscribe a user, grant file access or install extensions.
resource "azuredevops_notification_subscription" "work" {
  project_id    = var.owner
  subscriber_id = "00000000-0000-0000-0000-000000000003"
  description   = "Plan only"
  event_type    = "ms.vss-work.workitem-changed-event"

  clause {
    field_name = "System.State"
    operator   = "="
    value      = "Active"
  }
}

resource "azuredevops_pipeline_authorization" "file" {
  project_id  = var.owner
  type        = "securefile"
  resource_id = "00000000-0000-0000-0000-000000000004"
  pipeline_id = 42
}

resource "azuredevops_serviceendpoint_jfrog_platform_v2" "oidc" {
  project_id            = var.owner
  service_endpoint_name = "plan-only-jfrog"
  url                   = "https://example.invalid"
  oidc_provider_name    = "devops"
}

resource "azuredevops_git_repository_files" "batch" {
  repository_id = "00000000-0000-0000-0000-000000000005"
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
