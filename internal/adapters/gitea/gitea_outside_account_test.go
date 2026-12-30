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
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

// stubGitea answers what a test names, "METHOD /path" without the query, and
// keeps the writes. An unnamed listing is empty, and any other unnamed call a 404.
type stubGitea struct {
	mu      sync.Mutex
	answers map[string]func(w http.ResponseWriter, r *http.Request)
	writes  []string
}

func (s *stubGitea) start(t *testing.T) (*gitea, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.Method != http.MethodGet {
			s.writes = append(s.writes, r.Method+" "+r.URL.Path)
		}
		if answer := s.answers[r.Method+" "+r.URL.Path]; answer != nil {
			answer(w, r)
			return
		}
		if r.Method == http.MethodGet && !strings.HasPrefix(r.URL.Path, "/api/v1/users/") {
			_, _ = w.Write([]byte("[]"))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	g, err := newGitea(ports.Config{URL: srv.URL, Owner: "o",
		Credentials: ports.Credentials{Username: "operator", Token: rand.Text()}}, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	return g, srv.URL
}

func status(code int) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

// firstPage answers v on the first page and none after it.
func firstPage(v any) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") != "1" {
			v = []any{}
		}
		_ = json.NewEncoder(w).Encode(v)
	}
}

const stubUID = "0b7e6f52-uid"

// #962: a search that finds more than was asked for, as a Gitea that doesn't know
// login_name answers, touches none of what it finds.
func TestOutsideMarkIsReadExactly962(t *testing.T) {
	t.Parallel()
	mark := outsideMark + stubUID
	s := &stubGitea{answers: map[string]func(http.ResponseWriter, *http.Request){
		"GET /api/v1/admin/users": func(w http.ResponseWriter, r *http.Request) {
			firstPage([]outsideUser{
				{Login: "ada"},
				{Login: "of-a-directory", LoginName: mark, SourceID: 3},
				{Login: "of-another", LoginName: mark + "1"},
				{Login: "upper", LoginName: strings.ToUpper(mark)},
				{Login: "shop-api-agent", LoginName: "shop-api-agent"},
			})(w, r)
		},
	}}
	g, _ := s.start(t)
	if got, err := g.OutsideAccount(context.Background(), stubUID); err != nil || got != (ports.OutsideAccount{}) {
		t.Errorf("OutsideAccount() = %+v, %v; want none", got, err)
	}
	if err := g.CloseOutsideAccount(context.Background(), stubUID); err != nil {
		t.Error(err)
	}
	if len(s.writes) > 0 {
		t.Errorf("wrote %q", s.writes)
	}
	for _, uid := range []string{"", "short", stubUID + ":code", stubUID + "&x=1"} {
		if err := g.CloseOutsideAccount(context.Background(), uid); err == nil {
			t.Errorf("CloseOutsideAccount(%q) = no error", uid)
		}
	}
}

