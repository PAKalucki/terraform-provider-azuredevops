package serviceendpoint

import (
	"context"
	"fmt"
	"maps"
	"os"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/writeonly"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/serviceendpoint/migration"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/tfhelper"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
)

const endpointValidationTimeoutSeconds = 60 * time.Second

// ResourceServiceEndpointAzureRM schema and implementation for AzureRM service endpoint resource
func ResourceServiceEndpointAzureRM() *schema.Resource {
	r := &schema.Resource{
		Create:        resourceServiceEndpointAzureRMCreate,
		CustomizeDiff: planAzureRMScope,
		Read:          resourceServiceEndpointAzureRMRead,
		Update:        resourceServiceEndpointAzureRMUpdate,
		Delete:        resourceServiceEndpointAzureRMDelete,
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(2 * time.Minute),
			Read:   schema.DefaultTimeout(1 * time.Minute),
			Update: schema.DefaultTimeout(2 * time.Minute),
			Delete: schema.DefaultTimeout(2 * time.Minute),
		},
		Importer: tfhelper.ImportProjectQualifiedResourceUUID(),
		Schema:   baseSchema(),
	}

	maps.Copy(r.Schema, map[string]*schema.Schema{
		"azurerm_spn_tenantid": {
			Type:        schema.TypeString,
			Required:    true,
			DefaultFunc: schema.EnvDefaultFunc("ARM_TENANT_ID", nil),
			Description: "The service principal tenant id which should be used.",
		},

		"resource_group": {
			Type:          schema.TypeString,
			Optional:      true,
			ForceNew:      true,
			Description:   "Scope Resource Group",
			ConflictsWith: []string{"credentials", "azurerm_management_group_id"},
		},

		// Subscription scopeLevel
		"azurerm_subscription_id": {
			Type:        schema.TypeString,
			Optional:    true,
			Computed:    true,
			Description: "The Azure subscription Id which should be used.",
		},

		"azurerm_subscription_name": {
			Type:          schema.TypeString,
			Optional:      true,
			Computed:      true,
			Description:   "The Azure subscription name which should be used.",
			ConflictsWith: []string{"azurerm_management_group_id"},
		},

		// ManagementGroup scopeLevel
		"azurerm_management_group_id": {
			Type:          schema.TypeString,
			Optional:      true,
			Computed:      true,
			Description:   "The Azure managementGroup Id which should be used.",
			ConflictsWith: []string{"azurerm_subscription_id", "resource_group"},
		},

		"azurerm_management_group_name": {
			Type:          schema.TypeString,
			Optional:      true,
			Computed:      true,
			Description:   "The Azure managementGroup name which should be used.",
			ConflictsWith: []string{"azurerm_subscription_id", "resource_group"},
		},

		"credentials": {
			Type:          schema.TypeList,
			Optional:      true,
			MaxItems:      1,
			ConflictsWith: []string{"resource_group"},
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"serviceprincipalid": {
						Type:        schema.TypeString,
						Required:    true,
						Description: "The service principal id which should be used.",
					},
					"serviceprincipalkey": {
						Type:     schema.TypeString,
						Optional: true,
						ConflictsWith: []string{
							"credentials.0.serviceprincipalcertificate",
							"credentials.0.serviceprincipalkey_wo",
						},
						Sensitive:    true,
						ValidateFunc: validation.StringIsNotEmpty,
					},
					"serviceprincipalkey_wo": {
						Type:      schema.TypeString,
						Optional:  true,
						WriteOnly: true,
						Sensitive: true,
						ConflictsWith: []string{
							"credentials.0.serviceprincipalkey",
							"credentials.0.serviceprincipalcertificate",
						},
						ValidateFunc: validation.StringIsNotEmpty,
					},
					"serviceprincipalkey_wo_version": {
						Type:         schema.TypeInt,
						Optional:     true,
						RequiredWith: []string{"credentials.0.serviceprincipalkey_wo"},
					},
					"serviceprincipalcertificate": {
						Type:     schema.TypeString,
						Optional: true,
						ConflictsWith: []string{
							"credentials.0.serviceprincipalkey",
							"credentials.0.serviceprincipalkey_wo",
						},
						Sensitive:    true,
						ValidateFunc: validation.StringIsNotEmpty,
					},
				},
			},
		},

		"environment": {
			Type:         schema.TypeString,
			Optional:     true,
			ForceNew:     true,
			Description:  "Environment (Azure Cloud type)",
			Default:      "AzureCloud",
			ValidateFunc: validation.StringInSlice([]string{"AzureCloud", "AzureChinaCloud", "AzureUSGovernment", "AzureGermanCloud", "AzureStack"}, false),
		},

		"service_endpoint_authentication_scheme": {
			Type:         schema.TypeString,
			Optional:     true,
			ForceNew:     true,
			Description:  "The AzureRM Service Endpoint Authentication Scheme, this can be 'WorkloadIdentityFederation', 'ManagedServiceIdentity' or 'ServicePrincipal'.",
			Default:      "ServicePrincipal",
			ValidateFunc: validation.StringInSlice([]string{"WorkloadIdentityFederation", "ManagedServiceIdentity", "ServicePrincipal"}, false),
		},

		"server_url": {
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ForceNew:     true,
			ValidateFunc: validation.IsURLWithHTTPorHTTPS,
		},

		"workload_identity_federation_issuer": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "The issuer of the workload identity federation service principal.",
		},

		"workload_identity_federation_subject": {
			Type:        schema.TypeString,
			Computed:    true,
			Description: "The subject of the workload identity federation service principal.",
		},

		"service_principal_id": {
			Type:     schema.TypeString,
			Computed: true,
		},

		"features": {
			Type:     schema.TypeList,
			Optional: true,
			MaxItems: 1,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"validate": {
						Type:        schema.TypeBool,
						Optional:    true,
						Default:     false,
						Description: "Whether or not to validate connection with azure after create or update operations",
					},
				},
			},
		},
	})

	r.SchemaVersion = 2
	r.StateUpgraders = []schema.StateUpgrader{
		{
			Type:    migration.ServiceEndpointAzureRmSchemaV0ToV1().CoreConfigSchema().ImpliedType(),
			Upgrade: migration.ServiceEndpointAzureRmStateUpgradeV0ToV1(),
			Version: 0,
		},
		{
			Type:    migration.ServiceEndpointAzureRmSchemaV1ToV2().CoreConfigSchema().ImpliedType(),
			Upgrade: migration.ServiceEndpointAzureRmStateUpgradeV1ToV2(),
			Version: 1,
		},
	}

	return r
}

