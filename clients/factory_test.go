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

package clients

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/testutils"
)

const failedToParseURL = "failed to parse URL"

// errInvalidURL marks an expected URL parsing error.
var errInvalidURL = errors.New(failedToParseURL)

type apiKind int

const (
	platformAPI apiKind = iota
	accountAPI
	classicAPI
)

type constructor struct {
	name   string
	kind   apiKind
	create func(t *testing.T, f factory) error
}

// build adapts a factory method and asserts that a client is returned exactly when there is no error.
func build[T any](fn func(factory, context.Context) (*T, error)) func(*testing.T, factory) error {
	return func(t *testing.T, f factory) error {
		c, err := fn(f, t.Context())
		if err != nil {
			assert.Nil(t, c)
			return err
		}
		assert.NotNil(t, c)
		return nil
	}
}

var constructors = []constructor{
	{"AutomationClient", platformAPI, build(factory.AutomationClient)},
	{"BucketClient", platformAPI, build(factory.BucketClient)},
	{"CredentialVaultClient", platformAPI, build(factory.CredentialVaultClient)},
	{"DocumentClient", platformAPI, build(factory.DocumentClient)},
	{"SegmentsClient", platformAPI, build(factory.SegmentsClient)},
	{"SLOClient", platformAPI, build(factory.SLOClient)},
	{"SyntheticClient", platformAPI, build(factory.SyntheticClient)},
	{"CreatePlatformClient", platformAPI, build(factory.CreatePlatformClient)},
	{"AccountClient", accountAPI, build(factory.AccountClient)},
	{"AccountRestClient", accountAPI, build(factory.AccountRestClient)},
	{"CreateClassicClient", classicAPI, build(func(f factory, _ context.Context) (*rest.Client, error) { return f.CreateClassicClient() })},
	{"CreateClassicClientWithContext", classicAPI, build(factory.CreateClassicClientWithContext)},
}

func validFactory() factory {
	return Factory().
		WithPlatformURL("https://example.com/api").
		WithOAuthCredentials(clientcredentials.Config{
			ClientID:     "client_id",
			ClientSecret: "client_secret",
			TokenURL:     "https://auth.example.com/token",
		}).
		WithAccessToken("abc123").
		WithClassicURL("https://example.com/classicapi").
		WithAccountURL("https://example.com/accountapi").
		WithUserAgent("MyUserAgent")
}

