// @license
// Copyright 2023 Dynatrace LLC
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

package rest

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsRequest(t *testing.T) {
	// Test when RequestResponse contains an HTTP request
	req := &http.Request{}
	rr := RequestResponse{Request: req}
	request, isRequest := rr.IsRequest()

	assert.True(t, isRequest)
	assert.Equal(t, req, request)

	// Test when RequestResponse does not contain an HTTP request
	rr = RequestResponse{}
	request, isRequest = rr.IsRequest()

	assert.False(t, isRequest)
	assert.Nil(t, request)
}

func TestIsResponse(t *testing.T) {
	// Test when RequestResponse contains an HTTP response
	resp := &http.Response{}
	rr := RequestResponse{Response: resp}
	response, isResponse := rr.IsResponse()

	assert.True(t, isResponse)
	assert.Equal(t, resp, response)

	// Test when RequestResponse does not contain an HTTP response
	rr = RequestResponse{}
	response, isResponse = rr.IsResponse()

	assert.False(t, isResponse)
	assert.Nil(t, response)
}

func TestOnRequest(t *testing.T) {
	var capturedRequest RequestResponse
	callback := func(rr RequestResponse) {
		capturedRequest = rr
	}
	listener := HTTPListener{Callback: callback}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/path", nil)
	require.NoError(t, err)
	listener.onRequest("testID", req)

	assert.Equal(t, "testID", capturedRequest.ID)
	assert.Equal(t, req, capturedRequest.Request)
}

func TestOnResponse(t *testing.T) {
	// Test the onResponse method of HTTPListener
	var capturedResponse RequestResponse
	callback := func(rr RequestResponse) {
		capturedResponse = rr
	}
	listener := HTTPListener{Callback: callback}

	resp := &http.Response{}
	err := errors.New("test error")
	listener.onResponse("testID", resp, err)

	assert.Equal(t, "testID", capturedResponse.ID)
	assert.Equal(t, resp, capturedResponse.Response)
	assert.Equal(t, err, capturedResponse.Error)
}

func captureListener(captured *[]RequestResponse) *HTTPListener {
	return &HTTPListener{Callback: func(rr RequestResponse) {
		*captured = append(*captured, rr)
	}}
}

func newRequestWithHeader(t *testing.T, header http.Header) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.com/path", nil)
	require.NoError(t, err)
	req.Header = header
	return req
}

func TestOnRequest_RedactsHeadersNotOnAllowlist(t *testing.T) {
	var captured []RequestResponse
	req := newRequestWithHeader(t, http.Header{
		"Authorization":  {"Api-Token secret"},
		"Cookie":         {"session=secret", "other=secret"},
		"X-Custom-Token": {"secret"},
	})

	captureListener(&captured).onRequest("testID", req)

	require.Len(t, captured, 1)
	assert.Equal(t, http.Header{
		"Authorization":  {RedactedFieldValue},
		"Cookie":         {RedactedFieldValue},
		"X-Custom-Token": {RedactedFieldValue},
	}, captured[0].Request.Header)
}

func TestOnRequest_KeepsAllowlistedHeaders(t *testing.T) {
	var captured []RequestResponse
	header := http.Header{
		"Accept":           {"application/json"},
		"Accept-Encoding":  {"gzip"},
		"Content-Encoding": {"gzip"},
		"Content-Length":   {"42"},
		"Content-Type":     {"application/json"},
		"User-Agent":       {"monaco/2.0"},
	}
	req := newRequestWithHeader(t, header.Clone())

	captureListener(&captured).onRequest("testID", req)

	require.Len(t, captured, 1)
	assert.Equal(t, header, captured[0].Request.Header)
}

func TestOnRequest_KeepsAllowlistedHeaderWithNonCanonicalKey(t *testing.T) {
	var captured []RequestResponse
	req := newRequestWithHeader(t, http.Header{"content-type": {"application/json"}})

	captureListener(&captured).onRequest("testID", req)

	require.Len(t, captured, 1)
	assert.Equal(t, http.Header{"content-type": {"application/json"}}, captured[0].Request.Header)
}

func TestOnRequest_RedactsTrailersNotOnAllowlist(t *testing.T) {
	var captured []RequestResponse
	req := newRequestWithHeader(t, http.Header{})
	req.Trailer = http.Header{"X-Custom-Token": {"secret"}, "Content-Type": {"application/json"}}

	captureListener(&captured).onRequest("testID", req)

	require.Len(t, captured, 1)
	assert.Equal(t, http.Header{"X-Custom-Token": {RedactedFieldValue}, "Content-Type": {"application/json"}}, captured[0].Request.Trailer)
}

