package build

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/suppress"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
)

// ResourceResourceAuthorization schema and implementation for resource authorization resource
func ResourceResourceAuthorization() *schema.Resource {
	return &schema.Resource{
		Create: resourceResourceAuthorizationCreate,
		Read:   resourceResourceAuthorizationRead,
		Update: resourceResourceAuthorizationUpdate,
		Delete: resourceResourceAuthorizationDelete,
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(2 * time.Minute),
			Update: schema.DefaultTimeout(2 * time.Minute),
			Delete: schema.DefaultTimeout(2 * time.Minute),
		},

		DeprecationMessage: "This resource will be deprecated and removed in the future. Please use `azuredevops_pipeline_authorization` instead.",

		Schema: map[string]*schema.Schema{
			"project_id": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"resource_id": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "id of the resource",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			"definition_id": {
				Type:         schema.TypeInt,
				Optional:     true,
				ForceNew:     true,
				Description:  "id of the build definition",
				ValidateFunc: validation.IntAtLeast(1),
			},
			"type": {
				Type:             schema.TypeString,
				Optional:         true,
				ForceNew:         true,
				Default:          "endpoint",
				Description:      "type of the resource",
				DiffSuppressFunc: suppress.CaseDifference,
				ValidateFunc:     validation.StringInSlice([]string{"endpoint", "queue", "variablegroup"}, false),
			},
			"authorized": {
				Type:        schema.TypeBool,
				Required:    true,
				Description: "indicates whether the resource is authorized for use",
			},
		},
	}
}

func resourceResourceAuthorizationCreate(d *schema.ResourceData, m interface{}) error {
	return setResourceAuthorization(d, m.(*client.AggregatedClient), schema.TimeoutCreate)
}

func resourceResourceAuthorizationUpdate(d *schema.ResourceData, m interface{}) error {
	return setResourceAuthorization(d, m.(*client.AggregatedClient), schema.TimeoutUpdate)
}

func resourceResourceAuthorizationDelete(d *schema.ResourceData, m interface{}) error {
	return setResourceAuthorization(d, m.(*client.AggregatedClient), schema.TimeoutDelete)
}

func setResourceAuthorization(d *schema.ResourceData, clients *client.AggregatedClient, operation string) error {
	ref, project, definition := expandAuthorizedResource(d)
	if operation == schema.TimeoutDelete {
		ref.Authorized = converter.Bool(false)
	}
	target := authorizationTarget{project, *ref.Type, *ref.Id}
	var confirm func(context.Context) (bool, error)
	if *ref.Authorized {
		confirm = func(ctx context.Context) (bool, error) {
			actual, err := target.findGrant(ctx, clients.BuildClient, definition)
			return actual != nil && converter.ToBool(actual.Authorized, false), err
		}
	}
	err := target.change(clients.Ctx, d.Timeout(operation), func(ctx context.Context) error {
		err := sendAuthorizedResourceToAPI(ctx, clients, ref, project, definition)
		if err == nil && operation != schema.TimeoutDelete {
			d.SetId(*ref.Id)
		}
		return err
	}, confirm)
	if err != nil {
		return fmt.Errorf("setting resource authorization for %s %q: %w", target.kind, target.resource, err)
	}
	return nil
}

func (target authorizationTarget) findGrant(ctx context.Context, api build.Client, definitionID int) (*build.DefinitionResourceReference, error) {
	var refs *[]build.DefinitionResourceReference
	var err error
	if definitionID == 0 {
		refs, err = api.GetProjectResources(ctx, build.GetProjectResourcesArgs{
			Project: &target.project,
			Type:    &target.kind,
			Id:      &target.resource,
		})
	} else {
		refs, err = api.GetDefinitionResources(ctx, build.GetDefinitionResourcesArgs{
			Project:      &target.project,
			DefinitionId: &definitionID,
		})
	}
	if err != nil || refs == nil {
		return nil, err
	}
	for _, ref := range *refs {
		if ref.Id != nil && ref.Type != nil && strings.EqualFold(*ref.Id, target.resource) && strings.EqualFold(*ref.Type, target.kind) {
			return &ref, nil
		}
	}
	return nil, nil
}

func resourceResourceAuthorizationRead(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	expected, projectID, definitionID := expandAuthorizedResource(d)
	target := authorizationTarget{projectID, *expected.Type, *expected.Id}
	actual, err := target.findGrant(clients.Ctx, clients.BuildClient, definitionID)
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			d.SetId("")
			return nil
		}
		return err
	}
	if actual == nil {
		// Azure DevOps omits revoked grants from the list. An explicit false
		// authorization is already in its requested state in that case.
		if *expected.Authorized {
			d.SetId("")
		}
		return nil
	}
	flattenAuthorizedResource(d, actual, projectID, definitionID)
	return nil
}

func flattenAuthorizedResource(d *schema.ResourceData, authorizedResource *build.DefinitionResourceReference, projectID string, definitionID int) {
	d.Set("resource_id", authorizedResource.Id)
	d.Set("type", authorizedResource.Type)
	d.Set("authorized", authorizedResource.Authorized)
	d.Set("project_id", projectID)
	d.Set("definition_id", definitionID)
}

func expandAuthorizedResource(d *schema.ResourceData) (*build.DefinitionResourceReference, string, int) {
	resourceRef := build.DefinitionResourceReference{
		Authorized: converter.Bool(d.Get("authorized").(bool)),
		Id:         converter.String(d.Get("resource_id").(string)),
		Name:       nil,
		Type:       converter.String(d.Get("type").(string)),
	}

	return &resourceRef, d.Get("project_id").(string), d.Get("definition_id").(int)
}

func sendAuthorizedResourceToAPI(ctx context.Context, clients *client.AggregatedClient, resourceRef *build.DefinitionResourceReference, projectID string, definitionID int) error {
	var err error
	if definitionID == 0 {
		_, err = clients.BuildClient.AuthorizeProjectResources(ctx, build.AuthorizeProjectResourcesArgs{
			Resources: &[]build.DefinitionResourceReference{*resourceRef},
			Project:   &projectID,
		})
	} else {
		_, err = clients.BuildClient.AuthorizeDefinitionResources(ctx, build.AuthorizeDefinitionResourcesArgs{
			Resources:    &[]build.DefinitionResourceReference{*resourceRef},
			Project:      &projectID,
			DefinitionId: &definitionID,
		})
	}

	return err
}
