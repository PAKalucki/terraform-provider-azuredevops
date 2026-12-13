package taskagent

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/writeonly"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/tfhelper"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/taskagent"
)

const (
	azureKeyVaultType          = "AzureKeyVault"
	defaultKeyVaultSearchDepth = 20
)

type KeyVaultSecretAttributes struct {
	Enabled       *bool   `json:"enabled,omitempty"`
	Created       *int64  `json:"created,omitempty"`
	Updated       *int64  `json:"updated,omitempty"`
	Expire        *int64  `json:"exp,omitempty"`
	RecoveryLevel *string `json:"recoveryLevel,omitempty"`
}

type KeyVaultSecret struct {
	ContentType              *string `json:"contentType,omitempty"`
	ID                       *string `json:"id,omitempty"`
	KeyVaultSecretAttributes `json:"attributes,omitempty"`
}

type KeyVaultSecretResult struct {
	Value    *[]KeyVaultSecret `json:"value,omitempty"`
	NextLink *string           `json:"nextLink,omitempty"`
}

// ResourceVariableGroup schema and implementation for variable group resource
func ResourceVariableGroup() *schema.Resource {
	return &schema.Resource{
		Create: resourceVariableGroupCreate,
		Read:   resourceVariableGroupRead,
		Update: resourceVariableGroupUpdate,
		Delete: resourceVariableGroupDelete,
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(10 * time.Minute),
			Read:   schema.DefaultTimeout(5 * time.Minute),
			Update: schema.DefaultTimeout(10 * time.Minute),
			Delete: schema.DefaultTimeout(10 * time.Minute),
		},
		Importer: tfhelper.ImportProjectQualifiedResourceInteger(),
		Schema: map[string]*schema.Schema{
			"project_id": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.IsUUID,
			},
			"name": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			"description": {
				Type:     schema.TypeString,
				Optional: true,
				Default:  "",
			},
			"allow_access": {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  false,
			},
			"variable_wo": writeonly.VariableSchema(),
			"variable": {
				Type:         schema.TypeSet,
				Optional:     true,
				AtLeastOneOf: []string{"variable", "variable_wo"},
				MinItems:     1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"name": {
							Type:     schema.TypeString,
							Required: true,
						},
						"value": {
							Type:          schema.TypeString,
							Optional:      true,
							Default:       "",
							ConflictsWith: []string{"key_vault"},
						},
						"secret_value": {
							Type:          schema.TypeString,
							Optional:      true,
							Sensitive:     true,
							Default:       "",
							ConflictsWith: []string{"key_vault"},
						},
						"is_secret": {
							Type:          schema.TypeBool,
							Optional:      true,
							Default:       false,
							ConflictsWith: []string{"key_vault"},
						},
						"content_type": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"enabled": {
							Type:     schema.TypeBool,
							Computed: true,
						},
						"expires": {
							Type:     schema.TypeString,
							Computed: true,
						},
					},
				},
			},
			"key_vault": {
				Type:     schema.TypeList,
				Optional: true,
				MaxItems: 1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"name": {
							Type:         schema.TypeString,
							Required:     true,
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						"service_endpoint_id": {
							Type:         schema.TypeString,
							Required:     true,
							ValidateFunc: validation.IsUUID,
						},
						"search_depth": {
							Type:     schema.TypeInt,
							Optional: true,
							Default:  defaultKeyVaultSearchDepth,
						},
					},
				},
			},
		},
	}
}

func resourceVariableGroupCreate(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	variableGroupParameters, projectID, err := expandVariableGroupParameters(clients, d)
	if err != nil {
		return fmt.Errorf("Expanding variable group resource data: %+v", err)
	}

	addedVariableGroup, err := createVariableGroup(clients, variableGroupParameters, projectID, d.Timeout(schema.TimeoutCreate))
	if err != nil {
		return fmt.Errorf("creating variable group in Azure DevOps: %+v", err)
	}

	err = flattenVariableGroup(d, addedVariableGroup, projectID)
	if err != nil {
		return fmt.Errorf("Flattening variable group: %+v", err)
	}

	// Update Allow Access with definition Reference
	definitionResourceReferenceArgs := expandAllowAccess(d)
	definitionResourceReference, err := updateDefinitionResourceAuth(clients, definitionResourceReferenceArgs, projectID)
	if err != nil {
		return fmt.Errorf("Creating definitionResourceReference Azure DevOps object: %+v", err)
	}

	flattenAllowAccess(d, definitionResourceReference)

	return resourceVariableGroupRead(d, m)
}

