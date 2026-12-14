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

package api

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ErrInvalidPathSegment is returned by JoinPath for a segment that cannot stand as a single path segment.
var ErrInvalidPathSegment = errors.New("invalid path segment")

// JoinPath appends each segment to basePath as exactly one path segment and rejects segments that would alter the path around them.
func JoinPath(basePath string, segments ...string) (string, error) {
	for _, segment := range segments {
		if !isValidPathSegment(segment) {
			return "", fmt.Errorf("%w: %q", ErrInvalidPathSegment, segment)
		}
	}
	return url.JoinPath(basePath, segments...)
}

func isValidPathSegment(segment string) bool {
	if segment == "" || segment == "." || segment == ".." {
		return false
	}
	return !strings.ContainsAny(segment, "/%")
}