func resourceServiceEndpointAzureRMCreate(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	serviceEndpoint, err := expandServiceEndpointAzureRM(d)
	if err != nil {
		return fmt.Errorf(errMsgTfConfigRead, err)
	}

	resp, err := createServiceEndpoint(d, clients, serviceEndpoint)
	if err != nil {
		return err
	}

	serviceEndpoint.Id = resp.Id
	if shouldValidate(endpointFeatures(d)) {
		if err := validateServiceEndpoint(clients, serviceEndpoint, writeonly.Get(d, "project_id").(string), endpointValidationTimeoutSeconds); err != nil {
			if delErr := clients.ServiceEndpointClient.DeleteServiceEndpoint(
				clients.Ctx,
				serviceendpoint.DeleteServiceEndpointArgs{
					ProjectIds: &[]string{
						(*serviceEndpoint.ServiceEndpointProjectReferences)[0].ProjectReference.Id.String(),
					},
					EndpointId: resp.Id,
				},
			); delErr != nil {
				return fmt.Errorf("Delete service endpoint error %v", delErr)
			}
			return err
		}
	}

	d.SetId(resp.Id.String())
	return resourceServiceEndpointAzureRMRead(d, m)
}

func resourceServiceEndpointAzureRMRead(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	getArgs, err := serviceEndpointGetArgs(d)
	if err != nil {
		return err
	}

	serviceEndpoint, err := clients.ServiceEndpointClient.GetServiceEndpointDetails(clients.Ctx, *getArgs)
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			d.SetId("")
			return nil
		}
		return fmt.Errorf("looking up service endpoint given ID (%v) and project ID (%v): %v", getArgs.EndpointId, *getArgs.Project, err)
	}
	if serviceEndpoint == nil || serviceEndpoint.Id == nil {
		return fmt.Errorf("unexpected nil service endpoint, ID: (%v), project ID: (%v)", getArgs.EndpointId, *getArgs.Project)
	}

	if serviceEndpoint.Authorization == nil || serviceEndpoint.Authorization.Parameters == nil || serviceEndpoint.Authorization.Scheme == nil {
		return fmt.Errorf("incomplete Azure Resource Manager service connection authorization for endpoint %v", getArgs.EndpointId)
	}

	d.Set("features", writeonly.Get(d, "features"))

	if err = checkServiceConnection(serviceEndpoint); err != nil {
		return err
	}
	flattenServiceEndpointAzureRM(d, serviceEndpoint)
	return nil
}

