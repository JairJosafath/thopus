/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package oci

import (
	"errors"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/hosttest"
)

// What a host answers a failed call with stays out of the error, but for the
// message of its own API error.
func TestErrorsAreShort(t *testing.T) {
	t.Parallel()
	api := func(m string) string { return `{"errors":[{"code":"DENIED","message":` + m + `}]}` }
	digest := "sha256:" + strings.Repeat("ab", 32)
	hosttest.ShortErrors(t, api, func(t *testing.T, url string) error {
		from := Registry{Host: strings.TrimPrefix(url, "http://")}
		err := Copy(t.Context(), from, "acme/app", digest, from, "acme/copy", "")
		if !errors.Is(err, ErrSource) || strings.Contains(err.Error(), "403") && !Refused(err) {
			t.Errorf("Copy() = %v, want the source's error, and a refusal still one", err)
		}
		return err
	})
}