func TestClientCreation(t *testing.T) {
	tests := []struct {
		name    string
		factory factory
		wantErr map[apiKind]error
	}{
		{
			name:    "valid configuration",
			factory: validFactory(),
		},
		{
			name:    "missing platform URL",
			factory: validFactory().WithPlatformURL(""),
			wantErr: map[apiKind]error{platformAPI: ErrPlatformURLMissing},
		},
		{
			name:    "invalid platform URL",
			factory: validFactory().WithPlatformURL(":invalid-url"),
			wantErr: map[apiKind]error{platformAPI: errInvalidURL},
		},
		{
			name: "missing OAuth credentials",
			factory: func() factory {
				f := validFactory()
				f.oauthConfig = nil
				return f
			}(),
			wantErr: map[apiKind]error{platformAPI: ErrNoPlatformCredentialsProvided, accountAPI: ErrOAuthCredentialsMissing},
		},
		{
			name:    "missing account URL",
			factory: validFactory().WithAccountURL(""),
			wantErr: map[apiKind]error{accountAPI: ErrAccountURLMissing},
		},
		{
			name:    "invalid account URL",
			factory: validFactory().WithAccountURL(":invalid-url"),
			wantErr: map[apiKind]error{accountAPI: errInvalidURL},
		},
		{
			name:    "missing classic URL",
			factory: validFactory().WithClassicURL(""),
			wantErr: map[apiKind]error{classicAPI: ErrClassicURLMissing},
		},
		{
			name:    "invalid classic URL",
			factory: validFactory().WithClassicURL(":invalid-url"),
			wantErr: map[apiKind]error{classicAPI: errInvalidURL},
		},
		{
			name:    "missing access token",
			factory: validFactory().WithAccessToken(""),
			wantErr: map[apiKind]error{classicAPI: ErrAccessTokenMissing},
		},
	}

	for _, tt := range tests {
		for _, c := range constructors {
			t.Run(tt.name+"/"+c.name, func(t *testing.T) {
				err := c.create(t, tt.factory)

				switch want := tt.wantErr[c.kind]; want {
				case nil:
					require.NoError(t, err)
				case errInvalidURL:
					require.ErrorContains(t, err, failedToParseURL)
				default:
					require.ErrorIs(t, err, want)
				}
			})
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func respondWith(status int) roundTripFunc {
	return func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
	}
}

// newPlatformClient creates a platform client from f whose requests are served by rt instead of the network.
func newPlatformClient(t *testing.T, f factory, rt http.RoundTripper) *rest.Client {
	t.Helper()
	ctx := context.WithValue(t.Context(), oauth2.HTTPClient, &http.Client{Transport: rt})
	client, err := f.WithPlatformURL("https://example.com/api").WithPlatformToken("token").CreatePlatformClient(ctx)
	require.NoError(t, err)
	return client
}

// get sends a GET request and returns its status code. It is safe to call from any goroutine.
func get(t *testing.T, client *rest.Client) int {
	resp, err := client.GET(t.Context(), "", rest.RequestOptions{})
	if !assert.NoError(t, err) {
		return 0
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestFactory_WithHTTPListener(t *testing.T) {
	var calls int
	listener := &rest.HTTPListener{Callback: func(rest.RequestResponse) { calls++ }}
	client := newPlatformClient(t, Factory().WithHTTPListener(listener), respondWith(http.StatusOK))

	get(t, client)

	assert.Equal(t, 2, calls, "expected a request and a response callback")
}

func TestFactory_WithRetryOptions(t *testing.T) {
	var calls int
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return respondWith(http.StatusServiceUnavailable)(r)
		}
		return respondWith(http.StatusOK)(r)
	})
	f := Factory().WithRetryOptions(&rest.RetryOptions{MaxRetries: 1, ShouldRetryFunc: rest.RetryIfTooManyRequestsOrServiceUnavailable})
	client := newPlatformClient(t, f, rt)

	assert.Equal(t, http.StatusOK, get(t, client))
	assert.Equal(t, 2, calls)
}

func TestFactory_WithRateLimiter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := newPlatformClient(t, Factory().WithRateLimiter(true), respondWith(http.StatusTooManyRequests))
		get(t, client)

		start := time.Now()
		get(t, client)

		assert.Positive(t, time.Since(start), "expected the second request to wait for the rate limit reset")
	})
}

func TestFactory_WithConcurrentRequestLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		release := make(chan struct{})
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			<-release
			return respondWith(http.StatusOK)(r)
		})
		client := newPlatformClient(t, Factory().WithConcurrentRequestLimit(1), rt)

		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() { get(t, client) })
		}
		synctest.Wait()
		assert.EqualValues(t, 1, calls.Load(), "expected the second request to wait for a free slot")

		close(release)
		wg.Wait()
		assert.EqualValues(t, 2, calls.Load())
	})
}

func TestFactory_WithCustomHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "some-value", r.Header.Get("Some-Key"))
		assert.Equal(t, "MyUserAgent", r.Header.Get("User-Agent"))
		w.WriteHeader(http.StatusOK)
		w.Write([]byte{})
	}))

	f := Factory().
		WithUserAgent("MyUserAgent").
		WithCustomHeaders(map[string]string{"Some-Key": "some-value"})

	restClient, err := f.createRestClient(server.URL, server.Client())
	require.NoError(t, err)
	assert.NotNil(t, restClient)

	resp, err := restClient.GET(t.Context(), "", rest.RequestOptions{})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestCreatePlatformClient_OAuthBased(t *testing.T) {
	server := testutils.OAuthMockServer(t, "mocked-token")
	defer server.Close()

	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		assert.Equal(t, "Bearer mocked-token", auth)
		w.WriteHeader(http.StatusOK)
	}))
	defer apiServer.Close()

	client, err := Factory().
		WithPlatformURL(apiServer.URL).
		WithOAuthCredentials(clientcredentials.Config{
			ClientID:     "test-client-id",
			ClientSecret: "test-client-secret",
			TokenURL:     server.URL,
		}).
		CreatePlatformClient(t.Context())
	require.NoError(t, err)

	resp, err := client.GET(t.Context(), "", rest.RequestOptions{})
	require.NoError(t, err)
	defer resp.Body.Close()
}
func TestCreateClassicClient(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		assert.Equal(t, "Api-Token test-access-token", auth)
		w.WriteHeader(http.StatusOK)
	}))
	defer apiServer.Close()

	client, err := Factory().
		WithClassicURL(apiServer.URL).
		WithAccessToken("test-access-token").
		CreateClassicClient()
	require.NoError(t, err)

	resp, err := client.GET(t.Context(), "", rest.RequestOptions{})
	require.NoError(t, err)
	defer resp.Body.Close()
}

