package memberentitlementmanagement

import (
	"encoding/json"
	"fmt"
	"sort"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/memberentitlementmanagement"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/webapi"
	"github.com/stretchr/testify/require"
)

// Offline proposal only. The caller must track which project IDs it owns.
// A nil desired map means unmanaged. A non-nil empty map releases owned rules.
func projectRulePatch(current *memberentitlementmanagement.GroupEntitlement, owned map[uuid.UUID]bool, desired map[uuid.UUID]string) ([]webapi.JsonPatchOperation, error) {
	if desired == nil {
		return nil, nil
	}
	if current.ProjectEntitlements == nil {
		return nil, fmt.Errorf("incomplete project rule inventory")
	}
	existing := map[uuid.UUID]string{}
	for _, rule := range *current.ProjectEntitlements {
		if rule.ProjectRef == nil || rule.ProjectRef.Id == nil || rule.Group == nil || rule.Group.GroupType == nil {
			return nil, fmt.Errorf("incomplete project rule")
		}
		id := *rule.ProjectRef.Id
		if _, seen := existing[id]; seen {
			return nil, fmt.Errorf("ambiguous project rule")
		}
		existing[id] = string(*rule.Group.GroupType)
		_, requested := desired[id]
		if requested && !owned[id] {
			return nil, fmt.Errorf("import the existing project rule first")
		}
		if owned[id] && (rule.ProjectPermissionInherited == nil || *rule.ProjectPermissionInherited != memberentitlementmanagement.ProjectPermissionInheritedValues.NotInherited) {
			return nil, fmt.Errorf("cannot own an inherited or ambiguous rule")
		}
	}
	var patch []webapi.JsonPatchOperation
	for id, group := range existing {
		if !owned[id] {
			continue
		}
		if want, ok := desired[id]; ok {
			if want != group {
				return nil, fmt.Errorf("changing the project group requires a separately verified operation")
			}
			continue
		}
		patch = append(patch, webapi.JsonPatchOperation{Op: &webapi.OperationValues.Remove, Path: converter.String("/projectEntitlements/" + id.String()), Value: ""})
	}
	sort.Slice(patch, func(i, j int) bool { return *patch[i].Path < *patch[j].Path })
	for id := range desired {
		if _, ok := existing[id]; !ok {
			return nil, fmt.Errorf("grant requires an explicit licensing review")
		}
	}
	return patch, nil
}

func TestProjectRuleContract(t *testing.T) {
	id := uuid.New()
	fixture := fmt.Sprintf(`{"licenseRule":{"accountLicenseType":"stakeholder"},"members":[{"id":"%s"}],"projectEntitlements":[{"projectRef":{"id":"%s"},"group":{"groupType":"projectReader"},"projectPermissionInherited":"notInherited"},{"projectRef":{"id":"%s"},"group":{"groupType":"projectContributor"},"projectPermissionInherited":"inherited"}]}`, uuid.NewString(), id, uuid.NewString())
	var current memberentitlementmanagement.GroupEntitlement
	require.NoError(t, json.Unmarshal([]byte(fixture), &current))
	before, err := json.Marshal(current)
	require.NoError(t, err)
	owned := map[uuid.UUID]bool{id: true}
	for _, want := range []map[uuid.UUID]string{nil, {id: "projectReader"}} {
		patch, err := projectRulePatch(&current, owned, want)
		require.NoError(t, err)
		require.Empty(t, patch)
	}
	patch, err := projectRulePatch(&current, owned, map[uuid.UUID]string{})
	require.NoError(t, err)
	require.Len(t, patch, 1)
	require.Equal(t, "/projectEntitlements/"+id.String(), *patch[0].Path)
	require.Equal(t, webapi.OperationValues.Remove, *patch[0].Op)
	after, err := json.Marshal(current)
	require.NoError(t, err)
	require.Equal(t, before, after)
	_, err = projectRulePatch(&current, nil, map[uuid.UUID]string{id: "projectReader"})
	require.Error(t, err)
	_, err = projectRulePatch(&current, nil, map[uuid.UUID]string{uuid.New(): "projectReader"})
	require.Error(t, err)
	owned[*(*current.ProjectEntitlements)[1].ProjectRef.Id] = true
	_, err = projectRulePatch(&current, owned, map[uuid.UUID]string{})
	require.Error(t, err)
}
