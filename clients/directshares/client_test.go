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

package directshares_test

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
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/directshares"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/testutils"
)

func TestNewClient(t *testing.T) {
	actual := directshares.NewClient(&rest.Client{})
	require.IsType(t, directshares.Client{}, *actual)
}

func TestList(t *testing.T) {
	t.Run("successfully returns all direct shares", func(t *testing.T) {
		apiResponse1 := `{
  "totalCount": 2,
  "nextPageKey": "key_for_next_page",
  "direct-shares": [
    {
      "id": "direct-share-id-1",
      "documentId": "doc-id-1",
      "access": [
        "read",
        "write"
      ],
      "userCount": 2,
      "groupCount": 2
    }
  ]
}`
		apiResponse2 := `{
  "totalCount": 2,
  "direct-shares": [
    {
      "id": "direct-share-id-2",
      "documentId": "doc-id-2",
      "access": [
        "read"
      ],
      "userCount": 2,
      "groupCount": 2
    }
  ]
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET /platform/document/v1/direct-shares", func(w http.ResponseWriter, r *http.Request) {
			switch v := r.URL.Query().Get("page-key"); v {
			case "":
				testutils.WriteJSON(w, http.StatusOK, apiResponse1)
			case "key_for_next_page":
				testutils.WriteJSON(w, http.StatusOK, apiResponse2)
			default:
				assert.Failf(t, "unexpected page-key", "%q", v)
			}
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context())

		assert.NotEmpty(t, resp)
		require.NoError(t, err)
		assert.Len(t, resp, 2, "for each call one listResponse should be present")
		assert.Len(t, resp.All(), 2, "two direct share objects in total should be downloaded")
	})

	t.Run("errors if can't execute all calls successfully", func(t *testing.T) {
		apiResponse1 := `{
  "totalCount": 2,
  "nextPageKey": "key_for_next_page",
  "direct-shares": [
    {
      "id": "direct-share-id-1",
      "documentId": "doc-id-1",
      "access": [
        "read",
        "write"
      ],
      "userCount": 2,
      "groupCount": 2
    }
  ]
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET /platform/document/v1/direct-shares", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page-key") == "" {
				testutils.WriteJSON(w, http.StatusOK, apiResponse1)
				return
			}
			testutils.WriteJSON(w, http.StatusInternalServerError, "Some error message from the server")
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context())

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		resp, err := client.List(t.Context())

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})

	t.Run("errors if JSON unmarshaling fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /platform/document/v1/direct-shares", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, `invalid json`)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context())

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.RuntimeError{})
	})
}

