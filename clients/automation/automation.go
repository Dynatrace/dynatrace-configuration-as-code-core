/*
 * @license
 * Copyright 2023 Dynatrace LLC
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 * http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
)

// Resource specifies information about a specific resource
type Resource struct {
	// Path is the API path to be used for this resource
	Path string
	// GetPath returns the URL path for single-resource GET requests given a resource ID.
	// If nil, the Get method falls back to api.JoinPath(Path, id).
	GetPath func(id string) (string, error)
}

// ResourceType enumerates different kind of resources
type ResourceType int

const (
	Workflows ResourceType = iota
	BusinessCalendars
	SchedulingRules
)

var (
	resourceNames = map[ResourceType]string{
		Workflows:         "automation workflows",
		BusinessCalendars: "automation business calendars",
		SchedulingRules:   "automation scheduling rules",
	}

	resources = map[ResourceType]Resource{
		Workflows: {
			Path: "/platform/automation/v1/workflows",
			GetPath: func(id string) (string, error) {
				return api.JoinPath("/platform/automation/v1/workflows", id)
			},
		},
		BusinessCalendars: {Path: "/platform/automation/v1/business-calendars"},
		SchedulingRules:   {Path: "/platform/automation/v1/scheduling-rules"},
	}
)

const urlCreationErrMsg = "failed to construct URL"

// idValidationErr returns the validation error for an operation requiring an id that was called with an empty id.
func idValidationErr(resourceType ResourceType) api.ValidationError {
	return api.ValidationError{Resource: resourceNames[resourceType], Field: "id", Reason: "is empty"}
}

type listResponse struct {
	Count   int               `json:"count"`
	Objects []json.RawMessage `json:"results"`
}

type listNextResult struct {
	api.ListResponse
	Count         int
	WfAdminAccess bool
}

// NewClient creates and returns a new instance a client which is used for interacting
// with automation resources.
//
// Parameters:
//
//   - client: A REST client used for making HTTP requests to interact with automation resources.
//
// Returns:
//
//   - *Client: A new instance of the Client type initialized with the provided REST client and resources.
func NewClient(client *rest.Client) *Client {
	c := &Client{
		restClient: client,
	}

	return c
}

// Client can be used to interact with the Automation API
type Client struct {
	restClient *rest.Client
}

// Get retrieves a single automation object based on the specified resource type and ID.
//
// It checks if the ID is non-empty, and if not, returns an error.
//
// Parameters:
//
//   - ctx: The context for the HTTP request.
//   - resourceType: The type of the resource to retrieve.
//   - id: The unique identifier of the object to retrieve.
//
// Returns:
//
//   - Response: A Response containing the result of the HTTP operation, including status code and data.
//   - error: An error if the HTTP call fails or another error happened.
func (a Client) Get(ctx context.Context, resourceType ResourceType, id string) (api.Response, error) {
	if id == "" {
		return api.Response{}, idValidationErr(resourceType)
	}

	resourceName := resourceNames[resourceType]
	r := resources[resourceType]
	getPath := r.GetPath
	if getPath == nil {
		getPath = func(id string) (string, error) {
			return api.JoinPath(r.Path, id)
		}
	}
	path, err := getPath(id)
	if err != nil {
		return api.Response{}, api.RuntimeError{Resource: resourceName, Identifier: id, Reason: urlCreationErrMsg, Wrapped: err}
	}

	httpResp, err := a.makeRequestWithAdminAccess(resourceType, func(options rest.RequestOptions) (*http.Response, error) {
		return a.restClient.GET(ctx, path, options)
	})
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resourceName, Identifier: id, Operation: http.MethodGet, Wrapped: err}
	}

	resp, err := api.NewResponseFromHTTPResponse(httpResp)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resourceName, Identifier: id, Operation: http.MethodGet, Wrapped: err}
	}
	return resp, nil
}

// Create creates a new automation object based on the specified resource type.
//
// Parameters:
//
//   - ctx: The context for the HTTP request.
//   - resourceType: The type of the resource to retrieve.
//   - data: the data of the resource
//
// Returns:
//
//   - Response: A Response containing the result of the HTTP operation, including status code and data.
//   - error: An error if the HTTP call fails or another error happened.
func (a Client) Create(ctx context.Context, resourceType ResourceType, data []byte) (api.Response, error) {
	resourceName := resourceNames[resourceType]
	httpResp, err := a.makeRequestWithAdminAccess(resourceType, func(options rest.RequestOptions) (*http.Response, error) {
		return a.restClient.POST(ctx, resources[resourceType].Path, bytes.NewReader(data), options)
	})
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resourceName, Operation: http.MethodPost, Wrapped: err}
	}

	resp, err := api.NewResponseFromHTTPResponse(httpResp)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resourceName, Operation: http.MethodPost, Wrapped: err}
	}
	return resp, nil
}

// Update updates an automation object based on the specified resource type and id
//
// Parameters:
//
//   - ctx: The context for the HTTP request.
//   - resourceType: The type of the resource to retrieve.
//   - id: the id of the resource to be updated
//   - data: the updated data
//
// Returns:
//
//   - Response: A Response containing the result of the HTTP operation, including status code and data.
//   - error: An error if the HTTP call fails or another error happened.
func (a Client) Update(ctx context.Context, resourceType ResourceType, id string, data []byte) (api.Response, error) {
	if id == "" {
		return api.Response{}, idValidationErr(resourceType)
	}

	resourceName := resourceNames[resourceType]
	if err := rmIDField(&data); err != nil {
		return api.Response{}, api.RuntimeError{Resource: resourceName, Identifier: id, Reason: "unable to remove id field from payload", Wrapped: err}
	}
	path, err := api.JoinPath(resources[resourceType].Path, id)
	if err != nil {
		return api.Response{}, api.RuntimeError{Resource: resourceName, Identifier: id, Reason: urlCreationErrMsg, Wrapped: err}
	}

	httpResp, err := a.makeRequestWithAdminAccess(resourceType, func(options rest.RequestOptions) (*http.Response, error) {
		return a.restClient.PUT(ctx, path, bytes.NewReader(data), options)
	})
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resourceName, Identifier: id, Operation: http.MethodPut, Wrapped: err}
	}

	resp, err := api.NewResponseFromHTTPResponse(httpResp)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resourceName, Identifier: id, Operation: http.MethodPut, Wrapped: err}
	}
	return resp, nil
}

// List retrieves a list of automation objects of the specified resource
//
// The function sends multiple HTTP GET requests to fetch paginated data. It continues making requests
// until the total number of objects retrieved matches the expected count provided by the server.
//
// The result is returned as a slice of ListResponse objects. Each ListResponse contains information about
// the HTTP response, including the status code, response data, and request details. The objects retrieved
// from each paginated request are stored as byte slices within the ListResponse.
//
// Parameters:
//   - ctx: A context.Context for controlling the request lifecycle.
//   - resourceType: The type of resource to list.
//
// Returns:
//
//   - ListResponse: A ListResponse which is an api.PagedListResponse containing all objects fetched from the api
//   - error: An error if the HTTP call fails or another error happened.
func (a Client) List(ctx context.Context, resourceType ResourceType) (api.PagedListResponse, error) {
	// retVal are the collected paginated API responses
	var retVal api.PagedListResponse

	// result is the latest API response received
	totalCount := 1 // ensure starting condition is met, after the first API call this will be actual total count of objects
	retrieved := 0

	wfAdminAccess := resourceType == Workflows // only use admin access for workflows

	for retrieved < totalCount {
		if nextResult, err := a.listPage(ctx, resourceType, wfAdminAccess, retrieved); err != nil {
			return api.PagedListResponse{}, err
		} else {
			if wfAdminAccess && !nextResult.WfAdminAccess {
				wfAdminAccess = false
				continue
			}

			totalCount = nextResult.Count
			retrieved += len(nextResult.Objects)
			retVal = append(retVal, nextResult.ListResponse)
		}
	}

	return retVal, nil
}

func (a Client) listPage(ctx context.Context, resourceType ResourceType, wfAdminAccess bool, offset int) (listNextResult, error) {
	opts := rest.RequestOptions{
		QueryParams: url.Values{
			"offset": []string{strconv.Itoa(offset)},
		},
	}
	if wfAdminAccess {
		opts.QueryParams["adminAccess"] = []string{"true"}
	}

	resourceName := resourceNames[resourceType]
	resp, err := a.restClient.GET(ctx, resources[resourceType].Path, opts)
	if err != nil {
		return listNextResult{}, api.ClientError{Resource: resourceName, Operation: http.MethodGet, Wrapped: err}
	}
	res, err := api.NewResponseFromHTTPResponse(resp)
	if err != nil {
		var apiErr api.APIError
		// if Workflow API rejected the initial request with admin permissions -> retry without
		if wfAdminAccess && errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusForbidden {
			return listNextResult{WfAdminAccess: false}, nil
		}
		return listNextResult{}, api.ClientError{Resource: resourceName, Operation: http.MethodGet, Wrapped: err}
	}

	result, err := unmarshalJSONList(res.Data)
	if err != nil {
		return listNextResult{}, api.RuntimeError{Resource: resourceName, Reason: "unmarshalling failed", Wrapped: err}
	}

	b := make([][]byte, len(result.Objects))
	for i, v := range result.Objects {
		b[i], _ = v.MarshalJSON() // marshalling the JSON back to JSON will not fail
	}

	return listNextResult{
		api.ListResponse{
			StatusCode: resp.StatusCode,
			Data:       res.Data,
			Request: rest.RequestInfo{
				Method: resp.Request.Method,
				URL:    resp.Request.URL.String(),
			},
			Objects: b,
		},
		result.Count,
		wfAdminAccess,
	}, nil
}

func (a Client) makeRequestWithAdminAccess(resourceType ResourceType, request func(options rest.RequestOptions) (*http.Response, error)) (*http.Response, error) {
	if resourceType == Workflows {
		opts := rest.RequestOptions{
			QueryParams: url.Values{"adminAccess": []string{"true"}},
		}
		resp, err := request(opts)
		if err != nil {
			return nil, err
		}
		if resp != nil && resp.StatusCode == http.StatusForbidden {
			resp.Body.Close()
			return request(rest.RequestOptions{})
		}
		return resp, err
	}

	return request(rest.RequestOptions{})
}

// Delete removes an automation object of the specified resource type by its unique identifier (ID).
//
// If the initial DELETE request results in a forbidden status code (HTTP 403) for Workflows, it retries
// the request without the "adminAccess" parameter.
//
// Parameters:
//   - ctx: A context.Context for controlling the request lifecycle.
//   - resourceType: The type of resource from which to delete the object.
//   - id: The unique identifier (ID) of the object to delete.
//
// Returns:
//
//   - Response: A Response containing the result of the HTTP operation, including status code and data.
//   - error: An error if the HTTP call fails or another error happened.
func (a Client) Delete(ctx context.Context, resourceType ResourceType, id string) (api.Response, error) {
	if id == "" {
		return api.Response{}, idValidationErr(resourceType)
	}

	resourceName := resourceNames[resourceType]
	path, err := api.JoinPath(resources[resourceType].Path, id)
	if err != nil {
		return api.Response{}, api.RuntimeError{Resource: resourceName, Identifier: id, Reason: urlCreationErrMsg, Wrapped: err}
	}

	httpResp, err := a.makeRequestWithAdminAccess(resourceType, func(options rest.RequestOptions) (*http.Response, error) {
		return a.restClient.DELETE(ctx, path, options)
	})
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resourceName, Identifier: id, Operation: http.MethodDelete, Wrapped: err}
	}

	resp, err := api.NewResponseFromHTTPResponse(httpResp)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resourceName, Identifier: id, Operation: http.MethodDelete, Wrapped: err}
	}
	return resp, nil
}

func unmarshalJSONList(body []byte) (listResponse, error) {
	var r listResponse
	err := json.Unmarshal(body, &r)
	if err != nil {
		return listResponse{}, fmt.Errorf("failed to unmarshal response: %w", err)
	}
	return r, nil
}

func rmIDField(data *[]byte) error {
	var m map[string]any
	err := json.Unmarshal(*data, &m)
	if err != nil {
		return err
	}
	delete(m, "id")
	*data, err = json.Marshal(m)
	if err != nil {
		return err
	}
	return nil
}
