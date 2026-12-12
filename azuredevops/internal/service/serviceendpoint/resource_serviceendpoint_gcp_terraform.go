package serviceendpoint

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/writeonly"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/tfhelper"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
)

// ResourceServiceEndpointGcp schema and implementation for gcp service endpoint resource
func ResourceServiceEndpointGcp() *schema.Resource {
	r := &schema.Resource{
		Create: resourceServiceEndpointGcpTerraformCreate,
		Read:   resourceServiceEndpointGcpTerraformRead,
		Update: resourceServiceEndpointGcpTerraformUpdate,
		Delete: resourceServiceEndpointGcpTerraformDelete,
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
		"private_key": {
			Type:        schema.TypeString,
			Required:    true,
			Sensitive:   true,
			DefaultFunc: schema.EnvDefaultFunc("AZDO_GCP_SERVICE_CONNECTION_PRIVATE_KEY", nil),
			Description: "The private_key field of a Google service account JSON key.",
			ValidateFunc: func(v interface{}, key string) ([]string, []error) {
				value := gcpTaskPrivateKey(v.(string))
				if strings.TrimSpace(v.(string)) == "" || !json.Valid([]byte(`"`+value+`"`)) {
					return nil, []error{fmt.Errorf("%s must contain just the private_key field from the service account key", key)}
				}
				return nil, nil
			},
		},

		"token_uri": {
			Type:        schema.TypeString,
			Required:    true,
			DefaultFunc: schema.EnvDefaultFunc("AZDO_GCP_SERVICE_CONNECTION_TOKEN_URI", nil),
			Description: "The token uri field in the JSON key file for creating the JSON Web Token.",
		},
		"gcp_project_id": {
			Type:        schema.TypeString,
			Required:    true,
			DefaultFunc: schema.EnvDefaultFunc("AZDO_GCP_SERVICE_CONNECTION_GCP_PROJECT_ID", nil),
			Description: "Scope to be provided",
		},
		"client_email": {
			Type:        schema.TypeString,
			Optional:    true,
			DefaultFunc: schema.EnvDefaultFunc("AZDO_GCP_SERVICE_CONNECTION_CLIENT_EMAIL", nil),
			Description: "The client email field in the JSON key file for creating the JSON Web Token.",
		},
		"scope": {
			Type:        schema.TypeString,
			Optional:    true,
			DefaultFunc: schema.EnvDefaultFunc("AZDO_GCP_SERVICE_CONNECTION_SCOPE", nil),
			Description: "Scope to be provided",
		},
	})

	return r
}

func resourceServiceEndpointGcpTerraformCreate(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	serviceEndpoint := expandServiceEndpointGcp(d)
	serviceEndPoint, err := createServiceEndpoint(d, clients, serviceEndpoint)
	if err != nil {
		return err
	}

	d.SetId(serviceEndPoint.Id.String())
	return resourceServiceEndpointGcpTerraformRead(d, m)
}

func resourceServiceEndpointGcpTerraformRead(d *schema.ResourceData, m interface{}) error {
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
		return fmt.Errorf("looking up service endpoint given ID (%v) and project ID (%v): %v", getArgs.EndpointId, getArgs.Project, err)
	}
	if serviceEndpoint == nil || serviceEndpoint.Id == nil {
		return fmt.Errorf("unexpected nil service endpoint, ID: (%v), project ID: (%v)", getArgs.EndpointId, getArgs.Project)
	}

	if err = checkServiceConnection(serviceEndpoint); err != nil {
		return err
	}
	flattenServiceEndpointGcp(d, serviceEndpoint)
	return nil
}

func resourceServiceEndpointGcpTerraformUpdate(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	serviceEndpoint := expandServiceEndpointGcp(d)
	if _, err := updateServiceEndpoint(clients, serviceEndpoint); err != nil {
		return fmt.Errorf("Updating service endpoint in Azure DevOps: %+v", err)
	}

	return resourceServiceEndpointGcpTerraformRead(d, m)
}

func resourceServiceEndpointGcpTerraformDelete(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	serviceEndpoint := expandServiceEndpointGcp(d)
	return deleteServiceEndpoint(clients, serviceEndpoint, d.Timeout(schema.TimeoutDelete))
}

// TerraformTask v4 and v5 interpolate PrivateKey directly into a JSON string.
// Escape real PEM line endings once, preserving already escaped input.
func gcpTaskPrivateKey(key string) string {
	return strings.NewReplacer("\r\n", `\n`, "\r", `\n`, "\n", `\n`).Replace(key)
}

// Convert internal Terraform data structure to an AzDO data structure
func expandServiceEndpointGcp(d *schema.ResourceData) *serviceendpoint.ServiceEndpoint {
	serviceEndpoint := doBaseExpansion(d)
	serviceEndpoint.Authorization = &serviceendpoint.EndpointAuthorization{
		Parameters: &map[string]string{
			"Issuer":     writeonly.Get(d, "client_email").(string),
			"Audience":   writeonly.Get(d, "token_uri").(string),
			"Scope":      writeonly.Get(d, "scope").(string),
			"PrivateKey": gcpTaskPrivateKey(writeonly.Get(d, "private_key").(string)),
		},
		Scheme: converter.String("JWT"),
	}
	serviceEndpoint.Data = &map[string]string{
		"project": writeonly.Get(d, "gcp_project_id").(string),
	}
	serviceEndpoint.Type = converter.String("GoogleCloudServiceEndpoint")
	serviceEndpoint.Url = converter.String("https://www.googleapis.com/")
	return serviceEndpoint
}

// Convert AzDO data structure to internal Terraform data structure
func flattenServiceEndpointGcp(d *schema.ResourceData, serviceEndpoint *serviceendpoint.ServiceEndpoint) {
	doBaseFlattening(d, serviceEndpoint)

	d.Set("private_key", writeonly.Get(d, "private_key").(string))
	d.Set("client_email", (*serviceEndpoint.Authorization.Parameters)["Issuer"])
	d.Set("token_uri", (*serviceEndpoint.Authorization.Parameters)["Audience"])
	d.Set("scope", (*serviceEndpoint.Authorization.Parameters)["Scope"])
	d.Set("gcp_project_id", (*serviceEndpoint.Data)["project"])
}
