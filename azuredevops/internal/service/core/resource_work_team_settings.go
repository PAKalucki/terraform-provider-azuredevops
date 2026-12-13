package core

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/work"
)

const currentIterationMacro = "@currentIteration"

func ResourceWorkTeamSettings() *schema.Resource {
	idValidator := validation.All(validation.IsUUID, validation.StringNotInSlice([]string{uuid.Nil.String()}, false))
	return &schema.Resource{
		CreateContext: applyWorkTeamSettings,
		UpdateContext: applyWorkTeamSettings,
		ReadContext:   readWorkTeamSettings,
		DeleteContext: schema.NoopContext,
		Importer:      &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
		Schema: map[string]*schema.Schema{
			"project_id":              {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: idValidator},
			"team_id":                 {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: idValidator},
			"backlog_iteration_id":    {Type: schema.TypeString, Optional: true, Computed: true, ValidateFunc: idValidator},
			"default_iteration_id":    {Type: schema.TypeString, Optional: true, Computed: true, ValidateFunc: idValidator, ConflictsWith: []string{"default_iteration_macro"}},
			"default_iteration_macro": {Type: schema.TypeString, Optional: true, Computed: true, ValidateFunc: validation.StringInSlice([]string{currentIterationMacro}, false), ConflictsWith: []string{"default_iteration_id"}},
			"bugs_behavior":           {Type: schema.TypeString, Optional: true, Computed: true, ValidateFunc: validation.StringInSlice([]string{"off", "asTasks", "asRequirements"}, false)},
			"working_days": {
				Type: schema.TypeSet, Optional: true, Computed: true, MinItems: 1, MaxItems: 7,
				Elem: &schema.Schema{Type: schema.TypeString, ValidateFunc: validation.StringInSlice([]string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}, false)},
			},
			"backlog_visibilities": {Type: schema.TypeMap, Optional: true, Computed: true, Elem: &schema.Schema{Type: schema.TypeBool}, DiffSuppressFunc: ignoreInheritedBacklogs},
		},
	}
}

// A team reports all categories. Omission gives up ownership of a key
// without hiding changes to the explicit true or false entries.
func ignoreInheritedBacklogs(key, old, next string, _ *schema.ResourceData) bool {
	if key == "backlog_visibilities.%" {
		before, oldErr := strconv.Atoi(old)
		after, nextErr := strconv.Atoi(next)
		return oldErr == nil && nextErr == nil && after < before
	}
	return next == ""
}

func teamSettingsIDs(id string) (string, string, error) {
	project, team, _ := strings.Cut(id, "/")
	for _, raw := range []string{project, team} {
		parsed, err := uuid.Parse(raw)
		if err != nil || parsed == uuid.Nil {
			return "", "", fmt.Errorf("expected project_id/team_id with two nonempty GUIDs")
		}
	}
	return project, team, nil
}

