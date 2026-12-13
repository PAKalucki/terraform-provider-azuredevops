// --------------------------------------------------------------------------------------------
// Copyright (c) Microsoft Corporation. All rights reserved.
// Licensed under the MIT License.
// --------------------------------------------------------------------------------------------
// Adapted for this fork to retain the role assignment returned by the API.
// --------------------------------------------------------------------------------------------

package securityroles

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
)

type Client interface {
	DeleteSecurityRoleAssignment(ctx context.Context, args *DeleteSecurityRoleAssignmentArgs) error
	ListSecurityRoleDefinitions(ctx context.Context, args *ListSecurityRoleDefinitionsArgs) (*[]SecurityRoleDefinition, error)
	ListSecurityRoleAssignments(ctx context.Context, args *ListSecurityRoleAssignmentsArgs) (*[]SecurityRoleAssignment, error)
	GetSecurityRoleAssignment(ctx context.Context, args *GetSecurityRoleAssignmentArgs) (*SecurityRoleAssignment, error)
	SetSecurityRoleAssignment(ctx context.Context, args *SetSecurityRoleAssignmentArgs) (*SecurityRoleAssignment, error)
}

type ClientImpl struct {
	Client azuredevops.Client
}

func NewClient(ctx context.Context, connection *azuredevops.Connection) Client {
	client := connection.GetClientByUrl(connection.BaseUrl)
	return &ClientImpl{
		Client: *client,
	}
}

// Arguments for the ListSecurityRoleDefinitions function
type ListSecurityRoleDefinitionsArgs struct {
	Scope *string
}

func (client *ClientImpl) ListSecurityRoleDefinitions(ctx context.Context, args *ListSecurityRoleDefinitionsArgs) (*[]SecurityRoleDefinition, error) {
	routeValues := make(map[string]string)
	if args == nil {
		return nil, &azuredevops.ArgumentNilError{ArgumentName: "args.ScopeId"}
	}
	routeValues["scopeId"] = *args.Scope

	queryParams := url.Values{}

	locationId, err := uuid.Parse("f4cc9a86-453c-48d2-b44d-d3bd5c105f4f")
	if err != nil {
		return nil, err
	}

	resp, err := client.Client.Send(ctx, http.MethodGet, locationId, "7.1-preview.1", routeValues, queryParams, nil, "", "application/json", nil)
	if err != nil {
		return nil, err
	}

	var responseValue []SecurityRoleDefinition
	err = client.Client.UnmarshalCollectionBody(resp, &responseValue)
	return &responseValue, err
}

// Arguments for the ListSecurityRoleAssignmentsArgs function
type ListSecurityRoleAssignmentsArgs struct {
	Scope      *string
	ResourceId *string
}

func (client *ClientImpl) ListSecurityRoleAssignments(ctx context.Context, args *ListSecurityRoleAssignmentsArgs) (*[]SecurityRoleAssignment, error) {
	routeValues := make(map[string]string)
	if args == nil {
		return nil, &azuredevops.ArgumentNilError{ArgumentName: "args.ScopeId"}
	}

	resId := args.ResourceId

	routeValues["scopeId"] = *args.Scope
	routeValues["resource"] = "roleassignments"
	routeValues["resourceId"] = *resId

	queryParams := url.Values{}

	locationId, err := uuid.Parse("9461c234-c84c-4ed2-b918-2f0f92ad0a35")
	if err != nil {
		return nil, err
	}

	resp, err := client.Client.Send(ctx, http.MethodGet, locationId, "7.1-preview.1", routeValues, queryParams, nil, "", "application/json", nil)
	if err != nil {
		return nil, err
	}

	var responseValue []SecurityRoleAssignment
	err = client.Client.UnmarshalCollectionBody(resp, &responseValue)

	return &responseValue, err
}

// Arguments for the GetSecurityRoleAssignmentArgs function
type GetSecurityRoleAssignmentArgs struct {
	Scope      *string
	ResourceId *string
	IdentityId *uuid.UUID
}

