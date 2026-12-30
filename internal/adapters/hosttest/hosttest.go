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

// Package hosttest checks what an adapter's errors repeat of a host's answer.
// Tests alone import it.
package hosttest

import (
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// maxError is more than an error with a cut message and what was called takes.
const maxError = 700

// ShortErrors runs call against a host at url that fails, and checks that the
// error is short, on one line and printable, and says the HTTP status. A
// page, and a text with a line like a token in it, don't come through. body
// is the host's own API error with message, a JSON string, in it; that does
// come through. A nil body leaves that case out, for a protocol without one.
func ShortErrors(t *testing.T, body func(message string) string, call func(t *testing.T, url string) error) {
	t.Helper()
	line := rand.Text()
	for _, tc := range []struct {
		name, contentType, body, want string
		status                        int
	}{
		{name: "a long page", contentType: "text/html", status: http.StatusBadGateway,
			body: "<html>\n" + strings.Repeat("<p>"+line+"</p>\n", 1000) + "</html>"},
		{name: "a page of a refusal", contentType: "text/html", status: http.StatusForbidden,
			body: "<html>\n<p>" + line + "</p>\n</html>"},
		{name: "a line like a token", contentType: "text/plain", status: http.StatusForbidden,
			body: "upstream was sent\n" + line + "\n"},
		{name: "the API's own message", contentType: "application/json", status: http.StatusForbidden,
			want: "the name is taken xxx"},
	} {
		if tc.want != "" {
			if body == nil {
				continue
			}
			tc.body = body(`"the name\n\tis \u202e\u001btaken ` + strings.Repeat("x", 5000) + `"`)
		}
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)
			err := call(t, srv.URL)
			if err == nil {
				t.Fatal("no error")
			}
			got := err.Error()
			if len(got) > maxError || strings.ContainsFunc(got, func(r rune) bool { return !unicode.IsPrint(r) }) {
				t.Errorf("error = %.900q, want it short, printable and on one line", got)
			}
			if strings.Contains(got, line) || strings.Contains(got, "<") {
				t.Errorf("error = %.900q, which repeats the answer", got)
			}
			if !strings.Contains(got, tc.want) {
				t.Errorf("error = %.900q, want %q in it", got, tc.want)
			}
			if tc.want == "" && !strings.Contains(got, strconv.Itoa(tc.status)) &&
				!strings.Contains(got, http.StatusText(tc.status)) {
				t.Errorf("error = %.900q, want the status %d in it", got, tc.status)
			}
		})
	}
}
