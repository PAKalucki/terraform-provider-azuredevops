package core

import (
	"errors"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/core"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/notification"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestTeamNotificationDelivery(t *testing.T) {
	for _, scenario := range []string{"noDelivery", "eachMember", "preferredEmailAddress", "useDefault", "unknown", "forbidden", "readonly", "wrong team", "user", "missing address", "import"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := t.Context()
			ctrl := gomock.NewController(t)
			teams := azdosdkmocks.NewMockCoreClient(ctrl)
			api := azdosdkmocks.NewMockNotificationClient(ctrl)
			c := &client.AggregatedClient{CoreClient: teams, NotificationClient: api, Ctx: ctx}
			project, team := uuid.New(), uuid.New()
			mode := notification.NotificationSubscriberDeliveryPreference(scenario)
			if scenario == "import" || scenario == "missing address" {
				mode = "preferredEmailAddress"
			}
			if scenario == "forbidden" || scenario == "readonly" {
				mode = "noDelivery"
			}
			cfg := map[string]any{"project_id": project.String(), "team_id": team.String(), "delivery_preference": string(mode)}
			r := ResourceTeamNotificationDelivery()
			d := schema.TestResourceDataRaw(t, r.Schema, cfg)
			flags := notification.SubscriberFlags("isGroup, isTeam, deliveryPreferencesEditable, supportsNoDelivery, supportsEachMemberDelivery, supportsPreferredEmailAddressDelivery")
			initial := notification.NotificationSubscriberDeliveryPreferenceValues.EachMember
			sub := &notification.NotificationSubscriber{Id: &team, Flags: &flags, DeliveryPreference: &initial, PreferredEmailAddress: converter.String("team@example.invalid")}
			identity := &core.WebApiTeam{Id: &team, ProjectId: &project}
			if scenario == "wrong team" {
				other := uuid.New()
				identity.ProjectId = &other
			}
			teams.EXPECT().GetTeam(ctx, core.GetTeamArgs{ProjectId: converter.String(project.String()), TeamId: converter.String(team.String())}).Return(identity, nil).AnyTimes()
			get := notification.GetSubscriberArgs{SubscriberId: &team}
			id := project.String() + "/" + team.String()
			switch scenario {
			case "wrong team":
				require.True(t, r.CreateContext(ctx, d, c).HasError())
				return
			case "unknown":
				d.SetId(id)
				api.EXPECT().GetSubscriber(ctx, get).Return(nil, &azuredevops.WrappedError{StatusCode: converter.Int(404)})
				require.Empty(t, r.ReadContext(ctx, d, c))
				require.Empty(t, d.Id())
				return
			case "readonly", "user", "missing address":
				switch scenario {
				case "readonly":
					flags = "isTeam, supportsNoDelivery"
				case "user":
					flags = "isUser"
				default:
					sub.PreferredEmailAddress = nil
				}
				api.EXPECT().GetSubscriber(ctx, get).Return(sub, nil)
				require.True(t, r.CreateContext(ctx, d, c).HasError())
				return
			case "import":
				d = r.Data(nil)
				d.SetId(id)
				_, err := r.Importer.StateContext(ctx, d, c)
				require.NoError(t, err)
				sub.DeliveryPreference = &mode
				api.EXPECT().GetSubscriber(ctx, get).Return(sub, nil)
				require.Empty(t, r.ReadContext(ctx, d, c))
			default:
				api.EXPECT().GetSubscriber(ctx, get).Return(sub, nil)
				patch := notification.UpdateSubscriberArgs{SubscriberId: &team, UpdateParameters: &notification.NotificationSubscriberUpdateParameters{DeliveryPreference: &mode}}
				if scenario == "forbidden" {
					api.EXPECT().UpdateSubscriber(ctx, patch).Return(nil, errors.New("forbidden"))
					require.True(t, r.CreateContext(ctx, d, c).HasError())
					require.Empty(t, d.Id())
					return
				}
				after := *sub
				if scenario != "useDefault" {
					after.DeliveryPreference = &mode
				}
				api.EXPECT().UpdateSubscriber(ctx, patch).Return(&after, nil)
				api.EXPECT().GetSubscriber(ctx, get).Return(&after, nil)
				require.Empty(t, r.CreateContext(ctx, d, c))
				require.Equal(t, string(*after.DeliveryPreference), d.Get("effective_delivery_preference"))
			}
			require.Equal(t, id, d.Id())
			diff, err := r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), c)
			require.NoError(t, err)
			require.True(t, diff.Empty(), "%v", diff)
			require.Empty(t, r.DeleteContext(ctx, d, c))
		})
	}
}
