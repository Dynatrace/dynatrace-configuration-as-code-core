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

package extensions_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/extensions"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/testutils"
)

const (
	nextPageKeyParam = "next-page-key"
	pageSizeParam    = "page-size"

	extensionsPath           = "/platform/extensions/v2/extensions"
	fooPath                  = extensionsPath + "/com.dynatrace.extension.foo"
	fooMonitoringConfigsPath = fooPath + "/monitoring-configurations"
)

// newTestClient starts a test server for mux and returns a client pointing at it.
func newTestClient(t *testing.T, mux *http.ServeMux) *extensions.Client {
	t.Helper()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	return extensions.NewClient(rest.NewClient(u, server.Client()))
}

// newFaultyTestClient returns a client whose transport always fails.
func newFaultyTestClient(t *testing.T) *extensions.Client {
	t.Helper()
	server := httptest.NewServer(testutils.NoCallsMux(t))
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	return extensions.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))
}

// pagedHandler serves firstPage when no next-page-key is sent (asserting the page size) and secondPage for "key_for_next_page".
func pagedHandler(t *testing.T, pageSize string, firstPage func(w http.ResponseWriter), secondPage func(w http.ResponseWriter)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch v := r.URL.Query().Get(nextPageKeyParam); v {
		case "":
			assert.Equal(t, pageSize, r.URL.Query().Get(pageSizeParam))
			firstPage(w)
		case "key_for_next_page":
			assert.Equal(t, "", r.URL.Query().Get(pageSizeParam))
			secondPage(w)
		default:
			assert.Failf(t, "unexpected call", "unexpected call with next-page-key=%s", v)
		}
	}
}

func TestNewClient(t *testing.T) {
	actual := extensions.NewClient(&rest.Client{})
	require.IsType(t, extensions.Client{}, *actual)
}

func TestListExtensions(t *testing.T) {
	t.Run("successfully returns all extensions across multiple pages", func(t *testing.T) {
		apiResponse1 := `{
  "totalCount": 2,
  "nextPageKey": "key_for_next_page",
  "items": [
    {"extensionName": "com.dynatrace.extension.foo", "version": "1.0.0"}
  ]
}`
		apiResponse2 := `{
  "totalCount": 2,
  "items": [
    {"extensionName": "com.dynatrace.extension.bar", "version": "2.0.0"}
  ]
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+extensionsPath, pagedHandler(t, "100",
			func(w http.ResponseWriter) { testutils.WriteJSON(w, http.StatusOK, apiResponse1) },
			func(w http.ResponseWriter) { testutils.WriteJSON(w, http.StatusOK, apiResponse2) },
		))
		client := newTestClient(t, mux)

		resp, err := client.ListExtensions(t.Context())

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Len(t, resp, 2, "for each call one listResponse should be present")
		assert.Len(t, resp.All(), 2, "two extension objects in total should be downloaded")
	})

	t.Run("errors if can't execute all calls successfully", func(t *testing.T) {
		apiResponse1 := `{
  "totalCount": 2,
  "nextPageKey": "key_for_next_page",
  "items": [
    {"extensionName": "com.dynatrace.extension.foo", "version": "1.0.0"}
  ]
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+extensionsPath, pagedHandler(t, "100",
			func(w http.ResponseWriter) { testutils.WriteJSON(w, http.StatusOK, apiResponse1) },
			func(w http.ResponseWriter) {
				testutils.WriteJSON(w, http.StatusInternalServerError, "Some error message from the server")
			},
		))
		client := newTestClient(t, mux)

		resp, err := client.ListExtensions(t.Context())

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyTestClient(t)

		resp, err := client.ListExtensions(t.Context())

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})

	t.Run("errors if JSON unmarshalling fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+extensionsPath, func(w http.ResponseWriter, _ *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, `invalid json`)
		})
		client := newTestClient(t, mux)

		resp, err := client.ListExtensions(t.Context())

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.RuntimeError{})
	})
}

