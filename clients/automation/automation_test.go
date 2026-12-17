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

package automation_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/automation"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/testutils"
)

const (
	workflowsPath         = "/platform/automation/v1/workflows"
	businessCalendarsPath = "/platform/automation/v1/business-calendars"
	testID                = "91cc8988-2223-404a-a3f5-5f1a839ecd45"
	workflowPath          = workflowsPath + "/" + testID
	businessCalendarPath  = businessCalendarsPath + "/" + testID
)

// newClient returns a client talking to a test server that serves mux.
func newClient(t *testing.T, mux *http.ServeMux, opts ...rest.Option) *automation.Client {
	t.Helper()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	return automation.NewClient(rest.NewClient(u, server.Client(), opts...))
}

// newFaultyClient returns a client whose HTTP transport always fails.
func newFaultyClient(t *testing.T) *automation.Client {
	t.Helper()
	server := httptest.NewServer(testutils.NoCallsMux(t))
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	return automation.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))
}

func TestAutomationClient_Get(t *testing.T) {
	const payload = `{ "id" : "91cc8988-2223-404a-a3f5-5f1a839ecd45", "data" : "some-data1" }`

	t.Run("Get - no ID given", func(t *testing.T) {
		client := newClient(t, testutils.NoCallsMux(t))

		resp, err := client.Get(t.Context(), automation.Workflows, "")
		assert.Zero(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "automation workflows", Field: "id", Reason: "is empty"})
	})

	t.Run("Get - parent directory ID returns error and sends no request", func(t *testing.T) {
		client := automation.NewClient(&rest.Client{})

		resp, err := client.Get(t.Context(), automation.Workflows, "..")
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource automation workflows: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("Get - parent directory ID for resource without custom get path returns error and sends no request", func(t *testing.T) {
		client := automation.NewClient(&rest.Client{})

		resp, err := client.Get(t.Context(), automation.BusinessCalendars, "..")
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource automation business calendars: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("GET - OK", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, payload)
		})
		client := newClient(t, mux)

		resp, err := client.Get(t.Context(), automation.Workflows, testID)
		assert.NotNil(t, resp)
		assert.Equal(t, payload, string(resp.Data))
		require.NoError(t, err)
	})

	t.Run("GET - Invalid ID does not retry", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			testutils.WriteJSON(w, http.StatusBadRequest, payload)
		})
		client := newClient(t, mux, rest.WithRetryOptions(&rest.RetryOptions{MaxRetries: 10, ShouldRetryFunc: rest.RetryIfTooManyRequestsOrServiceUnavailable}))

		resp, err := client.Get(t.Context(), automation.Workflows, testID)
		assert.Zero(t, resp)
		require.Error(t, err)
		assert.Equal(t, 1, calls)
	})

	t.Run("GET - Unable to make HTTP call", func(t *testing.T) {
		client := newFaultyClient(t)

		resp, err := client.Get(t.Context(), automation.Workflows, testID)
		assert.Zero(t, resp)
		require.Error(t, err)
	})

	t.Run("GET - OK - BusinessCalendars uses default path without export", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+businessCalendarPath, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, payload)
		})
		client := newClient(t, mux)

		resp, err := client.Get(t.Context(), automation.BusinessCalendars, testID)
		assert.NotNil(t, resp)
		assert.Equal(t, payload, string(resp.Data))
		require.NoError(t, err)
	})

	t.Run("GET - API Call returned with != 2xx", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		})
		client := newClient(t, mux)

		resp, err := client.Get(t.Context(), automation.Workflows, testID)

		assert.Zero(t, resp)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusBadRequest, apiError.StatusCode)
	})
}