func resourceVariableGroupRead(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)

	projectID, variableGroupID, err := tfhelper.ParseProjectIDAndResourceID(d)
	if err != nil {
		return fmt.Errorf("Parsing the variable group ID from the Terraform resource data: %+v", err)
	}

	variableGroup, err := clients.TaskAgentClient.GetVariableGroup(
		clients.Ctx,
		taskagent.GetVariableGroupArgs{
			GroupId: &variableGroupID,
			Project: &projectID,
		},
	)
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			d.SetId("")
			return nil
		}
		return fmt.Errorf("Looking up variable group given ID (*%+v) and project ID (%+v): %+v", variableGroupID, projectID, err)
	}
	if variableGroup == nil || variableGroup.Id == nil {
		d.SetId("")
		return nil
	}

	err = flattenVariableGroup(d, variableGroup, &projectID)
	if err != nil {
		return fmt.Errorf("Flattening variable group: %+v", err)
	}

	// Read the Authorization Resource for get allow access property
	resourceRefType := "variablegroup"
	varGroupID := strconv.Itoa(variableGroupID)

	projectResources, err := clients.BuildClient.GetProjectResources(
		clients.Ctx,
		build.GetProjectResourcesArgs{
			Project: &projectID,
			Type:    &resourceRefType,
			Id:      &varGroupID,
		},
	)
	if err != nil {
		return fmt.Errorf("Looking up project resources given ID (%+v) and project ID (%+v): %+v", variableGroupID, projectID, err)
	}

	flattenAllowAccess(d, projectResources)
	return nil
}

func resourceVariableGroupUpdate(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)

	projectID, variableGroupID, err := tfhelper.ParseProjectIDAndResourceID(d)
	if err != nil {
		return fmt.Errorf("Parsing the variable group ID from the Terraform resource data: %+v", err)
	}

	// Pipeline authorization has its own API. Never rewrite variables on an
	// access-only change, including variables managed outside Terraform.
	if d.HasChangesExcept("allow_access") {
		params, _, err := expandVariableGroupParameters(clients, d)
		if err != nil {
			return fmt.Errorf("Expanding variable group resource data: %+v", err)
		}

		updated, err := updateVariableGroup(clients, params, &variableGroupID)
		if err != nil {
			return fmt.Errorf("Updating variable group in Azure DevOps: %+v", err)
		}

		if err := flattenVariableGroup(d, updated, &projectID); err != nil {
			return fmt.Errorf("Flattening variable group: %+v", err)
		}
	}

	if d.HasChange("allow_access") {
		references, err := updateDefinitionResourceAuth(clients, expandAllowAccess(d), &projectID)
		if err != nil {
			return fmt.Errorf("Updating definitionResourceReference Azure DevOps object: %+v", err)
		}
		flattenAllowAccess(d, references)
	}

	return resourceVariableGroupRead(d, m)
}

func resourceVariableGroupDelete(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	projectID, variableGroupID, err := tfhelper.ParseProjectIDAndResourceID(d)
	if err != nil {
		return fmt.Errorf("Parsing the variable group ID from the Terraform resource data: %+v", err)
	}
	// delete the definition resource (allow access)
	varGroupID := strconv.Itoa(variableGroupID)
	_, err = deleteDefinitionResourceAuth(clients, &varGroupID, &projectID)
	if err != nil {
		return fmt.Errorf("Deleting the allow access definitionResource for variable group ID (%+v) and project ID (%+v): %+v", variableGroupID, projectID, err)
	}
	// delete the variable group
	return deleteVariableGroup(clients, &projectID, &variableGroupID)
}

