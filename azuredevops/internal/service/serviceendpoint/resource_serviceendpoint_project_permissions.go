package serviceendpoint

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
)

// Updating shared names requires a read/modify/write of endpoint metadata.
// Serialize share mutations within this provider to preserve disjoint shares.
var endpointSharesMu sync.Mutex

// ResourceServiceEndpointProjectPermissions owns only the listed project shares.
// It never owns the endpoint itself or shares created by other resources.
func ResourceServiceEndpointProjectPermissions() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceServiceEndpointProjectPermissionsWrite,
		ReadContext:   resourceServiceEndpointProjectPermissionsRead,
		UpdateContext: resourceServiceEndpointProjectPermissionsWrite,
		DeleteContext: resourceServiceEndpointProjectPermissionsDelete,
		Importer: &schema.ResourceImporter{StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
			parts := strings.Split(d.Id(), "/")
			if len(parts) != 2 {
				return nil, fmt.Errorf("expected ownerProjectID/serviceEndpointID")
			}
			for _, part := range parts {
				if _, err := uuid.Parse(part); err != nil {
					return nil, err
				}
			}
			d.Set("project_id", parts[0])
			d.Set("serviceendpoint_id", parts[1])
			if diags := readEndpointProjectPermissions(ctx, d, m, true); diags.HasError() {
				return nil, fmt.Errorf("reading imported project shares: %s", diags[0].Summary)
			}
			return []*schema.ResourceData{d}, nil
		}},
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
			return validateEndpointShares(d.Get("project_id").(string), d.Get("project_reference").(*schema.Set))
		},
		Schema: map[string]*schema.Schema{
			"project_id":         {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.IsUUID, Description: "ID of the project that owns the service connection. Never include it in project_reference."},
			"serviceendpoint_id": {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"project_reference": {Type: schema.TypeSet, Required: true, MinItems: 1, Elem: &schema.Resource{Schema: map[string]*schema.Schema{
				"project_id":            {Type: schema.TypeString, Required: true, ValidateFunc: validation.IsUUID},
				"service_endpoint_name": {Type: schema.TypeString, Optional: true, Computed: true, ValidateFunc: validation.StringIsNotWhiteSpace},
				"description":           {Type: schema.TypeString, Optional: true, Computed: true},
			}}},
		},
	}
}

func validateEndpointShares(owner string, refs *schema.Set) error {
	seen := map[string]bool{}
	for _, value := range refs.List() {
		id := strings.ToLower(value.(map[string]interface{})["project_id"].(string))
		if id == "" {
			continue
		} // Unknown project IDs are validated during apply.
		if strings.EqualFold(id, owner) {
			return fmt.Errorf("project_reference must not contain the owning project")
		}
		if seen[id] {
			return fmt.Errorf("project_reference contains duplicate project_id %s", id)
		}
		seen[id] = true
	}
	return nil
}

func endpointSharesOwner(ctx context.Context, d *schema.ResourceData, clients *client.AggregatedClient) (*serviceendpoint.ServiceEndpoint, error) {
	id, err := uuid.Parse(d.Get("serviceendpoint_id").(string))
	if err != nil {
		return nil, err
	}
	ep, err := clients.ServiceEndpointClient.GetServiceEndpointDetails(ctx, serviceendpoint.GetServiceEndpointDetailsArgs{Project: converter.String(d.Get("project_id").(string)), EndpointId: &id})
	if utils.ResponseWasNotFound(err) || (err == nil && emptyWorkloadIdentityEndpoint(ep)) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if ep.Id == nil || ep.ServiceEndpointProjectReferences == nil {
		return nil, fmt.Errorf("incomplete service connection response; cannot safely manage project shares")
	}
	return ep, nil
}