func readWorkTeamSettings(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	project, team, err := teamSettingsIDs(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	settings, err := m.(*client.AggregatedClient).WorkClient.GetTeamSettings(ctx, work.GetTeamSettingsArgs{
		Project: &project, Team: &team,
	})
	if utils.ResponseWasNotFound(err) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return diag.FromErr(err)
	}
	if settings == nil || settings.BacklogIteration == nil || settings.BacklogIteration.Id == nil || *settings.BacklogIteration.Id == uuid.Nil {
		return diag.Errorf("team settings missing the backlog iteration ID")
	}
	macro := converter.ToString(settings.DefaultIterationMacro, "")
	defaultID := ""
	// The service can return a resolved iteration alongside a macro. Keeping
	// that changing ID in state would produce drift at every sprint boundary.
	if macro == "" {
		if settings.DefaultIteration == nil || settings.DefaultIteration.Id == nil || *settings.DefaultIteration.Id == uuid.Nil {
			return diag.Errorf("team settings missing the default iteration ID or macro")
		}
		defaultID = settings.DefaultIteration.Id.String()
	}
	d.Set("project_id", project)
	d.Set("team_id", team)
	d.Set("backlog_iteration_id", settings.BacklogIteration.Id.String())
	d.Set("default_iteration_id", defaultID)
	d.Set("default_iteration_macro", macro)
	d.Set("bugs_behavior", settings.BugsBehavior)
	if err := d.Set("working_days", settings.WorkingDays); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("backlog_visibilities", settings.BacklogVisibilities); err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func teamSettingsPatch(d *schema.ResourceData) (*work.TeamSettingsPatch, error) {
	raw := d.GetRawConfig()
	if raw.IsNull() || !raw.IsKnown() {
		return nil, fmt.Errorf("missing team settings configuration")
	}
	config := raw.AsValueMap()
	patch := &work.TeamSettingsPatch{}
	for key, v := range config {
		if v.IsNull() {
			continue
		}
		if !v.IsWhollyKnown() {
			return nil, fmt.Errorf("unknown team setting %s", key)
		}
		switch key {
		case "backlog_iteration_id", "default_iteration_id":
			id, err := uuid.Parse(v.AsString())
			if err != nil || id == uuid.Nil {
				return nil, fmt.Errorf("invalid %s", key)
			}
			if key == "backlog_iteration_id" {
				patch.BacklogIteration = &id
			} else {
				patch.DefaultIteration = &id
			}
		case "default_iteration_macro":
			if v.AsString() != currentIterationMacro {
				return nil, fmt.Errorf("unsupported default iteration macro")
			}
			patch.DefaultIterationMacro = converter.String(currentIterationMacro)
		case "bugs_behavior":
			behavior := work.BugsBehavior(v.AsString())
			patch.BugsBehavior = &behavior
		case "working_days":
			days := make([]string, 0, v.LengthInt())
			for _, day := range v.AsValueSlice() {
				if day.IsNull() {
					return nil, fmt.Errorf("working_days contains a null day")
				}
				days = append(days, day.AsString())
			}
			if len(days) == 0 {
				return nil, fmt.Errorf("working_days must include at least one day")
			}
			patch.WorkingDays = &days
		case "backlog_visibilities":
			vis := map[string]bool{}
			for category, visible := range v.AsValueMap() {
				if strings.TrimSpace(category) == "" || visible.IsNull() {
					return nil, fmt.Errorf("invalid backlog visibility")
				}
				vis[category] = visible.True()
			}
			if len(vis) > 0 {
				patch.BacklogVisibilities = &vis
			}
		}
	}
	if patch.DefaultIteration != nil && patch.DefaultIterationMacro != nil {
		return nil, fmt.Errorf("choose either default_iteration_id or default_iteration_macro")
	}
	return patch, nil
}

func applyWorkTeamSettings(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	id := d.Get("project_id").(string) + "/" + d.Get("team_id").(string)
	project, team, err := teamSettingsIDs(id)
	if err != nil {
		return diag.FromErr(err)
	}
	patch, err := teamSettingsPatch(d)
	if err != nil {
		return diag.FromErr(err)
	}
	if *patch != (work.TeamSettingsPatch{}) {
		_, err = m.(*client.AggregatedClient).WorkClient.UpdateTeamSettings(ctx, work.UpdateTeamSettingsArgs{
			Project: &project, Team: &team, TeamSettingsPatch: patch,
		})
		if err != nil {
			return diag.FromErr(err)
		}
	}
	d.SetId(id)
	// A successful PATCH can briefly be followed by the previous team
	// settings. Retry reads only, comparing only the explicitly owned keys.
	var diags diag.Diagnostics
	err = retry.RetryContext(ctx, 30*time.Second, func() *retry.RetryError {
		diags = readWorkTeamSettings(ctx, d, m)
		if diags.HasError() || d.Id() == "" {
			return retry.NonRetryableError(fmt.Errorf("cannot read team settings after update"))
		}
		if !teamPatchVisible(d, patch) {
			return retry.RetryableError(fmt.Errorf("team settings have not taken effect, check selected iterations and backlog categories"))
		}
		return nil
	})
	if diags.HasError() {
		return diags
	}
	if err != nil {
		return diag.FromErr(err)
	}
	return nil
}

func teamPatchVisible(d *schema.ResourceData, p *work.TeamSettingsPatch) bool {
	if p.BacklogIteration != nil && d.Get("backlog_iteration_id") != p.BacklogIteration.String() ||
		p.DefaultIteration != nil && d.Get("default_iteration_id") != p.DefaultIteration.String() ||
		p.DefaultIterationMacro != nil && d.Get("default_iteration_macro") != *p.DefaultIterationMacro ||
		p.BugsBehavior != nil && d.Get("bugs_behavior") != string(*p.BugsBehavior) {
		return false
	}
	if p.WorkingDays != nil {
		actual := d.Get("working_days").(*schema.Set)
		if len(*p.WorkingDays) != actual.Len() || slices.ContainsFunc(*p.WorkingDays, func(day string) bool { return !actual.Contains(day) }) {
			return false
		}
	}
	if p.BacklogVisibilities != nil {
		actual := d.Get("backlog_visibilities").(map[string]interface{})
		for key, value := range *p.BacklogVisibilities {
			if actual[key] != value {
				return false
			}
		}
	}
	return true
}
