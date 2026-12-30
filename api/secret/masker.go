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

// Package secret provides masking of secret values in JSON payloads.
package secret

import (
	"encoding/json"
	"regexp"
	"strings"
)

const maskedValue = "########"

var jsonKeysRegex = regexp.MustCompile(`"(\w+)"\s*:`)

// Mask replaces every string value below a JSON object key that contains one of keysToMask with "########".
// Keys are matched case-insensitively. If no key matches, data is returned unchanged. Data containing a matching
// key that is not valid JSON is replaced by `"NON-JSON CONTENT"`, as it cannot be masked reliably.
func Mask(data []byte, keysToMask []string) []byte {
	if len(keysToMask) == 0 {
		return data
	}

	jsonKeys := getJsonKeys(string(data))
	keysToSearch := make([]string, 0)
	for _, k := range jsonKeys {
		for _, kk := range keysToMask {
			if strings.Contains(strings.ToLower(k), strings.ToLower(kk)) {
				keysToSearch = append(keysToSearch, kk)
			}
		}
	}

	if len(keysToSearch) == 0 {
		return data
	}

	return mask(data, keysToSearch)
}

func mask(jsonStr []byte, keysToSearch []string) []byte {
	var data any
	err := json.Unmarshal(jsonStr, &data)
	if err != nil {
		return []byte(`"NON-JSON CONTENT"`)
	}

	maskRecursive(data, keysToSearch)

	maskedJson, err := json.Marshal(data)
	if err != nil {
		return jsonStr
	}

	return maskedJson
}

func getJsonKeys(json string) []string {
	matches := jsonKeysRegex.FindAllStringSubmatch(json, -1)
	jsonKeys := make([]string, len(matches))
	for i, match := range matches {
		if len(match) > 1 {
			jsonKeys[i] = strings.Trim(match[1], `"`)
		}
	}
	return jsonKeys
}

func maskRecursive(data any, keys []string) {
	switch v := data.(type) {
	case map[string]any:
	checkKeys:
		for k, val := range v {
			for _, key := range keys {
				if strings.Contains(strings.ToLower(k), key) {
					v[k] = maskAllStringValues(val)
					continue checkKeys
				}
			}
			maskRecursive(val, keys)
		}
	case []any:
		for i := range v {
			maskRecursive(v[i], keys)
		}
	}
}

func maskAllStringValues(data any) any {
	switch v := data.(type) {
	case string:
		data = maskedValue
	case map[string]any:
		for k, val := range v {
			v[k] = maskAllStringValues(val)
		}
	case []any:
		for i := range v {
			v[i] = maskAllStringValues(v[i])
		}
	}
	return data
}
