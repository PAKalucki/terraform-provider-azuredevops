package core

import (
	"testing"
	"testing/synctest"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/core"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestTeamConvergesWithNormalizedDescription(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		api := azdosdkmocks.NewMockCoreClient(gomock.NewController(t))
		clients := &client.AggregatedClient{CoreClient: api, Ctx: t.Context()}
		api.EXPECT().GetTeam(clients.Ctx, gomock.Any()).Return(&core.WebApiTeam{Name: converter.String("sample")}, nil).Times(2)
		d := schema.TestResourceDataRaw(t, ResourceTeam().Schema, nil)
		err := waitForTeamStateChange(d, clients, "project", "team", converter.String(" sample "), converter.String(""), nil, nil, nil)
		require.NoError(t, err)
	})
}

func TestTeamSetConvergence(t *testing.T) {
	set := func(ids ...interface{}) *schema.Set { return schema.NewSet(schema.HashString, ids) }
	require.True(t, teamSetSynced(set("requested"), set("requested", "server"), nil))
	require.False(t, teamSetSynced(set("requested"), set("other"), nil))
	require.False(t, teamSetSynced(set(), set("removed"), set("removed")))
	require.True(t, teamSetSynced(set(), set("server"), set("removed")))
}
