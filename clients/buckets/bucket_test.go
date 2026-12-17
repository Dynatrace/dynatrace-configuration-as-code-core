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

package buckets_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/buckets"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/testutils"
)

const (
	listPattern   = "/platform/storage/management/v1/bucket-definitions"
	bucketPattern = "/platform/storage/management/v1/bucket-definitions/{bucketName}"

	activeBucketResponse = `{
 "bucketName": "bucket name",
 "table": "metrics",
 "displayName": "Default metrics (15 months)",
 "status": "active",
 "retentionDays": 462,
 "metricInterval": "PT1M",
 "version": 1
}`

	creatingBucketResponse = `{
 "bucketName": "bucket name",
 "table": "metrics",
 "displayName": "Default metrics (15 months)",
 "status": "creating",
 "retentionDays": 462,
 "metricInterval": "PT1M",
 "version": 1
}`
	updatingBucketResponse = `{
 "bucketName": "bucket name",
 "table": "metrics",
 "displayName": "Default metrics (15 months)",
 "status": "updating",
 "retentionDays": 462,
 "metricInterval": "PT1M",
 "version": 1
}`

	deletingBucketResponse = `{
 "bucketName": "bucket name",
 "table": "metrics",
 "displayName": "Default metrics (15 months)",
 "status": "deleting",
 "retentionDays": 462,
 "metricInterval": "PT1M",
 "version": 1
}`
)

func TestGet(t *testing.T) {
	t.Run("parent directory bucket name returns error and sends no request", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Get(t.Context(), "..")
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource buckets: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("successfully fetch a bucket", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "bucket name", r.PathValue("bucketName"))
			testutils.WriteJSON(w, http.StatusOK, activeBucketResponse)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Get(t.Context(), "bucket name")
		require.NoError(t, err)
		assert.Equal(t, resp.Data, []byte(activeBucketResponse))
	})

	t.Run("returns an error in case of a server issue", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, "{}")
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Get(t.Context(), "bucket name")

		assert.Zero(t, resp)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusNotFound, apiError.StatusCode)
		assert.Equal(t, "{}", string(apiError.Body))
	})
}

func TestList(t *testing.T) {
	t.Run("successfully fetch a list of buckets", func(t *testing.T) {
		const bucket1 = `{
		"bucketName": "bucket name",
		"table": "metrics",
		"displayName": "Default metrics (15 months)",
		"status": "active",
		"retentionDays": 462,
		"metricInterval": "PT1M",
		"version": 1
	}`
		const bucket2 = `{
		"bucketName": "another name",
		"table": "metrics",
		"displayName": "Some logs",
		"status": "active",
		"retentionDays": 31,
		"metricInterval": "PT2M",
		"version": 42
	}`
		payload := fmt.Sprintf(`{
		"buckets": [
			%s,
			%s
		]
	}`, bucket1, bucket2)

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+listPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, payload)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context())

		require.NoError(t, err)
		assert.Equal(t, resp[0].Data, []byte(payload))
		assert.ElementsMatch(t, resp.All(), [][]byte{[]byte(bucket1), []byte(bucket2)})
	})

	t.Run("successfully returns empty response if no buckets exist", func(t *testing.T) {
		const payload = `{ "buckets": [] }`
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+listPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, payload)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context())

		require.NoError(t, err, "expected err to be nil")
		assert.Equal(t, resp[0].Data, []byte(payload))
		assert.Empty(t, resp.All())
	})

	t.Run("returns error in case of HTTP error", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+listPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusNotFound, "{}")
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context())
		assert.Len(t, resp, 0)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusNotFound, apiError.StatusCode)
		assert.Equal(t, "{}", string(apiError.Body))
	})

	t.Run("returns error in case of network error", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		resp, err := client.List(t.Context())
		require.Error(t, err)
		assert.Empty(t, resp)
	})

	t.Run("returns error if response is invalid JSON", func(t *testing.T) {
		const payload = `{ buckets: [] }`
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+listPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, payload)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context())
		var runtimeErr api.RuntimeError
		require.ErrorAs(t, err, &runtimeErr)
		assert.Equal(t, "unmarshalling failed", runtimeErr.Reason)
		assert.Empty(t, resp)
	})
}

func TestDelete(t *testing.T) {
	t.Run("fails if bucket name is empty", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		_, err := client.Delete(t.Context(), "")
		require.ErrorIs(t, err, api.ValidationError{Resource: "buckets", Field: "bucketName", Reason: "is empty"})
	})

	t.Run("parent directory bucket name returns error and sends no request", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Delete(t.Context(), "..")
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource buckets: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("delete bucket - OK", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "bucket name", r.PathValue("bucketName"))
			testutils.WriteJSON(w, http.StatusAccepted, deletingBucketResponse)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Delete(t.Context(), "bucket name")
		require.NoError(t, err)
		assert.Equal(t, http.StatusAccepted, resp.StatusCode)
		assert.Equal(t, deletingBucketResponse, string(resp.Data))
	})

	t.Run("returns an error when bucket to be deleted is not found", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Delete(t.Context(), "bucket name")

		assert.Zero(t, resp)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusNotFound, apiError.StatusCode)
	})

	t.Run("delete bucket - network error", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		resp, err := client.Delete(t.Context(), "bucket name")
		require.Error(t, err)
		assert.Zero(t, resp)
	})
}

