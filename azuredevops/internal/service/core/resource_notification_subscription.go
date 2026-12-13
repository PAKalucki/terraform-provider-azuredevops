package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/identity"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	n "github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/utils/sdk/notificationextras"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func ResourceNotificationSubscription() *schema.Resource {
	return &schema.Resource{
		CreateContext: createSubscription, ReadContext: readSubscription,
		UpdateContext: updateSubscription, DeleteContext: deleteSubscription,
		Importer: &schema.ResourceImporter{StateContext: func(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
			if !subscriptionID(d.Id()) {
				return nil, fmt.Errorf("expected a positive subscription ID")
			}
			return []*schema.ResourceData{d}, nil
		}},
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
			if d.Id() == "" && d.NewValueKnown("enabled") && !d.Get("enabled").(bool) {
				return fmt.Errorf("Azure DevOps creates subscriptions enabled, disable only an existing subscription")
			}
			return nil
		},
		Schema: map[string]*schema.Schema{
			"project_id":    {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"subscriber_id": {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"description":   {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringIsNotWhiteSpace},
			"event_type":    {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.StringIsNotWhiteSpace},
			"channel":       {Type: schema.TypeString, Optional: true, Default: "EmailHtml", ValidateFunc: validation.StringInSlice([]string{"EmailHtml"}, false)},
			"enabled":       {Type: schema.TypeBool, Optional: true, Default: true},
			"clause": {Type: schema.TypeList, Optional: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{
				"field_name":       {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringIsNotWhiteSpace},
				"operator":         {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringIsNotWhiteSpace},
				"value":            {Type: schema.TypeString, Required: true},
				"logical_operator": {Type: schema.TypeString, Optional: true, Default: "AND", ValidateFunc: validation.StringInSlice([]string{"AND", "OR"}, false)},
			}}},
		},
	}
}

func subscriptionID(id string) bool {
	value, err := strconv.ParseUint(id, 10, 64)
	return err == nil && value > 0 && strconv.FormatUint(value, 10) == id
}

func subscriptionFilter(d *schema.ResourceData) *n.Filter {
	criteria := &n.Criteria{Groups: []json.RawMessage{}, Clauses: []n.Clause{}}
	for i, v := range d.Get("clause").([]interface{}) {
		f := v.(map[string]interface{})
		logical := f["logical_operator"].(string)
		if i == 0 {
			logical = ""
		}
		criteria.Clauses = append(criteria.Clauses, n.Clause{Index: i + 1, FieldName: f["field_name"].(string), Operator: f["operator"].(string), Value: f["value"].(string), LogicalOperator: logical})
	}
	return &n.Filter{Type: "Expression", EventType: d.Get("event_type").(string), Criteria: criteria}
}

func subscriptionError(err error) diag.Diagnostics {
	if sdk := utils.SDKError(err); sdk != nil && sdk.StatusCode != nil {
		return diag.Errorf("notification subscription request failed (HTTP %d)", *sdk.StatusCode)
	}
	return diag.Errorf("notification subscription request failed")
}

func createSubscription(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	if !d.Get("enabled").(bool) {
		return diag.Errorf("Azure DevOps creates subscriptions enabled")
	}
	if d.Get("clause.0.logical_operator") == "OR" {
		return diag.Errorf("the first clause has no preceding expression, omit logical_operator")
	}
	api := m.(*client.AggregatedClient).SubscriptionClient
	project := d.Get("project_id").(string)
	subscriber := d.Get("subscriber_id").(string)
	if project == uuid.Nil.String() || subscriber == uuid.Nil.String() {
		return diag.Errorf("project_id and subscriber_id must identify a project and a user")
	}
	users, err := m.(*client.AggregatedClient).IdentityClient.ReadIdentities(ctx, identity.ReadIdentitiesArgs{IdentityIds: &subscriber})
	if err != nil {
		return subscriptionError(err)
	}
	if users == nil || len(*users) != 1 || (*users)[0].Id == nil || !strings.EqualFold((*users)[0].Id.String(), subscriber) || converter.ToBool((*users)[0].IsContainer, false) {
		return diag.Errorf("subscriber_id must resolve to one user, group subscriptions are unsupported")
	}
	input := &n.Subscription{
		Subscriber: &n.Reference{ID: subscriber}, Scope: &n.Reference{ID: project, Type: "none"},
		Channel:     &n.Channel{Type: d.Get("channel").(string)},
		Description: d.Get("description").(string), Filter: subscriptionFilter(d),
	}
	created, err := api.Subscription(ctx, http.MethodPost, "", input)
	if err != nil {
		return subscriptionError(err)
	}
	if created == nil || !subscriptionID(created.ID) {
		return diag.Errorf("missing valid subscription ID after create")
	}
	d.SetId(created.ID)
	return refreshSubscription(ctx, d, m, true)
}

