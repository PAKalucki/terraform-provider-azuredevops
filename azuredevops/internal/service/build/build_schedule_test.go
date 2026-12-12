package build

import (
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/build"
	"github.com/stretchr/testify/require"
)

func scheduledBuildData(t *testing.T, days []interface{}, zone string, hour, minute int) *schema.ResourceData {
	t.Helper()
	return schema.TestResourceDataRaw(t, ResourceBuildDefinition().Schema, map[string]interface{}{
		"name": "scheduled", "project_id": "project",
		"repository": []interface{}{map[string]interface{}{
			"repo_type": "TfsGit", "repo_id": "repo", "branch_name": "refs/heads/main", "yml_path": "pipeline.yml",
		}},
		"ci_trigger": []interface{}{map[string]interface{}{"use_yaml": false}},
		"schedules": []interface{}{map[string]interface{}{
			"branch_filter": []interface{}{map[string]interface{}{"include": []interface{}{"refs/heads/main"}}},
			"days_to_build": days, "schedule_only_with_changes": false,
			"time_zone": zone, "start_hours": hour, "start_minutes": minute,
		}},
	})
}

func TestBuildSchedulePayload(t *testing.T) {
	for _, tc := range []struct {
		days         []interface{}
		mask         int
		zone, zoneID string
		hour, minute int
	}{
		{[]interface{}{"Wed"}, 4, "(UTC) Coordinated Universal Time", "UTC", 8, 11},
		{[]interface{}{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}, 127, "(UTC+00:00) Dublin, Edinburgh, Lisbon, London", "GMT Standard Time", 12, 30},
	} {
		t.Run(tc.zoneID, func(t *testing.T) {
			d := scheduledBuildData(t, tc.days, tc.zone, tc.hour, tc.minute)
			// Creation and subsequent updates share the same request builder.
			for _, id := range []string{"", "42"} {
				d.SetId(id)
				definition, _, err := expandBuildDefinition(d, nil)
				require.NoError(t, err)
				wire, err := json.Marshal(definition)
				require.NoError(t, err)
				var decoded build.BuildDefinition
				require.NoError(t, json.Unmarshal(wire, &decoded))
				require.NotNil(t, decoded.Triggers)
				require.Len(t, *decoded.Triggers, 1, "disabled CI must not add a null trigger")
				trigger := (*decoded.Triggers)[0].(map[string]interface{})
				require.Equal(t, "schedule", trigger["triggerType"])
				schedules := trigger["schedules"].([]interface{})
				require.Len(t, schedules, 1)
				s := schedules[0].(map[string]interface{})
				require.Equal(t, []interface{}{"+refs/heads/main"}, s["branchFilters"])
				require.Equal(t, float64(tc.mask), s["daysToBuild"])
				require.Equal(t, tc.zoneID, s["timeZoneId"])
				require.Equal(t, float64(tc.hour), s["startHours"])
				require.Equal(t, float64(tc.minute), s["startMinutes"])
				require.Equal(t, false, s["scheduleOnlyWithChanges"])
				require.NotContains(t, s, "scheduleJobId", "Azure DevOps assigns the job ID")
			}
		})
	}
}

func TestBuildScheduleRead(t *testing.T) {
	d := scheduledBuildData(t, []interface{}{"Wed"}, "(UTC) Coordinated Universal Time", 8, 11)
	definition, _, err := expandBuildDefinition(d, nil)
	require.NoError(t, err)
	definition.Triggers = &[]interface{}{nil, map[string]interface{}{
		"triggerType": "schedule",
		"schedules": []interface{}{map[string]interface{}{
			"branchFilters": []interface{}{"+refs/heads/main"}, "daysToBuild": "wednesday",
			"scheduleOnlyWithChanges": false, "startHours": 8, "startMinutes": 11,
			"timeZoneId": "UTC", "scheduleJobId": "00000000-0000-0000-0000-000000000001",
		}},
	}}
	require.NoError(t, flattenBuildDefinition(d, definition, "project"))
	require.Equal(t, "00000000-0000-0000-0000-000000000001", d.Get("schedules.0.schedule_job_id"))
	require.Equal(t, "Wed", d.Get("schedules.0.days_to_build.0"))
	definition.Triggers = &[]interface{}{}
	require.NoError(t, flattenBuildDefinition(d, definition, "project"))
	require.Empty(t, d.Get("schedules"))
}

func TestBuildScheduleRepeatedDay(t *testing.T) {
	require.Equal(t, 4, DateToDays([]interface{}{"Wed", "Wed"}))
}
