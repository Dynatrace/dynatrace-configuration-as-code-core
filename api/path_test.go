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

package api_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
)

func TestJoinPath_AppendsPlainSegmentsUnchanged(t *testing.T) {
	path, err := api.JoinPath("platform/document/v1/documents", "b17ec54b-07ac", "content")

	assert.NoError(t, err)
	assert.Equal(t, "platform/document/v1/documents/b17ec54b-07ac/content", path)
}

func TestJoinPath_EscapesQueryAndFragmentCharactersWithinSegment(t *testing.T) {
	path, err := api.JoinPath("platform/document/v1/documents", "a?b#c d")

	assert.NoError(t, err)
	assert.Equal(t, "platform/document/v1/documents/a%3Fb%23c%20d", path)
}

func TestJoinPath_RejectsSegmentThatCannotStandAlone(t *testing.T) {
	tests := []struct {
		name          string
		segment       string
		expectedError string
	}{
		{name: "empty", segment: "", expectedError: `invalid path segment: ""`},
		{name: "current directory", segment: ".", expectedError: `invalid path segment: "."`},
		{name: "parent directory", segment: "..", expectedError: `invalid path segment: ".."`},
		{name: "slash", segment: "../../other/resource", expectedError: `invalid path segment: "../../other/resource"`},
		{name: "escaped slash", segment: "a%2Fb", expectedError: `invalid path segment: "a%2Fb"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, err := api.JoinPath("platform/document/v1/documents", "valid-id", tt.segment)

			assert.ErrorIs(t, err, api.ErrInvalidPathSegment)
			assert.EqualError(t, err, tt.expectedError)
			assert.Empty(t, path)
		})
	}
}
