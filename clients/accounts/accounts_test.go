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

package accounts_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/accounts"
	accountmanagement "github.com/dynatrace/dynatrace-configuration-as-code-core/gen/account_management"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/testutils"
)

func TestNewClient(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /env/v1/accounts/account-uuid/environments/env-uuid/ip-allowlist", func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, http.StatusOK, `{"enabled": true, "allowWebhookOverride": true}`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	u, _ := url.Parse(server.URL)
	client := accounts.NewClient(rest.NewClient(u, server.Client()))

	data, resp, err := client.EnvironmentManagementAPI.GetConfig(t.Context(), "account-uuid", "env-uuid").Execute()
	assert.NotNil(t, resp)
	require.NoError(t, err)
	assert.Equal(t, &accountmanagement.IpConfigDto{Enabled: true, AllowWebhookOverride: true, AdditionalProperties: map[string]any{}}, data)
}
