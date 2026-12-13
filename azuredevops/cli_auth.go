package azuredevops

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

const devOpsScope = "499b84ac-1321-427f-aa17-267ca6975798/.default"

// The DevOps SDK calls GetAuth for every request. AzureCLICredential runs
// a new process on every GetToken. Keep one token per configured CLI
// identity, for the single DevOps scope, and serialize refreshes.
type cliAuth struct {
	credential azcore.TokenCredential
	gate       chan struct{}
	token      azcore.AccessToken
}

func (a *cliAuth) GetAuth(ctx context.Context) (string, error) {
	select {
	case a.gate <- struct{}{}:
		defer func() { <-a.gate }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	now := time.Now()
	if now.Add(2*time.Minute).Before(a.token.ExpiresOn) && (a.token.RefreshOn.IsZero() || now.Before(a.token.RefreshOn)) {
		return "Bearer " + a.token.Token, nil
	}

	// A caller-supplied deadline gives slow CLI startups more than the SDK's
	// default ten seconds while respecting earlier Terraform cancellation.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	token, err := a.credential.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{devOpsScope}})
	if ctx.Err() != nil {
		return "", fmt.Errorf("Azure CLI token request did not complete: %w", ctx.Err())
	}
	if err != nil {
		if strings.Contains(err.Error(), "signal: killed") {
			return "", errors.New("Azure CLI token request was terminated. Check the runner's time and memory limits")
		}
		return "", fmt.Errorf("Azure CLI token request failed: %w", err)
	}
	if token.Token == "" || !time.Now().Before(token.ExpiresOn) {
		return "", errors.New("Azure CLI returned an empty or expired token. Check the active Azure CLI login")
	}
	a.token = token
	return "Bearer " + token.Token, nil
}
