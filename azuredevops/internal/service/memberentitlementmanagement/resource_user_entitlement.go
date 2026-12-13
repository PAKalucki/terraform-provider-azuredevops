package memberentitlementmanagement

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/suppress"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/accounts"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/graph"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/identity"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/licensing"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/memberentitlementmanagement"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/webapi"
)

// ResourceUserEntitlement schema and implementation for user entitlement resource
func ResourceUserEntitlement() *schema.Resource {
	return &schema.Resource{
		Create: resourceUserEntitlementCreate,
		Read:   resourceUserEntitlementRead,
		Delete: resourceUserEntitlementDelete,
		Update: resourceUserEntitlementUpdate,
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(10 * time.Minute),
			Read:   schema.DefaultTimeout(5 * time.Minute),
			Update: schema.DefaultTimeout(10 * time.Minute),
			Delete: schema.DefaultTimeout(10 * time.Minute),
		},
		Importer: &schema.ResourceImporter{
			State: importUserEntitlement,
		},
		Schema: map[string]*schema.Schema{
			"principal_name": {
				Type:             schema.TypeString,
				Optional:         true,
				Computed:         true,
				ForceNew:         true,
				ConflictsWith:    []string{"origin_id", "origin"},
				AtLeastOneOf:     []string{"origin_id", "principal_name"},
				DiffSuppressFunc: suppress.CaseDifference,
				ValidateFunc:     validation.StringIsNotWhiteSpace,
			},
			"origin_id": {
				Type:          schema.TypeString,
				Optional:      true,
				Computed:      true,
				ForceNew:      true,
				ConflictsWith: []string{"principal_name"},
				RequiredWith:  []string{"origin"},
				AtLeastOneOf:  []string{"origin_id", "principal_name"},
				ValidateFunc:  validation.StringIsNotWhiteSpace,
			},
			"origin": {
				Type:          schema.TypeString,
				Computed:      true,
				Optional:      true,
				ForceNew:      true,
				ConflictsWith: []string{"principal_name"},
				ValidateFunc:  validation.StringIsNotWhiteSpace,
			},
			"account_license_type": {
				Type:     schema.TypeString,
				Optional: true,
				Default:  licensing.AccountLicenseTypeValues.Express,
				ValidateFunc: validation.StringInSlice([]string{
					string(licensing.AccountLicenseTypeValues.Advanced),
					string(licensing.AccountLicenseTypeValues.EarlyAdopter),
					string(licensing.AccountLicenseTypeValues.Express),
					"basic",
					string(licensing.AccountLicenseTypeValues.None),
					string(licensing.AccountLicenseTypeValues.Professional),
					string(licensing.AccountLicenseTypeValues.Stakeholder),
				}, true),
				DiffSuppressFunc: func(_, old, new string, _ *schema.ResourceData) bool {
					equalEntitlements := []string{
						string(licensing.AccountLicenseTypeValues.EarlyAdopter),
						string(licensing.AccountLicenseTypeValues.Express),
						"basic",
					}
					stringInSlice := func(v string, valid []string) bool {
						for _, str := range valid {
							if strings.EqualFold(v, str) {
								return true
							}
						}
						return false
					}
					return strings.EqualFold(old, new) ||
						(stringInSlice(old, equalEntitlements) && stringInSlice(new, equalEntitlements))
				},
			},
			"licensing_source": {
				Type:     schema.TypeString,
				Optional: true,
				Default:  string(licensing.LicensingSourceValues.Account),
				ValidateFunc: validation.StringInSlice([]string{
					string(licensing.LicensingSourceValues.None),
					string(licensing.LicensingSourceValues.Account),
					string(licensing.LicensingSourceValues.Msdn),
					string(licensing.LicensingSourceValues.Profile),
					string(licensing.LicensingSourceValues.Auto),
					string(licensing.LicensingSourceValues.Trial),
				}, true),
				DiffSuppressFunc: suppress.CaseDifference,
			},
			"status":            {Type: schema.TypeString, Computed: true},
			"assignment_source": {Type: schema.TypeString, Computed: true},
			"descriptor": {
				Type:     schema.TypeString,
				Computed: true,
			},
		},
	}
}

func resourceUserEntitlementCreate(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	userEntitlement, err := expandUserEntitlement(d)
	if err != nil {
		return fmt.Errorf("Creating user entitlement: %v", err)
	}

	addedUserEntitlement, err := addUserEntitlement(clients, userEntitlement)
	if err != nil {
		return fmt.Errorf("Creating user entitlement: %v", err)
	}

	d.SetId(addedUserEntitlement.Id.String())
	return resourceUserEntitlementRead(d, m)
}