// Make the Azure DevOps API call to create the variable group
func createVariableGroup(clients *client.AggregatedClient, variableGroupParams *taskagent.VariableGroupParameters, project *string, timeOut time.Duration) (*taskagent.VariableGroup, error) {
	createdVG, err := clients.TaskAgentClient.AddVariableGroup(
		clients.Ctx,
		taskagent.AddVariableGroupArgs{
			VariableGroupParameters: variableGroupParams,
		})
	if err != nil {
		return nil, err
	}

	stateConf := &retry.StateChangeConf{
		ContinuousTargetOccurence: 2,
		Delay:                     5 * time.Second,
		MinTimeout:                10 * time.Second,
		Pending:                   []string{"inProgress"},
		Target:                    []string{"succeeded", "failed"},
		Refresh: func() (result interface{}, state string, err error) {
			createdVG, err = clients.TaskAgentClient.GetVariableGroup(
				clients.Ctx,
				taskagent.GetVariableGroupArgs{
					GroupId: createdVG.Id,
					Project: project,
				},
			)
			if err != nil {
				return createdVG, "failed", fmt.Errorf("fail to get Variable Group. %+v ", err)
			}
			if createdVG != nil && createdVG.Variables != nil && (len(*variableGroupParams.Variables) == len(*createdVG.Variables)) {
				return createdVG, "succeeded", nil
			}
			return createdVG, "inProgress", nil
		},
		Timeout: timeOut,
	}

	if _, err = stateConf.WaitForStateContext(clients.Ctx); err != nil {
		return nil, fmt.Errorf("waiting for Variable Group ready. %+v ", err)
	}
	return createdVG, nil
}

// Make the Azure DevOps API call to update the variable group
func updateVariableGroup(clients *client.AggregatedClient, parameters *taskagent.VariableGroupParameters, variableGroupID *int) (*taskagent.VariableGroup, error) {
	updatedVariableGroup, err := clients.TaskAgentClient.UpdateVariableGroup(
		clients.Ctx,
		taskagent.UpdateVariableGroupArgs{
			GroupId:                 variableGroupID,
			VariableGroupParameters: parameters,
		})

	return updatedVariableGroup, err
}

// Make the Azure DevOps API call to delete the variable group
func deleteVariableGroup(clients *client.AggregatedClient, projectId *string, variableGroupID *int) error {
	err := clients.TaskAgentClient.DeleteVariableGroup(
		clients.Ctx,
		taskagent.DeleteVariableGroupArgs{
			ProjectIds: &[]string{*projectId},
			GroupId:    variableGroupID,
		})

	return err
}

// Azure DevOps preserves an existing secret when the update sends an explicit
// JSON null. The SDK's VariableValue omits nil values, and "" clears the secret.
func variableGroupSecret(value string, unchanged bool) map[string]interface{} {
	if unchanged {
		return map[string]interface{}{"isSecret": true, "value": nil}
	}
	return map[string]interface{}{"isSecret": true, "value": value}
}