// #962: a token that couldn't be deleted leaves the account locked, and the
// close undone, so the next one tries again.
func TestCloseLocksWhatItCantEmpty962(t *testing.T) {
	t.Parallel()
	const name = "ai"
	user := outsideUser{Login: name, LoginName: outsideMark + stubUID, Restricted: true}
	fails := true
	s := &stubGitea{answers: map[string]func(http.ResponseWriter, *http.Request){
		"GET /api/v1/admin/users": func(w http.ResponseWriter, r *http.Request) {
			found := []outsideUser{}
			if r.URL.Query().Get("login_name") == user.LoginName {
				found = append(found, user)
			}
			firstPage(found)(w, r)
		},
		"PATCH /api/v1/admin/users/" + name: func(_ http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&user)
		},
		"GET /api/v1/users/" + name + "/keys": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`[]`)) },
		"GET /api/v1/user/emails":             func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`["one"]`)) },
		"GET /api/v1/users/" + name + "/tokens": func(w http.ResponseWriter, r *http.Request) {
			firstPage([]outsideToken{{ID: 7, Name: ports.ConnectTokenName,
				Scopes: strings.Split(ports.ConnectTokenScopes, ",")}})(w, r)
		},
		"DELETE /api/v1/users/" + name + "/tokens/7": func(w http.ResponseWriter, _ *http.Request) {
			if fails {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		},
	}}
	g, _ := s.start(t)
	if err := g.CloseOutsideAccount(context.Background(), stubUID); err == nil {
		t.Fatal("CloseOutsideAccount() = no error")
	}
	if !user.ProhibitLogin || user.LoginName != outsideMark+stubUID {
		t.Errorf("the account is %+v, want it locked with the mark it had", user)
	}
	fails = false
	if err := g.CloseOutsideAccount(context.Background(), stubUID); err != nil {
		t.Fatal(err)
	}
	if !user.ProhibitLogin || user.LoginName != outsideMark+stubUID+markClosed {
		t.Errorf("the account is %+v, want it closed", user)
	}
}

// #962: no error of a call that fails holds the code.
func TestCodeStaysOutOfErrors962(t *testing.T) {
	t.Parallel()
	code := rand.Text() + rand.Text()
	for _, answer := range []int{http.StatusUnauthorized, http.StatusBadRequest, http.StatusInternalServerError, http.StatusCreated} {
		s := &stubGitea{answers: map[string]func(http.ResponseWriter, *http.Request){
			"POST /api/v1/users/ai/tokens": status(answer), "POST /api/v1/admin/users": status(answer),
			"PATCH /api/v1/admin/users/ai": status(http.StatusInternalServerError),
		}}
		g, base := s.start(t)
		c, err := (Client{}).CodeExchange(ports.Config{URL: base})
		if err != nil {
			t.Fatal(err)
		}
		_, connect := c.ConnectWithCode(context.Background(), "ai", code)
		open := g.OpenOutsideAccount(context.Background(), stubUID, "ai", code)
		for what, err := range map[string]error{"ConnectWithCode()": connect, "OpenOutsideAccount()": open} {
			if err == nil || strings.Contains(err.Error(), code) {
				t.Errorf("%s on HTTP %d: want an error without the code in it", what, answer)
			}
		}
		if refused := answer == http.StatusUnauthorized || answer == http.StatusBadRequest; errors.Is(connect, ports.ErrCodeRefused) != refused {
			t.Errorf("ConnectWithCode() on HTTP %d = %v; ErrCodeRefused: want %v", answer, connect, refused)
		}
	}
}

// #962: a server that gives fewer a page than it was asked for is read to its end.
func TestWritableRepositoriesReadsShortPages962(t *testing.T) {
	t.Parallel()
	s := &stubGitea{answers: map[string]func(http.ResponseWriter, *http.Request){
		"GET /api/v1/user/repos": func(w http.ResponseWriter, r *http.Request) {
			repo := `[{"name":"r%[1]s","owner":{"login":"o"},"permissions":{"push":true}}]`
			page := r.URL.Query().Get("page")
			if page > "3" {
				repo = `[]%.0[1]s`
			}
			_, _ = fmt.Fprintf(w, repo, page)
		},
	}}
	_, base := s.start(t)
	a, err := (Client{}).Account(ports.Config{URL: base, Credentials: ports.Credentials{Token: rand.Text()}})
	if err != nil {
		t.Fatal(err)
	}
	repos, err := a.WritableRepositories(context.Background())
	names := make([]string, 0, len(repos))
	for _, r := range repos {
		names = append(names, r.Name)
	}
	if err != nil || !slices.Equal(names, []string{"r1", "r2", "r3"}) {
		t.Errorf("WritableRepositories() = %q, %v", names, err)
	}
	if _, err := (Client{}).Account(ports.Config{URL: base}); err == nil {
		t.Error("Account() without a token = no error")
	}
}