func resourceUserEntitlementRead(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	userEntitlementID := d.Id()
	id, err := uuid.Parse(userEntitlementID)
	if err != nil {
		return fmt.Errorf("Parsing UserEntitlementID: %s. %v", userEntitlementID, err)
	}

	userEntitlement, err := clients.MemberEntitleManagementClient.GetUserEntitlement(clients.Ctx, memberentitlementmanagement.GetUserEntitlementArgs{
		UserId: &id,
	})
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			d.SetId("")
			return nil
		}
		return fmt.Errorf("reading user entitlement %s: %w", userEntitlementID, err)
	}

	if userEntitlement == nil || userEntitlement.AccessLevel == nil {
		return fmt.Errorf("reading user entitlement %s: missing access level", userEntitlementID)
	}
	level := userEntitlement.AccessLevel
	if level.Status != nil && *level.Status == accounts.AccountUserStatusValues.Deleted {
		d.SetId("")
		return nil
	}
	user := userEntitlement.User
	if user == nil || user.Descriptor == nil || user.Origin == nil || user.PrincipalName == nil ||
		level.LicensingSource == nil || (level.AccountLicenseType == nil && !strings.EqualFold(string(*level.LicensingSource), "github") && *level.LicensingSource != licensing.LicensingSourceValues.Msdn) {
		return fmt.Errorf("reading user entitlement %s: incomplete user or license information", userEntitlementID)
	}

	flattenUserEntitlement(d, userEntitlement)
	return nil
}

func resourceUserEntitlementUpdate(d *schema.ResourceData, m interface{}) error {
	oldSource, _ := d.GetChange("licensing_source")
	if strings.EqualFold(d.Get("status").(string), "disabled") || strings.EqualFold(d.Get("assignment_source").(string), "groupRule") || strings.EqualFold(fmt.Sprint(oldSource), "github") ||
		(strings.EqualFold(fmt.Sprint(oldSource), "msdn") && !strings.EqualFold(d.Get("licensing_source").(string), "msdn")) {
		return fmt.Errorf("refusing to replace disabled, inherited or externally licensed user access, review the effective entitlement in Azure DevOps")
	}
	userEntitlementID := d.Id()
	id, err := uuid.Parse(userEntitlementID)
	if err != nil {
		return fmt.Errorf("Parsing UserEntitlement ID. UserEntitlementID: %s. %v", userEntitlementID, err)
	}

	accountLicenseType, err := converter.AccountLicenseType(d.Get("account_license_type").(string))
	if err != nil {
		return err
	}
	licensingSource, ok := d.GetOk("licensing_source")
	if !ok {
		return fmt.Errorf("Reading account licensing source for UserEntitlementID: %s", userEntitlementID)
	}

	clients := m.(*client.AggregatedClient)

	patchResponse, err := clients.MemberEntitleManagementClient.UpdateUserEntitlement(clients.Ctx,
		memberentitlementmanagement.UpdateUserEntitlementArgs{
			UserId: &id,
			Document: &[]webapi.JsonPatchOperation{
				{
					Op:   &webapi.OperationValues.Replace,
					From: nil,
					Path: converter.String("/accessLevel"),
					Value: struct {
						AccountLicenseType string `json:"accountLicenseType"`
						LicensingSource    string `json:"licensingSource"`
					}{
						string(*accountLicenseType),
						licensingSource.(string),
					},
				},
			},
		})
	if err != nil {
		return fmt.Errorf("Updating user entitlement: %v", err)
	}

	if !*patchResponse.IsSuccess {
		return fmt.Errorf("Updating user entitlement: %s", getUserEntitlementAPIErrorMessage(patchResponse.OperationResults))
	}
	return resourceUserEntitlementRead(d, m)
}

func resourceUserEntitlementDelete(d *schema.ResourceData, m interface{}) error {
	if d.Id() == "" {
		return nil
	}

	userEntitlementID := d.Id()
	id, err := uuid.Parse(userEntitlementID)
	if err != nil {
		return fmt.Errorf("Parsing UserEntitlement ID. UserEntitlementID: %s. %v", userEntitlementID, err)
	}

	clients := m.(*client.AggregatedClient)

	err = clients.MemberEntitleManagementClient.DeleteUserEntitlement(m.(*client.AggregatedClient).Ctx, memberentitlementmanagement.DeleteUserEntitlementArgs{
		UserId: &id,
	})
	if err != nil {
		return fmt.Errorf("Deleting user entitlement: %v", err)
	}

	return nil
}

func expandUserEntitlement(d *schema.ResourceData) (*memberentitlementmanagement.UserEntitlement, error) {
	origin := d.Get("origin").(string)
	originID := d.Get("origin_id").(string)
	principalName := d.Get("principal_name").(string)

	accountLicenseType, err := converter.AccountLicenseType(d.Get("account_license_type").(string))
	if err != nil {
		return nil, err
	}
	licensingSource, err := converter.AccountLicensingSource(d.Get("licensing_source").(string))
	if err != nil {
		return nil, err
	}

	// Empty strings are serialized even with omitempty on the SDK pointer
	// fields. Send only the configured identity instead of two alternatives.
	user := &graph.GraphUser{SubjectKind: converter.String("user")}
	if principalName != "" {
		user.PrincipalName = &principalName
	} else {
		user.Origin = &origin
		user.OriginId = &originID
	}

	return &memberentitlementmanagement.UserEntitlement{
		AccessLevel: &licensing.AccessLevel{
			AccountLicenseType: accountLicenseType,
			LicensingSource:    licensingSource,
		},
		User: user,
	}, nil
}