func (client *ClientImpl) GetSecurityRoleAssignment(ctx context.Context, args *GetSecurityRoleAssignmentArgs) (*SecurityRoleAssignment, error) {
	if args == nil {
		return nil, &azuredevops.ArgumentNilError{ArgumentName: "args.ScopeId"}
	}

	assignments, err := client.ListSecurityRoleAssignments(ctx, &ListSecurityRoleAssignmentsArgs{
		Scope:      args.Scope,
		ResourceId: args.ResourceId,
	})
	if err != nil {
		return nil, err
	}

	var responseValue SecurityRoleAssignment
	for _, assignment := range *assignments {
		if assignment.Identity != nil && assignment.Identity.ID != nil && strings.EqualFold(*assignment.Identity.ID, args.IdentityId.String()) {
			responseValue = assignment
			if assignment.Access == nil || !strings.EqualFold(*assignment.Access, "inherited") {
				break
			}
		}
	}

	return &responseValue, err
}

// Arguments for the SetSecurityRoleAssignment function
type SetSecurityRoleAssignmentArgs struct {
	Scope      *string
	ResourceId *string
	IdentityId *uuid.UUID
	RoleName   *string
}

func (client *ClientImpl) SetSecurityRoleAssignment(ctx context.Context, args *SetSecurityRoleAssignmentArgs) (*SecurityRoleAssignment, error) {
	if args == nil || args.Scope == nil || args.ResourceId == nil || args.IdentityId == nil || args.RoleName == nil {
		return nil, &azuredevops.ArgumentNilError{ArgumentName: "role assignment"}
	}
	routeValues := map[string]string{
		"scopeId":    *args.Scope,
		"resource":   "roleassignments",
		"resourceId": *args.ResourceId,
	}
	body, err := json.Marshal([]SetRoleAssignmentPayload{{UserID: args.IdentityId, RoleName: args.RoleName}})
	if err != nil {
		return nil, err
	}
	locationId := uuid.MustParse("9461c234-c84c-4ed2-b918-2f0f92ad0a35")
	resp, err := client.Client.Send(ctx, http.MethodPut, locationId, "7.1-preview.1", routeValues, nil, bytes.NewReader(body), "application/json", "application/json", nil)
	if err != nil {
		return nil, err
	}
	if resp == nil || resp.Body == nil {
		return nil, nil
	}
	defer resp.Body.Close()
	return readAssignmentResponse(resp.Body, *args.IdentityId)
}

func readAssignmentResponse(body io.Reader, id uuid.UUID) (*SecurityRoleAssignment, error) {
	var result struct {
		Count *int                     `json:"count"`
		Value []SecurityRoleAssignment `json:"value"`
	}
	if err := json.NewDecoder(body).Decode(&result); err != nil {
		if err == io.EOF {
			return nil, nil // Older servers can return no body. Poll the list.
		}
		return nil, fmt.Errorf("decoding role assignment: %w", err)
	}
	if result.Count != nil && *result.Count == 0 {
		return nil, fmt.Errorf("the identity was not recognized by Azure DevOps. Ensure you are using the internal identity ID (storage key).")
	}
	for i := range result.Value {
		assignment := &result.Value[i]
		if assignment.Identity != nil && assignment.Identity.ID != nil && strings.EqualFold(*assignment.Identity.ID, id.String()) {
			return assignment, nil
		}
	}
	return nil, nil
}

// Arguments for the SetSecurityRoleAssignment function
type DeleteSecurityRoleAssignmentArgs struct {
	Scope      *string
	ResourceId *string
	IdentityId *uuid.UUID
}

func (client *ClientImpl) DeleteSecurityRoleAssignment(ctx context.Context, args *DeleteSecurityRoleAssignmentArgs) error {
	if args == nil {
		return &azuredevops.ArgumentNilError{ArgumentName: "args.ScopeId"}
	}
	routeValues := make(map[string]string)
	resId := args.ResourceId

	routeValues["scopeId"] = *args.Scope
	routeValues["resource"] = "roleassignments"
	routeValues["resourceId"] = *resId

	bodyParams := []string{args.IdentityId.String()}

	body, marshalErr := json.Marshal(bodyParams)
	if marshalErr != nil {
		return marshalErr
	}

	locationId, err := uuid.Parse("9461c234-c84c-4ed2-b918-2f0f92ad0a35")
	if err != nil {
		return err
	}

	_, err = client.Client.Send(ctx, http.MethodPatch, locationId, "7.1-preview.1", routeValues, nil, bytes.NewReader(body), "application/json", "", nil)
	if err != nil {
		return err
	}

	return nil
}