func TestCreate(t *testing.T) {
	const someBucketData = `{
 "bucketName": "bucket name",
 "table": "metrics",
 "displayName": "Default metrics (15 months)",
 "retentionDays": 462,
 "metricInterval": "PT1M",
 "version": 1
}`

	t.Run("create bucket - OK", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST "+listPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusCreated, creatingBucketResponse)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Create(t.Context(), "bucket name", []byte(someBucketData))
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, resp.StatusCode)
		assert.Equal(t, creatingBucketResponse, string(resp.Data))
	})

	t.Run("create bucket - network error", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		resp, err := client.Create(t.Context(), "bucket name", []byte(someBucketData))
		require.Error(t, err)
		assert.Zero(t, resp)
	})

	t.Run("create bucket - invalid data", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Create(t.Context(), "bucket name", []byte("-)§/$/(="))
		var runtimeErr api.RuntimeError
		require.ErrorAs(t, err, &runtimeErr)
		assert.Equal(t, "unable to set bucket name", runtimeErr.Reason)
		assert.Zero(t, resp)
	})
}

func TestUpdate(t *testing.T) {
	t.Run("parent directory bucket name returns error and sends no request", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Update(t.Context(), "..", []byte("{}"))
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource buckets: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("returns an error when update fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, activeBucketResponse)
		})
		mux.HandleFunc("PUT "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusForbidden, "no write access message")
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Update(t.Context(), "bucket name", []byte("{}"))

		assert.Zero(t, resp)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusForbidden, apiError.StatusCode)
	})

	t.Run("update bucket - OK", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "bucket name", r.PathValue("bucketName"))
			testutils.WriteJSON(w, http.StatusOK, activeBucketResponse)
		})
		mux.HandleFunc("PUT "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "bucket name", r.PathValue("bucketName"))
			assert.Equal(t, "1", r.URL.Query().Get("optimistic-locking-version"))

			data, err := io.ReadAll(r.Body)
			assert.NoError(t, err)

			m := map[string]any{}
			err = json.Unmarshal(data, &m)
			assert.NoError(t, err)
			assert.Equal(t, "bucket name", m["bucketName"])

			testutils.WriteJSON(w, http.StatusOK, updatingBucketResponse)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Update(t.Context(), "bucket name", []byte("{}"))
		require.NoError(t, err)

		m := map[string]any{}
		err = json.Unmarshal(resp.Data, &m)
		require.NoError(t, err)

		assert.Equal(t, "bucket name", m["bucketName"])
	})

	t.Run("unmodified bucket - nothing happens", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "bucket name", r.PathValue("bucketName"))
			testutils.WriteJSON(w, http.StatusOK, activeBucketResponse)
		})
		mux.HandleFunc("PUT "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			assert.Fail(t, "unmodified bucket must not be updated")
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))
		data := []byte(`{
	 "bucketName": "bucket name",
	 "table": "metrics",
	 "displayName": "Default metrics (15 months)",
	 "retentionDays": 462,
	 "metricInterval": "PT1M"
	}`)

		resp, err := client.Update(t.Context(), "bucket name", data)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("returns an error when update fails with conflict", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, activeBucketResponse)
		})
		mux.HandleFunc("PUT "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusConflict, `some conflicting error'`)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Update(t.Context(), "bucket name", []byte("{}"))

		assert.Zero(t, resp)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusConflict, apiError.StatusCode)
	})

	t.Run("returns an error when update fails because GET fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusForbidden, "expected error, we don't want to get")
		})
		mux.HandleFunc("PUT "+bucketPattern, func(w http.ResponseWriter, r *http.Request) {
			assert.Fail(t, "PUT must not be called when GET fails")
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Update(t.Context(), "bucket name", []byte("{}"))

		assert.Zero(t, resp)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusForbidden, apiError.StatusCode)
	})
}

func TestDecodingBucketResponses(t *testing.T) {
	const bucket1 = `{
	"bucketName": "bucket name",
	"table": "metrics",
	"displayName": "Default metrics (15 months)",
	"status": "active",
	"retentionDays": 462,
	"metricInterval": "PT1M",
	"version": 1
}`
	const bucket2 = `{
	"bucketName": "another name",
	"table": "metrics",
	"displayName": "Some logs",
	"status": "active",
	"retentionDays": 31,
	"metricInterval": "PT2M",
	"version": 42
}`

	type bucket struct {
		Name          string `json:"bucketName"`
		Table         string `json:"table"`
		RetentionDays int    `json:"retentionDays"`
	}

	t.Run("Get single bucket", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+listPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, bucket1)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context())
		require.NoError(t, err)
		b, err := api.DecodeJSON[bucket](resp[0].Response)
		require.NoError(t, err)

		assert.Equal(t, "bucket name", b.Name)
		assert.Equal(t, "metrics", b.Table)
		assert.Equal(t, 462, b.RetentionDays)
	})

	t.Run("List multiple buckets", func(t *testing.T) {
		payload := fmt.Sprintf(`{
		"buckets": [
			%s,
			%s
		]
	}`, bucket1, bucket2)

		mux := http.NewServeMux()
		mux.HandleFunc("GET "+listPattern, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, payload)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := buckets.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context())
		require.NoError(t, err)

		list, err := api.DecodeJSONObjects[bucket](resp[0])
		require.NoError(t, err)
		assert.Len(t, list, 2)
		assert.Equal(t, bucket{
			Name:          "bucket name",
			Table:         "metrics",
			RetentionDays: 462,
		}, list[0])
		assert.Equal(t, bucket{
			Name:          "another name",
			Table:         "metrics",
			RetentionDays: 31,
		}, list[1])
	})
}
