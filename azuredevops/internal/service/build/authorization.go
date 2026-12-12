package build

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
)

type authorizationTarget struct {
	project  string
	kind     string
	resource string
}

// Azure DevOps updates the permission list for a resource as a unit. Independent
// pipeline grants to the same resource must therefore share a writer lock.
var authorizationWriters sync.Map

func (target authorizationTarget) acquire(ctx context.Context) (func(), error) {
	key := authorizationTarget{strings.ToLower(target.project), strings.ToLower(target.kind), strings.ToLower(target.resource)}
	done := make(chan struct{})
	for {
		current, busy := authorizationWriters.LoadOrStore(key, done)
		if !busy {
			return func() {
				authorizationWriters.Delete(key)
				close(done)
			}, nil
		}
		select {
		case <-current.(chan struct{}):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Only replay a write for the specific transient Azure DevOps error. Once a
// write succeeds, wait for the requested grant to propagate using reads alone.
func (target authorizationTarget) change(ctx context.Context, timeout time.Duration, write func(context.Context) error, confirm func(context.Context) (bool, error)) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	release, err := target.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()

	// Keep the lock until the last API call returns, even on cancellation.
	written := false
	for delay := 500 * time.Millisecond; ; delay = min(delay*2, 10*time.Second) {
		if ctx.Err() != nil {
			if err != nil {
				return fmt.Errorf("%w: %w", ctx.Err(), err)
			}
			return fmt.Errorf("waiting for authorization for %s %q in project %q: %w", target.kind, target.resource, target.project, ctx.Err())
		}
		if !written {
			err = write(ctx)
			written = err == nil
		}
		if written {
			if confirm == nil {
				return nil
			}
			var visible bool
			visible, err = confirm(ctx)
			if visible && err == nil {
				return nil
			}
		}

		if err != nil && !retryAuthorizationError(err, written) {
			return err
		}
		select {
		case <-ctx.Done():
		case <-time.After(delay):
		}
	}
}

func retryAuthorizationError(err error, written bool) bool {
	if written && utils.ResponseWasStatusCode(err, http.StatusNotFound) {
		return true
	}
	if api, ok := err.(azuredevops.WrappedError); ok && api.StatusCode != nil && *api.StatusCode < 500 {
		return false
	}
	return strings.HasPrefix(err.Error(), "TF400898:")
}
