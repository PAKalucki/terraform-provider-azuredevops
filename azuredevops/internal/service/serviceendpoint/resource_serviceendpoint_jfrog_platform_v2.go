package serviceendpoint

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/writeonly"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/tfhelper"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/validate"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
)

// ResourceServiceEndpointJFrogPlatformV2 schema and implementation for JFrog Artifactory service endpoint resource
func ResourceServiceEndpointJFrogPlatformV2() *schema.Resource {
	r := &schema.Resource{
		Create: resourceServiceEndpointJFrogPlatformV2Create,
		Read:   resourceServiceEndpointJFrogPlatformV2Read,
		Update: resourceServiceEndpointJFrogPlatformV2Update,
		Delete: resourceServiceEndpointJFrogPlatformV2Delete,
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
		"url": {
			Type:         schema.TypeString,
			Required:     true,
			ValidateFunc: validate.Url,
			Description:  "Url for the JFrog Artifactory Server",
		},

		"oidc_provider_name": {Type: schema.TypeString, Optional: true, ValidateFunc: validation.StringIsNotWhiteSpace, Description: "OpenID Connect provider configured in JFrog Platform."},
		"authentication_token": {
			Type:     schema.TypeList,
			Optional: true,
			MinItems: 1,
			MaxItems: 1,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"token": {
						Description: "The JFrog Artifactory access token.",
						Type:        schema.TypeString,
						Required:    true,
						Sensitive:   true,
					},
				},
			},
			ExactlyOneOf: []string{"authentication_basic", "authentication_token", "oidc_provider_name"},
		},

		"authentication_basic": {
			Type:     schema.TypeList,
			Optional: true,
			MinItems: 1,
			MaxItems: 1,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"username": {
						Description: "The JFrog Artifactory user name.",
						Type:        schema.TypeString,
						Required:    true,
						Sensitive:   true,
					},
					"password": {
						Description: "The JFrog Artifactory password.",
						Type:        schema.TypeString,
						Required:    true,
						Sensitive:   true,
					},
				},
			},
		},
	})

	return r
}

func resourceServiceEndpointJFrogPlatformV2Create(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	serviceEndpoint, err := expandServiceEndpointJFrogPlatformV2(d)
	if err != nil {
		return fmt.Errorf(errMsgTfConfigRead, err)
	}

	serviceEndPoint, err := createServiceEndpoint(d, clients, serviceEndpoint)
	if err != nil {
		return err
	}

	d.SetId(serviceEndPoint.Id.String())
	return resourceServiceEndpointJFrogPlatformV2Read(d, m)
}

func resourceServiceEndpointJFrogPlatformV2Read(d *schema.ResourceData, m interface{}) error {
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
	return flattenJFrogPlatform(d, serviceEndpoint)
}

func resourceServiceEndpointJFrogPlatformV2Update(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	serviceEndpoint, err := expandServiceEndpointJFrogPlatformV2(d)
	if err != nil {
		return fmt.Errorf(errMsgTfConfigRead, err)
	}

	if _, oidc := d.GetOk("oidc_provider_name"); oidc || d.HasChange("oidc_provider_name") {
		args, err := serviceEndpointGetArgs(d)
		if err != nil {
			return err
		}
		current, err := clients.ServiceEndpointClient.GetServiceEndpointDetails(clients.Ctx, *args)
		if err != nil {
			return fmt.Errorf("reading JFrog endpoint before update: %w", err)
		}
		if err = preserveJFrogSettings(serviceEndpoint, current); err != nil {
			return err
		}
	}
	if _, err = updateServiceEndpoint(clients, serviceEndpoint); err != nil {
		return fmt.Errorf("Updating service endpoint in Azure DevOps: %+v", err)
	}

	return resourceServiceEndpointJFrogPlatformV2Read(d, m)
}

func resourceServiceEndpointJFrogPlatformV2Delete(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	serviceEndpoint, err := expandServiceEndpointJFrogPlatformV2(d)
	if err != nil {
		return fmt.Errorf(errMsgTfConfigRead, err)
	}

	return deleteServiceEndpoint(clients, serviceEndpoint, d.Timeout(schema.TimeoutDelete))
}

