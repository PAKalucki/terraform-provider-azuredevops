// Package notificationextras retains expression criteria and delivery options
// that the SDK's ISubscriptionFilter and ISubscriptionChannel omit.
package notificationextras

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
)

type Clause struct {
	Index           int    `json:"index"`
	LogicalOperator string `json:"logicalOperator"`
	FieldName       string `json:"fieldName"`
	Operator        string `json:"operator"`
	Value           string `json:"value"`
}
type Criteria struct {
	Clauses       []Clause          `json:"clauses"`
	Groups        []json.RawMessage `json:"groups"`
	MaxGroupLevel int               `json:"maxGroupLevel"`
}
type Filter struct {
	Type      string    `json:"type"`
	EventType string    `json:"eventType"`
	Criteria  *Criteria `json:"criteria"`
}
type Reference struct {
	ID   string `json:"id"`
	Type string `json:"type,omitempty"`
}
type Channel struct {
	Type             string `json:"type"`
	UseCustomAddress bool   `json:"useCustomAddress,omitempty"`
}
type Subscription struct {
	ID          string     `json:"id,omitempty"`
	Flags       string     `json:"flags,omitempty"`
	Subscriber  *Reference `json:"subscriber,omitempty"`
	Scope       *Reference `json:"scope,omitempty"`
	Channel     *Channel   `json:"channel,omitempty"`
	Filter      *Filter    `json:"filter,omitempty"`
	Description string     `json:"description,omitempty"`
	Status      string     `json:"status,omitempty"`
}
type Client interface {
	Subscription(ctx context.Context, method, id string, input *Subscription) (*Subscription, error)
}
type subscriptions struct{ api *azuredevops.Client }

func NewClient(c *azuredevops.Connection) Client { return &subscriptions{c.GetClientByUrl(c.BaseUrl)} }

func (s *subscriptions) Subscription(ctx context.Context, method, id string, input *Subscription) (*Subscription, error) {
	var body io.Reader
	if input != nil {
		b, err := json.Marshal(input)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	route := map[string]string{}
	if id != "" {
		route["subscriptionId"] = id
	}
	start := time.Now()
	resp, err := s.api.Send(ctx, method, uuid.MustParse("70f911d6-abac-488c-85b3-a206bf57e165"), "7.1", route, nil, body, "application/json", "application/json", nil)
	if err != nil {
		tflog.Trace(ctx, "Azure DevOps notification subscription request failed", traceFields(method, time.Since(start), resp, err))
		return nil, err
	}
	if method == http.MethodDelete {
		if resp.Body != nil {
			resp.Body.Close()
		}
		return nil, nil
	}
	var result Subscription
	if err := s.api.UnmarshalBody(resp, &result); err != nil {
		return nil, fmt.Errorf("invalid subscription response")
	}
	return &result, nil
}

// Use a fixed set of fields. Send usually returns a nil response on error.
func traceFields(method string, elapsed time.Duration, resp *http.Response, err error) map[string]interface{} {
	fields := map[string]interface{}{"duration_ms": elapsed.Milliseconds()}
	switch method {
	case http.MethodGet, http.MethodPatch, http.MethodPost, http.MethodDelete:
		fields["method"] = method
	}
	status := 0
	if e := utils.SDKError(err); e != nil && e.StatusCode != nil {
		status = *e.StatusCode
	}
	if resp != nil {
		status = resp.StatusCode
		if id, e := uuid.Parse(resp.Header.Get("X-VSS-E2EID")); e == nil {
			fields["correlation_id"] = id.String()
		}
	}
	if status >= 100 && status <= 599 {
		fields["status"] = status
	}
	return fields
}
