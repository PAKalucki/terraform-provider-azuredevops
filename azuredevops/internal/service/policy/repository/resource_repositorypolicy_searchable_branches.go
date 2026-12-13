package repository

import (
	"context"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/validate"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/policy"
)

// GitRepositorySettings can include settings owned by other tools. Only
// manage a single repository scope containing the searchBranches key.
var searchPolicyType = uuid.MustParse("0517f88d-4ec5-4343-9d26-9930ebd53069")

func ResourceRepositoryPolicySearchableBranches() *schema.Resource {
	r := baseRepositoryPolicy()
	r.CreateContext = createSearchPolicy
	r.ReadContext = readSearchPolicy
	r.UpdateContext = updateSearchPolicy
	r.DeleteContext = deleteSearchPolicy
	scope := r.Schema["repository_ids"]
	scope.Required, scope.Optional, scope.ForceNew = true, false, true
	scope.MinItems, scope.MaxItems = 1, 1
	r.Schema["searchable_branches"] = &schema.Schema{
		Type: schema.TypeSet, Required: true, MinItems: 1, MaxItems: 5,
		Elem: &schema.Schema{Type: schema.TypeString, ValidateFunc: validate.BranchName},
	}
	return r
}

func createSearchPolicy(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).PolicyClient
	config, project, err := baseExpandFunc(d, searchPolicyType)
	if err != nil {
		return diag.FromErr(err)
	}
	repo := d.Get("repository_ids.0").(string)
	existing, err := api.GetPolicyConfigurations(ctx, policy.GetPolicyConfigurationsArgs{Project: project, PolicyType: &searchPolicyType})
	if err != nil {
		return diag.FromErr(err)
	}
	if existing == nil || existing.ContinuationToken != "" {
		return diag.Errorf("incomplete Git repository policy listing")
	}
	for _, p := range existing.Value {
		if converter.ToBool(p.IsDeleted, false) || p.Type == nil || p.Type.Id == nil || *p.Type.Id != searchPolicyType {
			continue
		}
		ids, err := flattenSettings(&p)
		if err != nil {
			return diag.FromErr(err)
		}
		for _, id := range ids {
			if strings.EqualFold(id.(string), repo) {
				return diag.Errorf("Git settings already exist for this repository, import the policy if it manages searchable branches")
			}
		}
	}
	config.Settings.(map[string]interface{})["searchBranches"] = d.Get("searchable_branches").(*schema.Set).List()
	created, err := api.CreatePolicyConfiguration(ctx, policy.CreatePolicyConfigurationArgs{Project: project, Configuration: config})
	if err != nil {
		return diag.FromErr(err)
	}
	if created == nil || created.Id == nil || *created.Id < 1 {
		return diag.Errorf("missing searchable branch policy ID")
	}
	d.SetId(strconv.Itoa(*created.Id))
	return readSearchPolicy(ctx, d, m)
}

func getSearchPolicy(ctx context.Context, d *schema.ResourceData, api policy.Client) (*policy.PolicyConfiguration, error) {
	id, err := strconv.Atoi(d.Id())
	if err != nil || id < 1 {
		return nil, fmt.Errorf("invalid policy ID")
	}
	project := d.Get("project_id").(string)
	p, err := api.GetPolicyConfiguration(ctx, policy.GetPolicyConfigurationArgs{Project: &project, ConfigurationId: &id})
	if utils.ResponseWasNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if p == nil || p.Id == nil || *p.Id != id {
		return nil, fmt.Errorf("missing or mismatched policy %d", id)
	}
	if converter.ToBool(p.IsDeleted, false) {
		return nil, nil
	}
	if p.Type == nil || p.Type.Id == nil || *p.Type.Id != searchPolicyType || p.IsEnabled == nil || p.IsBlocking == nil {
		return nil, fmt.Errorf("incorrect or incomplete policy type for searchable branches")
	}
	settings, _ := p.Settings.(map[string]interface{})
	scopes, _ := settings["scope"].([]interface{})
	if len(scopes) != 1 {
		return nil, fmt.Errorf("expected a single searchable repository scope")
	}
	scope, _ := scopes[0].(map[string]interface{})
	repo, _ := scope["repositoryId"].(string)
	if uuid.Validate(repo) != nil {
		return nil, fmt.Errorf("invalid searchable repository scope")
	}
	if expected, ok := d.GetOk("repository_ids.0"); ok && !strings.EqualFold(expected.(string), repo) {
		return nil, fmt.Errorf("repository scope changed for policy %d", id)
	}
	branches, ok := settings["searchBranches"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("policy %d does not contain a searchBranches list", id)
	}
	for _, entry := range branches {
		if s, ok := entry.(string); !ok || s == "" {
			return nil, fmt.Errorf("invalid searchBranches entry")
		}
	}
	return p, nil
}

func readSearchPolicy(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	p, err := getSearchPolicy(ctx, d, m.(*client.AggregatedClient).PolicyClient)
	if err != nil {
		return diag.FromErr(err)
	}
	if p == nil {
		d.SetId("")
		return nil
	}
	project := d.Get("project_id").(string)
	if err := baseFlattenFunc(d, p, &project); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("searchable_branches", p.Settings.(map[string]interface{})["searchBranches"]); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func updateSearchPolicy(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	if err := writeSearchPolicy(ctx, d, m.(*client.AggregatedClient).PolicyClient, false); err != nil {
		return diag.FromErr(err)
	}
	return readSearchPolicy(ctx, d, m)
}

func deleteSearchPolicy(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	if err := writeSearchPolicy(ctx, d, m.(*client.AggregatedClient).PolicyClient, true); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func writeSearchPolicy(ctx context.Context, d *schema.ResourceData, api policy.Client, remove bool) error {
	p, err := getSearchPolicy(ctx, d, api)
	if err != nil {
		return err
	}
	if p == nil {
		if remove {
			return nil
		}
		return fmt.Errorf("searchable branch policy disappeared before update")
	}
	project := d.Get("project_id").(string)
	settings := maps.Clone(p.Settings.(map[string]interface{}))
	if remove && len(settings) == 2 {
		err = api.DeletePolicyConfiguration(ctx, policy.DeletePolicyConfigurationArgs{Project: &project, ConfigurationId: p.Id})
		if utils.ResponseWasNotFound(err) {
			return nil
		}
		return err
	}
	update := &policy.PolicyConfiguration{Id: p.Id, Type: p.Type, Revision: p.Revision, Settings: settings, IsEnabled: p.IsEnabled, IsBlocking: p.IsBlocking}
	if remove {
		delete(settings, "searchBranches")
	} else {
		enabled, blocking := d.Get("enabled").(bool), d.Get("blocking").(bool)
		if len(settings) > 2 && (enabled != *p.IsEnabled || blocking != *p.IsBlocking) {
			return fmt.Errorf("cannot change policy-wide flags while other Git settings share the policy")
		}
		update.IsEnabled = &enabled
		update.IsBlocking = &blocking
		settings["searchBranches"] = d.Get("searchable_branches").(*schema.Set).List()
	}
	_, err = api.UpdatePolicyConfiguration(ctx, policy.UpdatePolicyConfigurationArgs{Project: &project, ConfigurationId: p.Id, Configuration: update})
	return err
}
