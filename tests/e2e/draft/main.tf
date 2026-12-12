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
