package utils

import (
	"errors"
	"net/http"
	"strings"

	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
)

// SDKError returns the first Azure DevOps error in a single error chain.
// The SDK returns values for JSON errors and pointers for empty responses.
// A joined error can describe unrelated failures, so never use one of its
// causes alone to conclude that an object is gone.
func SDKError(err error) *azuredevops.WrappedError {
	for err != nil {
		switch e := err.(type) {
		case azuredevops.WrappedError:
			return &e
		case *azuredevops.WrappedError:
			return e
		}
		err = errors.Unwrap(err)
	}
	return nil
}

// ResponseWasNotFound also recognizes the service's missing project and
// missing work item field codes, which are returned with HTTP 400.
func ResponseWasNotFound(err error) bool {
	e := SDKError(err)
	if e == nil || e.StatusCode == nil {
		return false
	}
	switch *e.StatusCode {
	case http.StatusNotFound:
		return true
	case http.StatusBadRequest:
		return ResponseContainsStatusMessage(e, "VS800075", "VS402806")
	}
	return false
}

func ResponseWasStatusCode(err error, statusCode int) bool {
	e := SDKError(err)
	return e != nil && e.StatusCode != nil && *e.StatusCode == statusCode
}

func ResponseContainsStatusMessage(err error, statusMessages ...string) bool {
	e := SDKError(err)
	if e == nil || e.Message == nil {
		return false
	}
	for _, message := range statusMessages {
		if strings.Contains(*e.Message, message) {
			return true
		}
	}
	return false
}

func ResponseWasTypeKey(err error, typeKey string) bool {
	e := SDKError(err)
	return e != nil && e.TypeKey != nil && *e.TypeKey == typeKey
}