// Convert internal Terraform data structure to an AzDO data structure
func expandVariableGroupParameters(clients *client.AggregatedClient, d *schema.ResourceData) (*taskagent.VariableGroupParameters, *string, error) {
	projectID := converter.String(d.Get("project_id").(string))
	name := converter.String(d.Get("name").(string))
	description := converter.String(d.Get("description").(string))
	variables := d.Get("variable").(*schema.Set).List()

	// needed to detect if the secret_value attribute is set in the config
	// see https://github.com/hashicorp/terraform-plugin-sdk/issues/741
	rawVariables := d.GetRawConfig().AsValueMap()["variable"]
	if !rawVariables.IsNull() {
		for it := rawVariables.ElementIterator(); it.Next(); {
			_, ctyVariable := it.Element()
			ctyVariableAsMap := ctyVariable.AsValueMap()
			name := ctyVariableAsMap["name"].AsString()
			valueSet := !ctyVariableAsMap["value"].IsNull()
			secretValueSet := !ctyVariableAsMap["secret_value"].IsNull()
			isSecret := !ctyVariableAsMap["is_secret"].IsNull()

			if valueSet && (secretValueSet || isSecret) || secretValueSet != isSecret {
				return nil, nil, fmt.Errorf("`%s` variable can have either only `value` attribute or both `is_secret` and `secret_value` attributes", name)
			}
		}
	}
	variableMap := make(map[string]interface{})

	previousVariables, _ := d.GetChange("variable")
	for _, variable := range variables {
		asMap := variable.(map[string]interface{})

		isSecret := converter.Bool(asMap["is_secret"].(bool))
		if *isSecret {
			unchanged := d.Id() != "" && previousVariables.(*schema.Set).Contains(asMap)
			variableMap[asMap["name"].(string)] = variableGroupSecret(asMap["secret_value"].(string), unchanged)
		} else {
			variableMap[asMap["name"].(string)] = taskagent.VariableValue{
				Value:    converter.String(asMap["value"].(string)),
				IsSecret: isSecret,
			}
		}
	}

	woVariables, err := writeonly.Variables(d)
	if err != nil {
		return nil, nil, err
	}
	if len(woVariables) > 0 && d.Get("key_vault.#").(int) > 0 {
		return nil, nil, fmt.Errorf("variable_wo cannot be used with key_vault")
	}
	// Match revisions by name so reordering variable_wo blocks never rotates a secret.
	previousWO, _ := d.GetChange("variable_wo")
	revisions := map[string]int{}
	for _, entry := range previousWO.([]interface{}) {
		block := entry.(map[string]interface{})
		revisions[block["name"].(string)] = block["value_wo_version"].(int)
	}
	for i, variable := range woVariables {
		if _, exists := variableMap[variable.Name]; exists {
			return nil, nil, fmt.Errorf("variable %q is configured in both variable and variable_wo", variable.Name)
		}
		previous, found := revisions[variable.Name]
		unchanged := d.Id() != "" && found && previous == d.Get(fmt.Sprintf("variable_wo.%d.value_wo_version", i)).(int)
		variableMap[variable.Name] = variableGroupSecret(variable.Value, unchanged)
	}
	projectUUId, err := uuid.Parse(*projectID)
	if err != nil {
		return nil, nil, err
	}

	variableGroup := &taskagent.VariableGroupParameters{
		Name:        name,
		Description: description,
		Variables:   &variableMap,
		VariableGroupProjectReferences: &[]taskagent.VariableGroupProjectReference{
			{
				Description: description,
				Name:        name,
				ProjectReference: &taskagent.ProjectReference{
					Id: &projectUUId,
				},
			},
		},
	}

	keyVault := d.Get("key_vault").([]interface{})

	// Note: this will be of length 1 based on the schema definition above.
	if len(keyVault) == 1 {
		kvConfigures := keyVault[0].(map[string]interface{})
		kvName := kvConfigures["name"].(string)
		serviceEndpointID := kvConfigures["service_endpoint_id"].(string)
		depth := kvConfigures["search_depth"].(int)

		serviceEndpointUUID, err := uuid.Parse(serviceEndpointID)
		if err != nil {
			return nil, nil, err
		}

		variableGroup.ProviderData = taskagent.AzureKeyVaultVariableGroupProviderData{
			ServiceEndpointId: &serviceEndpointUUID,
			Vault:             &kvName,
			LastRefreshedOn:   &azuredevops.Time{Time: time.Now()},
		}

		variableGroup.Type = converter.String(azureKeyVaultType)
		kvVariables, invalidVariables, err := searchAzureKVSecrets(clients, *projectID, kvName, serviceEndpointID, variables, depth)
		if err != nil {
			return nil, nil, err
		}

		if len(invalidVariables) > 0 {
			return nil, nil, fmt.Errorf("Invalid Key Vault secret: ( %s ) , can not find in Azure Key Vault or the secret has been disbled: ( %s ) ",
				strings.Join(invalidVariables, ","),
				kvName)
		} else {
			variableGroup.Variables = &kvVariables
		}
	}
	return variableGroup, projectID, nil
}

// Convert AzDO data structure to internal Terraform data structure
func flattenVariableGroup(d *schema.ResourceData, variableGroup *taskagent.VariableGroup, projectID *string) error {
	if variableGroup == nil || variableGroup.Id == nil || variableGroup.Name == nil {
		return fmt.Errorf("incomplete variable group response")
	}
	d.SetId(fmt.Sprintf("%d", *variableGroup.Id))
	d.Set("name", *variableGroup.Name)
	d.Set("description", converter.ToString(variableGroup.Description, ""))
	d.Set("project_id", projectID)

	variables, err := flattenVariables(d, variableGroup)
	if err != nil {
		return err
	}

	if err = d.Set("variable", variables); err != nil {
		return err
	}

	if isKeyVaultVariableGroupType(variableGroup.Type) {
		keyVault, err := flattenKeyVault(d, variableGroup)
		if err != nil {
			return err
		}

		if err = d.Set("key_vault", keyVault); err != nil {
			return err
		}
	}
	return nil
}

