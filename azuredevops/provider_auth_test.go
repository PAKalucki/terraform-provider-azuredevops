package azuredevops

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/stretchr/testify/require"
)

// Never use credentials from the environment running the tests.
func authData(t *testing.T, values map[string]interface{}) *schema.ResourceData {
	t.Helper()
	clearAuthEnv(t)
	return schema.TestResourceDataRaw(t, Provider().Schema, values)
}

func clearAuthEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"IDENTITY_ENDPOINT", "IDENTITY_HEADER", "IDENTITY_SERVER_THUMBPRINT", "MSI_ENDPOINT", "MSI_SECRET", "IMDS_ENDPOINT",
		"AZDO_PERSONAL_ACCESS_TOKEN", "ARM_CLIENT_ID", "ARM_CLIENT_ID_FILE_PATH", "AZURE_CLIENT_ID",
		"ARM_TENANT_ID", "AZURE_TENANT_ID", "ARM_AUXILIARY_TENANT_IDS",
		"ARM_CLIENT_SECRET", "AZURE_CLIENT_SECRET", "ARM_CLIENT_SECRET_PATH", "ARM_CLIENT_SECRET_FILE_PATH",
		"ARM_CLIENT_CERTIFICATE", "ARM_CLIENT_CERTIFICATE_PATH", "ARM_CLIENT_CERTIFICATE_PASSWORD",
		"ARM_USE_CLI", "ARM_USE_OIDC", "ARM_USE_MSI", "ARM_OIDC_TOKEN", "TFC_WORKLOAD_IDENTITY_TOKEN",
		"ARM_OIDC_TOKEN_FILE_PATH", "AZURE_FEDERATED_TOKEN_FILE", "ARM_OIDC_REQUEST_TOKEN", "ARM_OIDC_REQUEST_URL",
		"ACTIONS_ID_TOKEN_REQUEST_TOKEN", "ACTIONS_ID_TOKEN_REQUEST_URL", "SYSTEM_ACCESSTOKEN", "SYSTEM_OIDCREQUESTURI",
		"ARM_ADO_PIPELINE_SERVICE_CONNECTION_ID", "ARM_OIDC_AZURE_SERVICE_CONNECTION_ID", "AZURESUBSCRIPTION_SERVICE_CONNECTION_ID",
	} {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
}

func stubCLI(t *testing.T, script string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the CLI fixture is a shell script")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	calls := filepath.Join(dir, "calls")
	t.Setenv("CLI_CALLS", calls)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "az"), []byte("#!/bin/sh\necho call >> \"$CLI_CALLS\"\n"+script), 0o700))
	return calls
}

