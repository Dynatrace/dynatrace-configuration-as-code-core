// @license
// Copyright 2026 Dynatrace LLC
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package permissions

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
)

const (
	endpointConfigPath     = "platform/classic/environment-api/v2/settings/objects"
	permissionResourcePath = "permissions"
	allUsersAccessorType   = "all-users"
	resource               = "settings permissions"
)

// Validation errors returned for empty required arguments. They are api.ValidationError values, so callers can match
// them with errors.Is or match any validation failure with errors.As(err, &api.ValidationError{}).
var (
	ErrorMissingObjectID     error = api.ValidationError{Resource: resource, Field: "objectID", Reason: "is empty"}
	ErrorMissingAccessorID   error = api.ValidationError{Resource: resource, Field: "accessorID", Reason: "is empty"}
	ErrorMissingAccessorType error = api.ValidationError{Resource: resource, Field: "accessorType", Reason: "is empty"}
)

type Client struct {
	client *rest.Client
}

func NewClient(client *rest.Client) *Client {
	return &Client{client: client}
}

func (c *Client) GetAllAccessors(ctx context.Context, objectID string, adminAccess bool) (api.Response, error) {
	return c.get(ctx, objectID, "", "", adminAccess)
}

func (c *Client) GetAllUsersAccessor(ctx context.Context, objectID string, adminAccess bool) (api.Response, error) {
	return c.get(ctx, objectID, allUsersAccessorType, "", adminAccess)
}

func (c *Client) GetAccessor(ctx context.Context, objectID string, accessorType string, accessorID string, adminAccess bool) (api.Response, error) {
	if err := validateAccessor(accessorType, accessorID); err != nil {
		return api.Response{}, err
	}

	return c.get(ctx, objectID, accessorType, accessorID, adminAccess)
}

func (c *Client) get(ctx context.Context, objectID string, accessorType string, accessorID string, adminAccess bool) (api.Response, error) {
	if objectID == "" {
		return api.Response{}, ErrorMissingObjectID
	}

	path, err := url.JoinPath(endpointConfigPath, objectID, permissionResourcePath, accessorType, accessorID)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: objectID, Operation: http.MethodGet, Wrapped: err}
	}

	httpResp, err := c.client.GET(ctx, path, getRequestOptions(adminAccess))
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: objectID, Operation: http.MethodGet, Wrapped: err}
	}

	resp, err := api.NewResponseFromHTTPResponse(httpResp)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: objectID, Operation: http.MethodGet, Wrapped: err}
	}
	return resp, nil
}

func (c *Client) Create(ctx context.Context, objectID string, adminAccess bool, body []byte) (api.Response, error) {
	if objectID == "" {
		return api.Response{}, ErrorMissingObjectID
	}

	path, err := url.JoinPath(endpointConfigPath, objectID, permissionResourcePath)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: objectID, Operation: http.MethodPost, Wrapped: err}
	}

	httpResp, err := c.client.POST(ctx, path, bytes.NewReader(body), getRequestOptions(adminAccess))
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: objectID, Operation: http.MethodPost, Wrapped: err}
	}

	resp, err := api.NewResponseFromHTTPResponse(httpResp)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: objectID, Operation: http.MethodPost, Wrapped: err}
	}
	return resp, nil
}

func (c *Client) UpdateAllUsersAccessor(ctx context.Context, objectID string, adminAccess bool, body []byte) (api.Response, error) {
	return c.update(ctx, objectID, allUsersAccessorType, "", adminAccess, body)
}

func (c *Client) UpdateAccessor(ctx context.Context, objectID string, accessorType string, accessorID string, adminAccess bool, body []byte) (api.Response, error) {
	if err := validateAccessor(accessorType, accessorID); err != nil {
		return api.Response{}, err
	}

	return c.update(ctx, objectID, accessorType, accessorID, adminAccess, body)
}

func (c *Client) update(ctx context.Context, objectID string, accessorType string, accessorID string, adminAccess bool, body []byte) (api.Response, error) {
	if objectID == "" {
		return api.Response{}, ErrorMissingObjectID
	}

	path, err := url.JoinPath(endpointConfigPath, objectID, permissionResourcePath, accessorType, accessorID)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: objectID, Operation: http.MethodPut, Wrapped: err}
	}

	httpResp, err := c.client.PUT(ctx, path, bytes.NewReader(body), getRequestOptions(adminAccess))
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: objectID, Operation: http.MethodPut, Wrapped: err}
	}

	resp, err := api.NewResponseFromHTTPResponse(httpResp)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: objectID, Operation: http.MethodPut, Wrapped: err}
	}
	return resp, nil
}

func (c *Client) DeleteAllUsersAccessor(ctx context.Context, objectID string, adminAccess bool) (api.Response, error) {
	return c.delete(ctx, objectID, allUsersAccessorType, "", adminAccess)
}

func (c *Client) DeleteAccessor(ctx context.Context, objectID string, accessorType string, accessorID string, adminAccess bool) (api.Response, error) {
	if err := validateAccessor(accessorType, accessorID); err != nil {
		return api.Response{}, err
	}

	return c.delete(ctx, objectID, accessorType, accessorID, adminAccess)
}

func (c *Client) delete(ctx context.Context, objectID string, accessorType string, accessorID string, adminAccess bool) (api.Response, error) {
	if objectID == "" {
		return api.Response{}, ErrorMissingObjectID
	}

	path, err := url.JoinPath(endpointConfigPath, objectID, permissionResourcePath, accessorType, accessorID)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: objectID, Operation: http.MethodDelete, Wrapped: err}
	}

	httpResp, err := c.client.DELETE(ctx, path, getRequestOptions(adminAccess))
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: objectID, Operation: http.MethodDelete, Wrapped: err}
	}

	resp, err := api.NewResponseFromHTTPResponse(httpResp)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: objectID, Operation: http.MethodDelete, Wrapped: err}
	}
	return resp, nil
}

func validateAccessor(accessorType string, accessorID string) error {
	if accessorType == "" {
		return ErrorMissingAccessorType
	}
	if accessorID == "" {
		return ErrorMissingAccessorID
	}
	return nil
}

func getRequestOptions(adminAccess bool) rest.RequestOptions {
	return rest.RequestOptions{
		QueryParams: url.Values{"adminAccess": []string{strconv.FormatBool(adminAccess)}},
	}
}
