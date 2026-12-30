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
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

// #981: only the host's own 401 is a refused token. A host that is down,
// limits the rate, or knows the token and doesn't answer about it gives no
// verdict, and no error repeats what the host sent.
func TestCheckCredentialTellsARefusalFromAFailure981(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		status  int
		header  map[string]string
		body    string
		taken   bool
		refused bool
	}{
		{name: "taken", status: http.StatusOK, body: `{"login":"operator"}`, taken: true},
		{name: "refused", status: http.StatusUnauthorized, refused: true},
		{name: "a scope it lacks", status: http.StatusForbidden},
		{name: "a rate limit as 403", status: http.StatusForbidden, header: map[string]string{"X-RateLimit-Remaining": "0"}},
		{name: "a rate limit as 429", status: http.StatusTooManyRequests, header: map[string]string{"Retry-After": "60"}},
		{name: "a host that fails", status: http.StatusInternalServerError},
		{name: "a proxy whose host is down", status: http.StatusBadGateway},
		{name: "a page that is no answer", status: http.StatusOK, body: "<html>Maintenance</html>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			token := rand.Text()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for k, v := range tc.header {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tc.status)
				body := tc.body
				if body == "" {
					body = `{"message":"unwanted words about ` + token + `"}`
				}
				_, _ = w.Write([]byte(body))
			}))
			t.Cleanup(srv.Close)
			err := credentialHost(t, srv.URL, token).CheckCredential(t.Context())
			if (err == nil) != tc.taken || errors.Is(err, ports.ErrGitCredentialRefused) != tc.refused {
				t.Errorf("CheckCredential() = %v, want taken %t, refused %t", err, tc.taken, tc.refused)
			}
			if err != nil && (strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "unwanted")) {
				t.Errorf("CheckCredential() = %v, which repeats the host's text", err)
			}
		})
	}
	t.Run("no host", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Close()
		if err := credentialHost(t, srv.URL, rand.Text()).CheckCredential(t.Context()); err == nil ||
			errors.Is(err, ports.ErrGitCredentialRefused) {
			t.Errorf("CheckCredential() = %v, want an error that is no refusal", err)
		}
	})
}

// credentialHost is the host at url with token, and a user named in the Secret, which Login takes at its word.
func credentialHost(t *testing.T, url, token string) ports.GitHost {
	t.Helper()
	p, err := Client{}.Provider(ports.Config{URL: url, Owner: "apps",
		Credentials: ports.Credentials{Username: "operator", Token: token}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}