func resourceServiceEndpointAzureRMUpdate(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	serviceEndpoint, err := expandServiceEndpointAzureRM(d)
	if err != nil {
		return fmt.Errorf(errMsgTfConfigRead, err)
	}

	// Azure DevOps masks secrets on read. A metadata update must not replay
	// stale state or an unchanged write-only input after an external rotation.
	if *serviceEndpoint.Authorization.Scheme == string(ServicePrincipal) && (*serviceEndpoint.Data)["creationMode"] == string(Manual) && !d.HasChange("credentials") {
		// The API requires the field to be present even for a masked value.
		for _, field := range []string{"serviceprincipalkey", "servicePrincipalCertificate"} {
			if _, ok := (*serviceEndpoint.Authorization.Parameters)[field]; ok {
				(*serviceEndpoint.Authorization.Parameters)[field] = ""
			}
		}
	}

	if shouldValidate(endpointFeatures(d)) {
		if err := validateServiceEndpoint(clients, serviceEndpoint, writeonly.Get(d, "project_id").(string), endpointValidationTimeoutSeconds); err != nil {
			return err
		}
	}
	_, err = updateServiceEndpoint(clients, serviceEndpoint)
	if err != nil {
		return fmt.Errorf("updating service endpoint in Azure DevOps: %+v", err)
	}

	return resourceServiceEndpointAzureRMRead(d, m)
}

func resourceServiceEndpointAzureRMDelete(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	return deleteServiceEndpoint(clients, doBaseExpansion(d), d.Timeout(schema.TimeoutDelete))
}