func isKeyVaultVariableGroupType(variableGrouptype *string) bool {
	return variableGrouptype != nil && *variableGrouptype == azureKeyVaultType
}

// Convert AzDO Variables data structure to Terraform TypeSet
//
// Note: The AzDO API does not return the value for variables marked as a secret. For this reason
//
//	variables marked as secret will need to be pulled from the state itself
func flattenVariables(d *schema.ResourceData, variableGroup *taskagent.VariableGroup) (interface{}, error) {
	if variableGroup.Variables == nil {
		return nil, fmt.Errorf("Azure DevOps omitted variables from the variable group response")
	}
	variables := make([]map[string]interface{}, 0, len(*variableGroup.Variables))
	woNames := writeonly.VariableNames(d)
	remoteSecrets := map[string]bool{}

	for varName, varVal := range *variableGroup.Variables {
		variableAsJSON, err := json.Marshal(varVal)
		if err != nil {
			return nil, fmt.Errorf("Unable to marshal variable into JSON: %+v", err)
		}

		if woNames[varName] {
			var secret taskagent.AzureKeyVaultVariableValue
			if err := json.Unmarshal(variableAsJSON, &secret); err != nil {
				return nil, err
			}
			remoteSecrets[varName] = converter.ToBool(secret.IsSecret, false)
			continue
		}
		var flattened map[string]interface{}
		if isKeyVaultVariableGroupType(variableGroup.Type) {
			flattened, err = flattenKeyVaultVariable(variableAsJSON, varName)
		} else {
			flattened, err = flattenVariable(d, variableAsJSON, varName)
		}

		if err != nil {
			return nil, err
		}

		variables = append(variables, flattened)
	}
	writeonly.RefreshVariables(d, remoteSecrets)
	return variables, nil
}

func flattenKeyVaultVariable(variableAsJSON []byte, varName string) (map[string]interface{}, error) {
	var variable taskagent.AzureKeyVaultVariableValue
	err := json.Unmarshal(variableAsJSON, &variable)
	if err != nil {
		return nil, fmt.Errorf("Unable to unmarshal variable (%+v): %+v", variable, err)
	}

	variableMap := map[string]interface{}{
		"name":         varName,
		"value":        nil,
		"secret_value": nil,
		"is_secret":    false,
		"enabled":      converter.ToBool(variable.Enabled, false),
		"content_type": converter.ToString(variable.ContentType, ""),
	}
	if variable.Expires != nil {
		variableMap["expires"] = variable.Expires.String()
	}
	return variableMap, nil
}

func flattenVariable(d *schema.ResourceData, variableAsJSON []byte, varName string) (map[string]interface{}, error) {
	var variable taskagent.AzureKeyVaultVariableValue
	err := json.Unmarshal(variableAsJSON, &variable)
	if err != nil {
		return nil, fmt.Errorf("Unable to unmarshal variable (%+v): %+v", variable, err)
	}

	isSecret := converter.ToBool(variable.IsSecret, false)
	val := map[string]interface{}{
		"name":      varName,
		"value":     converter.ToString(variable.Value, ""),
		"is_secret": isSecret,
	}

	// read secret variables from state if exist
	if isSecret {
		if stateVal := tfhelper.FindMapInSetWithGivenKeyValue(d, "variable", "name", varName); stateVal != nil {
			val = stateVal
		}
	}
	return val, nil
}

func flattenKeyVault(d *schema.ResourceData, variableGroup *taskagent.VariableGroup) (interface{}, error) {
	providerDataAsJSON, err := json.Marshal(variableGroup.ProviderData)
	if err != nil {
		return nil, fmt.Errorf("Unable to marshal provider data into JSON: %+v", err)
	}

	var providerData taskagent.AzureKeyVaultVariableGroupProviderData
	err = json.Unmarshal(providerDataAsJSON, &providerData)
	if err != nil {
		return nil, fmt.Errorf("Unable to unmarshal provider data (%+v): %+v", providerData, err)
	}

	if providerData.ServiceEndpointId == nil || providerData.Vault == nil || *providerData.Vault == "" {
		return nil, fmt.Errorf("Azure Key Vault variable group requires a vault name and service endpoint ID")
	}

	keyVault := []map[string]interface{}{{
		"name":                providerData.Vault,
		"service_endpoint_id": providerData.ServiceEndpointId.String(),
	}}

	// Search depth is local resource configuration. The data source shares
	// this flattener but has no such field, and imports start without a block.
	if depth, ok := d.Get("key_vault.0.search_depth").(int); ok {
		if d.Get("key_vault.#").(int) == 0 {
			depth = defaultKeyVaultSearchDepth
		}
		keyVault[0]["search_depth"] = depth
	}

	return keyVault, nil
}