func TestListExtensionVersions(t *testing.T) {
	t.Run("successfully returns all versions across multiple pages", func(t *testing.T) {
		apiResponse1 := `{
  "totalCount": 2,
  "nextPageKey": "key_for_next_page",
  "pageSize": 100,
  "items": [
    {"extensionName": "com.dynatrace.extension.foo", "version": "1.0.0"}
  ]
}`
		apiResponse2 := `{
  "totalCount": 2,
  "pageSize": 100,
  "items": [
    {"extensionName": "com.dynatrace.extension.foo", "version": "1.1.0"}
  ]
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+fooPath, pagedHandler(t, "100",
			func(w http.ResponseWriter) { testutils.WriteJSON(w, http.StatusOK, apiResponse1) },
			func(w http.ResponseWriter) { testutils.WriteJSON(w, http.StatusOK, apiResponse2) },
		))
		client := newTestClient(t, mux)

		resp, err := client.ListExtensionVersions(t.Context(), "com.dynatrace.extension.foo")

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Len(t, resp, 2, "for each call one listResponse should be present")
		assert.Len(t, resp.All(), 2, "two version objects in total should be downloaded")
	})

	t.Run("errors if called without extension name", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.ListExtensionVersions(t.Context(), "")

		assert.Empty(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "extensions", Field: "extension-name", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory extension name", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.ListExtensionVersions(t.Context(), "..")

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource extensions: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("errors if can't execute all calls successfully", func(t *testing.T) {
		apiResponse1 := `{
  "totalCount": 2,
  "nextPageKey": "key_for_next_page",
  "pageSize": 100,
  "items": [
    {"extensionName": "com.dynatrace.extension.foo", "version": "1.0.0"}
  ]
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+fooPath, pagedHandler(t, "100",
			func(w http.ResponseWriter) { testutils.WriteJSON(w, http.StatusOK, apiResponse1) },
			func(w http.ResponseWriter) {
				testutils.WriteJSON(w, http.StatusInternalServerError, "Some error message from the server")
			},
		))
		client := newTestClient(t, mux)

		resp, err := client.ListExtensionVersions(t.Context(), "com.dynatrace.extension.foo")

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyTestClient(t)

		resp, err := client.ListExtensionVersions(t.Context(), "com.dynatrace.extension.foo")

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})

	t.Run("errors if JSON unmarshalling fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+fooPath, func(w http.ResponseWriter, _ *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, `invalid json`)
		})
		client := newTestClient(t, mux)

		resp, err := client.ListExtensionVersions(t.Context(), "com.dynatrace.extension.foo")

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.RuntimeError{})
	})
}

func TestListMonitoringConfigurations(t *testing.T) {
	t.Run("successfully returns all monitoring configurations across multiple pages", func(t *testing.T) {
		apiResponse1 := `{
  "totalCount": 2,
  "nextPageKey": "key_for_next_page",
  "items": [
    {"objectId": "config-id-1", "value": {"enabled": true}}
  ]
}`
		apiResponse2 := `{
  "totalCount": 2,
  "items": [
    {"objectId": "config-id-2", "value": {"enabled": false}}
  ]
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+fooMonitoringConfigsPath, pagedHandler(t, "500",
			func(w http.ResponseWriter) { testutils.WriteJSON(w, http.StatusOK, apiResponse1) },
			func(w http.ResponseWriter) { testutils.WriteJSON(w, http.StatusOK, apiResponse2) },
		))
		client := newTestClient(t, mux)

		resp, err := client.ListMonitoringConfigurations(t.Context(), "com.dynatrace.extension.foo", "")

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Len(t, resp, 2, "for each call one listResponse should be present")
		assert.Len(t, resp.All(), 2, "two monitoring configuration objects in total should be downloaded")
	})

	t.Run("forwards the set filter", func(t *testing.T) {
		filter := "version='a.b.c'"
		apiResponse := `{
		  "totalCount": 1,
		  "items": [
			{"objectId": "config-id-1", "value": {"enabled": true}}
		  ]
		}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+fooMonitoringConfigsPath, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, filter, r.URL.Query().Get("filter"))
			testutils.WriteJSON(w, http.StatusOK, apiResponse)
		})
		client := newTestClient(t, mux)

		resp, err := client.ListMonitoringConfigurations(t.Context(), "com.dynatrace.extension.foo", filter)

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
	})

	t.Run("doesn't forward the set filter if empty", func(t *testing.T) {
		apiResponse := `{
		  "totalCount": 1,
		  "items": [
			{"objectId": "config-id-1", "value": {"enabled": true}}
		  ]
		}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+fooMonitoringConfigsPath, func(w http.ResponseWriter, r *http.Request) {
			assert.False(t, r.URL.Query().Has("filter"))
			testutils.WriteJSON(w, http.StatusOK, apiResponse)
		})
		client := newTestClient(t, mux)

		resp, err := client.ListMonitoringConfigurations(t.Context(), "com.dynatrace.extension.foo", "")

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
	})

	t.Run("errors if called without extension name", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.ListMonitoringConfigurations(t.Context(), "", "")

		assert.Empty(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "extensions", Field: "extension-name", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory extension name", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.ListMonitoringConfigurations(t.Context(), "..", "")

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource monitoring-configurations: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("errors if can't execute all calls successfully", func(t *testing.T) {
		apiResponse1 := `{
  "totalCount": 2,
  "nextPageKey": "key_for_next_page",
  "items": [
    {"objectId": "config-id-1", "value": {"enabled": true}}
  ]
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+fooMonitoringConfigsPath, pagedHandler(t, "500",
			func(w http.ResponseWriter) { testutils.WriteJSON(w, http.StatusOK, apiResponse1) },
			func(w http.ResponseWriter) {
				testutils.WriteJSON(w, http.StatusInternalServerError, "Some error message from the server")
			},
		))
		client := newTestClient(t, mux)

		resp, err := client.ListMonitoringConfigurations(t.Context(), "com.dynatrace.extension.foo", "")

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyTestClient(t)

		resp, err := client.ListMonitoringConfigurations(t.Context(), "com.dynatrace.extension.foo", "")

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})

	t.Run("errors if JSON unmarshalling fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+fooMonitoringConfigsPath, func(w http.ResponseWriter, _ *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, `invalid json`)
		})
		client := newTestClient(t, mux)

		resp, err := client.ListMonitoringConfigurations(t.Context(), "com.dynatrace.extension.foo", "")

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.RuntimeError{})
	})
}

