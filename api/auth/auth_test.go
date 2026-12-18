/*
 * @license
 * Copyright 2025 Dynatrace LLC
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

package auth

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/testutils"
)

func TestNewOAuthBasedClient_TokenSetCorrectly(t *testing.T) {
	// Mock OAuth2 token server
	tokenServer := testutils.OAuthMockServer(t, "mocked-token")
	defer tokenServer.Close()

	// OAuth2 client credentials config
	config := &clientcredentials.Config{
		ClientID:     "test-client-id",
		ClientSecret: "test-client-secret",
		TokenURL:     tokenServer.URL,
	}

	client := NewOAuthClient(t.Context(), config)

	// Mock API server to verify Authorization header
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		assert.Equal(t, "Bearer mocked-token", auth)
		w.WriteHeader(http.StatusOK)
	}))
	defer apiServer.Close()

	// Make a request to the mock API server
	resp, err := client.Get(apiServer.URL)
	require.NoError(t, err)
	defer resp.Body.Close()
}

func TestNewPlatformTokenClient(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		assert.Equal(t, "Bearer platform-token", auth)
		w.WriteHeader(http.StatusOK)
	}))
	defer apiServer.Close()

	client := NewPlatformTokenClient(t.Context(), "platform-token")

	// Make a request to the mock API server
	resp, err := client.Get(apiServer.URL)
	require.NoError(t, err)
	defer resp.Body.Close()
}

func TestNewTokenSourceClient(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		assert.Equal(t, "Bearer token-from-source", auth)
		w.WriteHeader(http.StatusOK)
	}))
	defer apiServer.Close()

	client := NewTokenSourceClient(t.Context(), oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "token-from-source"}))

	// Make a request to the mock API server
	resp, err := client.Get(apiServer.URL)
	require.NoError(t, err)
	defer resp.Body.Close()
}

// recordingTransport counts the requests it forwards to its base transport.
type recordingTransport struct {
	base  http.RoundTripper
	calls int
}

func (t *recordingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	t.calls++
	return t.base.RoundTrip(request)
}

func TestNewTokenSourceClient_UsesTransportOfContextClient(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer apiServer.Close()

	transport := &recordingTransport{base: http.DefaultTransport}
	ctx := context.WithValue(t.Context(), oauth2.HTTPClient, &http.Client{Transport: transport})

	client := NewTokenSourceClient(ctx, oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "token-from-source"}))

	resp, err := client.Get(apiServer.URL)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, 1, transport.calls)
}

func TestNewTokenBasedClient(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		assert.Equal(t, "Api-Token api-token", auth)
		w.WriteHeader(http.StatusOK)
	}))
	defer apiServer.Close()

	client := NewAPITokenClient(t.Context(), "api-token")

	// Make a request to the mock API server
	resp, err := client.Get(apiServer.URL)
	require.NoError(t, err)
	defer resp.Body.Close()
}

func newRedirectingServer(t *testing.T, target string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(server.Close)
	return server
}

func newRedirectTargetServer(t *testing.T, receivedAuthorization *[]string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*receivedAuthorization = append(*receivedAuthorization, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestNewAPITokenClient_CrossOriginRedirect_IsNotFollowed(t *testing.T) {
	var receivedAuthorization []string
	target := newRedirectTargetServer(t, &receivedAuthorization)
	origin := newRedirectingServer(t, target.URL)

	client := NewAPITokenClient(t.Context(), "api-token")

	resp, err := client.Get(origin.URL)
	if resp != nil {
		defer resp.Body.Close()
	}

	assert.ErrorIs(t, err, ErrCrossOriginRedirect)
	assert.Empty(t, receivedAuthorization)
}

func TestNewOAuthClient_CrossOriginRedirect_IsNotFollowed(t *testing.T) {
	tokenServer := testutils.OAuthMockServer(t, "mocked-token")
	defer tokenServer.Close()

	var receivedAuthorization []string
	target := newRedirectTargetServer(t, &receivedAuthorization)
	origin := newRedirectingServer(t, target.URL)

	client := NewOAuthClient(t.Context(), &clientcredentials.Config{
		ClientID:     "test-client-id",
		ClientSecret: "test-client-secret",
		TokenURL:     tokenServer.URL,
	})

	resp, err := client.Get(origin.URL)
	if resp != nil {
		defer resp.Body.Close()
	}

	assert.ErrorIs(t, err, ErrCrossOriginRedirect)
	assert.Empty(t, receivedAuthorization)
}

func TestNewOAuthClient_CrossOriginRedirectOfTokenRequest_IsNotFollowed(t *testing.T) {
	var receivedBodies []string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		receivedBodies = append(receivedBodies, string(body))
	}))
	t.Cleanup(target.Close)
	tokenServer := newRedirectingServer(t, target.URL)

	client := NewOAuthClient(t.Context(), &clientcredentials.Config{
		ClientID:     "test-client-id",
		ClientSecret: "test-client-secret",
		TokenURL:     tokenServer.URL,
		AuthStyle:    oauth2.AuthStyleInParams,
	})

	resp, err := client.Get(tokenServer.URL)
	if resp != nil {
		defer resp.Body.Close()
	}

	assert.ErrorIs(t, err, ErrCrossOriginRedirect)
	assert.Empty(t, receivedBodies)
}

func TestNewAPITokenClient_SameOriginRedirect_IsFollowedWithToken(t *testing.T) {
	var receivedAuthorization []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/new", http.StatusTemporaryRedirect)
			return
		}
		receivedAuthorization = append(receivedAuthorization, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewAPITokenClient(t.Context(), "api-token")

	resp, err := client.Get(server.URL + "/old")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, []string{"Api-Token api-token"}, receivedAuthorization)
}

func TestNewTokenSourceClient_DoesNotModifyContextClient(t *testing.T) {
	contextClient := &http.Client{}
	ctx := context.WithValue(t.Context(), oauth2.HTTPClient, contextClient)

	client := NewTokenSourceClient(ctx, nil)

	assert.NotSame(t, contextClient, client)
	assert.Nil(t, contextClient.CheckRedirect)
}

func newRequest(t *testing.T, rawURL string) *http.Request {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, rawURL, nil)
	require.NoError(t, err)
	return request
}

func TestRejectCrossOriginRedirect_SchemeDowngradeOnSameHost_IsRejected(t *testing.T) {
	err := rejectCrossOriginRedirect(newRequest(t, "http://example.com/new"), []*http.Request{newRequest(t, "https://example.com/old")})

	assert.ErrorIs(t, err, ErrCrossOriginRedirect)
}

func TestRejectCrossOriginRedirect_HostDifferingOnlyInCase_IsAllowed(t *testing.T) {
	err := rejectCrossOriginRedirect(newRequest(t, "https://example.com/new"), []*http.Request{newRequest(t, "https://EXAMPLE.com/old")})

	assert.NoError(t, err)
}

func TestRejectCrossOriginRedirect_ComparesAgainstOriginalRequest(t *testing.T) {
	via := []*http.Request{newRequest(t, "https://example.com/first"), newRequest(t, "https://other.com/second")}

	err := rejectCrossOriginRedirect(newRequest(t, "https://other.com/third"), via)

	assert.ErrorIs(t, err, ErrCrossOriginRedirect)
}

func TestRejectCrossOriginRedirect_TooManyRedirects_IsRejected(t *testing.T) {
	via := make([]*http.Request, maxRedirects)
	for i := range via {
		via[i] = newRequest(t, "https://example.com/")
	}

	err := rejectCrossOriginRedirect(newRequest(t, "https://example.com/"), via)

	assert.ErrorIs(t, err, errTooManyRedirects)
}