// Convert internal Terraform data structure to an AzDO data structure
func expandServiceEndpointAzureRM(d *schema.ResourceData) (*serviceendpoint.ServiceEndpoint, error) {
	serviceEndpoint := doBaseExpansion(d)

	serviceEndPointAuthenticationScheme := EndpointAuthenticationScheme(writeonly.Get(d, "service_endpoint_authentication_scheme").(string))

	// Validate one of either subscriptionId or managementGroupId is set
	subId := writeonly.Get(d, "azurerm_subscription_id").(string)
	subName := writeonly.Get(d, "azurerm_subscription_name").(string)

	mgmtGrpId := writeonly.Get(d, "azurerm_management_group_id").(string)
	mgmtGrpName := writeonly.Get(d, "azurerm_management_group_name").(string)
	environment := writeonly.Get(d, "environment").(string)

	if err := validateAzureRMScope(subId, subName, mgmtGrpId, mgmtGrpName); err != nil {
		return nil, err
	}

	var scope string
	var scopeLevel string

	serviceEndPointAuthenticationSchemeHasCreationMode := serviceEndPointAuthenticationScheme == ServicePrincipal || serviceEndPointAuthenticationScheme == WorkloadIdentityFederation

	if _, ok := writeonly.GetOk(d, "azurerm_subscription_id"); ok {
		scope = fmt.Sprintf("/subscriptions/%s", writeonly.Get(d, "azurerm_subscription_id"))
		scopeLevel = "Subscription"
		if serviceEndPointAuthenticationSchemeHasCreationMode {
			if _, ok := writeonly.GetOk(d, "resource_group"); ok {
				scope += fmt.Sprintf("/resourcegroups/%s", writeonly.Get(d, "resource_group"))
				scopeLevel = "ResourceGroup"
			}
		}
	}

	var credentials map[string]interface{}

	if _, ok := writeonly.GetOk(d, "credentials"); ok {
		credentials = writeonly.Get(d, "credentials").([]interface{})[0].(map[string]interface{})
	}

	hasCredentials := len(credentials) > 0

	var serviceEndpointCreationMode EndpointCreationMode

	if serviceEndPointAuthenticationSchemeHasCreationMode {
		if hasCredentials {
			serviceEndpointCreationMode = Manual
		} else {
			serviceEndpointCreationMode = Automatic
		}
	}

	switch serviceEndPointAuthenticationScheme {
	case ServicePrincipal:
		if serviceEndpointCreationMode == Automatic {
			serviceEndpoint.Authorization = &serviceendpoint.EndpointAuthorization{
				Parameters: &map[string]string{
					"authenticationType":  "spnKey",
					"serviceprincipalid":  "",
					"serviceprincipalkey": "",
					"tenantid":            writeonly.Get(d, "azurerm_spn_tenantid").(string),
				},
				Scheme: converter.String(string(serviceEndPointAuthenticationScheme)),
			}
		}
		if serviceEndpointCreationMode == Manual {
			serviceEndpoint.Authorization = &serviceendpoint.EndpointAuthorization{
				Parameters: &map[string]string{
					"serviceprincipalid": credentials["serviceprincipalid"].(string),
					"tenantid":           writeonly.Get(d, "azurerm_spn_tenantid").(string),
				},
				Scheme: converter.String(string(serviceEndPointAuthenticationScheme)),
			}

			spnKey := credentials["serviceprincipalkey"].(string)
			if spnKey == "" {
				woSpnKey, err := writeOnlyServicePrincipalKey(d)
				if err != nil {
					return nil, err
				}
				spnKey = woSpnKey
			}
			if spnKey != "" {
				(*serviceEndpoint.Authorization.Parameters)["authenticationType"] = "spnKey"
				(*serviceEndpoint.Authorization.Parameters)["serviceprincipalkey"] = spnKey
			}
			if spnCert := credentials["serviceprincipalcertificate"].(string); spnCert != "" {
				(*serviceEndpoint.Authorization.Parameters)["authenticationType"] = "spnCertificate"
				(*serviceEndpoint.Authorization.Parameters)["servicePrincipalCertificate"] = spnCert
			}
		}

		serviceEndpoint.Data = &map[string]string{
			"creationMode": string(serviceEndpointCreationMode),
			"environment":  environment,
		}

	case ManagedServiceIdentity:
		serviceEndpoint.Authorization = &serviceendpoint.EndpointAuthorization{
			Parameters: &map[string]string{
				"tenantid": writeonly.Get(d, "azurerm_spn_tenantid").(string),
			},
			Scheme: converter.String(string(serviceEndPointAuthenticationScheme)),
		}

		serviceEndpoint.Data = &map[string]string{
			"environment": environment,
		}

	case WorkloadIdentityFederation:
		if serviceEndpointCreationMode == Automatic {
			serviceEndpoint.Authorization = &serviceendpoint.EndpointAuthorization{
				Parameters: &map[string]string{
					"serviceprincipalid": "",
					"tenantid":           writeonly.Get(d, "azurerm_spn_tenantid").(string),
				},
				Scheme: converter.String(string(serviceEndPointAuthenticationScheme)),
			}
		}
		if serviceEndpointCreationMode == Manual {
			servicePrincipalId := credentials["serviceprincipalid"].(string)
			if servicePrincipalId == "" {
				return nil, fmt.Errorf("serviceprincipalid is required for WorkloadIdentityFederation")
			}
			serviceEndpoint.Authorization = &serviceendpoint.EndpointAuthorization{
				Parameters: &map[string]string{
					"serviceprincipalid": servicePrincipalId,
					"tenantid":           writeonly.Get(d, "azurerm_spn_tenantid").(string),
				},
				Scheme: converter.String(string(serviceEndPointAuthenticationScheme)),
			}
		}

		serviceEndpoint.Data = &map[string]string{
			"creationMode": string(serviceEndpointCreationMode),
			"environment":  environment,
		}
	}

	var endpointUrl string
	switch environment {
	case "AzureCloud":
		endpointUrl = "https://management.azure.com/"
	case "AzureChinaCloud":
		endpointUrl = "https://management.chinacloudapi.cn/"
	case "AzureUSGovernment":
		endpointUrl = "https://management.usgovcloudapi.net/"
	case "AzureGermanCloud":
		endpointUrl = "https://management.microsoftazure.de"
	case "AzureStack":
		if serverUrl, ok := writeonly.GetOk(d, "server_url"); ok {
			endpointUrl = serverUrl.(string)
		} else {
			return nil, fmt.Errorf("`server_url` is required when `environment` is `AzureStack`")
		}
	}

	if scopeLevel == "Subscription" || scopeLevel == "ResourceGroup" {
		(*serviceEndpoint.Data)["scopeLevel"] = "Subscription"
		(*serviceEndpoint.Data)["subscriptionId"] = writeonly.Get(d, "azurerm_subscription_id").(string)
		(*serviceEndpoint.Data)["subscriptionName"] = writeonly.Get(d, "azurerm_subscription_name").(string)
	}

	if scopeLevel == "ResourceGroup" {
		(*serviceEndpoint.Authorization.Parameters)["scope"] = scope
	}

	if _, ok := writeonly.GetOk(d, "azurerm_management_group_id"); ok {
		(*serviceEndpoint.Data)["scopeLevel"] = "ManagementGroup"
		(*serviceEndpoint.Data)["managementGroupId"] = writeonly.Get(d, "azurerm_management_group_id").(string)
		(*serviceEndpoint.Data)["managementGroupName"] = writeonly.Get(d, "azurerm_management_group_name").(string)
	}

	serviceEndpoint.Type = converter.String("azurerm")
	serviceEndpoint.Url = converter.String(endpointUrl)
	return serviceEndpoint, nil
}

