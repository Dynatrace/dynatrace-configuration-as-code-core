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

package secret_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/secret"
)

func TestMask(t *testing.T) {
	keys := []string{"searchkey1", "searchkey2", "searchkey3"}

	tests := []struct {
		name    string
		jsonStr string
		want    string
	}{
		{
			name:    "Masking field string value",
			jsonStr: `{"searchKey1":"1234","username":"user1"}`,
			want:    `{"searchKey1":"########","username":"user1"}`,
		},
		{
			name:    "Masking nested field value",
			jsonStr: `{"user":{"searchKey1":"1234","username":"user1"}}`,
			want:    `{"user":{"searchKey1":"########","username":"user1"}}`,
		},
		{
			name:    "Masking strings in matching nested complex field value",
			jsonStr: `{"user":{"searchKey1":{"user":{"searchKey1":"1234","username":"user1"}},"username":"user1"}}`,
			want:    `{"user":{"searchKey1":{"user":{"searchKey1":"########","username":"########"}},"username":"user1"}}`,
		},
		{
			name:    "Masking multiple values",
			jsonStr: `{"searchKey1":"1234","user":{"searchKey2":{"user":{"searchKey3":"1234","username":"user1"}}}}`,
			want:    `{"searchKey1":"########","user":{"searchKey2":{"user":{"searchKey3":"########","username":"########"}}}}`,
		},
		{
			name:    "Masking field value with JSON Array",
			jsonStr: `[{"searchKey1":"1234","username":"user1"}]`,
			want:    `[{"searchKey1":"########","username":"user1"}]`,
		},
		{
			name:    "Masking objects within an array only where the key matches",
			jsonStr: `{"items":[{"searchKey1":"a"},{"name":"b"}]}`,
			want:    `{"items":[{"searchKey1":"########"},{"name":"b"}]}`,
		},
		{
			name:    "Masking field values, bool and numbers are not masked",
			jsonStr: `{"searchKey1":true,"searchKey2":2}`,
			want:    `{"searchKey1":true,"searchKey2":2}`,
		},
		{
			name:    "Masking field values, null is not masked",
			jsonStr: `{"searchKey1":null}`,
			want:    `{"searchKey1":null}`,
		},
		{
			name:    "Masking string array field values",
			jsonStr: `{"searchKey1":["abc","def"]}`,
			want:    `{"searchKey1":["########","########"]}`,
		},
		{
			name:    "Masking strings in nested arrays and objects below a matching key",
			jsonStr: `{"searchKey1":[["a",1],[{"x":"b","n":true,"z":null}]]}`,
			want:    `{"searchKey1":[["########",1],[{"x":"########","n":true,"z":null}]]}`,
		},
		{
			name:    "Masking strings in arrays of an object below a matching key",
			jsonStr: `{"searchKey1":{"list":["a","b"],"id":"c"}}`,
			want:    `{"searchKey1":{"list":["########","########"],"id":"########"}}`,
		},
		{
			name:    "Masking primitive json",
			jsonStr: `0`,
			want:    `0`,
		},
		{
			name:    "Masking primitive json with key word",
			jsonStr: `"searchKey1"`,
			want:    `"searchKey1"`,
		},
		{
			name:    "Masking with invalid json",
			jsonStr: `"searchKey1" :`,
			want:    `"NON-JSON CONTENT"`,
		},
		{
			name:    "Masking with truncated json",
			jsonStr: `{"searchKey1": "1234", "username": `,
			want:    `"NON-JSON CONTENT"`,
		},
		{
			name:    "Invalid json without matching key is returned unchanged",
			jsonStr: `{"username": `,
			want:    `{"username": `,
		},
		{
			name:    "Masking with empty json",
			jsonStr: ``,
			want:    ``,
		},
		{
			name:    "Masking with whitespace before colon",
			jsonStr: `{"searchKey1"  :  "1234"}`,
			want:    `{"searchKey1":"########"}`,
		},
		{
			name:    "Masking of values with keys contains a masking key",
			jsonStr: `{"searchKey1Plus":"1234"}`,
			want:    `{"searchKey1Plus":"########"}`,
		},
		{
			name:    "Masking of values with keys regardless of case",
			jsonStr: `{"SEARCHKEY1":"1234","SearchKey2Plus":"5678"}`,
			want:    `{"SEARCHKEY1":"########","SearchKey2Plus":"########"}`,
		},
		{
			name:    "Masking of complex values with keys regardless of case",
			jsonStr: `{"SEARCHKEY1":{"id":"1234"}}`,
			want:    `{"SEARCHKEY1":{"id":"########"}}`,
		},
		{
			name:    "Masked output keeps key order",
			jsonStr: `{"b":"1","searchKey1":"x","a":"2"}`,
			want:    `{"b":"1","searchKey1":"########","a":"2"}`,
		},
		{
			name:    "Masked output keeps duplicate keys",
			jsonStr: `{"searchKey1":"a","name":"n","searchKey1":"b"}`,
			want:    `{"searchKey1":"########","name":"n","searchKey1":"########"}`,
		},
		{
			name:    "Masked output keeps escape sequences in unmasked strings",
			jsonStr: `{"searchKey1":"x","name":"a\"b\u00e9"}`,
			want:    `{"searchKey1":"########","name":"a\"b\u00e9"}`,
		},
		{
			name:    "Masked output keeps large integers",
			jsonStr: `{"searchKey1":"x","id":12345678901234567890}`,
			want:    `{"searchKey1":"########","id":12345678901234567890}`,
		},
		{
			name:    "Masked output keeps number literals",
			jsonStr: `{"searchKey1":"x","a":1.10,"b":1e3,"c":-0}`,
			want:    `{"searchKey1":"########","a":1.10,"b":1e3,"c":-0}`,
		},
		{
			name:    "Numbers below a matching key are kept unmasked",
			jsonStr: `{"searchKey1":[1.50,"s"]}`,
			want:    `{"searchKey1":[1.50,"########"]}`,
		},
		{
			name:    "Masked output keeps HTML characters",
			jsonStr: `{"searchKey1":"x","url":"<a&b>"}`,
			want:    `{"searchKey1":"########","url":"<a&b>"}`,
		},
		{
			name:    "Masking with trailing data after json",
			jsonStr: `{"searchKey1":"x"} {}`,
			want:    `"NON-JSON CONTENT"`,
		},
		{
			name:    "Unmasked output without matching key keeps original formatting",
			jsonStr: `{ "b" : "1", "a" : "2" }`,
			want:    `{ "b" : "1", "a" : "2" }`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			masked := secret.Mask([]byte(tt.jsonStr), keys)
			assert.Equal(t, tt.want, string(masked))
		})
	}
}