func flattenUserEntitlement(d *schema.ResourceData, userEntitlement *memberentitlementmanagement.UserEntitlement) {
	d.Set("status", userEntitlement.AccessLevel.Status)
	d.Set("assignment_source", userEntitlement.AccessLevel.AssignmentSource)
	d.Set("descriptor", *userEntitlement.User.Descriptor)
	d.Set("origin", *userEntitlement.User.Origin)
	if userEntitlement.User.OriginId != nil {
		d.Set("origin_id", *userEntitlement.User.OriginId)
	}
	d.Set("principal_name", *userEntitlement.User.PrincipalName)
	accountType := licensing.AccountLicenseTypeValues.None
	if value := userEntitlement.AccessLevel.AccountLicenseType; value != nil {
		accountType = *value
	}
	d.Set("account_license_type", string(accountType))
	d.Set("licensing_source", *userEntitlement.AccessLevel.LicensingSource)
}

func addUserEntitlement(clients *client.AggregatedClient, userEntitlement *memberentitlementmanagement.UserEntitlement) (*memberentitlementmanagement.UserEntitlement, error) {
	userEntitlementsPostResponse, err := clients.MemberEntitleManagementClient.AddUserEntitlement(clients.Ctx, memberentitlementmanagement.AddUserEntitlementArgs{
		UserEntitlement: userEntitlement,
	})
	if err != nil {
		return nil, err
	}

	if userEntitlementsPostResponse == nil {
		return nil, fmt.Errorf("adding user entitlement: empty response")
	}
	if userEntitlementsPostResponse.IsSuccess == nil || !*userEntitlementsPostResponse.IsSuccess {
		opResults := []memberentitlementmanagement.UserEntitlementOperationResult{}
		if userEntitlementsPostResponse.OperationResult != nil {
			opResults = append(opResults, *userEntitlementsPostResponse.OperationResult)
		}
		return nil, fmt.Errorf("Adding user entitlement: %s", getUserEntitlementAPIErrorMessage(&opResults))
	}

	if userEntitlementsPostResponse.UserEntitlement == nil || userEntitlementsPostResponse.UserEntitlement.Id == nil {
		return nil, fmt.Errorf("adding user entitlement: missing entitlement ID")
	}
	return userEntitlementsPostResponse.UserEntitlement, nil
}

var emailRegexp = regexp.MustCompile("^[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$")

func importUserEntitlement(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	_, err := uuid.Parse(d.Id())
	if err != nil {
		upn := d.Id()
		if !emailRegexp.MatchString(upn) {
			return nil, fmt.Errorf("Only UUID and UPN values can used for import [%s]", upn)
		}

		clients := m.(*client.AggregatedClient)
		result, err := clients.IdentityClient.ReadIdentities(clients.Ctx, identity.ReadIdentitiesArgs{
			SearchFilter: converter.String("General"),
			FilterValue:  &upn,
		})
		if err != nil {
			return nil, err
		}

		if result == nil || len(*result) == 0 {
			return nil, fmt.Errorf("No entitlement found for [%s]", upn)
		}
		if len(*result) > 1 {
			return nil, fmt.Errorf("More than one identity found for [%s], import by entitlement UUID", upn)
		}

		user := (*result)[0]
		if user.Id == nil || (user.IsContainer != nil && *user.IsContainer) {
			return nil, fmt.Errorf("no user identity ID found for [%s], import by entitlement UUID", upn)
		}
		d.SetId(user.Id.String())
	}
	return []*schema.ResourceData{d}, nil
}

func getUserEntitlementAPIErrorMessage(operationResults *[]memberentitlementmanagement.UserEntitlementOperationResult) string {
	if operationResults == nil {
		return "Unknown API error"
	}
	var messages []string
	for _, result := range *operationResults {
		if (result.IsSuccess != nil && *result.IsSuccess) || result.Errors == nil {
			continue
		}
		for _, apiErr := range *result.Errors {
			if apiErr.Key == nil || apiErr.Value == nil {
				continue
			}
			code := fmt.Sprint(*apiErr.Key)
			message := fmt.Sprintf("(%s) %v", code, *apiErr.Value)
			switch code {
			case "5102":
				message += " Check that the caller can invite external users or provision the guest in the organization's directory first."
			case "5107":
				message += " Check that the user still exists in the organization's directory and that the principal name is current."
			}
			messages = append(messages, message)
		}
	}
	if len(messages) == 0 {
		return "Unknown API error"
	}
	return strings.Join(messages, "\n")
}