func TestOnRequest_LeavesOriginalRequestUnchanged(t *testing.T) {
	var captured []RequestResponse
	req := newRequestWithHeader(t, http.Header{"Authorization": {"Api-Token secret"}})

	captureListener(&captured).onRequest("testID", req)

	assert.Equal(t, http.Header{"Authorization": {"Api-Token secret"}}, req.Header)
}

func TestOnResponse_RedactsOnlySetCookieHeader(t *testing.T) {
	var captured []RequestResponse
	resp := &http.Response{Header: http.Header{"Set-Cookie": {"session=secret"}, "X-Ratelimit-Limit": {"100"}}}

	captureListener(&captured).onResponse("testID", resp, nil)

	require.Len(t, captured, 1)
	assert.Equal(t, http.Header{"Set-Cookie": {RedactedFieldValue}, "X-Ratelimit-Limit": {"100"}}, captured[0].Response.Header)
}

func TestOnResponse_RedactsOnlySetCookieTrailer(t *testing.T) {
	var captured []RequestResponse
	resp := &http.Response{Trailer: http.Header{"Set-Cookie": {"session=secret"}, "X-Ratelimit-Limit": {"100"}}}

	captureListener(&captured).onResponse("testID", resp, nil)

	require.Len(t, captured, 1)
	assert.Equal(t, http.Header{"Set-Cookie": {RedactedFieldValue}, "X-Ratelimit-Limit": {"100"}}, captured[0].Response.Trailer)
}

func TestOnResponse_RedactsHeadersOfItsRequest(t *testing.T) {
	var captured []RequestResponse
	resp := &http.Response{Request: newRequestWithHeader(t, http.Header{"Authorization": {"Api-Token secret"}})}

	captureListener(&captured).onResponse("testID", resp, nil)

	require.Len(t, captured, 1)
	assert.Equal(t, http.Header{"Authorization": {RedactedFieldValue}}, captured[0].Response.Request.Header)
}

func TestOnResponse_RedactsHeadersOfPreviousRedirectHops(t *testing.T) {
	var captured []RequestResponse
	firstHop := newRequestWithHeader(t, http.Header{"Authorization": {"Api-Token secret"}})
	secondHop := newRequestWithHeader(t, http.Header{})
	secondHop.Response = &http.Response{Header: http.Header{"Set-Cookie": {"session=secret"}}, Request: firstHop}
	resp := &http.Response{Request: secondHop}

	captureListener(&captured).onResponse("testID", resp, nil)

	require.Len(t, captured, 1)
	redirectResponse := captured[0].Response.Request.Response
	assert.Equal(t, http.Header{"Set-Cookie": {RedactedFieldValue}}, redirectResponse.Header)
	assert.Equal(t, http.Header{"Authorization": {RedactedFieldValue}}, redirectResponse.Request.Header)
}

func TestOnResponse_LeavesOriginalResponseUnchanged(t *testing.T) {
	var captured []RequestResponse
	resp := &http.Response{
		Header:  http.Header{"Set-Cookie": {"session=secret"}},
		Request: newRequestWithHeader(t, http.Header{"Authorization": {"Api-Token secret"}}),
	}

	captureListener(&captured).onResponse("testID", resp, nil)

	assert.Equal(t, http.Header{"Set-Cookie": {"session=secret"}}, resp.Header)
	assert.Equal(t, http.Header{"Authorization": {"Api-Token secret"}}, resp.Request.Header)
}

// addAuthorizationTransport sets the Authorization header on a copy of the request, as oauth2.Transport does.
type addAuthorizationTransport struct{}

func (addAuthorizationTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	authorized := req.Clone(req.Context())
	authorized.Header.Set("Authorization", "Api-Token secret")
	return http.DefaultTransport.RoundTrip(authorized)
}

func TestClient_HTTPListener_DoesNotReceiveTokenAddedByTransport(t *testing.T) {
	var receivedAuthorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuthorization = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	baseURL, err := url.Parse(server.URL)
	require.NoError(t, err)

	var captured []RequestResponse
	client := NewClient(baseURL, &http.Client{Transport: addAuthorizationTransport{}}, WithHTTPListener(captureListener(&captured)))

	resp, err := client.GET(t.Context(), "/path", RequestOptions{})
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, "Api-Token secret", receivedAuthorization)
	require.Len(t, captured, 2)
	assert.Equal(t, RedactedFieldValue, captured[1].Response.Request.Header.Get("Authorization"))
}