func writeOnlyServicePrincipalKey(d *schema.ResourceData) (string, error) {
	if d.GetRawConfig().IsNull() {
		return "", nil
	}

	value, diags := d.GetRawConfigAt(cty.GetAttrPath("credentials").IndexInt(0).GetAttr("serviceprincipalkey_wo"))
	if diags.HasError() {
		return "", fmt.Errorf("retrieving `credentials.0.serviceprincipalkey_wo`: %+v", diags)
	}
	if value.IsNull() {
		return "", nil
	}

	return value.AsString(), nil
}

// Convert AzDO data structure to internal Terraform data structure
func flattenServiceEndpointAzureRM(d *schema.ResourceData, serviceEndpoint *serviceendpoint.ServiceEndpoint) {
	doBaseFlattening(d, serviceEndpoint)
	scope := (*serviceEndpoint.Authorization.Parameters)["scope"]

	serviceEndPointType := EndpointAuthenticationScheme(*serviceEndpoint.Authorization.Scheme)
	d.Set("service_endpoint_authentication_scheme", string(serviceEndPointType))
	if v, ok := (*serviceEndpoint.Data)["environment"]; ok {
		d.Set("environment", v)
	}

	if serviceEndPointType == WorkloadIdentityFederation {
		d.Set("workload_identity_federation_issuer", (*serviceEndpoint.Authorization.Parameters)["workloadIdentityFederationIssuer"])
		d.Set("workload_identity_federation_subject", (*serviceEndpoint.Authorization.Parameters)["workloadIdentityFederationSubject"])
	}

	if (*serviceEndpoint.Data)["creationMode"] == "Manual" {
		if _, ok := writeonly.GetOk(d, "credentials"); !ok {
			credentials := make(map[string]interface{})
			credentials["serviceprincipalid"] = (*serviceEndpoint.Authorization.Parameters)["serviceprincipalid"]
			credentials["serviceprincipalkey"] = ""
			credentials["serviceprincipalcertificate"] = ""
			d.Set("credentials", []interface{}{credentials})
		}
	}

	if serviceEndpoint.Url != nil {
		d.Set("server_url", serviceEndpoint.Url)
	}

	s := strings.Split(scope, "/")
	if len(s) == 5 {
		d.Set("resource_group", s[4])
	}

	d.Set("azurerm_spn_tenantid", (*serviceEndpoint.Authorization.Parameters)["tenantid"])

	if v, ok := (*serviceEndpoint.Authorization.Parameters)["serviceprincipalid"]; ok {
		d.Set("service_principal_id", v)
	}

	if _, ok := (*serviceEndpoint.Data)["managementGroupId"]; ok {
		d.Set("azurerm_management_group_id", (*serviceEndpoint.Data)["managementGroupId"])
		d.Set("azurerm_management_group_name", (*serviceEndpoint.Data)["managementGroupName"])
	}

	if _, ok := (*serviceEndpoint.Data)["subscriptionId"]; ok {
		d.Set("azurerm_subscription_id", (*serviceEndpoint.Data)["subscriptionId"])
		d.Set("azurerm_subscription_name", (*serviceEndpoint.Data)["subscriptionName"])
	}
}

