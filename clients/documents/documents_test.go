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

package documents_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/documents"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/testutils"
)

const boundary = "Aas2UU1KdxSpaAyiNZ4-tnuzbwqnKuNK8vMOGy"

var contentType = fmt.Sprintf("multipart/form-data;boundary=%s", boundary)

const (
	documentsPath = "/platform/document/v1/documents"
	trashPath     = "/platform/document/v1/trash/documents"
)

// newClient starts a test server for the given mux and returns a documents client pointing at it.
func newClient(t *testing.T, mux *http.ServeMux) *documents.Client {
	t.Helper()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	u, _ := url.Parse(server.URL)
	return documents.NewClient(rest.NewClient(u, server.Client()))
}

// newFaultyClient returns a documents client whose transport always fails.
func newFaultyClient(t *testing.T) *documents.Client {
	t.Helper()
	server := httptest.NewServer(testutils.NoCallsMux(t))
	t.Cleanup(server.Close)

	u, _ := url.Parse(server.URL)
	return documents.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))
}

func TestDocumentClient_Get(t *testing.T) {
	const metadataContent = `Content-Disposition: form-data; name="metadata"
Content-Type: application/json

{
    "modificationInfo": {
        "createdBy": "12341234-1234-1234-1234-12341234",
        "createdTime": "2024-04-11T12:31:33.599Z",
        "lastModifiedBy": "2f321c04-566e-4779-b576-3c033b8cd9e9",
        "lastModifiedTime": "2024-04-11T12:31:33.599Z"
    },
    "access": [
        "read",
        "delete",
        "write"
    ],
    "id": "b17ec54b-07ac-4c73-9c4d-232e1b2e2420",
    "name": "my-test-db",
	"isPrivate": true,
    "type": "dashboard",
    "version": 1,
    "owner": "12341234-1234-1234-1234-12341234",
	"originAppId": "mytest.app",
	"originExtensionId": "mytest.extension"
}`
	const payloadContent = `Content-Disposition: form-data; name="content"; filename="my-test-db"
Content-Type: application/json

This is the document content`

	const getPath = "GET " + documentsPath + "/b17ec54b-07ac-4c73-9c4d-232e1b2e2420"

	payload := fmt.Sprintf("--%s\n%s\n--%s\n%s\n--%s--", boundary, metadataContent, boundary, payloadContent, boundary)
	payloadWithoutMetadata := fmt.Sprintf("--%s\n%s\n--%s--", boundary, payloadContent, boundary)
	payloadWithoutContent := fmt.Sprintf("--%s\n%s\n--%s--", boundary, metadataContent, boundary)

	t.Run("Get - no ID given", func(t *testing.T) {
		client := newClient(t, testutils.NoCallsMux(t))

		resp, err := client.Get(t.Context(), "")
		assert.Zero(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "documents", Field: "id", Reason: "is empty"})
	})

	t.Run("Get - parent directory id", func(t *testing.T) {
		client := newClient(t, testutils.NoCallsMux(t))

		resp, err := client.Get(t.Context(), "..")
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource documents: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("GET - OK", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(getPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", contentType)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(payload))
		})
		client := newClient(t, mux)

		multipartTempFileBeforeCount := getTemporaryMultipartFileCount(t)
		resp, err := client.Get(t.Context(), "b17ec54b-07ac-4c73-9c4d-232e1b2e2420")
		multipartTempFileAfterCount := getTemporaryMultipartFileCount(t)

		assert.NotZero(t, resp)
		assert.Equal(t, "b17ec54b-07ac-4c73-9c4d-232e1b2e2420", resp.ID)
		assert.Equal(t, "my-test-db", resp.Name)
		assert.Equal(t, true, resp.IsPrivate)
		assert.Equal(t, "dashboard", resp.Type)
		assert.Equal(t, 1, resp.Version)
		assert.Equal(t, "12341234-1234-1234-1234-12341234", resp.Owner)
		assert.NotNil(t, resp.OriginAppID)
		assert.Equal(t, "mytest.app", *resp.OriginAppID)
		assert.NotNil(t, resp.OriginExtensionID)
		assert.Equal(t, "mytest.extension", *resp.OriginExtensionID)
		assert.Equal(t, "This is the document content", string(resp.Data))
		assert.NotZero(t, resp.Request)
		require.NoError(t, err)
		assert.Equal(t, multipartTempFileBeforeCount, multipartTempFileAfterCount, "temporary multipart files should be cleaned up")
	})

	t.Run("GET - no multipart given", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(getPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(payload))
		})
		client := newClient(t, mux)

		_, err := client.Get(t.Context(), "b17ec54b-07ac-4c73-9c4d-232e1b2e2420")
		require.ErrorAs(t, err, &api.RuntimeError{})
		require.ErrorIs(t, err, http.ErrNotMultipart)
	})

	t.Run("GET - no boundary given", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(getPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "multipart/form-data")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(payload))
		})
		client := newClient(t, mux)

		_, err := client.Get(t.Context(), "b17ec54b-07ac-4c73-9c4d-232e1b2e2420")
		require.ErrorAs(t, err, &api.RuntimeError{})
		assert.ErrorContains(t, err, "unable to read multipart")
	})

	t.Run("GET - no metadata given", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(getPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", contentType)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(payloadWithoutMetadata))
		})
		client := newClient(t, mux)

		multipartTempFileBeforeCount := getTemporaryMultipartFileCount(t)
		_, err := client.Get(t.Context(), "b17ec54b-07ac-4c73-9c4d-232e1b2e2420")
		multipartTempFileAfterCount := getTemporaryMultipartFileCount(t)

		require.ErrorAs(t, err, &api.RuntimeError{})
		assert.ErrorContains(t, err, "metadata field not found in response")
		assert.Equal(t, multipartTempFileBeforeCount, multipartTempFileAfterCount, "temporary multipart files should be cleaned up")
	})

	t.Run("GET - no content given", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(getPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", contentType)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(payloadWithoutContent))
		})
		client := newClient(t, mux)

		multipartTempFileBeforeCount := getTemporaryMultipartFileCount(t)
		_, err := client.Get(t.Context(), "b17ec54b-07ac-4c73-9c4d-232e1b2e2420")
		multipartTempFileAfterCount := getTemporaryMultipartFileCount(t)

		require.ErrorAs(t, err, &api.RuntimeError{})
		assert.ErrorContains(t, err, "content field not found in response")
		assert.Equal(t, multipartTempFileBeforeCount, multipartTempFileAfterCount, "temporary multipart files should be cleaned up")
	})

	t.Run("GET - Unable to make HTTP call", func(t *testing.T) {
		client := newFaultyClient(t)

		resp, err := client.Get(t.Context(), "b17ec54b-07ac-4c73-9c4d-232e1b2e2420")
		assert.Zero(t, resp)
		require.Error(t, err)
	})

	t.Run("GET - API Call returned with != 2xx", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc(getPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		})
		client := newClient(t, mux)

		resp, err := client.Get(t.Context(), "b17ec54b-07ac-4c73-9c4d-232e1b2e2420")
		assert.Zero(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusBadRequest, apiError.StatusCode)
	})
}

