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
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode"
)

// What a registry answers a failed call with stays out of the error, but for
// the code and message of its own API error; a refusal is still one.
func TestErrorsAreShort(t *testing.T) {
	t.Parallel()
	line := rand.Text()
	digest := "sha256:" + strings.Repeat("ab", 32)
	for name, tc := range map[string]struct{ body, want string }{
		"a long page":           {"<html>\n" + strings.Repeat(line+"\n", 1000) + "</html>", "HTTP 403 Forbidden"},
		"a line like a token":   {"upstream was sent\n" + line + "\n", "HTTP 403 Forbidden"},
		"the API's own message": {`{"errors":[{"code":"DENIED","message":"no\n\u202epush ` + strings.Repeat("x", 5000) + `"}]}`, "push xxx"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)
			from := Registry{Host: strings.TrimPrefix(srv.URL, "http://")}
			err := Copy(t.Context(), from, "acme/app", digest, from, "acme/copy", "")
			if !errors.Is(err, ErrSource) || !Refused(err) {
				t.Fatalf("Copy() = %.900v, want the source's refusal", err)
			}
			got := err.Error()
			if len(got) > 900 || strings.ContainsFunc(got, func(r rune) bool { return !unicode.IsPrint(r) }) ||
				strings.Contains(got, line) || strings.Contains(got, "<") || !strings.Contains(got, tc.want) {
				t.Errorf("Copy() = %.900q, want it short, on one line and with %q", got, tc.want)
			}
		})
	}
}
