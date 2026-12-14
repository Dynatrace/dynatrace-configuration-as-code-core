// @license
// Copyright 2025 Dynatrace LLC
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

package slo

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
)

const (
	endpointPath      = "platform/slo/v1/slos"
	resource          = "slo"
	urlCreationErrMsg = "failed to construct URL"
)

var idValidationErr = api.ValidationError{Resource: resource, Field: "id", Reason: "is empty"}

func NewClient(client *rest.Client) *Client {
	c := &Client{
		restClient: client,
	}
	return c
}

type Client struct {
	restClient *rest.Client
}

func (c *Client) List(ctx context.Context) (api.PagedListResponse, error) {
	var retVal api.PagedListResponse

	for hasNextPage, nextPageKey := true, ""; hasNextPage; {
		var listResponse api.ListResponse
		var err error

		nextPageKey, listResponse, err = listPage(ctx, c, nextPageKey)
		if err != nil {
			return nil, err
		}

		retVal = append(retVal, listResponse)
		hasNextPage = nextPageKey != ""
	}

	return retVal, nil

}

func listPage(ctx context.Context, c *Client, pageKey string) (string, api.ListResponse, error) {
	ro := rest.RequestOptions{}
	if pageKey != "" {
		ro.QueryParams = url.Values{"page-key": {pageKey}}
	}

	resp, err := c.restClient.GET(ctx, endpointPath, ro)
	if err != nil {
		return "", api.ListResponse{}, api.ClientError{Resource: resource, Operation: http.MethodGet, Wrapped: err}
	}

	return processListResponse(resp)
}

func (c *Client) Get(ctx context.Context, id string) (api.Response, error) {
	if id == "" {
		return api.Response{}, idValidationErr
	}

	path, err := api.JoinPath(endpointPath, id)
	if err != nil {
		return api.Response{}, api.RuntimeError{Resource: resource, Identifier: id, Reason: urlCreationErrMsg, Wrapped: err}
	}

	httpResp, err := c.restClient.GET(ctx, path, rest.RequestOptions{})
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: id, Operation: http.MethodGet, Wrapped: err}
	}

	resp, err := api.NewResponseFromHTTPResponse(httpResp)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: id, Operation: http.MethodGet, Wrapped: err}
	}
	return resp, nil
}

func (c *Client) Create(ctx context.Context, body []byte) (api.Response, error) {
	httpResp, err := c.restClient.POST(ctx, endpointPath, bytes.NewReader(body), rest.RequestOptions{})
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Operation: http.MethodPost, Wrapped: err}
	}

	resp, err := api.NewResponseFromHTTPResponse(httpResp)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Operation: http.MethodPost, Wrapped: err}
	}
	return resp, nil
}

func (c *Client) Update(ctx context.Context, id string, body []byte) (api.Response, error) {
	if id == "" {
		return api.Response{}, idValidationErr
	}

	getResp, err := c.Get(ctx, id)
	if err != nil {
		return api.Response{}, err
	}

	version, err := getOptimisticLockingVersion(getResp)
	if err != nil {
		return api.Response{}, api.RuntimeError{Resource: resource, Identifier: id, Reason: "failed to read optimistic locking version", Wrapped: err}
	}

	path, err := api.JoinPath(endpointPath, id)
	if err != nil {
		return api.Response{}, api.RuntimeError{Resource: resource, Identifier: id, Reason: urlCreationErrMsg, Wrapped: err}
	}

	httpResp, err := c.restClient.PUT(ctx, path, bytes.NewReader(body), rest.RequestOptions{
		QueryParams: url.Values{"optimistic-locking-version": []string{version}},
	})
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: id, Operation: http.MethodPut, Wrapped: err}
	}

	resp, err := api.NewResponseFromHTTPResponse(httpResp)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: id, Operation: http.MethodPut, Wrapped: err}
	}
	return resp, nil
}

func (c *Client) Delete(ctx context.Context, id string) (api.Response, error) {
	if id == "" {
		return api.Response{}, idValidationErr
	}

	getResp, err := c.Get(ctx, id)
	if err != nil {
		return api.Response{}, err
	}

	version, err := getOptimisticLockingVersion(getResp)
	if err != nil {
		return api.Response{}, api.RuntimeError{Resource: resource, Identifier: id, Reason: "failed to read optimistic locking version", Wrapped: err}
	}

	path, err := api.JoinPath(endpointPath, id)
	if err != nil {
		return api.Response{}, api.RuntimeError{Resource: resource, Identifier: id, Reason: urlCreationErrMsg, Wrapped: err}
	}

	httpResp, err := c.restClient.DELETE(ctx, path, rest.RequestOptions{
		QueryParams: url.Values{"optimistic-locking-version": []string{version}},
	})
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: id, Operation: http.MethodDelete, Wrapped: err}
	}

	resp, err := api.NewResponseFromHTTPResponse(httpResp)
	if err != nil {
		return api.Response{}, api.ClientError{Resource: resource, Identifier: id, Operation: http.MethodDelete, Wrapped: err}
	}
	return resp, nil
}

func getOptimisticLockingVersion(resp api.Response) (string, error) {
	var body struct {
		Version string `json:"version"`
	}

	if err := json.Unmarshal(resp.Data, &body); err != nil {
		return "", err
	}

	return body.Version, nil
}

func processListResponse(httpResponse *http.Response) (string, api.ListResponse, error) {
	resp, err := api.NewResponseFromHTTPResponse(httpResponse)
	if err != nil {
		return "", api.ListResponse{}, api.ClientError{Resource: resource, Operation: http.MethodGet, Wrapped: err}
	}

	var s struct {
		NextPage string            `json:"nextPageKey"`
		Data     []json.RawMessage `json:"slos"`
	}

	if err := json.Unmarshal(resp.Data, &s); err != nil {
		return "", api.ListResponse{}, api.RuntimeError{Resource: resource, Reason: "unmarshalling failed", Wrapped: err}
	}

	var data [][]byte
	for _, it := range s.Data {
		data = append(data, it)
	}

	return s.NextPage, api.ListResponse{
		StatusCode: resp.StatusCode,
		Header:     resp.Header,
		Data:       nil,
		Request:    resp.Request,
		Objects:    data,
	}, nil
}