// Convert internal Terraform data structure to an AzDO data structure for Allow Access
func expandAllowAccess(d *schema.ResourceData) []build.DefinitionResourceReference {
	return []build.DefinitionResourceReference{{
		Type:       converter.String("variablegroup"),
		Authorized: converter.Bool(d.Get("allow_access").(bool)),
		Name:       converter.String(d.Get("name").(string)),
		Id:         converter.String(d.Id()),
	}}
}

// Make the Azure DevOps API call to update the Definition resource = Allow Access
func updateDefinitionResourceAuth(clients *client.AggregatedClient, definitionResource []build.DefinitionResourceReference, project *string) (*[]build.DefinitionResourceReference, error) {
	definitionResourceReference, err := clients.BuildClient.AuthorizeProjectResources(
		clients.Ctx, build.AuthorizeProjectResourcesArgs{
			Resources: &definitionResource,
			Project:   project,
		})

	return definitionResourceReference, err
}

// Make the Azure DevOps API call to delete the resource Auth Authorized=false
func deleteDefinitionResourceAuth(clients *client.AggregatedClient, variableGroupID *string, project *string) (*[]build.DefinitionResourceReference, error) {
	resourceRefType := "variablegroup"
	auth := false
	name := ""

	var ArrayDefinitionResourceReference []build.DefinitionResourceReference

	defResourceRef := build.DefinitionResourceReference{
		Type:       &resourceRefType,
		Authorized: &auth,
		Name:       &name,
		Id:         variableGroupID,
	}

	ArrayDefinitionResourceReference = append(ArrayDefinitionResourceReference, defResourceRef)

	definitionResourceReference, err := clients.BuildClient.AuthorizeProjectResources(
		clients.Ctx, build.AuthorizeProjectResourcesArgs{
			Resources: &ArrayDefinitionResourceReference,
			Project:   project,
		})

	return definitionResourceReference, err
}

// Convert AzDO data structure allow_access to internal Terraform data structure
func flattenAllowAccess(d *schema.ResourceData, definitionResource *[]build.DefinitionResourceReference) {
	variableGroupID := d.Id()
	allowAccess := false
	if definitionResource != nil {
		for _, authResource := range *definitionResource {
			if variableGroupID == *authResource.Id {
				allowAccess = *authResource.Authorized
			}
		}
	}
	d.Set("allow_access", allowAccess)
}

func searchAzureKVSecrets(clients *client.AggregatedClient, projectID, kvName, serviceEndpointID string, variables []interface{}, depth int) (kvSecrets map[string]interface{}, invalidSecrets []string, err error) {
	var azkvSecretsRaw *KeyVaultSecretResult
	token, loop := "", 0
	kvSecrets = make(map[string]interface{})
	invalidSecrets = make([]string, 0)

	secretNames := make(map[string]string)
	for _, val := range variables {
		name := val.(map[string]interface{})["name"].(string)
		secretNames[name] = name
	}
	for {
		kvSecretsMap := make(map[string]taskagent.AzureKeyVaultVariableValue)
		if azKVSecrets, err := getKVSecretServiceEndpointProxy(clients, kvName, projectID, serviceEndpointID, token); err == nil {
			azkvSecretsRaw, token, err = parseKVSecretResp(azKVSecrets)
			if err != nil {
				return nil, nil, err
			}
			for _, secret := range *azkvSecretsRaw.Value {
				name := getSecretName(*secret.ID)
				kvVariable := taskagent.AzureKeyVaultVariableValue{
					Value:       nil,
					ContentType: secret.ContentType,
					IsSecret:    converter.Bool(true),
					Enabled:     secret.Enabled,
				}

				if secret.ContentType == nil {
					kvVariable.ContentType = converter.String("")
				}
				if secret.Expire != nil {
					kvVariable.Expires = &azuredevops.Time{
						Time: time.Unix(*secret.Expire, 0),
					}
				}
				kvSecretsMap[name] = kvVariable
			}

			// search secret
			for name, secret := range kvSecretsMap {
				if len(secretNames) == 0 {
					break
				}
				if _, ok := secretNames[name]; ok && *secret.Enabled {
					kvSecrets[name] = secret
					delete(secretNames, name)
				}
			}

			// stop search
			if token == "" || loop == depth || len(secretNames) == 0 {
				for k := range secretNames {
					invalidSecrets = append(invalidSecrets, k)
				}
				return kvSecrets, invalidSecrets, err
			}
			loop++
		} else {
			return nil, nil, fmt.Errorf("Failed to get the Azure Key vault secrets. %+v ", err)
		}
	}
}

