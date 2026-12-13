package build

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/pipelinepermissions"
)

type pipelineAuthorizationId struct {
	projectId         string
	typ               string
	resourceId        string
	pipelineProjectId *string
	pipelineId        *int
}

func (pipelineAuthorizationId) pipelineProjectIdKey() string {
	return "pipeline_project_id"
}

func (pipelineAuthorizationId) pipelineIdKey() string {
	return "pipeline_id"
}

func (id pipelineAuthorizationId) id() string {
	output := fmt.Sprintf("%s/%s/%s", id.projectId, id.typ, id.resourceId)
	if id.pipelineProjectId != nil {
		output += fmt.Sprintf(";%s=%s", id.pipelineProjectIdKey(), *id.pipelineProjectId)
	}
	if id.pipelineId != nil {
		output += fmt.Sprintf(";%s=%s", id.pipelineIdKey(), strconv.Itoa(*id.pipelineId))
	}
	return output
}

func parsePipelineAuthorizationId(id string) (*pipelineAuthorizationId, error) {
	var output pipelineAuthorizationId
	segs := strings.Split(id, ";")
	ssegs := strings.Split(segs[0], "/")
	if len(ssegs) != 3 {
		return nil, fmt.Errorf("invalid id, expect base part to be `<project_id>/<type>/<resource_id>`, got=%s", segs[0])
	}
	output.projectId = ssegs[0]
	output.typ = ssegs[1]
	output.resourceId = ssegs[2]

	pairs := [][2]string{}
	for i, seg := range segs {
		if i == 0 {
			continue
		}
		k, v, ok := strings.Cut(seg, "=")
		if !ok {
			return nil, fmt.Errorf("invalid id, expect optional part to be `<key>=<value>`, got=%s", seg)
		}
		pairs = append(pairs, [2]string{k, v})
	}

	for _, pair := range pairs {
		k, v := pair[0], pair[1]
		switch k {
		case output.pipelineProjectIdKey():
			output.pipelineProjectId = &v
		case output.pipelineIdKey():
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, err
			}
			output.pipelineId = &n
		default:
			return nil, fmt.Errorf("invalid id, unknown optional key %s", k)
		}
	}
	if err := output.validate(); err != nil {
		return nil, err
	}
	return &output, nil
}

func ResourcePipelineAuthorization() *schema.Resource {
	return &schema.Resource{
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
			if d.NewValueKnown("type") && d.NewValueKnown("resource_id") {
				id := pipelineAuthorizationId{typ: d.Get("type").(string), resourceId: d.Get("resource_id").(string)}
				if v, ok := d.GetOk("pipeline_project_id"); ok {
					id.pipelineProjectId = converter.String(v.(string))
				}
				return id.validate()
			}
			return nil
		},
		Create: resourcePipelineAuthorizationCreateUpdate,
		Read:   resourcePipelineAuthorizationRead,
		Delete: resourcePipelineAuthorizationDelete,
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(2 * time.Minute),
			Read:   schema.DefaultTimeout(1 * time.Minute),
			Update: schema.DefaultTimeout(2 * time.Minute),
			Delete: schema.DefaultTimeout(2 * time.Minute),
		},
		Schema: map[string]*schema.Schema{
			"project_id": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"pipeline_project_id": {
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
			},
			"resource_id": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			"type": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringInSlice([]string{"endpoint", "queue", "variablegroup", "securefile", "environment", "repository"}, false),
			},
			"pipeline_id": {
				Type:         schema.TypeInt,
				Optional:     true,
				ForceNew:     true,
				ValidateFunc: validation.IntAtLeast(1),
			},
		},

		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
				id, err := parsePipelineAuthorizationId(d.Id())
				if err != nil {
					return nil, err
				}

				d.Set("project_id", id.projectId)
				d.Set("type", id.typ)
				d.Set("resource_id", id.resourceId)
				if id.pipelineProjectId != nil {
					d.Set("pipeline_project_id", *id.pipelineProjectId)
				}
				if id.pipelineId != nil {
					d.Set("pipeline_id", *id.pipelineId)
				}
				d.SetId(id.id())
				return []*schema.ResourceData{d}, nil
			},
		},
	}
}

func pipelineAuthorizationFromData(d *schema.ResourceData) pipelineAuthorizationId {
	id := pipelineAuthorizationId{
		projectId:  d.Get("project_id").(string),
		typ:        d.Get("type").(string),
		resourceId: d.Get("resource_id").(string),
	}
	if project := d.Get("pipeline_project_id").(string); project != "" {
		id.pipelineProjectId = &project
	}
	if pipeline := d.Get("pipeline_id").(int); pipeline != 0 {
		id.pipelineId = &pipeline
	}
	return id
}