// Convert internal Terraform data structure to an AzDO data structure
func expandServiceEndpointJFrogPlatformV2(d *schema.ResourceData) (*serviceendpoint.ServiceEndpoint, error) {
	serviceEndpoint := doBaseExpansion(d)
	serviceEndpoint.Type = converter.String("jfrogPlatformService")
	serviceEndpoint.Url = converter.String(writeonly.Get(d, "url").(string))
	authScheme := "Token"

	authParams := make(map[string]string)

	if name, ok := d.GetOk("oidc_provider_name"); ok {
		authScheme = "None"
		authParams["oidcProviderName"] = name.(string)
	} else if x, ok := writeonly.GetOk(d, "authentication_token"); ok {
		authScheme = "Token"
		msi := x.([]interface{})[0].(map[string]interface{})
		authParams["apitoken"], ok = msi["token"].(string)
		if !ok {
			return nil, errors.New("Unable to read 'token'")
		}
	} else if x, ok := writeonly.GetOk(d, "authentication_basic"); ok {
		authScheme = "UsernamePassword"
		msi := x.([]interface{})[0].(map[string]interface{})
		authParams["username"], ok = msi["username"].(string)
		if !ok {
			return nil, errors.New("Unable to read 'username'")
		}
		authParams["password"], ok = msi["password"].(string)
		if !ok {
			return nil, errors.New("Unable to read 'password'")
		}
	}
	serviceEndpoint.Authorization = &serviceendpoint.EndpointAuthorization{
		Parameters: &authParams,
		Scheme:     &authScheme,
	}

	return serviceEndpoint, nil
}

func flattenJFrogPlatform(d *schema.ResourceData, ep *serviceendpoint.ServiceEndpoint) error {
	if ep.Type == nil || !strings.EqualFold(*ep.Type, "jfrogPlatformService") || ep.Url == nil || ep.Authorization == nil || ep.Authorization.Scheme == nil {
		return fmt.Errorf("expected a JFrog Platform endpoint with authorization")
	}
	switch strings.ToLower(*ep.Authorization.Scheme) {
	case "none":
		var name string
		if ep.Authorization.Parameters != nil {
			for k, v := range *ep.Authorization.Parameters {
				if strings.EqualFold(k, "oidcProviderName") {
					name = v
				}
			}
		}
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("missing OpenID Connect provider name for JFrog Platform")
		}
		doBaseFlattening(d, ep)
		d.Set("url", *ep.Url)
		d.Set("authentication_basic", nil)
		d.Set("authentication_token", nil)
		return d.Set("oidc_provider_name", name)
	case "token", "usernamepassword":
		d.Set("oidc_provider_name", nil)
		if strings.EqualFold(*ep.Authorization.Scheme, "Token") {
			d.Set("authentication_basic", nil)
		} else {
			d.Set("authentication_token", nil)
		}
		flattenServiceEndpointArtifactoryV2(d, ep)
		return nil
	default:
		return fmt.Errorf("unsupported JFrog Platform authorization scheme")
	}
}

// Keep metadata and shares on an OIDC transition, never copy authentication parameters.
func preserveJFrogSettings(next, current *serviceendpoint.ServiceEndpoint) error {
	if current == nil || current.Id == nil || next.Id == nil || *current.Id != *next.Id || current.Type == nil || !strings.EqualFold(*current.Type, "jfrogPlatformService") || current.Data == nil || current.ServiceEndpointProjectReferences == nil {
		return fmt.Errorf("incomplete or unexpected JFrog Platform endpoint")
	}
	next.Data = current.Data
	next.IsShared = current.IsShared
	refs := append([]serviceendpoint.ServiceEndpointProjectReference(nil), (*current.ServiceEndpointProjectReferences)...)
	owner := (*next.ServiceEndpointProjectReferences)[0]
	for i, ref := range refs {
		if ref.ProjectReference != nil && ref.ProjectReference.Id != nil && *ref.ProjectReference.Id == *owner.ProjectReference.Id {
			refs[i].Name = owner.Name
			refs[i].Description = owner.Description
			next.ServiceEndpointProjectReferences = &refs
			return nil
		}
	}
	return fmt.Errorf("missing project reference for JFrog Platform endpoint")
}
