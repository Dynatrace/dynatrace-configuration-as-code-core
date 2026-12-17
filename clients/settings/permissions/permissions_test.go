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

package permissions_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/settings/permissions"
)

func TestNewClient(t *testing.T) {
	actual := permissions.NewClient(&rest.Client{})
	require.IsType(t, permissions.Client{}, *actual)
}

func TestClient_GetAllAccessors(t *testing.T) {
	t.Run("when called without id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		actual, err := client.GetAllAccessors(t.Context(), "", true)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "objectID", Reason: "is empty"})
		assert.Empty(t, actual)
	})

	t.Run("when called with parent directory id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.GetAllAccessors(t.Context(), "..", true)

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource settings permissions: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("successfully requesting all permissions for requested objectID", func(t *testing.T) {
		getResponse := `{
					"accessors": [
						{
						  "permissions": [
							"r"
						  ],
						  "accessor": {
							"type": "all-users"
						  }
						},
						{
						  "permissions": [
							"r",
							"w"
						  ],
						  "accessor": {
							"type": "group",
							"id": "4c75c5cb-4f85-4a49-811a-cdf9ae55fd4e"
						  }
						},
						{
						  "permissions": [
							"r",
							"w"
						  ],
						  "accessor": {
							"type": "user",
							"id": "b3d80429-98b7-44d7-b7ab-3ea453d2f18e"
						  }
						}
					  ]
					}`
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "true")
			t.Log(request.URL.String())
			assert.Equal(t, http.MethodGet, request.Method)
			assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/my-object-id/permissions", request.URL.Path)

			writer.WriteHeader(http.StatusOK)
			writer.Write([]byte(getResponse))
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		resp, err := client.GetAllAccessors(t.Context(), "my-object-id", true)

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Equal(t, getResponse, string(resp.Data))
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("tries to request all permissions without adminAccess", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "false")
			writer.WriteHeader(http.StatusNotFound)
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		_, err := client.GetAllAccessors(t.Context(), "my-object-id", false)

		require.Error(t, err)
	})

	t.Run("If settings object with ID doesn't exists on server returns error", func(t *testing.T) {
		errorResponse := `{"error": {"code": 404,"message": "Settings not found"}}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			switch request.Method {
			case http.MethodGet:
				assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/some-object-id/permissions", request.URL.Path)

				writer.WriteHeader(http.StatusNotFound)
				writer.Write([]byte(errorResponse))
			default:
				assert.Failf(t, "unexpected http call", "unexpected http call: %s %s", request.Method, request.URL)
			}
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		resp, err := client.GetAllAccessors(t.Context(), "some-object-id", true)

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.APIError{})

		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("when connection to server fails, error is returned", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {}))
		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		server.Close()
		resp, err := client.GetAllAccessors(t.Context(), "some-object-id", true)
		assert.Empty(t, resp)
		require.Error(t, err)

		var clientErr api.ClientError
		require.ErrorAs(t, err, &clientErr)
		assert.Equal(t, http.MethodGet, clientErr.Operation)
	})
}

func TestClient_GetAllUsersAccessor(t *testing.T) {
	t.Run("when called without id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		actual, err := client.GetAllUsersAccessor(t.Context(), "", true)
		assert.Empty(t, actual)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "objectID", Reason: "is empty"})
	})

	t.Run("when called with parent directory id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.GetAllUsersAccessor(t.Context(), "..", true)

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource settings permissions: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("successfully requesting all-user permissions for requested objectID", func(t *testing.T) {
		getResponse := `{"permissions": ["r","w"],"accessor": {"type": "all-users"}}`
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "true")
			t.Log(request.URL.String())
			assert.Equal(t, http.MethodGet, request.Method)
			assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/my-object-id/permissions/all-users", request.URL.Path)

			writer.WriteHeader(http.StatusOK)
			writer.Write([]byte(getResponse))
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		resp, err := client.GetAllUsersAccessor(t.Context(), "my-object-id", true)

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Equal(t, getResponse, string(resp.Data))
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("tries to request all-user permissions without adminAccess", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "false")
			writer.WriteHeader(http.StatusNotFound)
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		_, err := client.GetAllUsersAccessor(t.Context(), "my-object-id", false)

		require.Error(t, err)
	})

	t.Run("If settings object with ID doesn't exists on server returns error", func(t *testing.T) {
		errorResponse := `{"error": {"code": 404,"message": "Settings not found"}}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			switch request.Method {
			case http.MethodGet:
				assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/some-object-id/permissions/all-users", request.URL.Path)

				writer.WriteHeader(http.StatusNotFound)
				writer.Write([]byte(errorResponse))
			default:
				assert.Failf(t, "unexpected http call", "unexpected http call: %s %s", request.Method, request.URL)
			}
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		resp, err := client.GetAllUsersAccessor(t.Context(), "some-object-id", true)

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.APIError{})

		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("when connection to server fails, error is returned", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {}))
		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		server.Close()
		resp, err := client.GetAllUsersAccessor(t.Context(), "some-object-id", true)
		assert.Empty(t, resp)
		require.Error(t, err)

		var clientErr api.ClientError
		require.ErrorAs(t, err, &clientErr)
		assert.Equal(t, http.MethodGet, clientErr.Operation)
	})
}

