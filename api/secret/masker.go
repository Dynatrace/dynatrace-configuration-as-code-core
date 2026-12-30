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
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
	"regexp"
	"strings"
)

const (
	maskedValue    = "########"
	nonJSONContent = `"NON-JSON CONTENT"`
)

// DefaultKeysToMask are the keys that consumers of this package mask by default; pass them to Mask, or a copy extended
// with further keys. As Mask matches keys as case-insensitive substrings, longer variants such as "apiToken" or
// "clientSecret" are already covered by shorter entries and are not listed.
var DefaultKeysToMask = []string{
	"access",
	"applicationId",
	"certStoreId",
	"certificate",
	"credential",
	"directoryId",
	"key",
	"password",
	"policyArns",
	"roleArn",
	"secret",
	"token",
	"webhook",
}

var jsonKeysRegex = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"\s*:`)

// Mask replaces every string value below a JSON object key that contains one of keysToMask with "########".
// Keys are matched case-insensitively and empty keys are ignored. If no key matches, data is returned unchanged. Data containing a matching
// key that is not valid JSON is replaced by `"NON-JSON CONTENT"`, as it cannot be masked reliably.
func Mask(data []byte, keysToMask []string) []byte {
	lowerKeysToMask := make([]string, 0, len(keysToMask))
	for _, k := range keysToMask {
		if k != "" {
			lowerKeysToMask = append(lowerKeysToMask, strings.ToLower(k))
		}
	}
	if len(lowerKeysToMask) == 0 {
		return data
	}

	if !containsMaskedKey(data, lowerKeysToMask) {
		return data
	}

	return mask(data, lowerKeysToMask)
}

func mask(payload []byte, lowerKeys []string) []byte {
	// Duplicate names and invalid UTF-8 are allowed so that any payload encoding/json accepts can be masked.
	opts := []jsontext.Options{
		jsontext.AllowDuplicateNames(true),
		jsontext.AllowInvalidUTF8(true),
		jsontext.PreserveRawStrings(true),
	}
	dec := jsontext.NewDecoder(bytes.NewReader(payload), opts...)
	var buf bytes.Buffer
	enc := jsontext.NewEncoder(&buf, opts...)

	if err := copyMasked(dec, enc, lowerKeys, false); err != nil {
		return []byte(nonJSONContent)
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return []byte(nonJSONContent)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}

// copyMasked copies the next JSON value from dec to enc, replacing all strings with maskedValue if masking is set or
// they are below an object name matching one of lowerKeys.
func copyMasked(dec *jsontext.Decoder, enc *jsontext.Encoder, lowerKeys []string, masking bool) error {
	switch dec.PeekKind() {
	case jsontext.KindBeginObject:
		return copyContainer(dec, enc, '}', func() error {
			name, err := dec.ReadToken()
			if err != nil {
				return err
			}
			if err := enc.WriteToken(name); err != nil {
				return err
			}
			return copyMasked(dec, enc, lowerKeys, masking || matchesAny(name.String(), lowerKeys))
		})
	case jsontext.KindBeginArray:
		return copyContainer(dec, enc, ']', func() error {
			return copyMasked(dec, enc, lowerKeys, masking)
		})
	case jsontext.KindString:
		if masking {
			if err := dec.SkipValue(); err != nil {
				return err
			}
			return enc.WriteToken(jsontext.String(maskedValue))
		}
	}

	v, err := dec.ReadValue()
	if err != nil {
		return err
	}
	return enc.WriteValue(v)
}

func copyContainer(dec *jsontext.Decoder, enc *jsontext.Encoder, end jsontext.Kind, copyMember func() error) error {
	begin, err := dec.ReadToken()
	if err != nil {
		return err
	}
	if err := enc.WriteToken(begin); err != nil {
		return err
	}
	for dec.PeekKind() != end {
		if err := copyMember(); err != nil {
			return err
		}
	}
	endToken, err := dec.ReadToken()
	if err != nil {
		return err
	}
	return enc.WriteToken(endToken)
}

func containsMaskedKey(data []byte, lowerKeys []string) bool {
	for rest := data; ; {
		loc := jsonKeysRegex.FindSubmatchIndex(rest)
		if loc == nil {
			return false
		}
		if matchesAny(string(rest[loc[2]:loc[3]]), lowerKeys) {
			return true
		}
		rest = rest[loc[1]:]
	}
}

func matchesAny(key string, lowerKeys []string) bool {
	lowerKey := strings.ToLower(key)
	for _, k := range lowerKeys {
		if strings.Contains(lowerKey, k) {
			return true
		}
	}
	return false
}
