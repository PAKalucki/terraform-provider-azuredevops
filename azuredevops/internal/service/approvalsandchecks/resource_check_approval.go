package approvalsandchecks

import (
	"fmt"
	"strings"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/utils/sdk/pipelineschecksextras"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// Azure DevOps uses a single approval check type. Its definition selects
// the phase. Older standard approvals omit definitionRef entirely.
var approvalDefinitions = map[string]string{
	"approval":   "26014962-64a0-49f4-885b-4b874119a5cc",
	"pre_check":  "0f52a19b-c67e-468f-b8eb-0ae83b532c99",
	"post_check": "06441319-13fb-4756-b198-c2da116894a4",
}

// ResourceCheckApproval manages an approval on a protected resource.
func ResourceCheckApproval() *schema.Resource {
	r := genBaseCheckResource(flattenCheckApproval, expandCheckApproval)

	r.Schema["approval_kind"] = &schema.Schema{
		Type:         schema.TypeString,
		Optional:     true,
		Default:      "approval",
		ValidateFunc: validation.StringInSlice([]string{"approval", "pre_check", "post_check"}, false),
	}

	r.Schema["approvers"] = &schema.Schema{
		Type:     schema.TypeList,
		MinItems: 1,
		Required: true,
		Elem: &schema.Schema{
			Type:         schema.TypeString,
			ValidateFunc: validation.IsUUID,
		},
	}

	r.Schema["instructions"] = &schema.Schema{
		Type:     schema.TypeString,
		Optional: true,
	}

	r.Schema["requester_can_approve"] = &schema.Schema{
		Type:     schema.TypeBool,
		Optional: true,
		Default:  false,
	}

	r.Schema["minimum_required_approvers"] = &schema.Schema{
		Type:     schema.TypeInt,
		Optional: true,
	}

	r.Schema["timeout"] = &schema.Schema{
		Type:         schema.TypeInt,
		Optional:     true,
		Default:      43200,
		ValidateFunc: validation.IntBetween(1, 43200),
	}

	return r
}

func flattenCheckApproval(d *schema.ResourceData, check *pipelineschecksextras.CheckConfiguration, projectID string) error {
	if check == nil || check.Type == nil || check.Type.Id == nil || *check.Type.Id != *approvalAndCheckType.Approval.Id {
		return fmt.Errorf("expected an approval check")
	}
	settings, ok := check.Settings.(map[string]interface{})
	if !ok {
		return fmt.Errorf("invalid approval settings")
	}
	kind := "approval"
	if raw, found := settings["definitionRef"]; found {
		def, _ := raw.(map[string]interface{})
		id, _ := def["id"].(string)
		kind = ""
		for name, definitionID := range approvalDefinitions {
			if strings.EqualFold(id, definitionID) {
				kind = name
				break
			}
		}
		if kind == "" {
			return fmt.Errorf("missing or unrecognized approval definitionRef.id")
		}
	}
	if err := doBaseFlattening(d, check, projectID); err != nil {
		return err
	}
	d.Set("approval_kind", kind)

	if instructions, found := settings["instructions"]; found {
		d.Set("instructions", instructions)
	}

	if minRequiredApprovers, found := settings["minRequiredApprovers"]; found {
		d.Set("minimum_required_approvers", minRequiredApprovers)
	}

	if requesterCannotBeApprover, found := settings["requesterCannotBeApprover"]; found {
		blocked, ok := requesterCannotBeApprover.(bool)
		if !ok {
			return fmt.Errorf("invalid requesterCannotBeApprover setting")
		}
		d.Set("requester_can_approve", !blocked)
	} else {
		d.Set("requester_can_approve", true)
	}

	if approversRaw, found := settings["approvers"]; found {
		entries, ok := approversRaw.([]interface{})
		if !ok || len(entries) == 0 {
			return fmt.Errorf("invalid or empty list of approvers")
		}
		approverIds := make([]string, 0, len(entries))
		for _, approverRaw := range entries {
			approver, _ := approverRaw.(map[string]interface{})
			approverId, _ := approver["id"].(string)
			if approverId == "" {
				return fmt.Errorf("approval entry is missing its id")
			}

			approverIds = append(approverIds, approverId)
		}

		d.Set("approvers", approverIds)
	} else {
		return fmt.Errorf("approvers input not found")
	}

	if check.Timeout != nil {
		d.Set("timeout", *check.Timeout)
	}

	return nil
}

func expandCheckApproval(d *schema.ResourceData) (*pipelineschecksextras.CheckConfiguration, string, error) {
	approvers := make([]interface{}, 0)

	if userApproversRaw, ok := d.GetOk("approvers"); ok {
		userApprovers := userApproversRaw.([]interface{})
		for _, user := range userApprovers {
			approvers = append(approvers, map[string]interface{}{
				"id": user.(string),
			})
		}
	}

	settings := map[string]interface{}{
		"instructions":              d.Get("instructions").(string),
		"minRequiredApprovers":      d.Get("minimum_required_approvers").(int),
		"requesterCannotBeApprover": !d.Get("requester_can_approve").(bool),
		"approvers":                 approvers,
	}

	kind := d.Get("approval_kind").(string)
	// Preserve the original create payload for the default. On update,
	// switching back to a standard approval must be explicit.
	previous, _ := d.GetChange("approval_kind")
	if kind != "approval" || previous == "pre_check" || previous == "post_check" {
		id, ok := approvalDefinitions[kind]
		if !ok {
			return nil, "", fmt.Errorf("invalid approval kind %q", kind)
		}
		settings["definitionRef"] = map[string]interface{}{"id": id}
	}

	return doBaseExpansion(d, approvalAndCheckType.Approval, settings, converter.ToPtr(d.Get("timeout").(int)))
}
