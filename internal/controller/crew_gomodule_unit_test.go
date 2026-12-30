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

package controller

import (
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// The Go proxy's own error is a line of text; a page of something before it
// stays out of the Crew's condition.
func TestAskGoProxyRepeatsNoPage(t *testing.T) {
	t.Parallel()
	line := rand.Text()
	for _, tt := range []struct {
		name, contentType, body, want string
		status                        int
	}{
		{"a page", "text/html; charset=utf-8", "<html>" + line + "</html>", "HTTP 502", http.StatusBadGateway},
		{"no type", "", line, "HTTP 502", http.StatusBadGateway},
		{"the proxy's error", "text/plain; charset=UTF-8", "not found: unknown\u202e revision v1.0.0\nmore",
			"not found: unknown revision v1.0.0", http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header()["Content-Type"] = []string{tt.contentType}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			t.Cleanup(srv.Close)
			answer, detail := (&CrewReconciler{GoProxy: srv.URL}).askGoProxy(t.Context(), "example.com/lib", "v1.0.0")
			if detail != tt.want || (answer == model.ProxyMissing) != (tt.status == http.StatusNotFound) ||
				strings.Contains(detail, line) {
				t.Errorf("askGoProxy() = %s, %q, want %q", answer, detail, tt.want)
			}
		})
	}
}