func TestProviderCLIReuseDuringDiscovery(t *testing.T) {
	calls := stubCLI(t, fmt.Sprintf(`echo '{"accessToken":"fixture","expires_on":%d}'`, time.Now().Add(time.Hour).Unix()))
	var options, areas atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("OPTIONS /org/_apis", func(w http.ResponseWriter, _ *http.Request) {
		options.Add(1)
		fmt.Fprint(w, `{"count":1,"value":[{"id":"e81700f7-3be2-46de-8624-2eb35882fcaa","area":"location","resourceName":"resourceAreas","routeTemplate":"_apis/{resource}","minVersion":"1.0","maxVersion":"7.1","releasedVersion":"7.0","resourceVersion":1}]}`)
	})
	mux.HandleFunc("GET /org/_apis/resourceAreas", func(w http.ResponseWriter, r *http.Request) {
		areas.Add(1)
		if r.Header.Get("Authorization") != "Bearer fixture" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		// On-premises discovery returns no resource areas.
		fmt.Fprint(w, `{"count":0,"value":[]}`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	d := authData(t, map[string]interface{}{"use_cli": true, "org_service_url": server.URL + "/org"})
	client, diags := providerConfigure()(t.Context(), d)
	require.Empty(t, diags)
	require.NotNil(t, client)
	require.EqualValues(t, 1, options.Load())
	require.Positive(t, areas.Load())
	b, err := os.ReadFile(calls)
	require.NoError(t, err)
	t.Logf("%d OPTIONS, %d resource area lookups, %d CLI calls", options.Load(), areas.Load(), strings.Count(string(b), "call"))
	require.Equal(t, "call\n", string(b))
}

func TestProviderCLIConcurrentAndIsolated(t *testing.T) {
	calls := stubCLI(t, fmt.Sprintf(`echo '{"accessToken":"fixture","expires_on":%d}'`, time.Now().Add(time.Hour).Unix()))
	d := authData(t, map[string]interface{}{"use_cli": true})
	for range 2 {
		ap, err := GetAuthProvider(t.Context(), d)
		require.NoError(t, err)
		var wg sync.WaitGroup
		for range 10 {
			wg.Go(func() {
				got, err := ap.GetAuth(t.Context())
				if err != nil || got != "Bearer fixture" {
					t.Error("did not get the expected token")
				}
			})
		}
		wg.Wait()
	}
	b, err := os.ReadFile(calls)
	require.NoError(t, err)
	require.Equal(t, "call\ncall\n", string(b))
}

func TestProviderCLIRecovery(t *testing.T) {
	stubCLI(t, fmt.Sprintf(`if [ ! -f "$CLI_CALLS.failed" ]; then
		echo failed > "$CLI_CALLS.failed"
		echo "signal: killed" >&2
		exit 1
	fi
	echo '{"accessToken":"second","expires_on":%d}'`, time.Now().Add(time.Hour).Unix()))
	d := authData(t, map[string]interface{}{"use_cli": true})
	ap, err := GetAuthProvider(t.Context(), d)
	require.NoError(t, err)
	_, err = ap.GetAuth(t.Context())
	require.ErrorContains(t, err, "Azure CLI")
	got, err := ap.GetAuth(t.Context())
	require.NoError(t, err)
	require.Equal(t, "Bearer second", got)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = ap.GetAuth(ctx)
	require.ErrorIs(t, err, context.Canceled)
}

func TestProviderTFCWorkloadIdentity(t *testing.T) {
	d := authData(t, map[string]interface{}{
		"use_oidc": true, "use_cli": false,
		"tenant_id": "00000000-0000-0000-0000-000000000001",
		"client_id": "00000000-0000-0000-0000-000000000002",
	})
	t.Setenv("TFC_WORKLOAD_IDENTITY_TOKEN", "fixture-assertion")
	t.Setenv("AZDO_PERSONAL_ACCESS_TOKEN", "stale")
	ap, err := GetAuthProvider(t.Context(), d)
	require.NoError(t, err)
	require.IsType(t, azuredevops.NewAuthProviderAAD(nil, policy.TokenRequestOptions{}), ap)
}

func TestProviderIncompleteOIDC(t *testing.T) {
	calls := stubCLI(t, "exit 1")
	d := authData(t, map[string]interface{}{"use_oidc": true, "use_cli": true, "oidc_request_token": "fixture-request-token"})
	_, err := GetAuthProvider(t.Context(), d)
	require.ErrorContains(t, err, "OIDC")
	require.NotContains(t, err.Error(), "fixture-request-token")
	require.NoFileExists(t, calls)
}

func TestProviderDiscoveryDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{200, "<html>private body</html>", "JSON"},
		{502, "<html>private body</html>", "JSON"},
		{401, `{"message":"private body"}`, "401"},
		{403, `{"message":"private body"}`, "403"},
		{404, "", "404"},
	} {
		t.Run(fmt.Sprint(tc.status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			d := authData(t, map[string]interface{}{"personal_access_token": "fake-pat", "org_service_url": server.URL})
			_, diags := providerConfigure()(t.Context(), d)
			require.True(t, diags.HasError())
			require.Contains(t, diags[0].Summary, tc.want)
			require.NotContains(t, diags[0].Summary, "private body")
			require.NotContains(t, diags[0].Summary, "fake-pat")
		})
	}
}

func TestProviderWrappedDiscoveryError(t *testing.T) {
	code := http.StatusUnauthorized
	for _, err := range []error{
		azuredevops.WrappedError{StatusCode: &code},
		&azuredevops.WrappedError{StatusCode: &code},
	} {
		require.ErrorContains(t, clientErrorHandle(fmt.Errorf("discover: %w", err)), "401")
	}
	msg := "missing status"
	err := azuredevops.WrappedError{Message: &msg}
	require.ErrorContains(t, clientErrorHandle(err), msg)
	require.ErrorContains(t, clientErrorHandle(&err), msg)
}

type credentialFunc func(context.Context, policy.TokenRequestOptions) (azcore.AccessToken, error)

func (f credentialFunc) GetToken(ctx context.Context, opts policy.TokenRequestOptions) (azcore.AccessToken, error) {
	return f(ctx, opts)
}

func TestProviderCLIRefresh(t *testing.T) {
	now := time.Now()
	valid := azcore.AccessToken{Token: "refreshed", ExpiresOn: now.Add(time.Hour)}
	for _, cached := range []azcore.AccessToken{
		{Token: "expired", ExpiresOn: now.Add(-time.Minute)},
		{Token: "expiring", ExpiresOn: now.Add(time.Minute)},
		{Token: "refresh due", ExpiresOn: now.Add(time.Hour), RefreshOn: now.Add(-time.Second)},
	} {
		t.Run(cached.Token, func(t *testing.T) {
			calls := 0
			auth := cliAuth{gate: make(chan struct{}, 1), token: cached, credential: credentialFunc(func(ctx context.Context, opts policy.TokenRequestOptions) (azcore.AccessToken, error) {
				calls++
				require.Equal(t, []string{devOpsScope}, opts.Scopes)
				deadline, ok := ctx.Deadline()
				require.True(t, ok)
				require.LessOrEqual(t, time.Until(deadline), 30*time.Second)
				switch calls {
				case 1:
					return azcore.AccessToken{}, errors.New("refresh failed")
				case 2:
					return azcore.AccessToken{Token: "stale", ExpiresOn: now}, nil
				default:
					return valid, nil
				}
			})}
			for range 2 {
				got, err := auth.GetAuth(t.Context())
				require.Error(t, err)
				require.Empty(t, got)
			}
			for range 2 {
				got, err := auth.GetAuth(t.Context())
				require.NoError(t, err)
				require.Equal(t, "Bearer refreshed", got)
			}
			require.Equal(t, 3, calls)
		})
	}
}

func TestProviderOIDCPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values map[string]interface{}
		source string
	}{
		{"explicit token", map[string]interface{}{"oidc_token": "fixture", "oidc_token_file_path": "file"}, "fixture"},
		{"file", map[string]interface{}{"oidc_token_file_path": "file", "oidc_request_token": "request", "oidc_request_url": "https://example.invalid"}, "file"},
		{"GitHub", map[string]interface{}{"oidc_request_token": "request", "oidc_request_url": "https://example.invalid"}, "request"},
		{"Azure Pipelines", map[string]interface{}{"oidc_request_token": "request", "oidc_azure_service_connection_id": "endpoint"}, "request"},
		{"HCP Terraform", map[string]interface{}{}, "hcp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.values["use_oidc"] = true
			tc.values["use_cli"] = true
			tc.values["use_msi"] = true
			tc.values["client_secret"] = "other"
			d := authData(t, tc.values)
			t.Setenv("TFC_WORKLOAD_IDENTITY_TOKEN", "hcp")
			opts, err := credentialOptions(d)
			require.NoError(t, err)
			require.False(t, opts.UseAzureCLI || opts.UseMSI || opts.UseClientSecret || opts.UseClientCert)
			require.Equal(t, tc.source == "file", opts.UseOIDCTokenFile)
			require.Equal(t, tc.source == "request", opts.UseOIDCTokenRequest)
			require.Equal(t, tc.source == "fixture" || tc.source == "hcp", opts.UseOIDCToken)
			if opts.UseOIDCToken {
				require.Equal(t, tc.source, opts.OIDCToken)
			}
		})
	}

	d := authData(t, map[string]interface{}{"use_oidc": false, "use_cli": true})
	t.Setenv("TFC_WORKLOAD_IDENTITY_TOKEN", "hcp")
	opts, err := credentialOptions(d)
	require.NoError(t, err)
	require.False(t, opts.UseOIDCToken)
	require.True(t, opts.UseAzureCLI)

	t.Setenv("AZDO_PERSONAL_ACCESS_TOKEN", "stale")
	d = schema.TestResourceDataRaw(t, Provider().Schema, map[string]interface{}{"use_oidc": true})
	t.Setenv("TFC_WORKLOAD_IDENTITY_TOKEN", "")
	_, err = GetAuthProvider(t.Context(), d)
	require.ErrorContains(t, err, "use_oidc requires")
}

