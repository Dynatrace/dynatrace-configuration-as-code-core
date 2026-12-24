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
	"net/http"
	"slices"
	"time"
)

// RedactedFieldValue replaces the value of every redacted header or trailer field in what an [HTTPListener] receives.
const RedactedFieldValue = "REDACTED"

// Request fields may carry credentials under any name, so only these keep their value.
var visibleRequestFields = []string{"Accept", "Accept-Encoding", "Content-Encoding", "Content-Length", "Content-Type", "User-Agent"}

// Response fields are rarely secret and include useful rate-limit and tracing details, so only these are redacted.
var redactedResponseFields = []string{"Set-Cookie"}

// RequestResponse represents a recorded HTTP request and response.
type RequestResponse struct {
	ID        string         // ID to identify and correlate requests to responses
	Timestamp time.Time      // Timestamp of the recorded request/response
	Request   *http.Request  // HTTP request
	Response  *http.Response // HTTP response
	Error     error          // Error, if any, during request/response
}

// IsRequest checks if the RequestResponse value represents an HTTP request.
//
// It returns a pointer to an http.Request and true if the RequestResponse contains a request.
// If the RequestResponse does not contain a request, it returns nil and false.
func (r *RequestResponse) IsRequest() (*http.Request, bool) {
	if r.Request != nil {
		return r.Request, true
	}
	return nil, false
}

// IsResponse checks if the RequestResponse value represents an HTTP response.
//
// It returns a pointer to an http.Response and true if the RequestResponse contains a response.
// If the RequestResponse does not contain a response, it returns nil and false.
func (r *RequestResponse) IsResponse() (*http.Response, bool) {
	if r.Response != nil {
		return r.Response, true
	}
	return nil, false
}

// HTTPListener is a struct that can be used to listen for HTTP requests and responses
// and invoke a user-defined callback function.
// The callback receives copies in which every request header and trailer field except a few harmless ones (such as
// Content-Type and User-Agent), and the Set-Cookie response header and trailer field, are set to [RedactedFieldValue].
type HTTPListener struct {
	Callback func(response RequestResponse)
}

// onRequest is a method of HTTPListener that is called when an HTTP request is received.
// It invokes the user-defined callback function with the request information.
func (r *HTTPListener) onRequest(id string, req *http.Request) {
	if r != nil {
		r.Callback(RequestResponse{ID: id, Timestamp: time.Now(), Request: redactRequest(req)})
	}
}

// onResponse is a method of HTTPListener that is called when an HTTP response is received.
// It invokes the user-defined callback function with the response information.
func (r *HTTPListener) onResponse(id string, resp *http.Response, err error) {
	if r != nil {
		reqResp := RequestResponse{ID: id, Timestamp: time.Now(), Response: redactResponse(resp), Error: err}
		r.Callback(reqResp)
	}
}

func redactRequest(req *http.Request) *http.Request {
	if req == nil {
		return nil
	}
	redacted := req.Clone(req.Context())
	redacted.Header = redactFields(req.Header, shouldRedactRequestField)
	redacted.Trailer = redactFields(req.Trailer, shouldRedactRequestField)
	redacted.Response = redactResponse(req.Response)
	return redacted
}

// The response's request is the one the transport actually sent, so it carries the Authorization header
// that an authenticating transport such as oauth2's added; on redirects, it links back to the previous hops.
func redactResponse(resp *http.Response) *http.Response {
	if resp == nil {
		return nil
	}
	redacted := *resp
	redacted.Header = redactFields(resp.Header, shouldRedactResponseField)
	redacted.Trailer = redactFields(resp.Trailer, shouldRedactResponseField)
	redacted.Request = redactRequest(resp.Request)
	return &redacted
}

func shouldRedactRequestField(canonicalKey string) bool {
	return !slices.Contains(visibleRequestFields, canonicalKey)
}

func shouldRedactResponseField(canonicalKey string) bool {
	return slices.Contains(redactedResponseFields, canonicalKey)
}

// fields holds either header or trailer fields; both use the http.Header type.
func redactFields(fields http.Header, shouldRedact func(canonicalKey string) bool) http.Header {
	redacted := fields.Clone()
	for key := range redacted {
		if shouldRedact(http.CanonicalHeaderKey(key)) {
			redacted[key] = []string{RedactedFieldValue}
		}
	}
	return redacted
}
