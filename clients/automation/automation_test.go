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

func TestAutomationClient_Get(t *testing.T) {
	const payload = `{ "id" : "91cc8988-2223-404a-a3f5-5f1a839ecd45", "data" : "some-data1" }`

	t.Run("Get - no ID given", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("unexpected call: %s %s", r.Method, r.URL)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Get(t.Context(), automation.Workflows, "")
		assert.Zero(t, resp)
		assert.NotNil(t, err)
	})

	t.Run("GET - OK", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(payload))
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Get(t.Context(), automation.Workflows, testID)
		assert.NotNil(t, resp)
		assert.Equal(t, payload, string(resp.Data))
		assert.NoError(t, err)
	})

	t.Run("GET - Invalid ID does not retry", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(payload))
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client(), rest.WithRetryOptions(&rest.RetryOptions{MaxRetries: 10, ShouldRetryFunc: rest.RetryIfTooManyRequestsOrServiceUnavailable})))

		resp, err := client.Get(t.Context(), automation.Workflows, testID)
		assert.Zero(t, resp)
		assert.Error(t, err)
		assert.Equal(t, 1, calls)
	})

	t.Run("GET - Unable to make HTTP call", func(t *testing.T) {
		server := httptest.NewServer(http.NewServeMux())
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		resp, err := client.Get(t.Context(), automation.Workflows, testID)
		assert.Zero(t, resp)
		assert.Error(t, err)
	})

	t.Run("GET - OK - BusinessCalendars uses default path without export", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+businessCalendarPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(payload))
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Get(t.Context(), automation.BusinessCalendars, testID)
		assert.NotNil(t, resp)
		assert.Equal(t, payload, string(resp.Data))
		assert.NoError(t, err)
	})

	t.Run("GET - API Call returned with != 2xx", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Get(t.Context(), automation.Workflows, testID)

		assert.Zero(t, resp)
		var apiError api.APIError
		assert.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusBadRequest, apiError.StatusCode)
	})
}

func TestAutomationClient_Create(t *testing.T) {
	const payload = `{ "id" : "91cc8988-2223-404a-a3f5-5f1a839ecd45", "data" : "some-data1" }`

	t.Run("Create  - OK", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST "+workflowsPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(payload))
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Create(t.Context(), automation.Workflows, []byte(payload))
		assert.NotNil(t, resp)
		assert.Equal(t, payload, string(resp.Data))
		assert.NoError(t, err)
	})

	t.Run("Create - HTTP PUT returns non 2xx", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("POST "+workflowsPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("{}"))
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Create(t.Context(), automation.Workflows, []byte(payload))

		assert.Zero(t, resp)
		var apiError api.APIError
		assert.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("Create - Unable to make HTTP POST call", func(t *testing.T) {
		server := httptest.NewServer(http.NewServeMux())
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		resp, err := client.Create(t.Context(), automation.Workflows, []byte(payload))
		assert.Zero(t, resp)
		assert.Error(t, err)
	})
}