// Check the remote identity before any mutation, including after import.
func fetchSubscription(ctx context.Context, d *schema.ResourceData, api n.Client) (*n.Subscription, diag.Diagnostics) {
	if !subscriptionID(d.Id()) {
		return nil, diag.Errorf("invalid subscription ID")
	}
	s, err := api.Subscription(ctx, http.MethodGet, d.Id(), nil)
	if utils.ResponseWasStatusCode(err, http.StatusNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, subscriptionError(err)
	}
	if s == nil || s.ID != d.Id() || s.Subscriber == nil || s.Scope == nil || s.Filter == nil || s.Channel == nil ||
		!strings.EqualFold(s.Flags, "none") || !strings.EqualFold(s.Filter.Type, "Expression") || s.Filter.EventType == "" ||
		s.Filter.Criteria == nil || len(s.Filter.Criteria.Groups) != 0 || s.Filter.Criteria.MaxGroupLevel != 0 ||
		s.Channel.Type != "EmailHtml" || s.Channel.UseCustomAddress || !strings.EqualFold(s.Scope.Type, "none") ||
		s.Status != "enabled" && s.Status != "disabled" {
		return nil, diag.Errorf("expected a custom project subscription for one user with an ungrouped expression and default email delivery")
	}
	for key, value := range map[string]string{"project_id": s.Scope.ID, "subscriber_id": s.Subscriber.ID, "event_type": s.Filter.EventType} {
		if key != "event_type" && (uuid.Validate(value) != nil || value == uuid.Nil.String()) {
			return nil, diag.Errorf("invalid subscription %s", key)
		}
		if expected, ok := d.GetOk(key); ok && !strings.EqualFold(expected.(string), value) {
			return nil, diag.Errorf("subscription %s changed, refusing to manage a different subscription", key)
		}
	}
	for i, c := range s.Filter.Criteria.Clauses {
		if len(s.Filter.Criteria.Clauses) == 1 && c.FieldName == "" && c.Value == "" && c.Operator == "=" {
			s.Filter.Criteria.Clauses = nil
			break
		}
		if c.FieldName == "" || c.Operator == "" || i > 0 && !strings.EqualFold(c.LogicalOperator, "AND") && !strings.EqualFold(c.LogicalOperator, "OR") {
			return nil, diag.Errorf("unsupported subscription expression")
		}
	}
	return s, nil
}

func readSubscription(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return refreshSubscription(ctx, d, m, false)
}

func refreshSubscription(ctx context.Context, d *schema.ResourceData, m interface{}, created bool) diag.Diagnostics {
	s, diags := fetchSubscription(ctx, d, m.(*client.AggregatedClient).SubscriptionClient)
	if diags.HasError() {
		return diags
	}
	if s == nil {
		if created {
			return diag.Errorf("created subscription %s is not yet visible, refresh before retrying", d.Id())
		}
		d.SetId("")
		return nil
	}
	var clauses []map[string]interface{}
	for i, c := range s.Filter.Criteria.Clauses {
		logical := strings.ToUpper(c.LogicalOperator)
		if i == 0 {
			logical = "AND"
		}
		clauses = append(clauses, map[string]interface{}{"field_name": c.FieldName, "operator": c.Operator, "value": c.Value, "logical_operator": logical})
	}
	for key, value := range map[string]interface{}{"project_id": s.Scope.ID, "subscriber_id": s.Subscriber.ID, "event_type": s.Filter.EventType, "channel": s.Channel.Type, "enabled": s.Status == "enabled", "description": s.Description, "clause": clauses} {
		if err := d.Set(key, value); err != nil {
			return diag.FromErr(err)
		}
	}
	return nil
}

func updateSubscription(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).SubscriptionClient
	s, diags := fetchSubscription(ctx, d, api)
	if diags.HasError() {
		return diags
	}
	if s == nil {
		return diag.Errorf("subscription disappeared, refresh and re-plan")
	}
	if d.Get("clause.0.logical_operator") == "OR" {
		return diag.Errorf("omit logical_operator on the first clause")
	}
	patch := &n.Subscription{}
	if d.HasChange("description") {
		patch.Description = d.Get("description").(string)
	}
	if d.HasChange("clause") {
		patch.Filter = subscriptionFilter(d)
	}
	if d.HasChange("enabled") {
		patch.Status = "disabled"
		if d.Get("enabled").(bool) {
			patch.Status = "enabled"
		}
	}
	if _, err := api.Subscription(ctx, http.MethodPatch, d.Id(), patch); err != nil {
		return subscriptionError(err)
	}
	return readSubscription(ctx, d, m)
}

func deleteSubscription(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).SubscriptionClient
	s, diags := fetchSubscription(ctx, d, api)
	if diags.HasError() || s == nil {
		return diags
	}
	_, err := api.Subscription(ctx, http.MethodDelete, d.Id(), nil)
	if err != nil && !utils.ResponseWasStatusCode(err, http.StatusNotFound) {
		return subscriptionError(err)
	}
	return nil
}