// getTemporaryMultipartFileCount counts the number of temporary files with the prefix "multipart-".
// These are typically created by multipart reader in the system's temp directory.
// This function is used to ensure that such files are properly cleaned up after processing multipart responses.
func getTemporaryMultipartFileCount(t *testing.T) int {
	entries, err := os.ReadDir(os.TempDir())
	require.NoError(t, err, "failed to read temp dir")
	count := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "multipart-") {
			count++
		}
	}
	return count
}

func TestDocumentClient_Create(t *testing.T) {
	const (
		expected = `{
  "id": "f0427cd7-c779-4dc1-9cf6-2730738b4ea0",
  "name": "name",
  "type": "notebook",
  "isPrivate": false,
  "description": null,
  "version": 2
}`
		respCreate = `{
  "id": "f6e26fdd-1451-4655-b6ab-1240a00c1fba",
  "name": "name",
  "type": "notebook",
  "isPrivate": true,
  "description": null,
  "version": 1
}`
		respPatch = `{"documentMetadata":` + expected + `}`

		createdID = "f6e26fdd-1451-4655-b6ab-1240a00c1fba"
	)

	// payload returned by get call prior to delete. Here we reuse respCreate since the delete call only needs the version number from the metadata.
	deleteGetPayload := fmt.Sprintf("--%s\nContent-Disposition: form-data; name=\"metadata\"\nContent-Type: application/json\n\n%s\n--%s--", boundary, respCreate, boundary)

	handleCreate := func(mux *http.ServeMux) {
		mux.HandleFunc("POST "+documentsPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(respCreate))
		})
	}

	handleRollbackGet := func(mux *http.ServeMux) {
		mux.HandleFunc("GET "+documentsPath+"/"+createdID, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", contentType)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(deleteGetPayload))
		})
	}

	t.Run("simple case", func(t *testing.T) {
		mux := http.NewServeMux()
		handleCreate(mux)
		mux.HandleFunc("PATCH "+documentsPath+"/"+createdID, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(respPatch))
		})
		client := newClient(t, mux)

		res, err := client.Create(t.Context(), documents.Metadata{Name: "name", ID: "extID", Type: documents.Notebook}, []byte("this is the content"))

		require.NoError(t, err)
		assert.JSONEq(t, expected, string(res.Data))
	})

	t.Run("create call returns parent directory id", func(t *testing.T) {
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("POST "+documentsPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id": "..", "name": "name", "type": "notebook", "isPrivate": true, "version": 1}`))
		})
		client := newClient(t, mux)

		res, err := client.Create(t.Context(), documents.Metadata{Name: "name", ID: "extID", Type: documents.Notebook}, []byte("this is the content"))

		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, "invalid request with id .. in resource documents: failed to construct URL. invalid path segment: \"..\"\n"+
			"invalid request with id .. in resource documents: failed to construct URL. invalid path segment: \"..\"")
		assert.Empty(t, res)
	})

	t.Run("create call returns invalid response body", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST "+documentsPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		client := newClient(t, mux)

		_, err := client.Create(t.Context(), documents.Metadata{Name: "name", ID: "extID", Type: documents.Notebook}, []byte("this is the content"))

		require.ErrorAs(t, err, &api.RuntimeError{})
		jsonErr := &json.SyntaxError{}
		require.ErrorAs(t, err, &jsonErr)
	})

	t.Run("create call returns non successful response", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST "+documentsPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})
		client := newClient(t, mux)

		res, err := client.Create(t.Context(), documents.Metadata{Name: "name", ID: "extID", Type: documents.Notebook}, []byte("this is the content"))

		require.Empty(t, res)
		require.Error(t, err)
	})

	t.Run("patch call returns non successful response; rollback success", func(t *testing.T) {
		mux := http.NewServeMux()
		handleCreate(mux)
		mux.HandleFunc("PATCH "+documentsPath+"/"+createdID, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("some internal error"))
		})
		handleRollbackGet(mux)
		mux.HandleFunc("DELETE "+documentsPath+"/"+createdID, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		mux.HandleFunc("DELETE "+trashPath+"/"+createdID, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		client := newClient(t, mux)

		res, err := client.Create(t.Context(), documents.Metadata{Name: "name", ID: "extID", Type: documents.Notebook}, []byte("this is the content"))

		assert.Empty(t, res)
		require.Error(t, err)
		require.ErrorAs(t, err, &api.APIError{})
		assert.ErrorContains(t, err, "some internal error")
	})

	t.Run("patch call returns 404 - retry succeeds", func(t *testing.T) {
		patchCalls := 0
		mux := http.NewServeMux()
		handleCreate(mux)
		mux.HandleFunc("PATCH "+documentsPath+"/"+createdID, func(w http.ResponseWriter, r *http.Request) {
			patchCalls++
			if patchCalls == 1 {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(respPatch))
		})
		client := newClient(t, mux)

		res, err := client.Create(t.Context(), documents.Metadata{Name: "name", ID: "extID", Type: documents.Notebook}, []byte("this is the content"))

		require.NoError(t, err)
		assert.JSONEq(t, expected, string(res.Data))
		assert.Equal(t, 2, patchCalls)
	})

	t.Run("patch call returns 404 - retry fails", func(t *testing.T) {
		patchCalls := 0
		mux := http.NewServeMux()
		handleCreate(mux)
		mux.HandleFunc("PATCH "+documentsPath+"/"+createdID, func(w http.ResponseWriter, r *http.Request) {
			patchCalls++
			w.WriteHeader(http.StatusNotFound)
		})
		client := newClient(t, mux)

		res, err := client.Create(t.Context(), documents.Metadata{Name: "name", ID: "extID", Type: documents.Notebook}, []byte("this is the content"))

		assert.Empty(t, res)
		require.Error(t, err)
		require.ErrorAs(t, err, &api.APIError{})
		assert.ErrorContains(t, err, "failed with status code 404")
		assert.Equal(t, 5, patchCalls)
	})

	t.Run("patch call returns non successful response; rollback fails", func(t *testing.T) {
		mux := http.NewServeMux()
		handleCreate(mux)
		mux.HandleFunc("PATCH "+documentsPath+"/"+createdID, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("some internal error"))
		})
		handleRollbackGet(mux)
		mux.HandleFunc("DELETE "+documentsPath+"/"+createdID, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})
		mux.HandleFunc("DELETE "+trashPath+"/"+createdID, func(w http.ResponseWriter, r *http.Request) {
			assert.Fail(t, "trash must not be purged when the delete fails")
		})
		client := newClient(t, mux)

		res, err := client.Create(t.Context(), documents.Metadata{Name: "name", ID: "extID", Type: documents.Notebook}, []byte("this is the content"))

		assert.Empty(t, res)
		require.Error(t, err)
		require.ErrorAs(t, err, &api.APIError{})
		assert.ErrorContains(t, err, "some internal error")
	})
}

