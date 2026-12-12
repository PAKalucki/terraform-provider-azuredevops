package utils

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// SetPrincipalPermissions sets permissions for a specific security namespace.
func SetPrincipalPermissions(d *schema.ResourceData, sn *SecurityNamespace, forcePermission *PermissionType, forceReplace bool, removed ...ActionName) error {
	principal, ok := d.GetOk("principal")
	if !ok {
		return fmt.Errorf("Failed to get 'principal' from schema")
	}

	permissions, ok := d.GetOk("permissions")
	if !ok {
		return fmt.Errorf("Failed to get 'permissions' from schema")
	}

	bReplace := d.Get("replace")
	if forceReplace {
		bReplace = forceReplace
	}
	permissionMap := make(map[ActionName]PermissionType, len(permissions.(map[string]interface{})))
	for key, elem := range permissions.(map[string]interface{}) {
		if forcePermission != nil {
			permissionMap[ActionName(key)] = *forcePermission
		} else {
			permissionMap[ActionName(key)] = PermissionType(elem.(string))
		}
	}
	for _, key := range removed {
		permissionMap[key] = PermissionTypeValues.NotSet
	}
	setPermissions := []SetPrincipalPermission{
		{
			Replace: bReplace.(bool),
			PrincipalPermission: PrincipalPermission{
				SubjectDescriptor: principal.(string),
				Permissions:       permissionMap,
			},
		},
	}

	operation := schema.TimeoutUpdate
	if forcePermission != nil {
		operation = schema.TimeoutDelete
	} else if d.IsNewResource() || d.Id() == "" {
		operation = schema.TimeoutCreate
	}
	timeout := d.Timeout(operation)
	ctx, cancel := context.WithTimeout(sn.context, timeout)
	defer cancel()
	// Bound the SDK calls as well as the wait between checks.
	scoped := *sn
	scoped.context = ctx
	if err := scoped.SetPrincipalPermissions(&setPermissions); err != nil {
		return err
	}

	stateConf := &retry.StateChangeConf{
		Pending: []string{"Waiting"},
		Target:  []string{"Synched"},
		Refresh: func() (interface{}, string, error) {
			state := "Waiting"
			currentPermissions, err := scoped.GetPrincipalPermissions(&[]string{
				principal.(string),
			})
			if err != nil {
				return nil, "", fmt.Errorf("reading permissions for principal %s: %w", principal, err)
			}
			if currentPermissions == nil || len(*currentPermissions) == 0 {
				// A missing entry cannot confirm a grant or denial. Azure DevOps
				// can remove an entry entirely after its last explicit bit clears.
				for _, value := range permissionMap {
					if !strings.EqualFold(string(value), string(PermissionTypeValues.NotSet)) {
						return state, state, nil
					}
				}
				return "Synched", "Synched", nil
			}
			if len(*currentPermissions) != 1 || (*currentPermissions)[0].SubjectDescriptor != principal.(string) {
				return nil, "", fmt.Errorf("unexpected permission set for principal [%s]", principal.(string))
			}

			for key, want := range permissionMap {
				value, ok := (*currentPermissions)[0].Permissions[key]
				if !ok || !strings.EqualFold(string(want), string(value)) {
					return state, state, nil
				}
			}
			return "Synched", "Synched", nil
		},
		Timeout:    timeout,
		MinTimeout: 5 * time.Second,
	}

	if _, err := stateConf.WaitForStateContext(ctx); err != nil {
		return fmt.Errorf("waiting for permission update: %w", err)
	}

	d.SetId(fmt.Sprintf("%s/%s", sn.token, principal.(string)))
	return nil
}

// GetPrincipalPermissions gets permissions for a specific security namespac
func GetPrincipalPermissions(d *schema.ResourceData, sn *SecurityNamespace) (*PrincipalPermission, error) {
	principal, ok := d.GetOk("principal")
	if !ok {
		return nil, fmt.Errorf("Failed to get 'principal' from schema")
	}

	permissions, ok := d.GetOk("permissions")
	if !ok {
		return nil, fmt.Errorf("Failed to get 'permissions' from schema")
	}

	principalList := []string{*converter.StringFromInterface(principal)}
	principalPermissions, err := sn.GetPrincipalPermissions(&principalList)
	if err != nil {
		return nil, err
	}
	if principalPermissions == nil || len(*principalPermissions) == 0 {
		return nil, nil
	}
	if len(*principalPermissions) != 1 || (*principalPermissions)[0].SubjectDescriptor != principalList[0] {
		return nil, fmt.Errorf("Failed to retrieve current permissions for principal [%s]", principalList[0])
	}
	for key := range ((*principalPermissions)[0]).Permissions {
		if _, ok := permissions.(map[string]interface{})[string(key)]; !ok {
			delete(((*principalPermissions)[0]).Permissions, key)
		}
	}
	return &(*principalPermissions)[0], nil
}
