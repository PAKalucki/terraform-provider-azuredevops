---
layout: "azuredevops"
page_title: "AzureDevops: azuredevops_user_entitlement"
description: |-
  Manages a user entitlement within Azure DevOps organization.
---

# azuredevops_user_entitlement

Manages a user entitlement within Azure DevOps.

## Example Usage

```hcl
resource "azuredevops_user_entitlement" "example" {
  principal_name = "foo@contoso.com"
}
```

## Argument Reference

* `principal_name` - (Optional) The principal name is the PrincipalName of a graph member from the source provider. Usually, e-mail address.

* `origin_id` - (Optional) The unique identifier from the system of origin. Typically a sid, object id or Guid. e.g. Used for member of other tenant on Azure Active Directory.

* `origin` - (Optional) The type of source provider for the origin identifier.

* `account_license_type` - (Optional) Type of Account License. Valid values: `advanced`, `earlyAdopter`, `express`, `none`, `professional`, or `stakeholder`. Defaults to `express`. In addition the value `basic` is allowed which is an alias for `express` and reflects the name of the `express` license used in the Azure DevOps web interface.

* `licensing_source` - (Optional) The source of the licensing (e.g. Account. MSDN etc.) Valid values: `account` (Default), `auto`, `msdn`, `none`, `profile`, `trial`

Specify either `principal_name` alone or both `origin_id` and `origin`. For a Microsoft Entra user, use the user object ID in the directory connected to the organization and set `origin = "aad"`.

The Azure DevOps caller must be able to read and manage user entitlements. A failed authorization check during refresh returns an error and keeps the entitlement in state. If the caller is a service principal, check its own permissions to invite external users. For error 5102, verify guest provisioning and invitation permissions. For error 5107, verify that the user still exists in the connected directory and the principal name is current.

Review effective access after import and before applying a license change. Refresh reports the source returned by Azure DevOps. An access level update fails closed when the user is disabled, inherits the license through a group rule, has GitHub licensing, or would move away from Visual Studio (MSDN). This prevents automatic entitlement recognition from silently triggering a replacement account license. Resolve those changes in Azure DevOps before reconciling Terraform. Deleting the resource still removes the user entitlement.

## Attributes Reference

- `status` shows the reported account status, including `disabled`.
- `assignment_source` shows the reported license assignment source, including `groupRule`.

The following attributes are exported:

- `id` - The id of the entitlement.
- `descriptor` - The descriptor is the primary way to reference the graph subject while the system is running. This field will uniquely identify the user graph subject.

## Relevant Links

- [Azure DevOps Service REST API 7.0 - User Entitlements - Add](https://docs.microsoft.com/en-us/rest/api/azure/devops/memberentitlementmanagement/user-entitlements/add?view=azure-devops-rest-7.0)
- [Programmatic mapping of access levels](https://docs.microsoft.com/en-us/azure/devops/organizations/security/access-levels?view=azure-devops#programmatic-mapping-of-access-levels)

## Timeouts

The `timeouts` block allows you to specify [timeouts](https://developer.hashicorp.com/terraform/language/resources/syntax#operation-timeouts) for certain actions:

* `create` - (Defaults to 10 minutes) Used when creating the User Entitlement.
* `read` - (Defaults to 5 minute) Used when retrieving the User Entitlement.
* `update` - (Defaults to 10 minutes) Used when updating the User Entitlement.
* `delete` - (Defaults to 10 minutes) Used when deleting the User Entitlement.

## Import

Import by entitlement UUID or by a principal name that resolves to one Azure DevOps user. Use the UUID if the name is ambiguous. A Graph descriptor and an Entra object ID are different identifiers.

```sh
terraform import azuredevops_user_entitlement.example "00000000-0000-0000-0000-000000000000"
```

or 

```sh
terraform import azuredevops_user_entitlement.example "example@example.com"
```

## Legacy PAT scopes (deprecated)

- **Member Entitlement Management**: Read & Write