func parseKVSecretResp(azKVSecrets *serviceendpoint.ServiceEndpointRequestResult) (*KeyVaultSecretResult, string, error) {
	if azKVSecrets == nil || azKVSecrets.StatusCode == nil {
		return nil, "", fmt.Errorf("missing Azure Key Vault proxy response status")
	}
	if !strings.EqualFold(*azKVSecrets.StatusCode, "ok") {
		return nil, "", fmt.Errorf("Azure Key Vault proxy request failed (%s): %s", *azKVSecrets.StatusCode, converter.ToString(azKVSecrets.ErrorMessage, "no error message"))
	}
	result, ok := azKVSecrets.Result.([]interface{})
	if !ok || len(result) == 0 {
		return nil, "", fmt.Errorf("missing Azure Key Vault proxy result")
	}
	payload, ok := result[0].(string)
	var secrets KeyVaultSecretResult
	if !ok || json.Unmarshal([]byte(payload), &secrets) != nil || secrets.Value == nil {
		return nil, "", fmt.Errorf("invalid Azure Key Vault secret list")
	}
	for _, secret := range *secrets.Value {
		if secret.ID == nil || getSecretName(*secret.ID) == "" || secret.Enabled == nil {
			return nil, "", fmt.Errorf("incomplete Azure Key Vault secret metadata")
		}
	}
	token, err := getSkipToken(secrets.NextLink)
	if err != nil {
		return nil, "", fmt.Errorf("invalid Azure Key Vault continuation link")
	}
	return &secrets, token, nil
}

func getKVSecretServiceEndpointProxy(clients *client.AggregatedClient, kvName string, projectID string, serviceEndpointID string, token string) (*serviceendpoint.ServiceEndpointRequestResult, error) {
	reqArgs := serviceendpoint.ExecuteServiceEndpointRequestArgs{
		ServiceEndpointRequest: &serviceendpoint.ServiceEndpointRequest{
			DataSourceDetails: &serviceendpoint.DataSourceDetails{
				DataSourceName: converter.String("AzureKeyVaultSecrets"),
				Parameters: &map[string]string{
					"KeyVaultName": kvName,
				},
			},
			ResultTransformationDetails: &serviceendpoint.ResultTransformationDetails{},
		},
		Project:    &projectID,
		EndpointId: &serviceEndpointID,
	}
	if token != "" {
		(*reqArgs.ServiceEndpointRequest.DataSourceDetails.Parameters)["SkipToken"] = token
		reqArgs.ServiceEndpointRequest.DataSourceDetails.DataSourceName = converter.String("AzureKeyVaultSecretsWithSkipToken")
	}
	return clients.ServiceEndpointClient.ExecuteServiceEndpointRequest(clients.Ctx, reqArgs)
}

func getSecretName(secretID string) (secret string) {
	if len(secretID) == 0 {
		return ""
	}
	secretURL := strings.Split(secretID, "/")
	return secretURL[len(secretURL)-1]
}

func getSkipToken(link *string) (string, error) {
	if link == nil || len(*link) == 0 {
		return "", nil
	}
	linkUrl, err := url.Parse(*link)
	if err != nil {
		return "", err
	}

	params, err := url.ParseQuery(linkUrl.RawQuery)
	if err != nil {
		return "", err
	}

	token := params["$skiptoken"]
	if len(token) > 0 {
		return token[0], nil
	}
	// if skip token not found, just return "" as the skip token
	return "", nil
}
