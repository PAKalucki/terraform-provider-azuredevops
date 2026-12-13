package core

import (
	"context"
	"fmt"
	"strings"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/core"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/notification"
)

func ResourceTeamNotificationDelivery() *schema.Resource {
	return &schema.Resource{
		CreateContext: applyTeamDelivery,
		ReadContext:   readTeamDelivery,
		UpdateContext: applyTeamDelivery,
		DeleteContext: schema.NoopContext,
		Importer:      &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
		Schema: map[string]*schema.Schema{
			"project_id":                    {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"team_id":                       {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"delivery_preference":           {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringInSlice([]string{"noDelivery", "eachMember", "preferredEmailAddress", "useDefault"}, false)},
			"effective_delivery_preference": {Type: schema.TypeString, Computed: true},
		},
	}
}

// The subscriber endpoint is organization-wide. Confirm project membership
// first so that a user or a different project's team cannot be edited.
func teamSubscriber(ctx context.Context, c *client.AggregatedClient, project, team string) (*notification.NotificationSubscriber, error) {
	t, err := c.CoreClient.GetTeam(ctx, core.GetTeamArgs{ProjectId: &project, TeamId: &team})
	if err != nil {
		return nil, err
	}
	if t == nil || t.Id == nil || t.ProjectId == nil || !strings.EqualFold(t.Id.String(), team) || !strings.EqualFold(t.ProjectId.String(), project) {
		return nil, fmt.Errorf("cannot verify team in the requested project")
	}
	sub, err := c.NotificationClient.GetSubscriber(ctx, notification.GetSubscriberArgs{SubscriberId: t.Id})
	if err != nil {
		return nil, err
	}
	if sub == nil || sub.Id == nil || *sub.Id != *t.Id || sub.DeliveryPreference == nil || !hasSubscriberFlag(sub, "isTeam") {
		return nil, fmt.Errorf("incomplete or mismatched team subscriber")
	}
	return sub, nil
}

func hasSubscriberFlag(sub *notification.NotificationSubscriber, flag string) bool {
	if sub.Flags != nil {
		for _, v := range strings.Split(string(*sub.Flags), ",") {
			if strings.EqualFold(strings.TrimSpace(v), flag) {
				return true
			}
		}
	}
	return false
}

func readTeamDelivery(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	project, team, err := teamSettingsIDs(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	sub, err := teamSubscriber(ctx, m.(*client.AggregatedClient), project, team)
	if utils.ResponseWasNotFound(err) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return diag.FromErr(err)
	}
	d.Set("project_id", project)
	d.Set("team_id", team)
	value := string(*sub.DeliveryPreference)
	d.Set("effective_delivery_preference", value)
	// The hosted service resolves useDefault on reads. Import starts with
	// the observed value, while an explicit request to inherit stays sticky.
	if d.Get("delivery_preference") != "useDefault" {
		d.Set("delivery_preference", value)
	}
	return nil
}

func applyTeamDelivery(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	c := m.(*client.AggregatedClient)
	id := d.Get("project_id").(string) + "/" + d.Get("team_id").(string)
	project, team, err := teamSettingsIDs(id)
	if err != nil {
		return diag.FromErr(err)
	}
	sub, err := teamSubscriber(ctx, c, project, team)
	if err != nil {
		return diag.FromErr(err)
	}
	mode := notification.NotificationSubscriberDeliveryPreference(d.Get("delivery_preference").(string))
	flags := map[notification.NotificationSubscriberDeliveryPreference]string{"noDelivery": "supportsNoDelivery", "eachMember": "supportsEachMemberDelivery", "preferredEmailAddress": "supportsPreferredEmailAddressDelivery"}
	if !hasSubscriberFlag(sub, "deliveryPreferencesEditable") || (mode != "useDefault" && (flags[mode] == "" || !hasSubscriberFlag(sub, flags[mode]))) {
		return diag.Errorf("team does not support editing this notification delivery preference")
	}
	if mode == "preferredEmailAddress" && strings.TrimSpace(converter.ToString(sub.PreferredEmailAddress, "")) == "" {
		return diag.Errorf("configure the team's preferred email address in Azure DevOps first")
	}
	_, err = c.NotificationClient.UpdateSubscriber(ctx, notification.UpdateSubscriberArgs{
		SubscriberId: sub.Id, UpdateParameters: &notification.NotificationSubscriberUpdateParameters{DeliveryPreference: &mode},
	})
	if err != nil {
		return diag.Errorf("could not update team notification delivery, check team notification permissions and delivery settings")
	}
	d.SetId(id)
	diags := readTeamDelivery(ctx, d, m)
	if !diags.HasError() && (d.Id() == "" || d.Get("delivery_preference") != string(mode)) {
		return diag.Errorf("team notification delivery did not reflect the requested preference")
	}
	return diags
}
