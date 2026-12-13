package notificationextras

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/stretchr/testify/require"
)

func TestTraceFields(t *testing.T) {
	for _, code := range []int{401, 429, 502} {
		secret := "https://host/project?token=private Authorization: Bearer secret"
		err := azuredevops.WrappedError{StatusCode: &code, Message: &secret}
		fields := traceFields("PATCH", time.Second, nil, err)
		require.Equal(t, map[string]interface{}{"duration_ms": int64(1000), "method": "PATCH", "status": code}, fields)
		resp := &http.Response{StatusCode: code, Header: http.Header{}}
		resp.Header.Set("X-VSS-E2EID", secret)
		resp.Header.Set("Authorization", secret)
		require.Equal(t, map[string]interface{}{"duration_ms": int64(0), "status": code}, traceFields(secret, 0, resp, err))
		id := uuid.NewString()
		resp.Header.Set("X-VSS-E2EID", id)
		require.Equal(t, id, traceFields("GET", 0, resp, err)["correlation_id"])
	}
}

func TestSubscriptionWire(t *testing.T) {
	var sub Subscription
	require.NoError(t, json.Unmarshal([]byte(`{"channel":{"type":"EmailHtml","useCustomAddress":false,"address":"redacted@example.invalid"},"subscriber":{"id":"subject","uniqueName":"redacted@example.invalid"},"filter":{"type":"Expression","eventType":"event","criteria":{"clauses":[{"index":1,"fieldName":"Area","operator":"=","value":"one","logicalOperator":""}],"groups":[],"maxGroupLevel":0}}}`), &sub))
	b, err := json.Marshal(sub)
	require.NoError(t, err)
	require.NotContains(t, string(b), "redacted")
	require.Contains(t, string(b), `"fieldName":"Area"`)
	require.Contains(t, string(b), `"maxGroupLevel":0`)
}
