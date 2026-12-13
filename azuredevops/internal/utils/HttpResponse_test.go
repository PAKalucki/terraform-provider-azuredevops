package utils

import (
	"errors"
	"fmt"
	"testing"

	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/stretchr/testify/require"
)

func TestResponseContainsStatusMessage(t *testing.T) {
	cases := []struct {
		Name               string
		Error              error
		StatusMessageRegex string
		Result             bool
	}{
		{
			Name:               "ProjectNotFound",
			Error:              GetError(400, "VS800075: The project with id"),
			StatusMessageRegex: "VS800075",
			Result:             true,
		},
		{
			Name:               "RandomError",
			Error:              GetError(400, "VS800075: The project with id"),
			StatusMessageRegex: "VS800076",
			Result:             false,
		},
		{
			Name:               "MissingMessage",
			Error:              azuredevops.WrappedError{},
			StatusMessageRegex: "VS800076",
			Result:             false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			result := ResponseContainsStatusMessage(tc.Error, tc.StatusMessageRegex)

			if result != tc.Result {
				t.Errorf("ResponseContainsStatusMessage returned unexpected result.")
			}
		})
	}
}

func TestResponseWasNotFound(t *testing.T) {
	cases := []struct {
		Name   string
		Error  error
		Result bool
	}{
		{
			Name:   "NoStatus",
			Error:  azuredevops.WrappedError{},
			Result: false,
		},
		{
			Name:   "404NotFound",
			Error:  GetError(404, ""),
			Result: true,
		},
		{
			Name:   "400NotFound",
			Error:  GetError(400, "VS800075: The project with id"),
			Result: true,
		},
		{
			Name:   "400FieldNotFound",
			Error:  GetError(400, "VS402806: Work item type does not contain field"),
			Result: true,
		},
		{
			Name:   "400Different",
			Error:  GetError(400, "Some different issue"),
			Result: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			result := ResponseWasNotFound(tc.Error)

			if result != tc.Result {
				t.Errorf("ResponseWasNotFound returned unexpected result.")
			}
		})
	}
}

func GetError(statusCode int, message string) azuredevops.WrappedError {
	return azuredevops.WrappedError{
		StatusCode: &statusCode,
		Message:    &message,
	}
}

func TestResponseSDKErrorShapes(t *testing.T) {
	kind := "MissingField"
	absent := GetError(400, "VS402806: missing field")
	absent.TypeKey = &kind
	for _, err := range []error{absent, &absent, fmt.Errorf("read: %w", absent), fmt.Errorf("read: %w", &absent)} {
		require.True(t, ResponseWasNotFound(err))
		require.True(t, ResponseWasTypeKey(err, kind))
		require.False(t, ResponseWasStatusCode(err, 404))
	}
	var empty *azuredevops.WrappedError
	for _, err := range []error{nil, empty, errors.New("404 Not Found"), &azuredevops.WrappedError{}, GetError(403, "VS800075"), GetError(400, "unrelated"), errors.Join(GetError(404, ""), GetError(500, ""))} {
		require.False(t, ResponseWasNotFound(err))
	}
}