func TestDocumentClient_Update(t *testing.T) {
	const (
		expected = `{
"id": "038ab74f-0a3a-4bf8-9068-85e2d633a1e6",
"name": "my-test-db",
"isPrivate": true,
"type": "dashboard",
"version": 1
}`
		getPayload = `--Aas2UU1KdxSpaAyiNZ4-tnuzbwqnKuNK8vMOGy
Content-Disposition: form-data; name="metadata"
Content-Type: application/json

{
    "modificationInfo": {
        "createdBy": "12341234-1234-1234-1234-12341234",
        "createdTime": "2024-04-11T12:31:33.599Z",
        "lastModifiedBy": "2f321c04-566e-4779-b576-3c033b8cd9e9",
        "lastModifiedTime": "2024-04-11T12:31:33.599Z"
    },
    "access": [
        "read",
        "delete",
        "write"
    ],
    "id": "b17ec54b-07ac-4c73-9c4d-232e1b2e2420",
    "name": "my-test-db",
	"isPrivate": true,
    "type": "dashboard",
    "version": 1,
    "owner": "12341234-1234-1234-1234-12341234"
}
--Aas2UU1KdxSpaAyiNZ4-tnuzbwqnKuNK8vMOGy
Content-Disposition: form-data; name="content"; filename="my-test-db"
Content-Type: application/json

This is the document content
--Aas2UU1KdxSpaAyiNZ4-tnuzbwqnKuNK8vMOGy--
`

		documentContent = "This is the document content"

		patchPayload = `{"documentMetadata":` + expected + `}`

		documentPath = documentsPath + "/038ab74f-0a3a-4bf8-9068-85e2d633a1e6"
	)

	handleGet := func(mux *http.ServeMux, body string) {
		mux.HandleFunc("GET "+documentPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", contentType)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(body))
		})
	}

	t.Run("Update - Missing id", func(t *testing.T) {
		client := newClient(t, testutils.NoCallsMux(t))

		resp, err := client.Update(t.Context(), documents.Metadata{ID: "", Name: "my-dashboard", IsPrivate: true, Type: documents.Dashboard}, []byte(documentContent))
		assert.Zero(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "documents", Field: "id", Reason: "is empty"})
	})

	t.Run("Update - parent directory id", func(t *testing.T) {
		client := newClient(t, testutils.NoCallsMux(t))

		resp, err := client.Update(t.Context(), documents.Metadata{ID: "..", Name: "my-dashboard", IsPrivate: true, Type: documents.Dashboard}, []byte(documentContent))
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource documents: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("Update - Document not found", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+documentPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})
		client := newClient(t, mux)

		resp, err := client.Update(t.Context(), documents.Metadata{ID: "038ab74f-0a3a-4bf8-9068-85e2d633a1e6", Name: "my-dashboard", IsPrivate: true, Type: documents.Dashboard}, []byte(documentContent))
		assert.Zero(t, resp)
		require.Error(t, err)
	})

	t.Run("Update - Fails to fetch existing document", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+documentPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})
		client := newClient(t, mux)

		resp, err := client.Update(t.Context(), documents.Metadata{ID: "038ab74f-0a3a-4bf8-9068-85e2d633a1e6", Name: "my-dashboard", IsPrivate: true, Type: documents.Dashboard}, []byte(documentContent))

		assert.Zero(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("Update - Existing document found", func(t *testing.T) {
		mux := http.NewServeMux()
		handleGet(mux, getPayload)
		mux.HandleFunc("PATCH "+documentPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(patchPayload))
		})
		client := newClient(t, mux)

		resp, err := client.Update(t.Context(), documents.Metadata{ID: "038ab74f-0a3a-4bf8-9068-85e2d633a1e6", Name: "my-dashboard", IsPrivate: true, Type: documents.Dashboard}, []byte(documentContent))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.JSONEq(t, expected, string(resp.Data))
	})

	t.Run("Update - Existing document found with arbitrary document-kind", func(t *testing.T) {
		const someArbitraryDocumentType = "my-super-awesome-document-kind"

		mux := http.NewServeMux()
		handleGet(mux, strings.ReplaceAll(getPayload, documents.Dashboard, someArbitraryDocumentType))
		mux.HandleFunc("PATCH "+documentPath, func(w http.ResponseWriter, r *http.Request) {
			if err := r.ParseMultipartForm(32 << 10); !assert.NoError(t, err, "unable to parse multipart form data") { // 32 kb
				return
			}

			assert.Equal(t, []string{someArbitraryDocumentType}, r.MultipartForm.Value["type"])
			assert.Equal(t, []string{"false"}, r.MultipartForm.Value["isPrivate"])
			assert.Equal(t, []string{"my-dashboard"}, r.MultipartForm.Value["name"])

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(strings.ReplaceAll(patchPayload, documents.Dashboard, someArbitraryDocumentType)))
		})
		client := newClient(t, mux)

		resp, err := client.Update(t.Context(), documents.Metadata{ID: "038ab74f-0a3a-4bf8-9068-85e2d633a1e6", Name: "my-dashboard", Type: someArbitraryDocumentType}, []byte(documentContent))
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		expected := strings.ReplaceAll(expected, documents.Dashboard, someArbitraryDocumentType)

		assert.JSONEq(t, expected, string(resp.Data))
	})

	t.Run("Update - Existing document found - Update fails", func(t *testing.T) {
		mux := http.NewServeMux()
		handleGet(mux, getPayload)
		mux.HandleFunc("PATCH "+documentPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})
		client := newClient(t, mux)

		resp, err := client.Update(t.Context(), documents.Metadata{ID: "038ab74f-0a3a-4bf8-9068-85e2d633a1e6", Name: "my-dashboard", IsPrivate: true, Type: documents.Dashboard}, []byte(documentContent))

		assert.Zero(t, resp)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("Update - Existing document found - Update fails due to invalid response body", func(t *testing.T) {
		mux := http.NewServeMux()
		handleGet(mux, getPayload)
		mux.HandleFunc("PATCH "+documentPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		client := newClient(t, mux)

		_, err := client.Update(t.Context(), documents.Metadata{ID: "038ab74f-0a3a-4bf8-9068-85e2d633a1e6", Name: "my-dashboard", IsPrivate: true, Type: documents.Dashboard}, []byte(documentContent))

		require.ErrorAs(t, err, &api.RuntimeError{})
		jsonErr := &json.SyntaxError{}
		require.ErrorAs(t, err, &jsonErr)
	})
}

func TestDocumentClient_List(t *testing.T) {
	// The list endpoint returns a reduced metadata object. These payloads are what
	// it returns for the add-fields values List asks for: description, labels and
	// originExtensionId on top of the defaults. isReshareable is absent because it
	// cannot be requested — see Metadata.IsReshareable.
	const listPayloadPage1 = `{
    "documents": [
        {
            "modificationInfo": {
                "createdBy": "12341234-1234-1234-1234-12341234",
                "createdTime": "2024-04-10T17:21:06.797Z",
                "lastModifiedBy": "2f321c04-566e-4779-b576-3c033b8cd9e9",
                "lastModifiedTime": "2024-04-10T17:21:06.797Z"
            },
            "access": [
                "read",
                "write",
                "delete"
            ],
            "id": "id1",
            "name": "name1",
			"isPrivate": true,
            "type": "dashboard",
            "version": 1,
            "owner": "owner1",
			"originAppId": "app1",
      		"originExtensionId": null,
			"description": "description1",
			"labels": ["alpha", "beta"]
        }
    ],
    "nextPageKey": "next",
    "totalCount": 2
}`

	const listPayloadPage2 = `{
    "documents": [
        {
            "modificationInfo": {
                "createdBy": "12341234-1234-1234-1234-12341234",
                "createdTime": "2024-04-10T17:21:06.797Z",
                "lastModifiedBy": "2f321c04-566e-4779-b576-3c033b8cd9e9",
                "lastModifiedTime": "2024-04-10T17:21:06.797Z"
            },
            "access": [
                "read",
                "write",
                "delete"
            ],
            "id": "id2",
            "name": "name2",
			"isPrivate": false,
            "type": "dashboard",
            "version": 1,
            "owner": "owner2",
			"originAppId": null,
      		"originExtensionId": "extension1",
			"labels": []
        }
    ],
    "nextPageKey": null,
    "totalCount": 2
}`

	// wantAddFields is the add-field set List must request; without it the list
	// payloads above would come back without description, labels or
	// originExtensionId.
	const wantAddFields = "add-fields=description&add-fields=labels&add-fields=originExtensionId"

	t.Run("List - OK", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+documentsPath, func(w http.ResponseWriter, r *http.Request) {
			switch v := r.URL.Query().Get("page-key"); v {
			case "":
				assert.Equal(t, wantAddFields+"&filter=type+%3D%3D+%27dashboard%27", r.URL.RawQuery)
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(listPayloadPage1))
			case "next":
				assert.Equal(t, wantAddFields+"&filter=type+%3D%3D+%27dashboard%27&page-key=next", r.URL.RawQuery)
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(listPayloadPage2))
			default:
				assert.Failf(t, "unexpected page-key", "%q", v)
			}
		})
		client := newClient(t, mux)

		resp, err := client.List(t.Context(), "type == 'dashboard'")
		require.NoError(t, err)
		assert.Len(t, resp.Responses, 2)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		assert.Equal(t, "id1", resp.Responses[0].ID)
		assert.Equal(t, "name1", resp.Responses[0].Name)
		assert.Equal(t, true, resp.Responses[0].IsPrivate)
		assert.Equal(t, "dashboard", resp.Responses[0].Type)
		assert.Equal(t, 1, resp.Responses[0].Version)
		assert.Equal(t, "owner1", resp.Responses[0].Owner)
		assert.NotNil(t, resp.Responses[0].OriginAppID)
		assert.Equal(t, "app1", *resp.Responses[0].OriginAppID)
		assert.Nil(t, resp.Responses[0].OriginExtensionID)
		require.NotNil(t, resp.Responses[0].Description)
		assert.Equal(t, "description1", *resp.Responses[0].Description)
		assert.Equal(t, []string{"alpha", "beta"}, resp.Responses[0].Labels)
		assert.Nil(t, resp.Responses[0].IsReshareable, "the list endpoint cannot return isReshareable")
		assert.Equal(t, []string{"read", "write", "delete"}, resp.Responses[0].Access)
		require.NotNil(t, resp.Responses[0].ModificationInfo)
		assert.Equal(t, "12341234-1234-1234-1234-12341234", resp.Responses[0].ModificationInfo.CreatedBy)
		assert.Equal(t, http.StatusOK, resp.Responses[0].StatusCode)

		assert.Equal(t, "id2", resp.Responses[1].ID)
		assert.Equal(t, "name2", resp.Responses[1].Name)
		assert.Equal(t, false, resp.Responses[1].IsPrivate)
		assert.Equal(t, "dashboard", resp.Responses[1].Type)
		assert.Equal(t, 1, resp.Responses[1].Version)
		assert.Equal(t, "owner2", resp.Responses[1].Owner)
		assert.Nil(t, resp.Responses[1].OriginAppID)
		assert.NotNil(t, resp.Responses[1].OriginExtensionID)
		assert.EqualValues(t, "extension1", *resp.Responses[1].OriginExtensionID)
		assert.Nil(t, resp.Responses[1].Description)
		assert.Nil(t, resp.Responses[1].IsReshareable, "the list endpoint cannot return isReshareable")
		assert.Empty(t, resp.Responses[1].Labels)
		require.NotNil(t, resp.Responses[1].ModificationInfo)
		assert.Equal(t, http.StatusOK, resp.Responses[1].StatusCode)
	})

	t.Run("List - Loading Page Fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+documentsPath, func(w http.ResponseWriter, r *http.Request) {
			switch v := r.URL.Query().Get("page-key"); v {
			case "":
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(listPayloadPage1))
			case "next": // the request for the second page fails
				w.WriteHeader(http.StatusInternalServerError)
			default:
				assert.Failf(t, "unexpected page-key", "%q", v)
			}
		})
		client := newClient(t, mux)

		resp, err := client.List(t.Context(), "")

		assert.Zero(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
		assert.Len(t, resp.Responses, 0)
	})

	t.Run("List - Request Fails", func(t *testing.T) {
		client := newFaultyClient(t)

		resp, err := client.List(t.Context(), "")
		assert.Zero(t, resp)
		require.Error(t, err)
	})

	t.Run("List - Requested data is invalid", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+documentsPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		client := newClient(t, mux)

		_, err := client.List(t.Context(), "type == 'dashboard'")
		require.ErrorAs(t, err, &api.RuntimeError{})
		jsonErr := &json.SyntaxError{}
		require.ErrorAs(t, err, &jsonErr)
	})
}