func TestProviderDiscoveryUnavailable(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	d := authData(t, map[string]interface{}{"org_service_url": server.URL, "personal_access_token": "fixture"})
	_, diags := providerConfigure()(t.Context(), d)
	require.True(t, diags.HasError())
	require.Contains(t, diags[0].Summary, "org_service_url")

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, diags = providerConfigure()(ctx, d)
	require.True(t, diags.HasError())
	require.Contains(t, diags[0].Summary, "context canceled")
}

func TestProviderIdentitySelection(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values map[string]any
		env    map[string]string
		want   string
	}{
		{"default CLI", nil, nil, "cli"},
		{"disabled CLI", map[string]any{"use_cli": false}, nil, "error"},
		{"disabled CLI environment", nil, map[string]string{"ARM_USE_CLI": "false"}, "error"},
		{"explicit CLI", map[string]any{"use_cli": true, "client_certificate_path": "ignored"}, map[string]string{"AZDO_PERSONAL_ACCESS_TOKEN": "stale"}, "cli"},
		{"environment CLI", nil, map[string]string{"ARM_USE_CLI": "true", "AZDO_PERSONAL_ACCESS_TOKEN": "stale"}, "cli"},
		{"explicit PAT", map[string]any{"personal_access_token": "fixture"}, nil, "pat"},
		{"environment PAT", nil, map[string]string{"AZDO_PERSONAL_ACCESS_TOKEN": "fixture"}, "pat"},
		{"PAT without CLI", map[string]any{"use_cli": false}, map[string]string{"AZDO_PERSONAL_ACCESS_TOKEN": "fixture"}, "pat"},
		{"invalid client certificate", map[string]any{"client_certificate_path": "missing"}, map[string]string{"AZDO_PERSONAL_ACCESS_TOKEN": "stale"}, "error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearAuthEnv(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			d := schema.TestResourceDataRaw(t, Provider().Schema, tc.values)
			ap, err := GetAuthProvider(t.Context(), d)
			if tc.want == "error" {
				require.Error(t, err)
				require.Nil(t, ap)
				return
			}
			require.NoError(t, err)
			switch tc.want {
			case "cli":
				require.IsType(t, &cliAuth{}, ap)
			case "pat":
				require.Equal(t, azuredevops.NewAuthProviderPAT("fixture"), ap)
			}
		})
	}
}