func TestAutomationClient_Create(t *testing.T) {
	const payload = `{ "id" : "91cc8988-2223-404a-a3f5-5f1a839ecd45", "data" : "some-data1" }`

	t.Run("Create  - OK", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST "+workflowsPath, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusCreated, payload)
		})
		client := newClient(t, mux)

		resp, err := client.Create(t.Context(), automation.Workflows, []byte(payload))
		assert.NotNil(t, resp)
		assert.Equal(t, payload, string(resp.Data))
		require.NoError(t, err)
	})

	t.Run("Create - HTTP PUT returns non 2xx", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST "+workflowsPath, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusInternalServerError, "{}")
		})
		client := newClient(t, mux)

		resp, err := client.Create(t.Context(), automation.Workflows, []byte(payload))

		assert.Zero(t, resp)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("Create - Unable to make HTTP POST call", func(t *testing.T) {
		client := newFaultyClient(t)

		resp, err := client.Create(t.Context(), automation.Workflows, []byte(payload))
		assert.Zero(t, resp)
		require.Error(t, err)
	})
}

func TestAutomationClient_Update(t *testing.T) {
	const payload = `{ "id" : "91cc8988-2223-404a-a3f5-5f1a839ecd45", "data" : "some-data1" }`

	t.Run("Update - no ID given", func(t *testing.T) {
		client := newClient(t, testutils.NoCallsMux(t))

		resp, err := client.Update(t.Context(), automation.Workflows, "", []byte(payload))
		assert.Zero(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "automation workflows", Field: "id", Reason: "is empty"})
	})

	t.Run("Update - parent directory ID returns error and sends no request", func(t *testing.T) {
		client := automation.NewClient(&rest.Client{})

		resp, err := client.Update(t.Context(), automation.Workflows, "..", []byte(payload))
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource automation workflows: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("Update  - try with adminAccess -if fails try without - OK", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("PUT "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			adminAccessQP := r.URL.Query()["adminAccess"]
			status := http.StatusOK
			if calls == 1 {
				assert.Equal(t, []string{"true"}, adminAccessQP)
				status = http.StatusForbidden
			} else {
				assert.Empty(t, adminAccessQP)
			}
			testutils.WriteJSON(w, status, payload)
		})
		client := newClient(t, mux)

		resp, err := client.Update(t.Context(), automation.Workflows, testID, []byte(payload))
		assert.NotNil(t, resp)
		assert.Equal(t, payload, string(resp.Data))
		require.NoError(t, err)
		assert.Equal(t, 2, calls)
	})

	t.Run("Update - HTTP PUT returns non 2xx", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("PUT "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusInternalServerError, "{}")
		})
		client := newClient(t, mux)

		resp, err := client.Update(t.Context(), automation.Workflows, testID, []byte(payload))

		assert.Zero(t, resp)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("Update - HTTP PUT call is not possible", func(t *testing.T) {
		client := newFaultyClient(t)

		resp, err := client.Update(t.Context(), automation.Workflows, testID, []byte(payload))

		assert.Zero(t, resp)
		require.Error(t, err)
	})

	t.Run("Update - Fails if payload is invalid", func(t *testing.T) {
		client := newClient(t, testutils.NoCallsMux(t))
		_, err := client.Update(t.Context(), automation.Workflows, testID, []byte("invalid data"))

		var runtimeErr api.RuntimeError
		require.ErrorAs(t, err, &runtimeErr)
		assert.Equal(t, "unable to remove id field from payload", runtimeErr.Reason)
		var syntaxErr *json.SyntaxError
		require.ErrorAs(t, err, &syntaxErr)
	})
}

