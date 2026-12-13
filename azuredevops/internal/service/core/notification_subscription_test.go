package core

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	n "github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/utils/sdk/notificationextras"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/identity"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

type fakeSubscriptions struct {
	t       *testing.T
	sub     *n.Subscription
	methods []string
	failure int
}

func (f *fakeSubscriptions) Subscription(_ context.Context, method, id string, input *n.Subscription) (*n.Subscription, error) {
	f.methods = append(f.methods, method)
	if f.failure != 0 {
		return nil, azuredevops.WrappedError{StatusCode: &f.failure, Message: converter.String("private message")}
	}
	if method != "POST" {
		require.Equal(f.t, "42", id)
	}
	switch method {
	case "POST":
		require.Empty(f.t, input.Status)
		require.Empty(f.t, id)
		require.Equal(f.t, "none", input.Scope.Type)
		require.Equal(f.t, "EmailHtml", input.Channel.Type)
		require.Equal(f.t, "", input.Filter.Criteria.Clauses[0].LogicalOperator)
		require.Equal(f.t, "OR", input.Filter.Criteria.Clauses[1].LogicalOperator)
		f.sub = input
		f.sub.Status = "enabled"
		f.sub.ID = "42"
		f.sub.Flags = "none"
	case "PATCH":
		require.Nil(f.t, input.Subscriber)
		require.Nil(f.t, input.Scope)
		require.Nil(f.t, input.Channel)
		f.sub.Status = input.Status
		f.sub.Description = input.Description
		f.sub.Filter = input.Filter
	case "DELETE":
		f.sub = nil
	}
	return f.sub, nil
}

func TestScopedSubscription(t *testing.T) {
	api := &fakeSubscriptions{t: t}
	c := &client.AggregatedClient{Ctx: t.Context(), SubscriptionClient: api}
	r := ResourceNotificationSubscription()
	cfg := map[string]interface{}{
		"description": "Watch", "subscriber_id": uuid.NewString(), "project_id": uuid.NewString(), "event_type": "ms.vss-work.workitem-changed-event",
		"clause": []interface{}{map[string]interface{}{"field_name": "State", "operator": "=", "value": "Active"}, map[string]interface{}{"field_name": "State", "operator": "=", "value": "New", "logical_operator": "OR"}},
	}
	d := schema.TestResourceDataRaw(t, r.Schema, cfg)
	ids := azdosdkmocks.NewMockIdentityClient(gomock.NewController(t))
	c.IdentityClient = ids
	subscriber := cfg["subscriber_id"].(string)
	lookup := identity.ReadIdentitiesArgs{IdentityIds: &subscriber}
	ids.EXPECT().ReadIdentities(t.Context(), lookup).Return(&[]identity.Identity{{Id: converter.UUID(subscriber), IsContainer: converter.Bool(true)}}, nil)
	require.True(t, createSubscription(t.Context(), d, c).HasError())
	require.Empty(t, api.methods)
	ids.EXPECT().ReadIdentities(t.Context(), lookup).Return(&[]identity.Identity{{Id: converter.UUID(subscriber)}}, nil)
	require.Empty(t, createSubscription(t.Context(), d, c))
	require.Equal(t, "42", d.Id())
	imported := r.Data(nil)
	imported.SetId("42")
	_, err := r.Importer.StateContext(t.Context(), imported, c)
	require.NoError(t, err)
	require.Empty(t, readSubscription(t.Context(), imported, c))
	diff, err := r.Diff(t.Context(), imported.State(), terraform.NewResourceConfigRaw(cfg), c)
	require.NoError(t, err)
	require.True(t, diff.Empty(), "%v", diff)
	cfg["enabled"] = false
	cfg["description"] = "Paused"
	cfg["clause"] = []interface{}{}
	diff, err = r.Diff(t.Context(), imported.State(), terraform.NewResourceConfigRaw(cfg), c)
	require.NoError(t, err)
	state, diags := r.Apply(t.Context(), imported.State(), diff, c)
	require.Empty(t, diags)
	require.Equal(t, "false", state.Attributes["enabled"])
	require.Empty(t, api.sub.Filter.Criteria.Clauses)
	d = r.Data(state)
	api.sub.Filter.Criteria.Clauses = []n.Clause{{Index: 1, Operator: "="}}
	require.Empty(t, readSubscription(t.Context(), d, c))
	require.Zero(t, d.Get("clause.#"))
	require.Equal(t, []string{"POST", "GET", "GET", "GET", "PATCH", "GET", "GET"}, api.methods)
	for _, tamper := range []func(*n.Subscription){
		func(s *n.Subscription) { s.Flags = "contributedSubscription" },
		func(s *n.Subscription) { s.ID = "99" },
		func(s *n.Subscription) { s.Subscriber.ID = uuid.NewString() },
		func(s *n.Subscription) { s.Scope.ID = uuid.NewString() },
		func(s *n.Subscription) { s.Channel.UseCustomAddress = true },
		func(s *n.Subscription) { s.Filter.Criteria.Groups = []json.RawMessage{nil} },
		func(s *n.Subscription) { s.Status = "disabledByAdmin" },
	} {
		original, err := json.Marshal(api.sub)
		require.NoError(t, err)
		tamper(api.sub)
		require.True(t, deleteSubscription(t.Context(), d, c).HasError())
		require.True(t, updateSubscription(t.Context(), d, c).HasError())
		api.sub = nil
		require.NoError(t, json.Unmarshal(original, &api.sub))
	}
	api.failure = 403
	denied := readSubscription(t.Context(), d, c)
	require.True(t, denied.HasError())
	require.NotContains(t, denied[0].Summary, "private")
	require.Equal(t, "42", d.Id())
	api.failure = 0
	require.Empty(t, deleteSubscription(t.Context(), d, c))
	require.Nil(t, api.sub)
	api.failure = 404
	require.Empty(t, readSubscription(t.Context(), d, c))
	require.Empty(t, d.Id())
}
