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
	"errors"
	"fmt"
	"net/http"
	"strings"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

const DynatraceSSOTokenURL = "https://sso.dynatrace.com/sso/oauth2/token" //nolint:gosec

// ErrCrossOriginRedirect is returned when a request is redirected to another scheme or host, as following it would send the credentials there.
var ErrCrossOriginRedirect = errors.New("cross-origin redirect")

// NewAPITokenClient creates a new [http.Client] that sets the Authentication header to use [Dynatrace API tokens].
//
// [Dynatrace API tokens]: https://docs.dynatrace.com/docs/discover-dynatrace/references/dynatrace-api/basics/dynatrace-api-authentication
func NewAPITokenClient(ctx context.Context, apiToken string) *http.Client {
	return NewTokenSourceClient(ctx, oauth2.StaticTokenSource(&oauth2.Token{TokenType: "Api-Token", AccessToken: apiToken}))
}

// NewPlatformTokenClient creates a new [http.Client] that sets the Authentication header to use [Dynatrace platform tokens].
//
// [Dynatrace platform tokens]: https://docs.dynatrace.com/docs/manage/identity-access-management/access-tokens-and-oauth-clients/platform-tokens
func NewPlatformTokenClient(ctx context.Context, platformToken string) *http.Client {
	return NewTokenSourceClient(ctx, oauth2.StaticTokenSource(&oauth2.Token{AccessToken: platformToken}))
}

// NewTokenSourceClient creates a new [http.Client] using the given [oauth2.TokenSource].
func NewTokenSourceClient(ctx context.Context, tokenSource oauth2.TokenSource) *http.Client {
	return withSameOriginRedirects(oauth2.NewClient(ctx, tokenSource))
}

// NewOAuthClient creates a new [http.Client] with OAuth2 client credentials authentication.
// If the [credentials.TokenURL] is not provided, we fall back to the Dynatrace SSO token URL.
// For more information see the [Dynatrace OAuth client documentation].
//
// [Dynatrace OAuth client documentation]: https://docs.dynatrace.com/docs/manage/identity-access-management/access-tokens-and-oauth-clients/oauth-clients
func NewOAuthClient(ctx context.Context, credentials *clientcredentials.Config) *http.Client {
	if credentials.TokenURL == "" {
		credentials.TokenURL = DynatraceSSOTokenURL
	}

	tokenClient := withSameOriginRedirects(oauth2.NewClient(ctx, nil))
	ctx = context.WithValue(ctx, oauth2.HTTPClient, tokenClient)

	return withSameOriginRedirects(credentials.Client(ctx))
}

// Replacing the default policy drops its documented limit of 10 redirects (see [http.Client.CheckRedirect]), so it is kept here.
const maxRedirects = 10

var errTooManyRedirects = fmt.Errorf("stopped after %d redirects", maxRedirects)

// The oauth2 transport sets the Authorization header on every hop, so net/http's stripping of
// credentials on cross-domain redirects never applies; the client must refuse such redirects itself.
func withSameOriginRedirects(client *http.Client) *http.Client {
	clientCopy := *client
	clientCopy.CheckRedirect = rejectCrossOriginRedirect
	return &clientCopy
}

func rejectCrossOriginRedirect(request *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errTooManyRedirects
	}

	original := via[0].URL
	if request.URL.Scheme != original.Scheme || !strings.EqualFold(request.URL.Host, original.Host) {
		return fmt.Errorf("refusing to follow redirect from %s://%s to %s://%s: %w", original.Scheme, original.Host, request.URL.Scheme, request.URL.Host, ErrCrossOriginRedirect)
	}
	return nil
}
