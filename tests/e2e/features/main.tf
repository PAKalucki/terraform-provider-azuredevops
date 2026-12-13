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

variable "repository_id" { type = string }

resource "azuredevops_iteration" "release" {
  project_id = var.project_id
  name       = "Release 1"
}

resource "azuredevops_iteration" "sprint" {
  project_id          = var.project_id
  parent_iteration_id = azuredevops_iteration.release.node_id
  name                = "Sprint 1"
  start_date          = "2027-01-04"
  finish_date         = "2027-01-15"
}

data "azuredevops_iteration" "sprint" {
  project_id     = var.project_id
  path           = azuredevops_iteration.sprint.path
  fetch_children = false
}

resource "azuredevops_git_repository_branch_lock" "release" {
  repository_id = var.repository_id
  branch        = "release/stable"
}

resource "azuredevops_project_pipeline_retention_settings" "example" {
  project_id                       = var.project_id
  purge_runs                       = 90
  purge_artifacts                  = 30
  purge_pull_request_runs          = 10
  retain_runs_per_protected_branch = 3
}

resource "azuredevops_project_pipeline_settings" "classic" {
  project_id                                = var.project_id
  disable_classic_build_pipeline_creation   = true
  disable_classic_release_pipeline_creation = false
}

resource "azuredevops_git_repository_file" "binary" {
  delete_commit_message = "Retire binary fixture"
  repository_id         = var.repository_id
  branch                = "refs/heads/main"
  file                  = "assets/data.bin"
  content_encoding      = "base64"
  content               = "AP+A/w=="
}

variable "team_id" { type = string }

resource "azuredevops_repository_policy_searchable_branches" "release" {
  project_id          = var.project_id
  repository_ids      = [var.repository_id]
  searchable_branches = ["release/stable", "Release/Next"]
}

resource "azuredevops_work_team_settings" "delivery" {
  project_id           = var.project_id
  team_id              = var.team_id
  default_iteration_id = data.azuredevops_iteration.sprint.id
  bugs_behavior        = "asTasks"
  working_days         = ["monday", "tuesday", "wednesday", "thursday", "friday"]
  backlog_visibilities = {
    "Microsoft.EpicCategory" = true
  }
}

resource "azuredevops_workitem_relation" "delivery" {
  project_id    = var.project_id
  source_id     = 101
  relation_type = "successor"
  target_id     = 102
}

data "azuredevops_users" "member" {
  principal_name = "member@example.invalid"
}

variable "feed_id" { type = string }
variable "collection_id" { type = string }
variable "shared_project_id" { type = string }
variable "shared_feed_id" { type = string }
variable "shared_view_id" { type = string }
variable "dashboard_id" { type = string }

resource "azuredevops_feed_upstream_sources" "packages" {
  project_id = var.project_id
  feed_id    = var.feed_id

  source {
    name          = "Shared packages"
    type          = "internal"
    protocol      = "nuget"
    collection_id = var.collection_id
    project_id    = var.shared_project_id
    feed_id       = var.shared_feed_id
    view_id       = var.shared_view_id
  }

  source {
    name     = "NuGet"
    type     = "public"
    protocol = "nuget"
    location = "https://api.nuget.org/v3/index.json"
  }
}

resource "azuredevops_team_notification_delivery" "delivery" {
  project_id          = var.project_id
  team_id             = var.team_id
  delivery_preference = "useDefault"
}

resource "azuredevops_dashboard_widget" "notes" {
  project_id   = var.project_id
  dashboard_id = var.dashboard_id
  team_id      = var.team_id
  name         = "Release checklist"
  row          = 1
  column       = 4
  row_span     = 2
  column_span  = 2
  settings     = "## Release checklist\n- Review the deployment plan"
}

resource "azuredevops_release_folder" "delivery" {
  project_id  = var.project_id
  path        = "/Delivery"
  description = "Classic releases"
}

resource "azuredevops_release_folder" "stable" {
  project_id = var.project_id
  path       = "${azuredevops_release_folder.delivery.path}/Stable"
}

data "azuredevops_feed_packages" "packages" {
  project_id  = var.project_id
  feed_id     = var.feed_id
  protocol    = "NuGet"
  name        = "Example"
  latest_only = true
}

data "azuredevops_release_definition" "delivery" {
  project_id    = var.project_id
  definition_id = 17
}

data "azuredevops_security_namespace_token" "stable" {
  namespace_id = "c788c23e-1b46-4162-8f5e-d7585343b5de"
  identifiers = {
    project_id = var.project_id
    path       = azuredevops_release_folder.stable.path
  }
}

variable "subject_descriptor" { type = string }

resource "azuredevops_security_permissions" "stable" {
  namespace_id = data.azuredevops_security_namespace_token.stable.namespace_id
  principal    = var.subject_descriptor
  token        = data.azuredevops_security_namespace_token.stable.token
  replace      = false
  permissions  = { ViewReleaseDefinition = "Allow" }
}

resource "azuredevops_securityrole_assignment" "reader" {
  scope       = "distributedtask.environmentreferencerole"
  resource_id = "${var.project_id}_${var.environment_id}"
  identity_id = var.approver_id
  role_name   = "Reader"
}