func TestGetEnvironmentConfiguration(t *testing.T) {
	t.Run("successfully returns environment configuration", func(t *testing.T) {
		getResponse := `{"version": "1.2.3"}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+fooPath+"/environment-configuration", func(w http.ResponseWriter, _ *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, getResponse)
		})
		client := newTestClient(t, mux)

		resp, err := client.GetEnvironmentConfiguration(t.Context(), "com.dynatrace.extension.foo")

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Equal(t, getResponse, string(resp.Data))
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("errors if called without extension name", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.GetEnvironmentConfiguration(t.Context(), "")

		assert.Empty(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "extensions", Field: "extension-name", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory extension name", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.GetEnvironmentConfiguration(t.Context(), "..")

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource environment-configuration: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("errors if extension doesn't exist on server", func(t *testing.T) {
		errorResponse := `{
  "error": {
    "code": 404,
    "message": "Extension 'com.dynatrace.extension.unknown' not found."
  }
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+extensionsPath+"/com.dynatrace.extension.unknown/environment-configuration", func(w http.ResponseWriter, _ *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, errorResponse)
		})
		client := newTestClient(t, mux)

		resp, err := client.GetEnvironmentConfiguration(t.Context(), "com.dynatrace.extension.unknown")

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyTestClient(t)

		resp, err := client.GetEnvironmentConfiguration(t.Context(), "com.dynatrace.extension.foo")

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})
}

func TestGetMonitoringConfiguration(t *testing.T) {
	t.Run("successfully returns monitoring configuration for requested IDs", func(t *testing.T) {
		getResponse := `{"objectId": "config-id-1", "value": {"enabled": true}}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+fooMonitoringConfigsPath+"/config-id-1", func(w http.ResponseWriter, _ *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, getResponse)
		})
		client := newTestClient(t, mux)

		resp, err := client.GetMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "config-id-1")

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Equal(t, getResponse, string(resp.Data))
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("errors if called without extension name", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.GetMonitoringConfiguration(t.Context(), "", "config-id-1")

		assert.Empty(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "extensions", Field: "extension-name", Reason: "is empty"})
	})

	t.Run("errors if called without configuration ID", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.GetMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "")

		assert.Empty(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "monitoring-configurations", Field: "configuration-id", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory extension name", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.GetMonitoringConfiguration(t.Context(), "..", "config-id-1")

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id config-id-1 in resource monitoring-configurations: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("errors if called with parent directory configuration ID", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.GetMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "..")

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource monitoring-configurations: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("errors if monitoring configuration with ID doesn't exist on server", func(t *testing.T) {
		errorResponse := `{
  "error": {
    "code": 404,
    "message": "Monitoring configuration 'false_ID' not found."
  }
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+fooMonitoringConfigsPath+"/false_ID", func(w http.ResponseWriter, _ *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, errorResponse)
		})
		client := newTestClient(t, mux)

		resp, err := client.GetMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "false_ID")

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyTestClient(t)

		resp, err := client.GetMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "config-id-1")

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})
}