func TestClient_GetAccessor(t *testing.T) {
	t.Run("when called without object id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.GetAccessor(t.Context(), "", "user", "user-id", true)
		assert.Empty(t, resp)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "objectID", Reason: "is empty"})
	})

	t.Run("when called without accessor type parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		actual, err := client.GetAccessor(t.Context(), "my-object-id", "", "user-id", true)
		assert.Empty(t, actual)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "accessorType", Reason: "is empty"})
	})

	t.Run("when called without accessor id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		actual, err := client.GetAccessor(t.Context(), "my-object-id", "group", "", true)
		assert.Empty(t, actual)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "accessorID", Reason: "is empty"})
	})

	t.Run("when called with parent directory object id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.GetAccessor(t.Context(), "..", "user", "user-id", true)

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource settings permissions: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("when called with parent directory accessor id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.GetAccessor(t.Context(), "my-object-id", "group", "..", true)

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id my-object-id in resource settings permissions: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("successfully requesting group permissions for requested objectID and groupID", func(t *testing.T) {
		getResponse := `{"permissions": ["r"],"accessor": {"type": "group","id": "4c75c5cb-4f85-4a49-811a-cdf9ae55fd4e"}},`
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "true")
			t.Log(request.URL.String())
			assert.Equal(t, http.MethodGet, request.Method)
			assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/my-object-id/permissions/group/4c75c5cb-4f85-4a49-811a-cdf9ae55fd4e", request.URL.Path)

			writer.WriteHeader(http.StatusOK)
			writer.Write([]byte(getResponse))
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		resp, err := client.GetAccessor(t.Context(), "my-object-id", "group", "4c75c5cb-4f85-4a49-811a-cdf9ae55fd4e", true)

		require.NoError(t, err)
		assert.NotEmpty(t, resp)
		assert.Equal(t, getResponse, string(resp.Data))
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("tries to request group permissions without adminAccess", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "false")

			writer.WriteHeader(http.StatusNotFound)
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		_, err := client.GetAccessor(t.Context(), "my-object-id", "group", "4c75c5cb-4f85-4a49-811a-cdf9ae55fd4e", false)

		require.Error(t, err)
	})

	t.Run("If settings object with ID doesn't exists on server returns error", func(t *testing.T) {
		errorResponse := `{"error": {"code": 404,"message": "Settings not found"}}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			switch request.Method {
			case http.MethodGet:
				assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/some-object-id/permissions/user/uid", request.URL.Path)

				writer.WriteHeader(http.StatusNotFound)
				writer.Write([]byte(errorResponse))
			default:
				assert.Failf(t, "unexpected http call", "unexpected http call: %s %s", request.Method, request.URL)
			}
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		resp, err := client.GetAccessor(t.Context(), "some-object-id", "user", "uid", true)
		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.APIError{})

		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, errorResponse, string(apiErr.Body))
	})

	t.Run("when connection to server fails, error is returned", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {}))
		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		server.Close()
		resp, err := client.GetAccessor(t.Context(), "some-object-id", "user", "uid", true)
		assert.Empty(t, resp)
		require.Error(t, err)

		var clientErr api.ClientError
		require.ErrorAs(t, err, &clientErr)
		assert.Equal(t, http.MethodGet, clientErr.Operation)
	})
}

func TestClient_Create(t *testing.T) {
	t.Run("when called without id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.Create(t.Context(), "", true, nil)
		assert.Empty(t, resp)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "objectID", Reason: "is empty"})
	})

	t.Run("when called with parent directory id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.Create(t.Context(), "..", true, nil)

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource settings permissions: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("successful creation of settings object permission with given payload", func(t *testing.T) {
		given := `{"accessor": {"id": "03c7e839-ee7e-4023-b5db-6da0dc9697bc","type": "user"},"permissions": ["r"]}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "true")
			t.Log(request.URL.String())
			assert.Equal(t, http.MethodPost, request.Method)
			assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/my-object-id/permissions", request.URL.Path)
			requestBody, _ := io.ReadAll(request.Body)
			assert.JSONEq(t, given, string(requestBody))

			writer.WriteHeader(http.StatusCreated)
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		actual, err := client.Create(t.Context(), "my-object-id", true, json.RawMessage(given))

		require.NoError(t, err)
		assert.NotEmpty(t, actual)
		assert.Equal(t, http.StatusCreated, actual.StatusCode)
	})

	t.Run("tries to create settings object permission without adminAccess", func(t *testing.T) {
		given := `{"accessor": {"id": "03c7e839-ee7e-4023-b5db-6da0dc9697bc","type": "user"},"permissions": ["r"]}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "false")
			writer.WriteHeader(http.StatusNotFound)
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		_, err := client.Create(t.Context(), "my-object-id", false, json.RawMessage(given))

		require.Error(t, err)
	})

	t.Run("when connection to server fails, error is returned", func(t *testing.T) {
		given := `{"accessor": {"id": "03c7e839-ee7e-4023-b5db-6da0dc9697bc","type": "user"},"permissions": ["r"]}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {}))
		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		server.Close()
		resp, err := client.Create(t.Context(), "my-object-id", true, json.RawMessage(given))
		assert.Empty(t, resp)
		require.Error(t, err)

		var clientErr api.ClientError
		require.ErrorAs(t, err, &clientErr)
		assert.Equal(t, http.MethodPost, clientErr.Operation)
	})
}

