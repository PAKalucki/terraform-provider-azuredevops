---
layout: "azuredevops"
page_title: "Convert an AzureRM service connection issuer"
description: |-
  Preserve the Azure DevOps endpoint ID when moving an existing federated AzureRM service connection to the Microsoft Entra issuer.
---

# Convert an existing AzureRM issuer

Microsoft [plans to retire the Azure DevOps issuer on July 1, 2027](https://devblogs.microsoft.com/devops/retirement-of-azure-devops-issuer-in-workload-identity-federation-service-connections/). This guide applies to `azuredevops_serviceendpoint_azurerm` connections that already use `WorkloadIdentityFederation` with a `https://vstoken.dev.azure.com/` issuer. Converting a secret-based connection to federation, signing in to Terraform and managing native Azure DevOps service connections are separate operations.

## Prepare

1. Record the endpoint ID, project shares, checks, pipeline authorizations, backing identity, issuer and subject. Check which Terraform workspace or administrator owns the federated credential. Protect your state backup and plan files.
2. Run a normal `terraform plan` to establish a clean baseline. Keep `service_endpoint_authentication_scheme`, credentials and endpoint names unchanged. The issuer and subject are computed.
3. Arrange service connection administration access. Coordinate with the owner of the app registration or user-assigned managed identity before starting. Avoid parallel changes in either workspace during conversion.

## Convert in place

Follow [Microsoft's conversion procedure](https://learn.microsoft.com/en-us/azure/devops/pipelines/release/convert-service-connections?view=azure-devops). In **Project settings → Service connections**, open the flagged connection and choose **Update**. Preserve its ID.

- For automatically provisioned connections, allow the supported conversion to update the backing credential if the caller has the required access. Check the resulting credential before making any separate Entra changes.
- For manually managed credentials or when automatic conversion cannot finish, give the identity owner the exact new issuer and subject displayed by Azure DevOps. Create or reconcile the matching federated credential in its owning workspace or portal. Avoid creating a duplicate if Azure DevOps already created it. Return to Azure DevOps and verify the connection after propagation. Microsoft's CLI example for app registrations does not cover managed identities.

## Verify Terraform and pipelines

Run `terraform plan -refresh-only -out=issuer-refresh.tfplan`. Review `terraform show issuer-refresh.tfplan` for the new issuer and subject, the original endpoint ID and unchanged project shares. If the refresh is as expected, record it with `terraform apply issuer-refresh.tfplan`. Review a new `terraform plan`, including the identity workspace when separate. Resolve any proposed endpoint replacement, lost check, authorization change or duplicate credential before applying further changes.

Check the connection and an authorized pipeline using it, including shared projects. Keep the old credential until verified and confirm no other connection uses it before retiring it. If validation fails, keep the endpoint and complete or repair the credential handoff with its owner. Restoring a Terraform state backup alone cannot reverse an issuer change.

## Provider behavior

Refresh only reads the Azure DevOps endpoint. The [REST 7.1 update reference](https://learn.microsoft.com/en-us/rest/api/azure/devops/serviceendpoint/endpoints/update-service-endpoint?view=azure-devops-rest-7.1) accepts a string operation but does not specify a repeatable issuer migration or its partial-failure recovery. The provider leaves conversion to the documented workflow and never changes Entra credentials during refresh.