func TestGet(t *testing.T) {

	t.Run("successfully returns direct share for requested ID", func(t *testing.T) {
		getResponse := `{
  "id": "direct-share-id-1",
  "documentId": "doc-id-1",
  "access": [
    "read",
    "write"
  ],
  "userCount": 2,
  "groupCount": 2
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET /platform/document/v1/direct-shares/direct-share-id-1", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, getResponse)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Get(t.Context(), "direct-share-id-1")

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Equal(t, getResponse, string(resp.Data))
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("errors if called without ID parameter", func(t *testing.T) {
		client := directshares.NewClient(&rest.Client{})

		actual, err := client.Get(t.Context(), "")

		assert.Empty(t, actual)
		require.ErrorIs(t, err, api.ValidationError{Resource: "direct-shares", Field: "id", Reason: "is empty"})

	})

	t.Run("errors if called with parent directory ID", func(t *testing.T) {
		client := directshares.NewClient(&rest.Client{})

		actual, err := client.Get(t.Context(), "..")

		assert.Empty(t, actual)
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource direct-shares: failed to construct URL. invalid path segment: ".."`)
	})

	t.Run("errors if direct share with ID doesn't exist on server", func(t *testing.T) {
		errorResponse := `{
  "error": {
    "code": 404,
    "message": "Provided ID 'false_ID' is not a direct share."
  }
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET /platform/document/v1/direct-shares/false_ID", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, errorResponse)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Get(t.Context(), "false_ID")

		assert.Empty(t, resp)

		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		resp, err := client.Get(t.Context(), "some-id")

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})
}

func TestGetRecipients(t *testing.T) {
	t.Run("successfully returns all recipients for given ID", func(t *testing.T) {
		apiResponse1 := `{
  "totalCount": 2,
  "nextPageKey": "key_for_next_page",
  "recipients": [
	{
	  "type": "user",
	  "id": "user-id-1"
	}
  ]
}`
		apiResponse2 := `{
  "totalCount": 2,
  "recipients": [
	{
	  "type": "group",
	  "id": "group-id-1"
	}
  ]
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET /platform/document/v1/direct-shares/direct-share-id-1/recipients", func(w http.ResponseWriter, r *http.Request) {
			switch v := r.URL.Query().Get("page-key"); v {
			case "":
				testutils.WriteJSON(w, http.StatusOK, apiResponse1)
			case "key_for_next_page":
				testutils.WriteJSON(w, http.StatusOK, apiResponse2)
			default:
				assert.Failf(t, "unexpected page-key", "%q", v)
			}
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.GetRecipients(t.Context(), "direct-share-id-1")

		assert.NotEmpty(t, resp)
		require.NoError(t, err)
		assert.Len(t, resp, 2, "for each call one listResponse should be present")
		assert.Len(t, resp.All(), 2, "two recipient objects in total should be downloaded")
	})

	t.Run("errors if called without ID parameter", func(t *testing.T) {
		client := directshares.NewClient(&rest.Client{})

		resp, err := client.GetRecipients(t.Context(), "")

		assert.Empty(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "direct-shares", Field: "id", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory ID", func(t *testing.T) {
		client := directshares.NewClient(&rest.Client{})

		resp, err := client.GetRecipients(t.Context(), "..")

		assert.Empty(t, resp)
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource direct-shares: failed to construct URL. invalid path segment: ".."`)
	})

	t.Run("errors if can't execute all calls successfully", func(t *testing.T) {
		apiResponse1 := `{
  "totalCount": 2,
  "nextPageKey": "key_for_next_page",
  "recipients": [
	{
	  "type": "user",
	  "id": "user-id-1"
	}
  ]
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET /platform/document/v1/direct-shares/direct-share-id-1/recipients", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page-key") == "" {
				testutils.WriteJSON(w, http.StatusOK, apiResponse1)
				return
			}
			testutils.WriteJSON(w, http.StatusInternalServerError, "Some error message from the server")
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.GetRecipients(t.Context(), "direct-share-id-1")

		assert.Empty(t, resp)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)
	})

	t.Run("errors if direct share with ID doesn't exist on server", func(t *testing.T) {
		errorResponse := `{
  "error": {
	"code": 404,
	"message": "Provided ID 'false_ID' is not a direct share."
  }
}`

		mux := http.NewServeMux()
		mux.HandleFunc("GET /platform/document/v1/direct-shares/false_ID/recipients", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, errorResponse)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.GetRecipients(t.Context(), "false_ID")

		assert.Empty(t, resp)

		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		resp, err := client.GetRecipients(t.Context(), "some-id")

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})

	t.Run("errors if JSON unmarshaling fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /platform/document/v1/direct-shares/direct-share-id-1/recipients", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, `invalid json`)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.GetRecipients(t.Context(), "direct-share-id-1")
		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.RuntimeError{})
	})
}
func TestAddRecipients(t *testing.T) {
	t.Run("successfully adds recipients for given ID", func(t *testing.T) {
		given := `{"recipients":[{"type":"user","id":"user-id-1"}]}`

		mux := http.NewServeMux()
		mux.HandleFunc("POST /platform/document/v1/direct-shares/direct-share-id-1/recipients/add", func(w http.ResponseWriter, r *http.Request) {
			requestBody, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, given, string(requestBody))
			w.WriteHeader(http.StatusOK)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		err := client.AddRecipients(t.Context(), "direct-share-id-1", []byte(given))

		require.NoError(t, err)
	})

	t.Run("errors if called without ID parameter", func(t *testing.T) {
		client := directshares.NewClient(&rest.Client{})

		err := client.AddRecipients(t.Context(), "", []byte(`{}`))

		require.ErrorIs(t, err, api.ValidationError{Resource: "direct-shares", Field: "id", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory ID", func(t *testing.T) {
		client := directshares.NewClient(&rest.Client{})

		err := client.AddRecipients(t.Context(), "..", []byte(`{}`))

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource direct-shares: failed to construct URL. invalid path segment: ".."`)
	})

	t.Run("errors if server returns an error", func(t *testing.T) {
		errorResponse := `{
  "error": {
    "code": 404,
    "message": "Provided ID 'false_ID' is not a direct share."
  }
}`

		mux := http.NewServeMux()
		mux.HandleFunc("POST /platform/document/v1/direct-shares/false_ID/recipients/add", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, errorResponse)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		err := client.AddRecipients(t.Context(), "false_ID", []byte(`{}`))

		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		err := client.AddRecipients(t.Context(), "some-id", []byte(`{}`))

		require.ErrorAs(t, err, &api.ClientError{})
	})
}

func TestRemoveRecipients(t *testing.T) {
	t.Run("successfully removes recipients for given ID", func(t *testing.T) {
		given := `{"ids":["user-id-1"]}`

		mux := http.NewServeMux()
		mux.HandleFunc("POST /platform/document/v1/direct-shares/direct-share-id-1/recipients/remove", func(w http.ResponseWriter, r *http.Request) {
			requestBody, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, given, string(requestBody))
			w.WriteHeader(http.StatusOK)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		err := client.RemoveRecipients(t.Context(), "direct-share-id-1", []byte(given))

		require.NoError(t, err)
	})

	t.Run("errors if called without ID parameter", func(t *testing.T) {
		client := directshares.NewClient(&rest.Client{})

		err := client.RemoveRecipients(t.Context(), "", []byte(`{}`))

		require.ErrorIs(t, err, api.ValidationError{Resource: "direct-shares", Field: "id", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory ID", func(t *testing.T) {
		client := directshares.NewClient(&rest.Client{})

		err := client.RemoveRecipients(t.Context(), "..", []byte(`{}`))

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource direct-shares: failed to construct URL. invalid path segment: ".."`)
	})

	t.Run("errors if server returns an error", func(t *testing.T) {
		errorResponse := `{
  "error": {
    "code": 403,
    "message": "Not authorized."
  }
}`

		mux := http.NewServeMux()
		mux.HandleFunc("POST /platform/document/v1/direct-shares/false_ID/recipients/remove", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusForbidden, errorResponse)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		err := client.RemoveRecipients(t.Context(), "false_ID", []byte(`{}`))

		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusForbidden, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		err := client.RemoveRecipients(t.Context(), "some-id", []byte(`{}`))

		require.ErrorAs(t, err, &api.ClientError{})
	})
}

func TestCreate(t *testing.T) {
	given := `{
  "documentId": "doc-id-1",
  "access": "read",
  "recipients": [
	{
	  "type": "user",
	  "id": "user-id-1"
	}
  ]
}`

	t.Run("successfully creates a direct share", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST /platform/document/v1/direct-shares", func(w http.ResponseWriter, r *http.Request) {
			requestBody, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, given, string(requestBody))
			w.WriteHeader(http.StatusCreated)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		actual, err := client.Create(t.Context(), []byte(given))

		assert.NotEmpty(t, actual)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, actual.StatusCode)
	})

	t.Run("errors if server returns an error", func(t *testing.T) {
		errorResponse := `{
	  "error": {
		"code": 400,
		"message": "Invalid request body"
	  }
	}`

		mux := http.NewServeMux()
		mux.HandleFunc("POST /platform/document/v1/direct-shares", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusBadRequest, errorResponse)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		actual, err := client.Create(t.Context(), []byte(given))

		assert.Empty(t, actual)
		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		actual, err := client.Create(t.Context(), []byte(given))
		assert.Empty(t, actual)
		require.ErrorAs(t, err, &api.ClientError{})
	})
}