func TestClient_UpdateAllUsersAccessor(t *testing.T) {
	t.Run("when called without object id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.UpdateAllUsersAccessor(t.Context(), "", true, nil)
		assert.Empty(t, resp)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "objectID", Reason: "is empty"})
	})

	t.Run("when called with parent directory object id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.UpdateAllUsersAccessor(t.Context(), "..", true, nil)

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource settings permissions: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("successful permission update for settings object with given payload", func(t *testing.T) {
		given := `{"permissions": ["r"]}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "true")
			switch request.Method {
			case http.MethodPut:
				assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/my-object-id/permissions/all-users", request.URL.Path)
				requestBody, _ := io.ReadAll(request.Body)
				assert.JSONEq(t, given, string(requestBody))

				writer.WriteHeader(http.StatusOK)
			default:
				assert.Failf(t, "unexpected http call", "unexpected http call: %s %s", request.Method, request.URL)
			}
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		resp, err := client.UpdateAllUsersAccessor(t.Context(), "my-object-id", true, json.RawMessage(given))

		assert.NotEmpty(t, resp)
		require.NoError(t, err)
	})

	t.Run("tries to update permission for settings object without adminAccess", func(t *testing.T) {
		given := `{"permissions": ["r"]}`
		mux := http.NewServeMux()
		mux.HandleFunc("PUT /platform/classic/environment-api/v2/settings/objects/my-object-id/permissions/all-users", func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "false")
			writer.WriteHeader(http.StatusNotFound)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		_, err := client.UpdateAllUsersAccessor(t.Context(), "my-object-id", false, json.RawMessage(given))

		require.Error(t, err)
	})

	t.Run("permission update for non existing settings object fails with error", func(t *testing.T) {
		get404Response := `{"error": {"code": 404,"message": "Settings not found"}}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			switch request.Method {
			case http.MethodPut:
				assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/some-object-id/permissions/all-users", request.URL.Path)

				writer.WriteHeader(http.StatusNotFound)
				writer.Write([]byte(get404Response))
			default:
				assert.Failf(t, "unexpected http call", "unexpected http call: %s %s", request.Method, request.URL)
			}
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		resp, err := client.UpdateAllUsersAccessor(t.Context(), "some-object-id", true, nil)

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.APIError{})

		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, get404Response, string(apiErr.Body))
	})

	t.Run("when connection to server fails, error is returned", func(t *testing.T) {
		given := `{"permissions": ["r"]}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {}))
		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		server.Close()
		resp, err := client.UpdateAllUsersAccessor(t.Context(), "my-object-id", true, json.RawMessage(given))
		assert.Empty(t, resp)
		require.Error(t, err)

		var clientErr api.ClientError
		require.ErrorAs(t, err, &clientErr)
		assert.Equal(t, http.MethodPut, clientErr.Operation)
	})
}

func TestClient_UpdateAccessor(t *testing.T) {
	t.Run("when called without object id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.UpdateAccessor(t.Context(), "", "user", "uid", true, nil)
		assert.Empty(t, resp)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "objectID", Reason: "is empty"})
	})

	t.Run("when called without accessor type parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.UpdateAccessor(t.Context(), "object-id", "", "uid", true, nil)
		assert.Empty(t, resp)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "accessorType", Reason: "is empty"})
	})

	t.Run("when called without accessor id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.UpdateAccessor(t.Context(), "object-id", "user", "", true, nil)
		assert.Empty(t, resp)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "accessorID", Reason: "is empty"})
	})

	t.Run("when called with parent directory object id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.UpdateAccessor(t.Context(), "..", "user", "user-id", true, nil)

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource settings permissions: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("successful permission update for settings object with given payload", func(t *testing.T) {
		given := `{"permissions": ["r"]}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "true")
			switch request.Method {
			case http.MethodPut:
				assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/my-object-id/permissions/user/03c7e839-ee7e-4023-b5db-6da0dc9697bc", request.URL.Path)
				requestBody, _ := io.ReadAll(request.Body)
				assert.JSONEq(t, given, string(requestBody))

				writer.WriteHeader(http.StatusOK)
			default:
				assert.Failf(t, "unexpected http call", "unexpected http call: %s %s", request.Method, request.URL)
			}
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		resp, err := client.UpdateAccessor(t.Context(), "my-object-id", "user", "03c7e839-ee7e-4023-b5db-6da0dc9697bc", true, json.RawMessage(given))

		assert.NotEmpty(t, resp)
		require.NoError(t, err)

	})

	t.Run("tries to update permission for settings object without adminAccess", func(t *testing.T) {
		given := `{"permissions": ["r"]}`

		mux := http.NewServeMux()
		mux.HandleFunc("PUT /platform/classic/environment-api/v2/settings/objects/my-object-id/permissions/user/03c7e839-ee7e-4023-b5db-6da0dc9697bc", func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "false")
			writer.WriteHeader(http.StatusNotFound)
		})

		server := httptest.NewServer(mux)
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		_, err := client.UpdateAccessor(t.Context(), "my-object-id", "user", "03c7e839-ee7e-4023-b5db-6da0dc9697bc", false, json.RawMessage(given))

		require.Error(t, err)

	})

	t.Run("permission update for non existing settings object fails with error", func(t *testing.T) {
		get404Response := `{"error": {"code": 404,"message": "Settings not found"}}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			switch request.Method {
			case http.MethodPut:
				assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/some-object-id/permissions/user/uid", request.URL.Path)

				writer.WriteHeader(http.StatusNotFound)
				writer.Write([]byte(get404Response))
			default:
				assert.Failf(t, "unexpected http call", "unexpected http call: %s %s", request.Method, request.URL)
			}
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		resp, err := client.UpdateAccessor(t.Context(), "some-object-id", "user", "uid", true, nil)

		assert.Empty(t, resp)
		require.ErrorAs(t, err, &api.APIError{})

		var apiErr api.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, get404Response, string(apiErr.Body))
	})

	t.Run("when connection to server fails, error is returned", func(t *testing.T) {
		given := `{"permissions": ["r"]}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {}))
		url, _ := url.Parse(server.URL + "/invalid-path")
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		server.Close()
		resp, err := client.UpdateAccessor(t.Context(), "some-object-id", "user", "uid", true, json.RawMessage(given))
		assert.Empty(t, resp)
		require.Error(t, err)

		var clientErr api.ClientError
		require.ErrorAs(t, err, &clientErr)
		assert.Equal(t, http.MethodPut, clientErr.Operation)
	})
}

