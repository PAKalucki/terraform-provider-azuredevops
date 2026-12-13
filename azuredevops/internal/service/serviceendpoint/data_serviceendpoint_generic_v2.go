package serviceendpoint

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	SE "github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
)

// DataServiceEndpointGenericV2 schema and implementation for generic service endpoint data source
func DataServiceEndpointGenericV2() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataServiceEndpointGenericV2Read,
		Timeouts: &schema.ResourceTimeout{
			Read: schema.DefaultTimeout(1 * time.Minute),
		},
		Schema: map[string]*schema.Schema{
			"project_id": {
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.IsUUID,
			},
			"shared_project_ids": {
				Type:     schema.TypeSet,
				Computed: true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			// Use id to look up by ID
			"id": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.IsUUID,
				ExactlyOneOf: []string{"id", "name"},
			},
			// Use name to look up by name
			"name": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringIsNotWhiteSpace,
				ExactlyOneOf: []string{"id", "name"},
			},
			"expected_type": {
				Type:         schema.TypeString,
				Optional:     true,
				ValidateFunc: validation.StringIsNotWhiteSpace,
				Description:  "If supplied, require the endpoint to have this type.",
			},
			// Read-only fields that are returned
			"type": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"description": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"server_url": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"authorization_scheme": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"authorization_parameters": {
				Type:     schema.TypeMap,
				Computed: true,
			},
			"data": {
				Type:     schema.TypeMap,
				Computed: true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
		},
	}
}

func dataServiceEndpointGenericV2Read(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	clients := m.(*client.AggregatedClient)
	projectID := d.Get("project_id").(string)

	var serviceEndpointID string
	var err error

	// Look up service endpoint by ID if provided
	if id, ok := d.GetOk("id"); ok {
		serviceEndpointID = id.(string)
	} else {
		// Look up service endpoint by name if ID not provided
		serviceEndpointName := d.Get("name").(string)
		serviceEndpointID, err = findServiceEndpointByName(ctx, clients, serviceEndpointName, projectID)
		if err != nil {
			return diag.FromErr(err)
		}
	}

	serviceEndpoint, err := getServiceEndpointGenericV2(ctx, clients, serviceEndpointID, projectID)
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			return diag.FromErr(fmt.Errorf("service endpoint with ID %s does not exist in project %s", serviceEndpointID, projectID))
		}
		return diag.FromErr(err)
	}

	if serviceEndpoint == nil || serviceEndpoint.Id == nil || !strings.EqualFold(serviceEndpoint.Id.String(), serviceEndpointID) ||
		serviceEndpoint.Name == nil || *serviceEndpoint.Name == "" || serviceEndpoint.Type == nil || *serviceEndpoint.Type == "" {
		return diag.Errorf("incomplete or mismatched service endpoint response for ID %s", serviceEndpointID)
	}
	if expected, ok := d.GetOk("expected_type"); ok && !strings.EqualFold(expected.(string), *serviceEndpoint.Type) {
		return diag.Errorf("service endpoint %s has type %q, expected %q", serviceEndpointID, *serviceEndpoint.Type, expected)
	}

	// These maps are extension-defined. A denylist of secret names cannot
	// protect state when a new extension adds an unknown credential field.
	parameters, data := publicEndpointMetadata(serviceEndpoint)
	scheme := ""
	if auth := serviceEndpoint.Authorization; auth != nil && auth.Scheme != nil {
		scheme = *auth.Scheme
	}
	d.SetId(serviceEndpointID)
	d.Set("name", *serviceEndpoint.Name)
	d.Set("type", *serviceEndpoint.Type)
	d.Set("description", serviceEndpoint.Description)
	d.Set("server_url", endpointPublicURL(serviceEndpoint.Url))
	d.Set("authorization_scheme", scheme)
	d.Set("authorization_parameters", parameters)
	d.Set("data", data)

	err = d.Set("shared_project_ids", endpointSharedProjectIDs(serviceEndpoint, projectID))
	if err != nil {
		return diag.FromErr(fmt.Errorf("error setting shared_project_ids: %w", err))
	}

	return nil
}

// Keep the existing map shapes, original key casing and only validated,
// non-credential identifiers. Rebuild both maps even for empty responses.
func publicEndpointMetadata(ep *SE.ServiceEndpoint) (map[string]string, map[string]string) {
	auth, data := map[string]string{}, map[string]string{}
	if ep.Authorization != nil && ep.Authorization.Parameters != nil {
		for key, value := range *ep.Authorization.Parameters {
			switch strings.ToLower(key) {
			case "tenantid", "serviceprincipalid", "clientid":
				if uuid.Validate(value) == nil {
					auth[key] = value
				}
			}
		}
	}
	if ep.Data != nil {
		for key, value := range *ep.Data {
			switch strings.ToLower(key) {
			case "subscriptionid", "appobjectid", "spnobjectid":
				if uuid.Validate(value) == nil {
					data[key] = value
				}
			case "creationmode":
				if value == "Manual" || value == "Automatic" {
					data[key] = value
				}
			case "environment":
				if _, ok := azureCRClouds[value]; ok {
					data[key] = value
				}
			}
		}
	}
	return auth, data
}

func endpointPublicURL(raw *string) string {
	if raw == nil {
		return ""
	}
	u, err := url.Parse(*raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment = nil, "", false, ""
	return u.String()
}

// findServiceEndpointByName retrieves a service endpoint ID by name
func findServiceEndpointByName(ctx context.Context, clients *client.AggregatedClient, endpointName, projectID string) (string, error) {
	serviceEndpoints, err := clients.ServiceEndpointClient.GetServiceEndpoints(ctx, SE.GetServiceEndpointsArgs{
		Project: &projectID,
	})
	if err != nil {
		return "", fmt.Errorf("error looking up service endpoints in project: %v", err)
	}

	if serviceEndpoints == nil {
		return "", fmt.Errorf("no service endpoints found in project %s", projectID)
	}

	var match string
	for _, endpoint := range *serviceEndpoints {
		if endpoint.Name == nil || *endpoint.Name != endpointName || endpoint.Id == nil {
			continue
		}
		id := endpoint.Id.String()
		if match != "" && match != id {
			return "", fmt.Errorf("multiple service endpoints named %q in project %s. Specify the endpoint ID", endpointName, projectID)
		}
		match = id
	}
	if match != "" {
		return match, nil
	}

	return "", fmt.Errorf("service endpoint with name '%s' not found in project %s", endpointName, projectID)
}