func TestDocumentClient_Delete(t *testing.T) {

	const getPayload = `--Aas2UU1KdxSpaAyiNZ4-tnuzbwqnKuNK8vMOGy
Content-Disposition: form-data; name="metadata"
Content-Type: application/json

{
    "modificationInfo": {
        "createdBy": "12341234-1234-1234-1234-12341234",
        "createdTime": "2024-04-11T12:31:33.599Z",
        "lastModifiedBy": "2f321c04-566e-4779-b576-3c033b8cd9e9",
        "lastModifiedTime": "2024-04-11T12:31:33.599Z"
    },
    "access": [
        "read",
        "delete",
        "write"
    ],
    "id": "b17ec54b-07ac-4c73-9c4d-232e1b2e2420",
    "name": "my-test-db",
	"isPrivate": true,
    "type": "dashboard",
    "version": 1,
    "owner": "12341234-1234-1234-1234-12341234"
}
--Aas2UU1KdxSpaAyiNZ4-tnuzbwqnKuNK8vMOGy
Content-Disposition: form-data; name="content"; filename="my-test-db"
Content-Type: application/json

This is the document content
--Aas2UU1KdxSpaAyiNZ4-tnuzbwqnKuNK8vMOGy--
`

	const (
		documentPath      = documentsPath + "/id-of-document"
		trashDocumentPath = trashPath + "/id-of-document"
	)

	handleGet := func(mux *http.ServeMux) {
		mux.HandleFunc("GET "+documentPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", contentType)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(getPayload))
		})
	}

	handleStatus := func(mux *http.ServeMux, pattern string, status int) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		})
	}

	t.Run("Delete - id missing", func(t *testing.T) {
		client := newClient(t, testutils.NoCallsMux(t))

		resp, err := client.Delete(t.Context(), "")
		assert.Zero(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "documents", Field: "id", Reason: "is empty"})
	})

	t.Run("Delete - parent directory id", func(t *testing.T) {
		client := newClient(t, testutils.NoCallsMux(t))

		resp, err := client.Delete(t.Context(), "..")
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource documents: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("Delete - OK", func(t *testing.T) {
		mux := http.NewServeMux()
		handleGet(mux)
		handleStatus(mux, "DELETE "+documentPath, http.StatusOK)
		handleStatus(mux, "DELETE "+trashDocumentPath, http.StatusOK)
		client := newClient(t, mux)

		resp, err := client.Delete(t.Context(), "id-of-document")
		assert.Zero(t, resp)
		require.NoError(t, err)
	})

	t.Run("Delete - Document not found - still purges trash", func(t *testing.T) {
		trashCalled := false
		mux := http.NewServeMux()
		handleStatus(mux, "GET "+documentPath, http.StatusNotFound)
		mux.HandleFunc("DELETE "+trashDocumentPath, func(w http.ResponseWriter, r *http.Request) {
			trashCalled = true
			w.WriteHeader(http.StatusOK)
		})
		client := newClient(t, mux)

		resp, err := client.Delete(t.Context(), "id-of-document")

		assert.Zero(t, resp)
		require.NoError(t, err)
		assert.True(t, trashCalled, "trash should be purged")
	})

	t.Run("Delete - Document not found - trash call also fails", func(t *testing.T) {
		mux := http.NewServeMux()
		handleStatus(mux, "GET "+documentPath, http.StatusNotFound)
		handleStatus(mux, "DELETE "+trashDocumentPath, http.StatusInternalServerError)
		client := newClient(t, mux)

		resp, err := client.Delete(t.Context(), "id-of-document")

		assert.Zero(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("Delete - Fails to fetch existing document", func(t *testing.T) {
		mux := http.NewServeMux()
		handleStatus(mux, "GET "+documentPath, http.StatusInternalServerError)
		client := newClient(t, mux)

		resp, err := client.Delete(t.Context(), "id-of-document")

		assert.Zero(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("Delete - Trash call returns non-successful response", func(t *testing.T) {
		mux := http.NewServeMux()
		handleGet(mux)
		handleStatus(mux, "DELETE "+documentPath, http.StatusOK)
		handleStatus(mux, "DELETE "+trashDocumentPath, http.StatusInternalServerError)
		client := newClient(t, mux)

		resp, err := client.Delete(t.Context(), "id-of-document")

		assert.Zero(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("Delete - Trash call fails to execute", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		mux := http.NewServeMux()
		handleGet(mux)
		handleStatus(mux, "DELETE "+documentPath, http.StatusOK)
		mux.HandleFunc("DELETE "+trashDocumentPath, func(w http.ResponseWriter, r *http.Request) {
			cancel() // cancel the client context to simulate a request failure
			// wait until the client has abandoned the request so no response reaches it
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
			w.WriteHeader(http.StatusOK)
		})
		client := newClient(t, mux)

		resp, err := client.Delete(ctx, "id-of-document")

		assert.Zero(t, resp)
		require.ErrorAs(t, err, &api.ClientError{})
	})

	t.Run("Delete - Failed to execute Request", func(t *testing.T) {
		client := newFaultyClient(t)

		resp, err := client.Delete(t.Context(), "id-of-document")
		assert.Zero(t, resp)
		require.Error(t, err)
	})
}