func TestProviderPATDeprecation(t *testing.T) {
	clearAuthEnv(t)
	diags := Provider().Validate(terraform.NewResourceConfigRaw(map[string]any{"personal_access_token": "synthetic-pat"}))
	require.Len(t, diags, 1)
	require.Equal(t, diag.Warning, diags[0].Severity)
	require.Contains(t, diags[0].Summary+diags[0].Detail, "use_msi")
	require.NotContains(t, fmt.Sprint(diags), "synthetic-pat")

	for _, selector := range []string{"use_msi", "use_oidc", "use_cli"} {
		d := authData(t, map[string]any{"personal_access_token": "synthetic-pat", selector: true})
		_, err := GetAuthProvider(t.Context(), d)
		require.ErrorContains(t, err, "conflicts")
		require.NotContains(t, err.Error(), "synthetic-pat")
	}

	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	t.Setenv("AZDO_PERSONAL_ACCESS_TOKEN", "synthetic-pat")
	for _, cli := range []bool{false, true} {
		if cli {
			stubCLI(t, fmt.Sprintf(`echo '{"accessToken":"fixture","expires_on":%d}'`, time.Now().Add(time.Hour).Unix()))
		}
		d := schema.TestResourceDataRaw(t, Provider().Schema, map[string]any{"org_service_url": server.URL, "use_cli": cli})
		_, diags := providerConfigure()(t.Context(), d)
		require.True(t, diags.HasError())
		require.Len(t, diags, 2)
		require.Equal(t, diag.Warning, diags[1].Severity)
		require.Contains(t, diags[1].Summary, "AZDO_PERSONAL_ACCESS_TOKEN")
		require.Equal(t, cli, strings.Contains(diags[1].Summary, "Ignoring"))
		require.NotContains(t, fmt.Sprint(diags), "synthetic-pat")
	}
}

func TestProviderManagedIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, clientID string
		fail           bool
	}{
		{"system assigned", "", false},
		{"user assigned", "00000000-0000-0000-0000-000000000001", false},
		{"unavailable", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearAuthEnv(t)
			var requests atomic.Int32
			host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.URL.Query().Get("client_id") != tc.clientID || r.URL.Query().Get("resource") != strings.TrimSuffix(devOpsScope, "/.default") {
					t.Error("unexpected managed identity or audience")
				}
				w.Header().Set("Content-Type", "application/json")
				if tc.fail {
					w.WriteHeader(http.StatusBadRequest)
					fmt.Fprint(w, `{"error":"unavailable"}`)
					return
				}
				// Keep the token inside MSAL's refresh window so the process-wide
				// cache cannot satisfy the next test's request.
				fmt.Fprintf(w, `{"access_token":"host-token","token_type":"Bearer","expires_on":"%d"}`, time.Now().Add(time.Minute).Unix())
			}))
			defer host.Close()
			t.Setenv("IDENTITY_ENDPOINT", host.URL)
			t.Setenv("IDENTITY_HEADER", "fixture")
			t.Setenv("ARM_USE_MSI", "true")
			t.Setenv("AZDO_PERSONAL_ACCESS_TOKEN", "stale")
			if tc.clientID != "" {
				t.Setenv("ARM_CLIENT_ID", tc.clientID)
			}
			d := schema.TestResourceDataRaw(t, Provider().Schema, map[string]any{"use_cli": true, "client_secret": "ignored"})
			opts, err := credentialOptions(d)
			require.NoError(t, err)
			require.True(t, opts.UseMSI)
			require.False(t, opts.UseAzureCLI || opts.UseClientSecret || opts.UseClientCert)
			auth, err := GetAuthProvider(t.Context(), d)
			require.NoError(t, err)
			got, err := auth.GetAuth(t.Context())
			require.Positive(t, requests.Load())
			if tc.fail {
				require.Error(t, err)
				require.Empty(t, got)
			} else {
				require.NoError(t, err)
				require.Equal(t, "Bearer host-token", got)
			}
		})
	}
}