func TestCreateClassicClientWithContext(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		assert.Equal(t, "Api-Token test-access-token", auth)
		w.WriteHeader(http.StatusOK)
	}))
	defer apiServer.Close()

	client, err := Factory().
		WithClassicURL(apiServer.URL).
		WithAccessToken("test-access-token").
		CreateClassicClientWithContext(t.Context())
	require.NoError(t, err)

	resp, err := client.GET(t.Context(), "", rest.RequestOptions{})
	require.NoError(t, err)
	defer resp.Body.Close()
}

func TestCreatePlatformClient_PlatformTokenBased(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		assert.Equal(t, "Bearer mocked-token", auth)
		w.WriteHeader(http.StatusOK)
	}))
	defer apiServer.Close()

	client, err := Factory().
		WithPlatformURL(apiServer.URL).
		WithPlatformToken("mocked-token").
		CreatePlatformClient(t.Context())
	require.NoError(t, err)

	resp, err := client.GET(t.Context(), "", rest.RequestOptions{})
	require.NoError(t, err)
	defer resp.Body.Close()
}

func TestCreatePlatformClient_PlatformTokenSourceBased(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		assert.Equal(t, "Bearer token-from-source", auth)
		w.WriteHeader(http.StatusOK)
	}))
	defer apiServer.Close()

	client, err := Factory().
		WithPlatformURL(apiServer.URL).
		WithPlatformTokenSource(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "token-from-source"})).
		CreatePlatformClient(t.Context())
	require.NoError(t, err)

	resp, err := client.GET(t.Context(), "", rest.RequestOptions{})
	require.NoError(t, err)
	defer resp.Body.Close()
}

func TestCreatePlatformClient_PlatformTokenTakesPrecedenceOverOAuth(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		assert.Equal(t, "Bearer mocked-token", auth)
		w.WriteHeader(http.StatusOK)
	}))
	defer apiServer.Close()

	client, err := Factory().
		WithPlatformURL(apiServer.URL).
		WithOAuthCredentials(clientcredentials.Config{}).
		WithPlatformToken("mocked-token").
		CreatePlatformClient(t.Context())
	require.NoError(t, err)

	resp, err := client.GET(t.Context(), "", rest.RequestOptions{})
	require.NoError(t, err)
	defer resp.Body.Close()
}

func TestCreatePlatformClient_PlatformTokenSourceTakesPrecedenceOverPlatformToken(t *testing.T) {
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		assert.Equal(t, "Bearer token-from-source", auth)
		w.WriteHeader(http.StatusOK)
	}))
	defer apiServer.Close()

	client, err := Factory().
		WithPlatformURL(apiServer.URL).
		WithPlatformToken("mocked-token").
		WithPlatformTokenSource(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "token-from-source"})).
		CreatePlatformClient(t.Context())
	require.NoError(t, err)

	resp, err := client.GET(t.Context(), "", rest.RequestOptions{})
	require.NoError(t, err)
	defer resp.Body.Close()
}

func TestCreatePlatformClient_NoTokenSet(t *testing.T) {
	_, err := Factory().
		WithPlatformURL("does not matter").
		CreatePlatformClient(t.Context())
	require.ErrorIs(t, err, ErrNoPlatformCredentialsProvided)

}
