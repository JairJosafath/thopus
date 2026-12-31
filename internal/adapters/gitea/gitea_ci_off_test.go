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

package gitea

import (
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

// #962: Actions count as off only when Gitea says so.
func TestDisableCI962(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		status int
		answer string
		ok     bool
	}{
		"off":              {http.StatusOK, `{"name":"problem-shop","has_actions":false}`, true},
		"still on":         {http.StatusOK, `{"name":"problem-shop","has_actions":true}`, false},
		"not said":         {http.StatusOK, `{"name":"problem-shop"}`, false},
		"refused":          {http.StatusForbidden, `{"message":"no"}`, false},
		"unreadable reply": {http.StatusOK, `<html>`, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var asked string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				asked = r.Method + " " + r.URL.Path + " " + string(body)
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.answer))
			}))
			t.Cleanup(srv.Close)
			g, err := newGitea(ports.Config{URL: srv.URL, Owner: "acme",
				Credentials: ports.Credentials{Username: "c4admin", Token: rand.Text()}}, srv.Client())
			if err != nil {
				t.Fatal(err)
			}
			if err := g.DisableCI(t.Context(), g.Repository("problem-shop")); (err == nil) != c.ok {
				t.Errorf("#962 DisableCI() = %v, want ok %t", err, c.ok)
			}
			if want := `PATCH /api/v1/repos/acme/problem-shop {"has_actions":false}`; asked != want {
				t.Errorf("#962 asked %q, want %q", asked, want)
			}
		})
	}
}