func resourceServiceEndpointProjectPermissionsWrite(ctx context.Context, d *schema.ResourceData, m interface{}) (diags diag.Diagnostics) {
	endpointSharesMu.Lock()
	defer endpointSharesMu.Unlock()
	clients := m.(*client.AggregatedClient)
	refs := d.Get("project_reference").(*schema.Set)
	if err := validateEndpointShares(d.Get("project_id").(string), refs); err != nil {
		return diag.FromErr(err)
	}
	ep, err := endpointSharesOwner(ctx, d, clients)
	if err != nil {
		return diag.FromErr(err)
	}
	if ep == nil {
		return diag.Errorf("owning service connection does not exist")
	}
	old, _ := d.GetChange("project_reference")
	// An update can partially succeed. Keep ownership of both old and requested
	// targets on failure, then refresh it, so a failed removal can be retried.
	defer func() {
		if !diags.HasError() || d.Id() == "" {
			return
		}
		owned := map[string]interface{}{}
		for _, set := range []*schema.Set{old.(*schema.Set), refs} {
			for _, value := range set.List() {
				owned[strings.ToLower(value.(map[string]interface{})["project_id"].(string))] = value
			}
		}
		values := make([]interface{}, 0, len(owned))
		for _, value := range owned {
			values = append(values, value)
		}
		if err := d.Set("project_reference", values); err != nil {
			diags = append(diags, diag.FromErr(err)...)
			return
		}
		diags = append(diags, resourceServiceEndpointProjectPermissionsRead(ctx, d, m)...)
	}()
	requested := make([]serviceendpoint.ServiceEndpointProjectReference, 0, refs.Len())
	wanted := map[string]bool{}
	for _, value := range refs.List() {
		ref := value.(map[string]interface{})
		id, err := uuid.Parse(ref["project_id"].(string))
		if err != nil {
			return diag.FromErr(err)
		}
		name := ref["service_endpoint_name"].(string)
		if name == "" && ep.Name != nil {
			name = *ep.Name
		}
		description := ref["description"].(string)
		if description == "" && ep.Description != nil {
			configured := false
			raw := d.GetRawConfig()
			if !raw.IsNull() && raw.IsKnown() {
				values := raw.GetAttr("project_reference")
				if !values.IsNull() && values.IsKnown() {
					for it := values.ElementIterator(); it.Next(); {
						_, value := it.Element()
						pid := value.GetAttr("project_id")
						if pid.IsKnown() && !pid.IsNull() && strings.EqualFold(pid.AsString(), id.String()) {
							configured = !value.GetAttr("description").IsNull()
						}
					}
				}
			}
			if !configured {
				description = *ep.Description
			}
		}
		requested = append(requested, serviceendpoint.ServiceEndpointProjectReference{ProjectReference: &serviceendpoint.ProjectReference{Id: &id}, Name: &name, Description: &description})
		wanted[id.String()] = true
	}
	// Retain the identity on partial failure so Terraform can retry or clean up.
	d.SetId(d.Get("project_id").(string) + "/" + ep.Id.String())
	// PATCH adds references, but Azure DevOps rejects already-shared targets.
	// Rename existing references with PUT, retaining all other endpoint metadata
	// and project references returned by the server (including unmanaged shares).
	additions := []serviceendpoint.ServiceEndpointProjectReference{}
	metadataChanged := false
	for _, desired := range requested {
		found := false
		for i, current := range *ep.ServiceEndpointProjectReferences {
			if current.ProjectReference == nil || current.ProjectReference.Id == nil {
				return diag.Errorf("incomplete project reference; refusing to update shares")
			}
			if *current.ProjectReference.Id == *desired.ProjectReference.Id {
				found = true
				if converter.ToString(current.Name, "") != *desired.Name || converter.ToString(current.Description, "") != *desired.Description {
					(*ep.ServiceEndpointProjectReferences)[i].Name = desired.Name
					(*ep.ServiceEndpointProjectReferences)[i].Description = desired.Description
					metadataChanged = true
				}
				break
			}
		}
		if !found {
			additions = append(additions, desired)
		}
	}
	if metadataChanged {
		if ep.Name == nil || ep.Type == nil || ep.Url == nil {
			return diag.Errorf("incomplete owning endpoint metadata; refusing to update shared names")
		}
		if _, err := clients.ServiceEndpointClient.UpdateServiceEndpoint(ctx, serviceendpoint.UpdateServiceEndpointArgs{EndpointId: ep.Id, Endpoint: ep}); err != nil {
			return diag.FromErr(err)
		}
	}
	if len(additions) > 0 {
		if err := clients.ServiceEndpointClient.ShareServiceEndpoint(ctx, serviceendpoint.ShareServiceEndpointArgs{EndpointId: ep.Id, EndpointProjectReferences: &additions}); err != nil {
			return diag.FromErr(err)
		}
	}
	for _, value := range old.(*schema.Set).List() {
		id := value.(map[string]interface{})["project_id"].(string)
		if !wanted[strings.ToLower(id)] {
			if err := unshareEndpointProject(ctx, clients, ep.Id, d.Get("project_id").(string), id); err != nil {
				return diag.FromErr(err)
			}
		}
	}
	return resourceServiceEndpointProjectPermissionsRead(ctx, d, m)
}

func resourceServiceEndpointProjectPermissionsRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return readEndpointProjectPermissions(ctx, d, m, false)
}

func readEndpointProjectPermissions(ctx context.Context, d *schema.ResourceData, m interface{}, importing bool) diag.Diagnostics {
	clients := m.(*client.AggregatedClient)
	ep, err := endpointSharesOwner(ctx, d, clients)
	if err != nil {
		return diag.FromErr(err)
	}
	if ep == nil {
		d.SetId("")
		return nil
	}
	managed := map[string]bool{}
	for _, value := range d.Get("project_reference").(*schema.Set).List() {
		managed[strings.ToLower(value.(map[string]interface{})["project_id"].(string))] = true
	}
	// Import adopts all non-owner references. Subsequent reads retain only this resource's shares.
	refs := []interface{}{}
	for _, ref := range *ep.ServiceEndpointProjectReferences {
		if ref.ProjectReference == nil || ref.ProjectReference.Id == nil {
			return diag.Errorf("incomplete project reference in service connection response")
		}
		id := ref.ProjectReference.Id.String()
		if strings.EqualFold(id, d.Get("project_id").(string)) || (!importing && !managed[id]) {
			continue
		}
		refs = append(refs, map[string]interface{}{"project_id": id, "service_endpoint_name": converter.ToString(ref.Name, ""), "description": converter.ToString(ref.Description, "")})
	}
	return diag.FromErr(d.Set("project_reference", refs))
}

func unshareEndpointProject(ctx context.Context, clients *client.AggregatedClient, endpointID *uuid.UUID, owner, project string) error {
	if strings.EqualFold(owner, project) {
		return fmt.Errorf("refusing to unshare the owning project")
	}
	err := clients.ServiceEndpointClient.DeleteServiceEndpoint(ctx, serviceendpoint.DeleteServiceEndpointArgs{EndpointId: endpointID, ProjectIds: &[]string{project}, Deep: converter.Bool(false)})
	if utils.ResponseWasNotFound(err) {
		return nil
	}
	return err
}

func resourceServiceEndpointProjectPermissionsDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	endpointSharesMu.Lock()
	defer endpointSharesMu.Unlock()
	clients := m.(*client.AggregatedClient)
	ep, err := endpointSharesOwner(ctx, d, clients)
	if err != nil {
		return diag.FromErr(err)
	}
	if ep != nil {
		for _, value := range d.Get("project_reference").(*schema.Set).List() {
			if err := unshareEndpointProject(ctx, clients, ep.Id, d.Get("project_id").(string), value.(map[string]interface{})["project_id"].(string)); err != nil {
				return diag.FromErr(err)
			}
		}
	}
	d.SetId("")
	return nil
}
