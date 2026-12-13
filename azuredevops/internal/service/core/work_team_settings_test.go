package core

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/work"
	"github.com/stretchr/testify/require"
)

type workSettingsFixture struct {
	work.Client
	reads   []work.TeamSetting
	updates []work.UpdateTeamSettingsArgs
}

func (f *workSettingsFixture) GetTeamSettings(_ context.Context, _ work.GetTeamSettingsArgs) (*work.TeamSetting, error) {
	got := f.reads[0]
	f.reads = f.reads[1:]
	return &got, nil
}

func (f *workSettingsFixture) UpdateTeamSettings(_ context.Context, args work.UpdateTeamSettingsArgs) (*work.TeamSetting, error) {
	f.updates = append(f.updates, args)
	return nil, nil
}

func TestWorkTeamSettingsLifecycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		project, team := uuid.NewString(), uuid.NewString()
		backlog, sprint := uuid.New(), uuid.New()
		initial := work.TeamSetting{
			BacklogIteration:      &work.TeamSettingsIteration{Id: &backlog},
			DefaultIteration:      &work.TeamSettingsIteration{Id: &sprint},
			DefaultIterationMacro: converter.String(currentIterationMacro),
			BugsBehavior:          &work.BugsBehaviorValues.AsTasks,
			WorkingDays:           &[]string{"monday", "tuesday"},
			BacklogVisibilities:   &map[string]bool{"Microsoft.EpicCategory": true, "other": true},
		}
		next := initial
		next.DefaultIterationMacro = nil
		next.BacklogVisibilities = &map[string]bool{"Microsoft.EpicCategory": false, "other": true}
		next.WorkingDays = &[]string{"monday", "friday"}
		fixture := &workSettingsFixture{reads: []work.TeamSetting{initial, initial, next, next}}
		c := &client.AggregatedClient{Ctx: t.Context(), WorkClient: fixture}
		r := ResourceWorkTeamSettings()
		imported := r.Data(nil)
		imported.SetId(project + "/" + team)
		_, err := r.Importer.StateContext(t.Context(), imported, c)
		require.NoError(t, err)
		require.Empty(t, r.ReadContext(t.Context(), imported, c))
		require.Empty(t, imported.Get("default_iteration_id"))
		require.Equal(t, currentIterationMacro, imported.Get("default_iteration_macro"))
		require.Equal(t, "asTasks", imported.Get("bugs_behavior"))
		config := map[string]any{
			"project_id": project, "team_id": team, "working_days": []any{"friday", "monday"},
			"default_iteration_id": sprint.String(), "backlog_visibilities": map[string]any{"Microsoft.EpicCategory": false},
		}
		raw := cty.ObjectVal(map[string]cty.Value{
			"working_days":         cty.SetVal([]cty.Value{cty.StringVal("friday"), cty.StringVal("monday")}),
			"default_iteration_id": cty.StringVal(sprint.String()),
			"backlog_visibilities": cty.MapVal(map[string]cty.Value{"Microsoft.EpicCategory": cty.False}),
			"bugs_behavior":        cty.NullVal(cty.String),
		})
		state := imported.State()
		state.RawConfig = raw
		d := r.Data(state)
		require.Empty(t, r.UpdateContext(t.Context(), d, c))
		require.Len(t, fixture.updates, 1)
		patch := fixture.updates[0].TeamSettingsPatch
		require.Equal(t, &sprint, patch.DefaultIteration)
		require.Nil(t, patch.DefaultIterationMacro)
		require.Nil(t, patch.BacklogIteration)
		require.Nil(t, patch.BugsBehavior)
		require.Equal(t, &map[string]bool{"Microsoft.EpicCategory": false}, patch.BacklogVisibilities)
		require.ElementsMatch(t, []string{"monday", "friday"}, *patch.WorkingDays)
		require.Equal(t, sprint.String(), d.Get("default_iteration_id"))
		require.Empty(t, d.Get("default_iteration_macro"))
		require.Empty(t, r.ReadContext(t.Context(), imported, c))
		diff, err := r.Diff(t.Context(), imported.State(), terraform.NewResourceConfigRaw(config), c)
		require.NoError(t, err)
		require.True(t, diff.Empty(), "%v", diff)
		config["backlog_visibilities"] = map[string]any{"Microsoft.EpicCategory": true}
		diff, err = r.Diff(t.Context(), imported.State(), terraform.NewResourceConfigRaw(config), c)
		require.NoError(t, err)
		require.False(t, diff.Empty())
		require.Empty(t, r.DeleteContext(t.Context(), d, c))
		require.Len(t, fixture.updates, 1)
	})
}

func TestWorkTeamSettingsPatch(t *testing.T) {
	r := ResourceWorkTeamSettings()
	project, team := uuid.NewString(), uuid.NewString()
	for _, id := range []string{"", team, project + "/wrong", project + "/" + uuid.Nil.String()} {
		_, _, err := teamSettingsIDs(id)
		require.Error(t, err)
	}
	for _, cfg := range []map[string]cty.Value{
		{"default_iteration_id": cty.StringVal("invalid")},
		{"default_iteration_macro": cty.StringVal("@unexpected")},
		{"default_iteration_id": cty.StringVal(uuid.NewString()), "default_iteration_macro": cty.StringVal(currentIterationMacro)},
		{"backlog_iteration_id": cty.StringVal(uuid.Nil.String())},
		{"working_days": cty.SetValEmpty(cty.String)},
		{"working_days": cty.SetVal([]cty.Value{cty.NullVal(cty.String)})},
		{"backlog_visibilities": cty.MapVal(map[string]cty.Value{"example": cty.NullVal(cty.Bool)})},
	} {
		_, err := teamSettingsPatch(r.Data(&terraform.InstanceState{RawConfig: cty.ObjectVal(cfg)}))
		require.Error(t, err)
	}
	id := uuid.New()
	patch, err := teamSettingsPatch(r.Data(&terraform.InstanceState{RawConfig: cty.ObjectVal(map[string]cty.Value{
		"backlog_iteration_id": cty.StringVal(id.String()), "default_iteration_macro": cty.StringVal(currentIterationMacro), "bugs_behavior": cty.StringVal("off"),
	})}))
	require.NoError(t, err)
	require.Equal(t, &id, patch.BacklogIteration)
	require.Nil(t, patch.DefaultIteration)
	require.Equal(t, currentIterationMacro, *patch.DefaultIterationMacro)
	require.Equal(t, work.BugsBehaviorValues.Off, *patch.BugsBehavior)
	fixture := &workSettingsFixture{reads: []work.TeamSetting{{}, {BacklogIteration: &work.TeamSettingsIteration{Id: &id}}}}
	c := &client.AggregatedClient{Ctx: t.Context(), WorkClient: fixture}
	d := r.Data(nil)
	d.SetId(project + "/" + team)
	for range 2 {
		require.True(t, r.ReadContext(t.Context(), d, c).HasError())
		require.NotEmpty(t, d.Id())
	}
}
