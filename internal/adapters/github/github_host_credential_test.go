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

package github

import (
	"crypto/rand"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/github/githubtest"
	"github.com/JairJosafath/thopus/internal/model"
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

// credentialHost is the host at url with token.
func credentialHost(t *testing.T, url, token string) ports.GitHost {
	t.Helper()
	p, err := Client{}.Provider(ports.Config{URL: url, Owner: "apps",
		Credentials: ports.Credentials{Token: token}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// #981: a provider whose Secret names an App too is asked about both, and a
// refused App has a reason of its own: its fix is another key of the Secret.
func TestCheckCredentialAsksForTheApp981(t *testing.T) {
	t.Parallel()
	gh := githubtest.New(t, "ada", hostToken)
	gh.AddOrg("acme")
	secret, _ := agentsSecret(gh, "acme", agentPermissions())
	check := func(token string, secret map[string][]byte) error {
		h, err := Client{}.Host(ports.Config{URL: gh.URL(), Owner: "acme",
			Credentials: ports.Credentials{Token: token}, Secret: secret})
		if err != nil {
			t.Fatal(err)
		}
		return h.CheckCredential(t.Context())
	}
	if err := check(hostToken, secret); err != nil {
		t.Errorf("CheckCredential() with a good token and App = %v", err)
	}
	other := maps.Clone(secret)
	other[model.GitHubSecretAppID] = []byte("424242")
	refused, ok := errors.AsType[*ports.CredentialRefusedError](check(hostToken, other))
	if !ok || refused.Reason != ReasonGitHubAppRefused || !strings.Contains(refused.Message, "GitHub App 424242") {
		t.Errorf("CheckCredential() with an App GitHub doesn't know = %+v, want %s", refused, ReasonGitHubAppRefused)
	}
	refused, ok = errors.AsType[*ports.CredentialRefusedError](check(rand.Text(), other))
	if !ok || refused.Reason != "" {
		t.Errorf("CheckCredential() with a bad token and App = %+v, want the token's refusal first", refused)
	}
}

// #981: GitHub failing on the App's question is no refusal of the App.
func TestCheckCredentialKeepsNoVerdictOnTheApp981(t *testing.T) {
	t.Parallel()
	fake := githubtest.New(t, "ada", hostToken)
	secret, _ := agentsSecret(fake, "acme", agentPermissions())
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests, http.StatusBadGateway} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/app") {
				w.WriteHeader(status)
				return
			}
			_, _ = w.Write([]byte(`{"login":"ada"}`))
		}))
		t.Cleanup(srv.Close)
		h, err := Client{}.Host(ports.Config{URL: srv.URL, Owner: "acme",
			Credentials: ports.Credentials{Token: hostToken}, Secret: secret})
		if err != nil {
			t.Fatal(err)
		}
		if err := h.CheckCredential(t.Context()); err == nil || errors.Is(err, ports.ErrGitCredentialRefused) {
			t.Errorf("CheckCredential() with HTTP %d for the App = %v, want an error that is no refusal", status, err)
		}
	}
}