func TestMask_DefaultKeys(t *testing.T) {
	masked := []string{
		"access", "credential", "publicAccess",
		"apiKey", "apiToken", "applicationId", "authToken", "authorizationToken", "certStoreId", "certificate",
		"certificateFormat", "clientSecret", "client_secret", "directoryId", "key", "password", "roleArn", "secretKey",
		"secretUrl", "secretValue", "serviceApiKey", "signingSecret", "tenantToken", "token", "webhook",
	}
	for _, key := range masked {
		t.Run(key+" is masked", func(t *testing.T) {
			payload := fmt.Sprintf(`{%q:"value"}`, key)
			assert.Equal(t, fmt.Sprintf(`{%q:"########"}`, key), string(secret.Mask([]byte(payload), secret.DefaultKeysToMask)))
		})
	}

	t.Run("policyArns is masked", func(t *testing.T) {
		payload := []byte(`{"policyArns":["arn:a","arn:b"]}`)
		assert.Equal(t, `{"policyArns":["########","########"]}`, string(secret.Mask(payload, secret.DefaultKeysToMask)))
	})

	for _, key := range []string{"url", "user", "name"} {
		t.Run(key+" is not masked", func(t *testing.T) {
			payload := []byte(fmt.Sprintf(`{%q:"value"}`, key))
			assert.Equal(t, payload, secret.Mask(payload, secret.DefaultKeysToMask))
		})
	}
}

func TestMask_NoKeys(t *testing.T) {
	jsonStr := []byte(`{"password":"1234","user":{"searchKey2":{"user":{"searchKey3":"1234","username":"user1"}}}}`)

	t.Run("nil keys", func(t *testing.T) {
		assert.Equal(t, jsonStr, secret.Mask(jsonStr, nil))
	})

	t.Run("empty keys", func(t *testing.T) {
		assert.Equal(t, jsonStr, secret.Mask(jsonStr, []string{}))
	})
}