func TestAutomationClient_Delete(t *testing.T) {
	t.Run("Delete - no ID given", func(t *testing.T) {
		client := newClient(t, testutils.NoCallsMux(t))

		resp, err := client.Delete(t.Context(), automation.BusinessCalendars, "")
		assert.Zero(t, resp)
		require.ErrorIs(t, err, api.ValidationError{Resource: "automation business calendars", Field: "id", Reason: "is empty"})
	})

	t.Run("Delete - parent directory ID returns error and sends no request", func(t *testing.T) {
		client := automation.NewClient(&rest.Client{})

		resp, err := client.Delete(t.Context(), automation.BusinessCalendars, "..")
		assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
		assert.EqualError(t, err, `invalid request with id .. in resource automation business calendars: failed to construct URL. invalid path segment: ".."`)
		assert.Empty(t, resp)
	})

	t.Run("Delete - HTTP Call fails", func(t *testing.T) {
		client := newFaultyClient(t)

		resp, err := client.Delete(t.Context(), automation.Workflows, testID)
		assert.Zero(t, resp)
		var clientErr api.ClientError
		require.ErrorAs(t, err, &clientErr)
	})

	t.Run("Delete - adminAccess query parameter set", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, []string{"true"}, r.URL.Query()["adminAccess"])
			testutils.WriteJSON(w, http.StatusOK, "{}")
		})
		mux.HandleFunc("DELETE "+businessCalendarPath, func(w http.ResponseWriter, r *http.Request) {
			assert.Nil(t, r.URL.Query()["adminAccess"])
			testutils.WriteJSON(w, http.StatusOK, "{}")
		})
		client := newClient(t, mux)
		_, err := client.Delete(t.Context(), automation.Workflows, testID)
		require.NoError(t, err)
		_, err = client.Delete(t.Context(), automation.BusinessCalendars, testID)
		require.NoError(t, err)
	})

	t.Run("Delete - adminAccess forbidden", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			adminAccessQP := r.URL.Query()["adminAccess"]
			status := http.StatusOK
			if calls == 1 {
				assert.Equal(t, []string{"true"}, adminAccessQP)
				status = http.StatusForbidden
			} else {
				assert.Empty(t, adminAccessQP)
			}
			testutils.WriteJSON(w, status, "{}")
		})
		client := newClient(t, mux)

		resp, err := client.Delete(t.Context(), automation.Workflows, testID)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 2, calls)
		require.NoError(t, err)
	})

	t.Run("Delete - adminAccess forbidden - DELETE API Call returned with != 2xx", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			status := http.StatusInternalServerError
			if calls == 1 {
				status = http.StatusForbidden
			}
			testutils.WriteJSON(w, status, "{}")
		})
		client := newClient(t, mux)

		resp, err := client.Delete(t.Context(), automation.Workflows, testID)
		assert.Equal(t, 2, calls)
		assert.Zero(t, resp)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("Delete - adminAccess forbidden - resource not found", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			testutils.WriteJSON(w, http.StatusNotFound, "{}")
		})
		client := newClient(t, mux)

		resp, err := client.Delete(t.Context(), automation.Workflows, testID)
		assert.Equal(t, 1, calls)
		assert.Zero(t, resp)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusNotFound, apiError.StatusCode)
	})
}