func TestAutomationClient_Update(t *testing.T) {
	const payload = `{ "id" : "91cc8988-2223-404a-a3f5-5f1a839ecd45", "data" : "some-data1" }`

	t.Run("Update - no ID given", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("unexpected call: %s %s", r.Method, r.URL)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Update(t.Context(), automation.Workflows, "", []byte(payload))
		assert.Zero(t, resp)
		assert.NotNil(t, err)
	})

	t.Run("Update  - try with adminAccess -if fails try without - OK", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("PUT "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			adminAccessQP := r.URL.Query()["adminAccess"]
			switch calls {
			case 1:
				assert.Equal(t, []string{"true"}, adminAccessQP)
				w.WriteHeader(http.StatusForbidden)
			default:
				assert.Empty(t, adminAccessQP)
				w.WriteHeader(http.StatusOK)
			}
			_, _ = w.Write([]byte(payload))
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Update(t.Context(), automation.Workflows, testID, []byte(payload))
		assert.NotNil(t, resp)
		assert.Equal(t, payload, string(resp.Data))
		assert.NoError(t, err)
		assert.Equal(t, 2, calls)
	})

	t.Run("Update - HTTP PUT returns non 2xx", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("PUT "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("{}"))
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Update(t.Context(), automation.Workflows, testID, []byte(payload))

		assert.Zero(t, resp)
		var apiError api.APIError
		assert.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("Update - HTTP PUT call is not possible", func(t *testing.T) {
		server := httptest.NewServer(http.NewServeMux())
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		resp, err := client.Update(t.Context(), automation.Workflows, testID, []byte(payload))

		assert.Zero(t, resp)
		assert.Error(t, err)
	})

	t.Run("Update - Fails if payload is invalid", func(t *testing.T) {
		server := httptest.NewServer(http.NewServeMux())
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))
		_, err := client.Update(t.Context(), automation.Workflows, testID, []byte("invalid data"))

		var clientErr api.ClientError
		require.ErrorAs(t, err, &clientErr)
		assert.Equal(t, "unable to remove id field from payload", clientErr.Reason)
		var syntaxErr *json.SyntaxError
		assert.ErrorAs(t, err, &syntaxErr)
	})
}