func TestCreateMonitoringConfiguration(t *testing.T) {
	given := `{"value": {"enabled": true, "description": "my config"}}`

	t.Run("successfully creates a monitoring configuration", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST "+fooMonitoringConfigsPath, func(w http.ResponseWriter, r *http.Request) {
			requestBody, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, given, string(requestBody))
			testutils.WriteJSON(w, http.StatusCreated, `{"objectId": "new-config-id"}`)
		})
		client := newTestClient(t, mux)

		resp, err := client.CreateMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", []byte(given))

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Equal(t, http.StatusCreated, resp.StatusCode)
	})

	t.Run("errors if called without extension name", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.CreateMonitoringConfiguration(t.Context(), "", []byte(given))

		assert.Empty(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "extensions", Field: "extension-name", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory extension name", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.CreateMonitoringConfiguration(t.Context(), "..", nil)

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource monitoring-configurations: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("errors if server returns an error", func(t *testing.T) {
		errorResponse := `{
  "error": {
    "code": 400,
    "message": "Invalid request body"
  }
}`

		mux := http.NewServeMux()
		mux.HandleFunc("POST "+fooMonitoringConfigsPath, func(w http.ResponseWriter, _ *http.Request) {
			testutils.WriteJSON(w, http.StatusBadRequest, errorResponse)
		})
		client := newTestClient(t, mux)

		resp, err := client.CreateMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", []byte(given))

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyTestClient(t)

		resp, err := client.CreateMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", []byte(given))

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})
}

func TestUpdateMonitoringConfiguration(t *testing.T) {
	given := `{"value": {"enabled": false, "description": "updated config"}}`

	t.Run("successfully updates a monitoring configuration", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("PUT "+fooMonitoringConfigsPath+"/config-id-1", func(w http.ResponseWriter, r *http.Request) {
			requestBody, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, given, string(requestBody))
			testutils.WriteJSON(w, http.StatusOK, `{"objectId": "config-id-1"}`)
		})
		client := newTestClient(t, mux)

		resp, err := client.UpdateMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "config-id-1", []byte(given))

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("errors if called without extension name", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.UpdateMonitoringConfiguration(t.Context(), "", "config-id-1", []byte(given))

		assert.Empty(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "extensions", Field: "extension-name", Reason: "is empty"})
	})

	t.Run("errors if called without configuration ID", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.UpdateMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "", []byte(given))

		assert.Empty(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "monitoring-configurations", Field: "configuration-id", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory configuration ID", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		resp, err := client.UpdateMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "..", nil)

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource monitoring-configurations: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("errors if server returns an error", func(t *testing.T) {
		errorResponse := `{
  "error": {
    "code": 404,
    "message": "Monitoring configuration 'false_ID' not found."
  }
}`

		mux := http.NewServeMux()
		mux.HandleFunc("PUT "+fooMonitoringConfigsPath+"/false_ID", func(w http.ResponseWriter, _ *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, errorResponse)
		})
		client := newTestClient(t, mux)

		resp, err := client.UpdateMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "false_ID", []byte(given))

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyTestClient(t)

		resp, err := client.UpdateMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "config-id-1", []byte(given))

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})
}

func TestDeleteMonitoringConfiguration(t *testing.T) {
	t.Run("successfully deletes a monitoring configuration", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+fooMonitoringConfigsPath+"/config-id-1", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		client := newTestClient(t, mux)

		err := client.DeleteMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "config-id-1")

		require.NoError(t, err)
	})

	t.Run("errors if called without extension name", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		err := client.DeleteMonitoringConfiguration(t.Context(), "", "config-id-1")

		require.ErrorIs(t, err, api.ValidationError{Resource: "extensions", Field: "extension-name", Reason: "is empty"})
	})

	t.Run("errors if called without configuration ID", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		err := client.DeleteMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "")

		require.ErrorIs(t, err, api.ValidationError{Resource: "monitoring-configurations", Field: "configuration-id", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory configuration ID", func(t *testing.T) {
		client := extensions.NewClient(&rest.Client{})

		err := client.DeleteMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "..")

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource monitoring-configurations: failed to construct URL. invalid path segment: ".."`)
	})

	t.Run("errors if monitoring configuration with ID doesn't exist on server", func(t *testing.T) {
		errorResponse := `{
  "error": {
    "code": 404,
    "message": "Monitoring configuration 'false_ID' not found."
  }
}`

		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+fooMonitoringConfigsPath+"/false_ID", func(w http.ResponseWriter, _ *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, errorResponse)
		})
		client := newTestClient(t, mux)

		err := client.DeleteMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "false_ID")

		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyTestClient(t)

		err := client.DeleteMonitoringConfiguration(t.Context(), "com.dynatrace.extension.foo", "config-id-1")

		require.ErrorAs(t, err, &api.ClientError{})
	})
}
