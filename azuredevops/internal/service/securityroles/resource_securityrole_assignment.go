package securityroles

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/tfhelper"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/utils/sdk/securityroles"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func ResourceSecurityRoleAssignment() *schema.Resource {
	return &schema.Resource{
		Create: resourceSecurityRoleAssignmentCreateOrUpdate,
		Read:   resourceSecurityRoleAssignmentRead,
		Update: resourceSecurityRoleAssignmentCreateOrUpdate,
		Delete: resourceSecurityRoleAssignmentDelete,
		Importer: &schema.ResourceImporter{
			StateContext: importSecurityRoleAssignment,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(10 * time.Minute),
			Read:   schema.DefaultTimeout(5 * time.Minute),
			Update: schema.DefaultTimeout(10 * time.Minute),
			Delete: schema.DefaultTimeout(10 * time.Minute),
		},
		Schema: map[string]*schema.Schema{
			"scope": {
				ForceNew:     true,
				Type:         schema.TypeString,
				ValidateFunc: validation.StringIsNotEmpty,
				Required:     true,
			},
			"resource_id": {
				Type:         schema.TypeString,
				ValidateFunc: validation.StringIsNotEmpty,
				Required:     true,
				ForceNew:     true,
			},
			"identity_id": {
				Type:         schema.TypeString,
				ValidateFunc: validation.IsUUID,
				Required:     true,
				ForceNew:     true,
			},
			"role_name": {
				Type:         schema.TypeString,
				ValidateFunc: validation.StringIsNotEmpty,
				Required:     true,
			},
		},
	}
}

func resourceSecurityRoleAssignmentCreateOrUpdate(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	scope := d.Get("scope").(string)
	resourceId := d.Get("resource_id").(string)
	roleName := d.Get("role_name").(string)

	identityId, err := uuid.Parse(d.Get("identity_id").(string))
	if err != nil {
		return fmt.Errorf("parsing identity_id: %+v", err)
	}

	confirmed, err := clients.SecurityRolesClient.SetSecurityRoleAssignment(clients.Ctx, &securityroles.SetSecurityRoleAssignmentArgs{
		Scope:      &scope,
		ResourceId: &resourceId,
		IdentityId: &identityId,
		RoleName:   &roleName,
	})
	if err != nil {
		return err
	}

	// PUT can confirm the assignment long before the list includes a newly
	// entitled principal. Only trust a response matching the requested identity,
	// role and scope, and avoid a second stale read after confirmation.
	if !assignmentMatches(confirmed, scope, roleName, identityId) {
		timeout := d.Timeout(schema.TimeoutCreate)
		if d.Id() != "" {
			timeout = d.Timeout(schema.TimeoutUpdate)
		}
		stateConf := &retry.StateChangeConf{
			ContinuousTargetOccurence: 2,
			Delay:                     5 * time.Second,
			MinTimeout:                10 * time.Second,
			Timeout:                   timeout,
			Pending:                   []string{"syncing"},
			Target:                    []string{"succeed"},
			Refresh:                   getSecurityRoleAssignment(*clients, scope, roleName, resourceId, identityId),
		}
		if _, err := stateConf.WaitForStateContext(clients.Ctx); err != nil {
			return err
		}
	}
	d.SetId(fmt.Sprintf("%s/%s/%s", scope, resourceId, identityId.String()))
	return nil
}

func resourceSecurityRoleAssignmentRead(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	scope := d.Get("scope").(string)
	resourceId := d.Get("resource_id").(string)
	identityId, err := uuid.Parse(d.Get("identity_id").(string))
	if err != nil {
		return fmt.Errorf("parsing identity_id: %+v", err)
	}

	assignment, err := clients.SecurityRolesClient.GetSecurityRoleAssignment(clients.Ctx, &securityroles.GetSecurityRoleAssignmentArgs{
		Scope:      &scope,
		ResourceId: &resourceId,
		IdentityId: &identityId,
	})
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			d.SetId("")
			return nil
		}
		return fmt.Errorf("reading security role assignment: %+v", err)
	}

	if assignment == nil || inheritedAssignment(assignment) || (assignment.Identity == nil && assignment.Role == nil) {
		d.SetId("")
		return nil
	}

	if assignment.Role == nil || assignment.Role.Scope == nil || assignment.Role.Name == nil ||
		assignment.Identity == nil || assignment.Identity.ID == nil {
		return fmt.Errorf("incomplete security role assignment response")
	}
	if !strings.EqualFold(*assignment.Identity.ID, identityId.String()) {
		return fmt.Errorf("unexpected principal in security role assignment")
	}
	// A role definition can come from the parent scope. Keep the requested assignment scope.
	d.Set("scope", scope)
	d.Set("role_name", *assignment.Role.Name)
	d.Set("identity_id", *assignment.Identity.ID)
	d.Set("resource_id", resourceId)

	return nil
}

func resourceSecurityRoleAssignmentDelete(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	scope := d.Get("scope").(string)
	resourceId := d.Get("resource_id").(string)

	identityId, err := uuid.Parse(d.Get("identity_id").(string))
	if err != nil {
		return fmt.Errorf("parsing identity_id: %+v", err)
	}

	err = clients.SecurityRolesClient.DeleteSecurityRoleAssignment(clients.Ctx, &securityroles.DeleteSecurityRoleAssignmentArgs{
		Scope:      &scope,
		ResourceId: &resourceId,
		IdentityId: &identityId,
	})
	if err != nil {
		return err
	}

	return nil
}

func assignmentMatches(assignment *securityroles.SecurityRoleAssignment, scope, roleName string, id uuid.UUID) bool {
	return assignment != nil && !inheritedAssignment(assignment) && assignment.Identity != nil && assignment.Identity.ID != nil &&
		strings.EqualFold(*assignment.Identity.ID, id.String()) &&
		assignment.Role != nil && assignment.Role.Name != nil && assignment.Role.Scope != nil &&
		strings.EqualFold(*assignment.Role.Name, roleName) && strings.EqualFold(*assignment.Role.Scope, scope)
}

func getSecurityRoleAssignment(clients client.AggregatedClient, scope, roleName, resourceId string, identityId uuid.UUID) retry.StateRefreshFunc {
	return func() (interface{}, string, error) {
		assigns, err := clients.SecurityRolesClient.GetSecurityRoleAssignment(clients.Ctx, &securityroles.GetSecurityRoleAssignmentArgs{
			Scope:      &scope,
			ResourceId: &resourceId,
			IdentityId: &identityId,
		})
		if err != nil {
			if utils.ResponseWasNotFound(err) {
				return "", "syncing", nil
			}
			return nil, "failed", err
		}
		if !assignmentMatches(assigns, scope, roleName, identityId) {
			return "", "syncing", nil
		}
		return assigns, "succeed", nil
	}
}

func importSecurityRoleAssignment(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	parts, err := tfhelper.ParseImportedNameParts(d.Id(), "scope/resource_id/identity_id", 3)
	if err != nil {
		return nil, err
	}

	d.Set("scope", parts[0])
	d.Set("resource_id", parts[1])
	d.Set("identity_id", parts[2])
	d.SetId(d.Id())

	return []*schema.ResourceData{d}, nil
}

func inheritedAssignment(a *securityroles.SecurityRoleAssignment) bool {
	return a.Access != nil && strings.EqualFold(*a.Access, "inherited")
}