func TestMask_EmptyKeysAreIgnored(t *testing.T) {
	t.Run("only empty keys", func(t *testing.T) {
		jsonStr := []byte(`{"name":"n","password":"p"}`)
		assert.Equal(t, jsonStr, secret.Mask(jsonStr, []string{""}))
	})

	t.Run("empty key next to a regular key", func(t *testing.T) {
		masked := secret.Mask([]byte(`{"name":"n","password":"p"}`), []string{"", "password"})
		assert.Equal(t, `{"name":"n","password":"########"}`, string(masked))
	})
}

func TestMask_InvalidUTF8IsStillMasked(t *testing.T) {
	masked := string(secret.Mask([]byte("{\"password\":\"x\",\"name\":\"\xff\"}"), []string{"password"}))
	assert.Contains(t, masked, `"password":"########"`)
}

func TestMask_NilData(t *testing.T) {
	assert.Nil(t, secret.Mask(nil, []string{"password"}))
}

func TestMask_KeysNotMatchingWordCharacters(t *testing.T) {
	tests := []struct {
		name    string
		jsonStr string
		keys    []string
		want    string
	}{
		{
			name:    "key with hyphen",
			jsonStr: `{"api-token":"x","name":"n"}`,
			keys:    []string{"token"},
			want:    `{"api-token":"########","name":"n"}`,
		},
		{
			name:    "key with dot",
			jsonStr: `{"x.secret":"y"}`,
			keys:    []string{"secret"},
			want:    `{"x.secret":"########"}`,
		},
		{
			name:    "key with space",
			jsonStr: `{"my password":"y"}`,
			keys:    []string{"password"},
			want:    `{"my password":"########"}`,
		},
		{
			name:    "key with escaped quote",
			jsonStr: `{"a\"password":"y"}`,
			keys:    []string{"password"},
			want:    `{"a\"password":"########"}`,
		},
		{
			name:    "string value followed by colon is not treated as key",
			jsonStr: `{"name":"password: 1"}`,
			keys:    []string{"password"},
			want:    `{"name":"password: 1"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, string(secret.Mask([]byte(tt.jsonStr), tt.keys)))
		})
	}
}

func TestMask_MixedCaseKeysToMask(t *testing.T) {
	tests := []struct {
		name    string
		jsonStr string
		keys    []string
		want    string
	}{
		{
			name:    "mixed-case key against different case in JSON",
			jsonStr: `{"PublicAccess":"x"}`,
			keys:    []string{"publicAccess"},
			want:    `{"PublicAccess":"########"}`,
		},
		{
			name:    "upper-case key against lower-case JSON key",
			jsonStr: `{"user":{"password":"x","name":"n"}}`,
			keys:    []string{"PASSWORD"},
			want:    `{"user":{"password":"########","name":"n"}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, string(secret.Mask([]byte(tt.jsonStr), tt.keys)))
		})
	}
}

func TestMask_DoesNotModifyKeysToMask(t *testing.T) {
	keys := []string{"PassWord"}
	secret.Mask([]byte(`{"password":"x"}`), keys)
	assert.Equal(t, []string{"PassWord"}, keys)
}

func BenchmarkMask(b *testing.B) {
	keys := []string{"access", "credential", "key", "password", "secret", "token", "publicAccess"}

	buildPayload := func(object string) []byte {
		var sb strings.Builder
		sb.WriteString("[")
		for i := range 5000 {
			if i > 0 {
				sb.WriteString(",")
			}
			fmt.Fprintf(&sb, object, i)
		}
		sb.WriteString("]")
		return []byte(sb.String())
	}

	payloads := map[string][]byte{
		"matching":     buildPayload(`{"id":%d,"apiKey":"abc","displayName":"name","nested":{"token":"def","enabled":true}}`),
		"non-matching": buildPayload(`{"id":%d,"name":"abc","displayName":"name","nested":{"value":"def","enabled":true}}`),
	}

	for name, payload := range payloads {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				secret.Mask(payload, keys)
			}
		})
	}
}