func TestAutomationClient_List(t *testing.T) {

	payloadePages := []string{`{ "count": 3,"results":
			[
				{"id": "82e7e7a4-dc69-4a7f-b0ad-7123f579ddf6","title": "Workflow1"},
				{"id": "da105889-3817-435a-8b15-ec9777374b99","title": "Workflow2"}
  			]
		}`,
		`{ "count": 3,"results":
			[
				{"id": "82e7e7a4-dc69-4a7f-b0ad-7123f579ddf6","title": "Workflow3"}
  			]
		}`,
	}

	t.Run("List - Paginated - OK", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowsPath, func(w http.ResponseWriter, r *http.Request) {
			switch offset := r.URL.Query().Get("offset"); offset {
			case "0":
				testutils.WriteJSON(w, http.StatusOK, payloadePages[0])
			case "2":
				testutils.WriteJSON(w, http.StatusOK, payloadePages[1])
			default:
				assert.Failf(t, "unexpected offset", "%q", offset)
			}
		})
		client := newClient(t, mux)

		resp, err := client.List(t.Context(), automation.Workflows)
		assert.Len(t, resp, 2)
		assert.Len(t, resp[0].Objects, 2)
		assert.Len(t, resp[1].Objects, 1)
		require.NoError(t, err)
	})

	t.Run("List - Paginated - With Admin Permissions Missing", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowsPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			if r.URL.Query().Get("adminAccess") == "true" {
				testutils.WriteJSON(w, http.StatusForbidden, "{}")
				return
			}

			switch offset := r.URL.Query().Get("offset"); offset {
			case "0":
				testutils.WriteJSON(w, http.StatusOK, `{ "count": 2,"results": [ {"id": "82e7e7a4-dc69-4a7f-b0ad-7123f579ddf6","title": "Workflow1"} ] }`)
			case "1":
				testutils.WriteJSON(w, http.StatusOK, `{ "count": 2,"results": [ {"id": "da105889-3817-435a-8b15-ec9777374b99","title": "Workflow2"} ] }`)
			default:
				assert.Failf(t, "unexpected offset", "%q", offset)
			}
		})
		client := newClient(t, mux)

		resp, err := client.List(t.Context(), automation.Workflows)
		assert.Len(t, resp, 2)
		assert.Len(t, resp[0].Objects, 1)
		assert.Len(t, resp[1].Objects, 1)
		require.NoError(t, err)
		assert.Equal(t, 3, calls)
	})

	t.Run("List - Paginated - Getting one page fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowsPath, func(w http.ResponseWriter, r *http.Request) {
			switch offset := r.URL.Query().Get("offset"); offset {
			case "0":
				testutils.WriteJSON(w, http.StatusOK, payloadePages[0])
			case "2":
				testutils.WriteJSON(w, http.StatusInternalServerError, `{}`)
			default:
				assert.Failf(t, "unexpected offset", "%q", offset)
			}
		})
		client := newClient(t, mux)

		resp, err := client.List(t.Context(), automation.Workflows)
		assert.Len(t, resp, 0)
		var apiError api.APIError
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("List - API Call returned with != 2xx", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowsPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			testutils.WriteJSON(w, http.StatusBadRequest, "{}")
		})
		client := newClient(t, mux)

		resp, err := client.List(t.Context(), automation.Workflows)
		var apiError api.APIError
		assert.Len(t, resp, 0)
		require.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusBadRequest, apiError.StatusCode)
		assert.Equal(t, 1, calls)
	})

	t.Run("List - invalid response body", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowsPath, func(w http.ResponseWriter, r *http.Request) {
			testutils.WriteJSON(w, http.StatusOK, "not json")
		})
		client := newClient(t, mux)

		resp, err := client.List(t.Context(), automation.Workflows)
		assert.Empty(t, resp)
		var runtimeErr api.RuntimeError
		require.ErrorAs(t, err, &runtimeErr)
		assert.Equal(t, "unmarshalling failed", runtimeErr.Reason)
	})

	t.Run("List - API Call failed", func(t *testing.T) {
		client := newFaultyClient(t)

		resp, err := client.List(t.Context(), automation.Workflows)
		assert.Equal(t, api.PagedListResponse{}, resp)
		require.Error(t, err)
	})
}

func TestAutomationClient_List_PaginationLogic(t *testing.T) {

	// prepare test data
	workflows := make([][]byte, 100)
	for i := range 100 {
		u, err := uuid.NewRandom()
		require.NoError(t, err)
		workflows[i] = fmt.Appendf(nil, `{"id": "%s","title": "Workflow%d"}`, u, i)
	}

	responseTmpl := `{ "count": %d,"results": [ %s ] }`

	getResponse := func(t *testing.T, pageSize int, offsetQuery []string, serverData [][]byte) string {
		offset := 0
		if len(offsetQuery) > 0 {
			assert.Len(t, offsetQuery, 1)
			var err error
			offset, err = strconv.Atoi(offsetQuery[0])
			assert.NoError(t, err, "failed to parse query string")
		}

		end := min(offset+pageSize, len(serverData))

		var s []string
		for _, b := range serverData[offset:end] {
			s = append(s, string(b))
		}

		return fmt.Sprintf(responseTmpl, len(serverData), strings.Join(s, ","))
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+workflowsPath, func(rw http.ResponseWriter, req *http.Request) {
		res := getResponse(t, 15, req.URL.Query()["offset"], workflows)
		testutils.WriteJSON(rw, http.StatusOK, res)
	})
	client := newClient(t, mux)

	resp, err := client.List(t.Context(), automation.Workflows)
	require.NoError(t, err)

	assert.Len(t, resp, 7) // expect 7 pages - 6x full size 15, 1x size 10
	for i := range 6 {
		assert.Len(t, resp[i].Objects, 15)
	}
	assert.Len(t, resp[6].Objects, 10)

	assert.ElementsMatch(t, workflows, resp.All())
}