func TestAutomationClient_Delete(t *testing.T) {
	t.Run("Delete - no ID given", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("unexpected call: %s %s", r.Method, r.URL)
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Delete(t.Context(), automation.Workflows, "")
		assert.Zero(t, resp)
		assert.NotNil(t, err)
	})

	t.Run("Delete - HTTP Call fails", func(t *testing.T) {
		server := httptest.NewServer(http.NewServeMux())
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		resp, err := client.Delete(t.Context(), automation.Workflows, "")
		assert.Zero(t, resp)
		assert.NotNil(t, err)
	})

	t.Run("Delete - adminAccess query parameter set", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, []string{"true"}, r.URL.Query()["adminAccess"])
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
		})
		mux.HandleFunc("DELETE "+businessCalendarPath, func(w http.ResponseWriter, r *http.Request) {
			assert.Nil(t, r.URL.Query()["adminAccess"])
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))
		_, err := client.Delete(t.Context(), automation.Workflows, testID)
		assert.NoError(t, err)
		_, err = client.Delete(t.Context(), automation.BusinessCalendars, testID)
		assert.NoError(t, err)
	})

	t.Run("Delete - adminAccess forbidden", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			adminAccessQP := r.URL.Query()["adminAccess"]
			switch calls {
			case 1:
				assert.Equal(t, []string{"true"}, adminAccessQP)
				w.WriteHeader(http.StatusForbidden)
			default:
				assert.Empty(t, adminAccessQP)
				w.WriteHeader(http.StatusOK)
			}
			_, _ = w.Write([]byte("{}"))
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Delete(t.Context(), automation.Workflows, testID)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 2, calls)
		assert.Nil(t, err)
	})

	t.Run("Delete - adminAccess forbidden - DELETE API Call returned with != 2xx", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			switch calls {
			case 1:
				w.WriteHeader(http.StatusForbidden)
			default:
				w.WriteHeader(http.StatusInternalServerError)
			}
			_, _ = w.Write([]byte("{}"))
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Delete(t.Context(), automation.Workflows, testID)
		assert.Equal(t, 2, calls)
		assert.Zero(t, resp)
		var apiError api.APIError
		assert.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("Delete - adminAccess forbidden - resource not found", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE "+workflowPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("{}"))
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.Delete(t.Context(), automation.Workflows, testID)
		assert.Equal(t, 1, calls)
		assert.Zero(t, resp)
		var apiError api.APIError
		assert.ErrorAs(t, err, &apiError)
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
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(payloadePages[0]))
			case "2":
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(payloadePages[1]))
			default:
				t.Errorf("unexpected offset %q", offset)
			}
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context(), automation.Workflows)
		assert.Len(t, resp, 2)
		assert.Len(t, resp[0].Objects, 2)
		assert.Len(t, resp[1].Objects, 1)
		assert.Nil(t, err)
	})

	t.Run("List - Paginated - With Admin Permissions Missing", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowsPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			if r.URL.Query().Get("adminAccess") == "true" {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte("{}"))
				return
			}

			switch offset := r.URL.Query().Get("offset"); offset {
			case "0":
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{ "count": 2,"results": [ {"id": "82e7e7a4-dc69-4a7f-b0ad-7123f579ddf6","title": "Workflow1"} ] }`))
			case "1":
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{ "count": 2,"results": [ {"id": "da105889-3817-435a-8b15-ec9777374b99","title": "Workflow2"} ] }`))
			default:
				t.Errorf("unexpected offset %q", offset)
			}
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context(), automation.Workflows)
		assert.Len(t, resp, 2)
		assert.Len(t, resp[0].Objects, 1)
		assert.Len(t, resp[1].Objects, 1)
		assert.Nil(t, err)
		assert.Equal(t, 3, calls)
	})

	t.Run("List - Paginated - Getting one page fails", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowsPath, func(w http.ResponseWriter, r *http.Request) {
			switch offset := r.URL.Query().Get("offset"); offset {
			case "0":
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(payloadePages[0]))
			case "2":
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{}`))
			default:
				t.Errorf("unexpected offset %q", offset)
			}
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context(), automation.Workflows)
		assert.Len(t, resp, 0)
		var apiError api.APIError
		assert.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusInternalServerError, apiError.StatusCode)
	})

	t.Run("List - API Call returned with != 2xx", func(t *testing.T) {
		calls := 0
		mux := http.NewServeMux()
		mux.HandleFunc("GET "+workflowsPath, func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("{}"))
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, server.Client()))

		resp, err := client.List(t.Context(), automation.Workflows)
		var apiError api.APIError
		assert.Len(t, resp, 0)
		assert.ErrorAs(t, err, &apiError)
		assert.Equal(t, http.StatusBadRequest, apiError.StatusCode)
		assert.Equal(t, 1, calls)
	})

	t.Run("List - API Call failed", func(t *testing.T) {
		server := httptest.NewServer(http.NewServeMux())
		defer server.Close()

		u, _ := url.Parse(server.URL)
		client := automation.NewClient(rest.NewClient(u, &http.Client{Transport: &testutils.ErrorTransport{}}))

		resp, err := client.List(t.Context(), automation.Workflows)
		assert.Equal(t, api.PagedListResponse{}, resp)
		assert.NotNil(t, err)
	})
}

func TestAutomationClient_List_PaginationLogic(t *testing.T) {

	// prepare test data
	workflows := make([][]byte, 100)
	for i := range 100 {
		u, err := uuid.NewRandom()
		assert.NoError(t, err)
		workflows[i] = fmt.Appendf(nil, `{"id": "%s","title": "Workflow%d"}`, u, i)
	}

	responseTmpl := `{ "count": %d,"results": [ %s ] }`

	getResponse := func(t *testing.T, pageSize int, offsetQuery []string, serverData [][]byte) string {
		offset := 0
		if len(offsetQuery) > 0 {
			assert.Len(t, offsetQuery, 1)
			var err error
			offset, err = strconv.Atoi(offsetQuery[0])
			if err != nil {
				t.Fatalf("failed to parse query string: %v", err)
			}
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
		_, _ = rw.Write([]byte(res))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	u, err := url.Parse(server.URL)
	assert.NoError(t, err)

	client := automation.NewClient(rest.NewClient(u, server.Client()))

	resp, err := client.List(t.Context(), automation.Workflows)
	assert.Nil(t, err)

	assert.Len(t, resp, 7) // expect 7 pages - 6x full size 15, 1x size 10
	for i := range 6 {
		assert.Len(t, resp[i].Objects, 15)
	}
	assert.Len(t, resp[6].Objects, 10)

	assert.ElementsMatch(t, workflows, resp.All())
}