// Scope defaults depend on other arguments. Independent schema defaults
// would inject subscription settings into a management group and vice versa.
func planAzureRMScope(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
	configured := func(key string) bool {
		if d.GetRawConfig().IsNull() {
			_, ok := d.GetOk(key)
			return ok
		}
		return !writeonly.Raw(d, key).IsNull()
	}
	sub := configured("azurerm_subscription_id") || configured("azurerm_subscription_name") || configured("resource_group")
	mg := configured("azurerm_management_group_id") || configured("azurerm_management_group_name")
	if sub && mg {
		return fmt.Errorf("subscription and management group scopes are mutually exclusive")
	}
	unknown := false
	for _, field := range []struct {
		key, env string
		enabled  bool
	}{
		{"azurerm_subscription_id", "ARM_SUBSCRIPTION_ID", !mg},
		{"azurerm_subscription_name", "ARM_SUBSCRIPTION_NAME", !mg},
		{"azurerm_management_group_id", "ARM_MGMT_GROUP_ID", !sub},
		{"azurerm_management_group_name", "ARM_MGMT_GROUP_NAME", !sub},
	} {
		if configured(field.key) {
			unknown = unknown || !d.NewValueKnown(field.key)
		} else {
			value := ""
			if field.enabled {
				value = os.Getenv(field.env)
			}
			if err := d.SetNew(field.key, value); err != nil {
				return err
			}
		}
	}
	if unknown {
		return nil
	}
	return validateAzureRMScope(d.Get("azurerm_subscription_id").(string), d.Get("azurerm_subscription_name").(string),
		d.Get("azurerm_management_group_id").(string), d.Get("azurerm_management_group_name").(string))
}

func validateAzureRMScope(subID, subName, mgID, mgName string) error {
	if subID != "" || subName != "" {
		if mgID != "" || mgName != "" {
			return fmt.Errorf("subscription and management group scopes are mutually exclusive")
		}
		// Historically subscription ID alone was sufficient. A display name
		// without an ID, however, cannot identify a subscription.
		if strings.TrimSpace(subID) == "" {
			return fmt.Errorf("azurerm_subscription_id is required for subscription scope")
		}
		return nil
	}
	if mgID == "" && mgName == "" {
		return fmt.Errorf("provide either a subscription or a management group scope")
	}
	if strings.TrimSpace(mgID) == "" || strings.TrimSpace(mgName) == "" {
		return fmt.Errorf("azurerm_management_group_id and azurerm_management_group_name must be provided together")
	}
	return nil
}

func endpointFeatures(d *schema.ResourceData) map[string]interface{} {
	features := writeonly.Get(d, "features").([]interface{})
	if len(features) != 0 {
		return features[0].(map[string]interface{})
	}
	return nil
}

func shouldValidate(features map[string]interface{}) bool {
	validate, ok := features["validate"].(bool)
	if !ok {
		return false
	}
	return validate
}
