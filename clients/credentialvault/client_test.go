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

package credentialvault_test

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
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/credentialvault"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/testutils"
)

func TestNewClient(t *testing.T) {
	actual := credentialvault.NewClient(&rest.Client{})
	require.IsType(t, credentialvault.Client{}, *actual)
}

const (
	entriesPath      = "/platform/credential-vault/v1/entries"
	nextPageKeyParam = "page-key"
	pageSizeParam    = "page-size"
	errorResponse    = `{
  "error": {
    "code": 400,
    "message": "Invalid request body"
  }
}`
)

// newClient starts a test server backed by mux and returns a client pointing at it.
func newClient(t *testing.T, mux *http.ServeMux) *credentialvault.Client {
	t.Helper()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	u, _ := url.Parse(server.URL)
	return credentialvault.NewClient(rest.NewClient(u, server.Client()))
}

// newFaultyClient returns a client whose HTTP transport always fails.
func newFaultyClient(t *testing.T) *credentialvault.Client {
	t.Helper()
	server := httptest.NewServer(testutils.NoCallsMux(t))
	t.Cleanup(server.Close)

	u, _ := url.Parse(server.URL)
	return credentialvault.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))
}

func TestList(t *testing.T) {
	t.Run("successfully returns all credential vault entries across multiple pages", func(t *testing.T) {
		apiResponse1 := `{
  "totalCount": 2,
  "nextPageKey": "key_for_next_page",
  "credentials": [
    {"name": "name-1", "id": "my-id-1"}
  ]
}`
		apiResponse2 := `{
  "totalCount": 2,
  "credentials": [
    {"name": "name-2", "id": "my-id-2"}
  ]
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+entriesPath, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Query().Get(nextPageKeyParam) {
			case "":
				assert.Equal(t, "500", r.URL.Query().Get(pageSizeParam))
				testutils.WriteJSON(w, http.StatusOK, apiResponse1)
			case "key_for_next_page":
				assert.Equal(t, "", r.URL.Query().Get(pageSizeParam))
				testutils.WriteJSON(w, http.StatusOK, apiResponse2)
			default:
				assert.Failf(t, "unexpected page key", "%q", r.URL.Query().Get(nextPageKeyParam))
			}
		})
		client := newClient(t, mux)

		resp, err := client.List(t.Context(), credentialvault.ListOptions{})

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Len(t, resp, 2, "for each call one listResponse should be present")
		assert.Len(t, resp.All(), 2, "two credential vault objects in total should be downloaded")
	})

	t.Run("sends all filters as query parameters", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+entriesPath, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, url.Values{
				"type":        {"TOKEN"},
				"name":        {`"my name"`},
				"user":        {"my-user"},
				"scope":       {"my-scope"},
				pageSizeParam: {"500"},
			}, r.URL.Query())
			testutils.WriteJSON(w, http.StatusOK, `{"credentials": []}`)
		})
		client := newClient(t, mux)

		_, err := client.List(t.Context(), credentialvault.ListOptions{Type: "TOKEN", Name: `"my name"`, User: "my-user", Scope: "my-scope"})

		require.NoError(t, err)
	})

	t.Run("omits empty filters from query parameters", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+entriesPath, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, url.Values{
				"scope":       {"my-scope"},
				pageSizeParam: {"500"},
			}, r.URL.Query())
			testutils.WriteJSON(w, http.StatusOK, `{"credentials": []}`)
		})
		client := newClient(t, mux)

		_, err := client.List(t.Context(), credentialvault.ListOptions{Scope: "my-scope"})

		require.NoError(t, err)
	})

	t.Run("sends only page key on subsequent pages when filtering", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+entriesPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			if r.URL.Query().Get(nextPageKeyParam) == "" {
				testutils.WriteJSON(w, http.StatusOK, `{"nextPageKey": "key_for_next_page", "credentials": []}`)
				return
			}
			assert.Equal(t, url.Values{nextPageKeyParam: {"key_for_next_page"}}, r.URL.Query())
			testutils.WriteJSON(w, http.StatusOK, `{"credentials": []}`)
		})
		client := newClient(t, mux)

		_, err := client.List(t.Context(), credentialvault.ListOptions{Type: "TOKEN"})

		require.NoError(t, err)
		assert.Equal(t, 2, calls)
	})

	t.Run("errors if can't execute all calls successfully", func(t *testing.T) {
		apiResponse1 := `{
  "totalCount": 2,
  "nextPageKey": "key_for_next_page",
  "credentials": [
    {"name": "my-name", "id": "my-id"}
  ]
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+entriesPath, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get(nextPageKeyParam) == "" {
				testutils.WriteJSON(w, http.StatusOK, apiResponse1)
				return
			}
			testutils.WriteJSON(w, http.StatusInternalServerError, "Some error message from the server")
		})
		client := newClient(t, mux)

		resp, err := client.List(t.Context(), credentialvault.ListOptions{})

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyClient(t)

		resp, err := client.List(t.Context(), credentialvault.ListOptions{})

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})

	t.Run("errors if JSON unmarshalling fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+entriesPath, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, `invalid json`)
		})
		client := newClient(t, mux)

		resp, err := client.List(t.Context(), credentialvault.ListOptions{})

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.RuntimeError{})
	})
}