func TestClient_DeleteAccessor(t *testing.T) {
	t.Run("when called without object id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		actual, err := client.DeleteAccessor(t.Context(), "", "user", "uid", true)
		assert.Empty(t, actual)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "objectID", Reason: "is empty"})
	})

	t.Run("when called without accessor type parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		actual, err := client.DeleteAccessor(t.Context(), "object-id", "", "uid", true)
		assert.Empty(t, actual)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "accessorType", Reason: "is empty"})
	})

	t.Run("when called without accessor id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		actual, err := client.DeleteAccessor(t.Context(), "object-id", "user", "", true)
		assert.Empty(t, actual)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "accessorID", Reason: "is empty"})
	})

	t.Run("when called with parent directory object id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.DeleteAccessor(t.Context(), "..", "user", "user-id", true)

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource settings permissions: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("successfully deleted permissions for settings object", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "true")
			switch request.Method {
			case http.MethodDelete:
				assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/my-object-id/permissions/user/uid", request.URL.Path)

				writer.WriteHeader(http.StatusOK)
			default:
				assert.Failf(t, "unexpected http call", "unexpected http call: %s %s", request.Method, request.URL)
			}
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		actual, err := client.DeleteAccessor(t.Context(), "my-object-id", "user", "uid", true)

		require.NoError(t, err)
		assert.Equal(t, actual.StatusCode, http.StatusOK)
	})

	t.Run("tries to delete permissions for settings object without adminAcdess", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE /platform/classic/environment-api/v2/settings/objects/my-object-id/permissions/user/uid", func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "false")
			writer.WriteHeader(http.StatusNotFound)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		_, err := client.DeleteAccessor(t.Context(), "my-object-id", "user", "uid", false)

		require.Error(t, err)
	})

	t.Run("If settings object with ID doesn't exists on server returns an error", func(t *testing.T) {
		get404Response := `{"error": {"code": 404,"message": "Settings not found"}}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			switch request.Method {
			case http.MethodDelete:
				assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/some-unknown-id/permissions/user/uid", request.URL.Path)

				writer.WriteHeader(http.StatusNotFound)
				writer.Write([]byte(get404Response))
			default:
				assert.Failf(t, "unexpected http call", "unexpected http call: %s %s", request.Method, request.URL)
			}
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		actual, err := client.DeleteAccessor(t.Context(), "some-unknown-id", "user", "uid", true)

		assert.Empty(t, actual)
		require.ErrorAs(t, err, &api.APIError{})

		var apiErr api.APIError
		errors.As(err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, get404Response, string(apiErr.Body))
	})

	t.Run("when connection to server fails, error is returned", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {}))
		url, _ := url.Parse(server.URL + "/invalid-path")
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		server.Close()
		actual, err := client.DeleteAccessor(t.Context(), "some-unknown-id", "user", "uid", true)
		assert.Empty(t, actual)
		require.Error(t, err)

		var clientErr api.ClientError
		require.ErrorAs(t, err, &clientErr)
		assert.Equal(t, http.MethodDelete, clientErr.Operation)
	})
}

func TestClient_DeleteAllUsersAccessor(t *testing.T) {
	t.Run("when called without object id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		actual, err := client.DeleteAllUsersAccessor(t.Context(), "", true)
		assert.Empty(t, actual)
		require.Error(t, err)

		require.ErrorIs(t, err, api.ValidationError{Resource: "settings permissions", Field: "objectID", Reason: "is empty"})
	})

	t.Run("when called with parent directory object id parameter, returns an error", func(t *testing.T) {
		client := permissions.NewClient(&rest.Client{})

		resp, err := client.DeleteAllUsersAccessor(t.Context(), "..", true)

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource settings permissions: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("successfully deleted permissions for settings object", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "true")
			switch request.Method {
			case http.MethodDelete:
				assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/my-object-id/permissions/all-users", request.URL.Path)

				writer.WriteHeader(http.StatusOK)
			default:
				assert.Failf(t, "unexpected http call", "unexpected http call: %s %s", request.Method, request.URL)
			}
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		actual, err := client.DeleteAllUsersAccessor(t.Context(), "my-object-id", true)

		require.NoError(t, err)
		assert.Equal(t, actual.StatusCode, http.StatusOK)
	})

	t.Run("tries to delete permissions for settings object without adminAccess", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE /platform/classic/environment-api/v2/settings/objects/my-object-id/permissions/all-users", func(writer http.ResponseWriter, request *http.Request) {
			assert.Equal(t, request.URL.Query().Get("adminAccess"), "false")
			writer.WriteHeader(http.StatusNotFound)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		_, err := client.DeleteAllUsersAccessor(t.Context(), "my-object-id", false)

		require.Error(t, err)
	})

	t.Run("If settings object with ID doesn't exists on server returns an error", func(t *testing.T) {
		get404Response := `{"error": {"code": 404,"message": "Settings not found"}}`

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			switch request.Method {
			case http.MethodDelete:
				assert.Equal(t, "/platform/classic/environment-api/v2/settings/objects/some-unknown-id/permissions/all-users", request.URL.Path)

				writer.WriteHeader(http.StatusNotFound)
				writer.Write([]byte(get404Response))
			default:
				assert.Failf(t, "unexpected http call", "unexpected http call: %s %s", request.Method, request.URL)
			}
		}))
		defer server.Close()

		url, _ := url.Parse(server.URL)
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		actual, err := client.DeleteAllUsersAccessor(t.Context(), "some-unknown-id", true)

		assert.Empty(t, actual)
		require.ErrorAs(t, err, &api.APIError{})

		var apiErr api.APIError
		errors.As(err, &apiErr)
		assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
		assert.Equal(t, get404Response, string(apiErr.Body))
	})

	t.Run("when connection to server fails, error is returned", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {}))
		url, _ := url.Parse(server.URL + "/invalid-path")
		client := permissions.NewClient(rest.NewClient(url, server.Client()))

		server.Close()
		actual, err := client.DeleteAllUsersAccessor(t.Context(), "some-unknown-id", true)
		assert.Empty(t, actual)
		require.Error(t, err)

		var clientErr api.ClientError
		require.ErrorAs(t, err, &clientErr)
		assert.Equal(t, http.MethodDelete, clientErr.Operation)
	})
}