func TestDelete(t *testing.T) {
	t.Run("successfully deletes entity with ID from server", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE /platform/document/v1/direct-shares/direct-share-id-1", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		err := client.Delete(t.Context(), "direct-share-id-1")

		require.NoError(t, err)
	})

	t.Run("errors when called without ID parameter", func(t *testing.T) {
		client := directshares.NewClient(&rest.Client{})

		err := client.Delete(t.Context(), "")

		require.ErrorIs(t, err, api.ValidationError{Resource: "direct-shares", Field: "id", Reason: "is empty"})
	})

	t.Run("errors if called with parent directory ID", func(t *testing.T) {
		client := directshares.NewClient(&rest.Client{})

		err := client.Delete(t.Context(), "..")

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource direct-shares: failed to construct URL. invalid path segment: ".."`)
	})

	t.Run("errors if direct share with ID doesn't exist on server", func(t *testing.T) {
		get404Response := `{
  "error": {
    "code": 404,
    "message": "Provided ID 'false_ID' is not a direct share."
  }
}`

		mux := http.NewServeMux()
		mux.HandleFunc("DELETE /platform/document/v1/direct-shares/false_ID", func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, get404Response)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, server.Client()))

		err := client.Delete(t.Context(), "false_ID")

		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, get404Response, string(apiErr.Body))
	})

	t.Run("errors if HTTP request fails", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := directshares.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		err := client.Delete(t.Context(), "some-id")
		require.ErrorAs(t, err, &api.ClientError{})
	})
}