func TestGet(t *testing.T) {
	t.Run("successfully returns a credential vault entry for the requested ID", func(t *testing.T) {
		getResponse := `{"name": "my-name", "id": "my-id"}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+entriesPath+"/my-id", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, getResponse)
		})
		client := newClient(t, mux)

		resp, err := client.Get(t.Context(), "my-id")

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Equal(t, getResponse, string(resp.Data))
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("errors if called without ID", func(t *testing.T) {
		client := credentialvault.NewClient(&rest.Client{})

		resp, err := client.Get(t.Context(), "")

		assert.Empty(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "credential-vault", Field: "ID", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory ID", func(t *testing.T) {
		client := credentialvault.NewClient(&rest.Client{})

		resp, err := client.Get(t.Context(), "..")

		assert.Empty(t, resp)
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource credential-vault: failed to construct URL. invalid path segment: ".."`)
	})

	t.Run("errors if credential vault entry with ID doesn't exist on server", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+entriesPath+"/false_ID", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, errorResponse)
		})
		client := newClient(t, mux)

		resp, err := client.Get(t.Context(), "false_ID")

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyClient(t)

		resp, err := client.Get(t.Context(), "my-id")

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})
}

func TestCreate(t *testing.T) {
	given := `{"name": "my-name"}`

	t.Run("successfully creates a credential vault entry", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST "+entriesPath, func(w http.ResponseWriter, r *http.Request) {
			requestBody, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, given, string(requestBody))
			testutils.WriteJSON(w, http.StatusCreated, `{"id": "new-id"}`)
		})
		client := newClient(t, mux)

		resp, err := client.Create(t.Context(), []byte(given))

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Equal(t, http.StatusCreated, resp.StatusCode)
	})

	t.Run("errors if server returns an error", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST "+entriesPath, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusBadRequest, errorResponse)
		})
		client := newClient(t, mux)

		resp, err := client.Create(t.Context(), []byte(given))

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyClient(t)

		resp, err := client.Create(t.Context(), []byte(given))

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})
}

func TestUpdate(t *testing.T) {
	given := `{"name": "updated"}`

	t.Run("successfully updates a credential vault entry", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("PUT "+entriesPath+"/my-id", func(w http.ResponseWriter, r *http.Request) {
			requestBody, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, given, string(requestBody))
			testutils.WriteJSON(w, http.StatusOK, `{}`)
		})
		client := newClient(t, mux)

		resp, err := client.Update(t.Context(), "my-id", []byte(given))

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("errors if called without ID", func(t *testing.T) {
		client := credentialvault.NewClient(&rest.Client{})

		resp, err := client.Update(t.Context(), "", []byte(given))

		assert.Empty(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "credential-vault", Field: "ID", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory ID", func(t *testing.T) {
		client := credentialvault.NewClient(&rest.Client{})

		resp, err := client.Update(t.Context(), "..", []byte(given))

		assert.Empty(t, resp)
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource credential-vault: failed to construct URL. invalid path segment: ".."`)
	})

	t.Run("errors if server returns an error", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("PUT "+entriesPath+"/false_ID", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, errorResponse)
		})
		client := newClient(t, mux)

		resp, err := client.Update(t.Context(), "false_ID", []byte(given))

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyClient(t)

		resp, err := client.Update(t.Context(), "my-id", []byte(given))

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})
}

func TestDelete(t *testing.T) {
	t.Run("successfully deletes a credential vault entry", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+entriesPath+"/my-id", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		client := newClient(t, mux)

		_, err := client.Delete(t.Context(), "my-id")

		require.NoError(t, err)
	})

	t.Run("errors if called without an ID", func(t *testing.T) {
		client := credentialvault.NewClient(&rest.Client{})

		_, err := client.Delete(t.Context(), "")

		require.ErrorIs(t, err, api.ValidationError{Resource: "credential-vault", Field: "ID", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory ID", func(t *testing.T) {
		client := credentialvault.NewClient(&rest.Client{})

		resp, err := client.Delete(t.Context(), "..")

		assert.Empty(t, resp)
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource credential-vault: failed to construct URL. invalid path segment: ".."`)
	})

	t.Run("errors if credential vault entry with ID doesn't exist on server", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+entriesPath+"/false_ID", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, errorResponse)
		})
		client := newClient(t, mux)

		_, err := client.Delete(t.Context(), "false_ID")

		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		client := newFaultyClient(t)

		_, err := client.Delete(t.Context(), "my-id")

		require.ErrorAs(t, err, &api.ClientError{})
	})
}