func (id pipelineAuthorizationId) target() authorizationTarget {
	target := authorizationTarget{id.projectId, id.typ, id.resourceId}
	if id.pipelineProjectId != nil {
		target.project = *id.pipelineProjectId
	}
	if strings.EqualFold(id.typ, "repository") {
		target.resource = id.projectId + "." + id.resourceId
	}
	return target
}

func (id pipelineAuthorizationId) granted(ctx context.Context, api pipelinepermissions.Client) (bool, error) {
	target := id.target()
	resp, err := api.GetPipelinePermissionsForResource(ctx, pipelinepermissions.GetPipelinePermissionsForResourceArgs{
		Project:      &target.project,
		ResourceType: &target.kind,
		ResourceId:   &target.resource,
	})
	if err != nil || resp == nil {
		return false, err
	}
	if id.pipelineId == nil {
		return resp.AllPipelines != nil && converter.ToBool(resp.AllPipelines.Authorized, false), nil
	}
	if resp.Pipelines != nil {
		for _, grant := range *resp.Pipelines {
			if grant.Id != nil && *grant.Id == *id.pipelineId {
				return converter.ToBool(grant.Authorized, false), nil
			}
		}
	}
	return false, nil
}

func resourcePipelineAuthorizationCreateUpdate(d *schema.ResourceData, m interface{}) error {
	return setPipelineAuthorization(d, m.(*client.AggregatedClient), true)
}

func resourcePipelineAuthorizationDelete(d *schema.ResourceData, m interface{}) error {
	return setPipelineAuthorization(d, m.(*client.AggregatedClient), false)
}

func setPipelineAuthorization(d *schema.ResourceData, clients *client.AggregatedClient, authorized bool) error {
	id := pipelineAuthorizationFromData(d)
	if err := id.validate(); err != nil {
		return err
	}
	target := id.target()
	grant := &pipelinepermissions.ResourcePipelinePermissions{}
	if id.pipelineId != nil {
		grant.Pipelines = &[]pipelinepermissions.PipelinePermission{{Id: id.pipelineId, Authorized: &authorized}}
	} else {
		grant.AllPipelines = &pipelinepermissions.Permission{Authorized: &authorized}
	}

	timeout := d.Timeout(schema.TimeoutDelete)
	var confirm func(context.Context) (bool, error)
	if authorized {
		timeout = d.Timeout(schema.TimeoutCreate)
		confirm = func(ctx context.Context) (bool, error) {
			return id.granted(ctx, clients.PipelinePermissionsClient)
		}
	}
	err := target.change(clients.Ctx, timeout, func(ctx context.Context) error {
		_, err := clients.PipelinePermissionsClient.UpdatePipelinePermisionsForResource(ctx, pipelinepermissions.UpdatePipelinePermisionsForResourceArgs{
			Project:               &target.project,
			ResourceType:          &target.kind,
			ResourceId:            &target.resource,
			ResourceAuthorization: grant,
		})
		if err == nil && authorized {
			d.SetId(id.id())
		}
		return err
	}, confirm)
	if err != nil {
		return fmt.Errorf("setting pipeline authorization for %s %q: %w", id.typ, id.resourceId, err)
	}
	return nil
}

func resourcePipelineAuthorizationRead(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	id := pipelineAuthorizationFromData(d)
	granted, err := id.granted(clients.Ctx, clients.PipelinePermissionsClient)
	if err != nil && !utils.ResponseWasNotFound(err) {
		return fmt.Errorf("reading pipeline authorization: %w", err)
	}
	// A missing grant is drift. Clearing pipeline_id instead would turn a
	// pipeline-specific deletion into a request to revoke all pipelines.
	if !granted {
		d.SetId("")
	}
	return nil
}

func (id pipelineAuthorizationId) validate() error {
	if id.typ != "securefile" {
		return nil
	}
	parsed, err := uuid.Parse(id.resourceId)
	if err != nil || parsed == uuid.Nil || !strings.EqualFold(parsed.String(), id.resourceId) {
		return fmt.Errorf("securefile resource_id must be the secure file GUID")
	}
	if id.pipelineProjectId != nil {
		return fmt.Errorf("secure files are project scoped, omit pipeline_project_id")
	}
	if id.pipelineId != nil && *id.pipelineId < 1 {
		return fmt.Errorf("pipeline_id must be positive")
	}
	return nil
}
