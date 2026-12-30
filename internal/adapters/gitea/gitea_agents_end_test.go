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
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

const (
	keptAgent = "shop-api-agent"
	// keptRepo is the repository the agent works in, and otherKept another it
	// was given.
	keptRepo, otherKept = "o/api", "o/web"
)

// keptGitea is a Gitea with one agent's account, which it refuses to delete,
// as Gitea 1.27.3 answered for one.
type keptGitea struct {
	t  *testing.T
	mu sync.Mutex

	there, locked bool
	note, pass    string
	limits        map[string]any
	tokens        map[int64]string // by ID, their names
	repos         map[string]bool
	made          int64

	deleteStatus int
	// breakAt is the call that breaks off, counted from 1, 0 for none: before
	// Gitea does it, or with done after.
	breakAt, calls int
	done           bool
}

func newKeptGitea(t *testing.T) (*keptGitea, ports.Provider) {
	t.Helper()
	k := &keptGitea{t: t, there: true, tokens: map[int64]string{1: agentTokenName, 2: agentTokenPrefix}, made: 2,
		repos: map[string]bool{keptRepo: true, otherKept: true}, deleteStatus: http.StatusUnprocessableEntity}
	srv := httptest.NewServer(k)
	t.Cleanup(srv.Close)
	p, err := Client{}.Provider(ports.Config{URL: srv.URL, Owner: "o",
		Credentials: ports.Credentials{Username: "operator", Token: rand.Text()}})
	if err != nil {
		t.Fatal(err)
	}
	return k, p
}

func (k *keptGitea) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.calls++
	if k.calls != k.breakAt {
		k.serve(w, r)
		return
	}
	if k.done {
		k.serve(httptest.NewRecorder(), r)
	}
	http.Error(w, `{"message":"broke off"}`, http.StatusBadGateway)
}

func (k *keptGitea) serve(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	reply := func(status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	const user, admin = "/api/v1/users/" + keptAgent, "/api/v1/admin/users/" + keptAgent
	repo, ofRepo := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/repos/"), "/collaborators/"+keptAgent)
	first := r.URL.Query().Get("page") == "1"
	switch call := r.Method + " " + r.URL.Path; {
	case call == "GET "+user && k.there:
		reply(http.StatusOK, map[string]any{"id": 7, "login": keptAgent, "login_name": keptAgent, "restricted": true,
			"last_login": neverSignedIn, "prohibit_login": k.locked, "description": k.note})
	case call == "GET "+user+"/keys":
		reply(http.StatusOK, []any{})
	case call == "DELETE "+admin:
		reply(k.deleteStatus, map[string]string{"message": "user still has ownership of repositories"})
	case call == "PATCH "+admin:
		k.change(body)
		reply(http.StatusOK, map[string]any{})
	case strings.HasPrefix(r.URL.Path, user+"/tokens"):
		k.serveTokens(r, body, first, reply)
	case call == "GET /api/v1/repos/search":
		found := []any{}
		if r.URL.Query().Get("uid") != "7" || r.URL.Query().Get("mode") != "collaborative" {
			k.t.Errorf("searched with %s", r.URL.RawQuery)
		}
		for _, name := range slices.Sorted(maps.Keys(k.repos)) {
			owner, name, _ := strings.Cut(name, "/")
			if first {
				found = append(found, map[string]any{"name": name, "owner": map[string]any{"login": owner}})
			}
		}
		reply(http.StatusOK, map[string]any{"data": found})
	case ofRepo && r.Method == http.MethodGet && !k.repos[repo]:
		w.WriteHeader(http.StatusNotFound)
	case ofRepo:
		switch r.Method {
		case http.MethodPut:
			k.repos[repo] = true
		case http.MethodDelete:
			delete(k.repos, repo)
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		k.t.Errorf("unexpected call %s", call)
		http.NotFound(w, r)
	}
}

// change is the administrator's PATCH of the account.
func (k *keptGitea) change(body map[string]any) {
	locked, asked := body["prohibit_login"].(bool)
	if asked && k.locked && !locked && len(k.repos) > 0 {
		k.t.Errorf("opened the account while it still writes to %v", k.repos)
	}
	if asked {
		k.locked = locked
	}
	if pass, ok := body["password"].(string); ok {
		k.pass = pass
	}
	if note, ok := body["description"].(string); ok {
		k.note = note
	}
	if _, ok := body["max_repo_creation"]; ok {
		k.limits = map[string]any{"repositories": body["max_repo_creation"],
			"organizations": body["allow_create_organization"]}
	}
}

func (k *keptGitea) serveTokens(r *http.Request, body map[string]any, first bool, reply func(int, any)) {
	name, pass, _ := r.BasicAuth()
	if r.Method == http.MethodGet && name == "operator" {
		list := []any{}
		for _, id := range slices.Sorted(maps.Keys(k.tokens)) {
			if first {
				list = append(list, map[string]any{"id": id, "name": k.tokens[id]})
			}
		}
		reply(http.StatusOK, list)
		return
	}
	if name != keptAgent || pass != k.pass || k.locked {
		reply(http.StatusForbidden, map[string]string{"message": "This account is prohibited from signing in"})
		return
	}
	if r.Method == http.MethodPost {
		k.made++
		k.tokens[k.made], _ = body["name"].(string)
		reply(http.StatusCreated, map[string]string{"sha1": rand.Text()})
		return
	}
	which := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	for id, name := range k.tokens {
		if name == which || strconv.FormatInt(id, 10) == which {
			delete(k.tokens, id)
			reply(http.StatusNoContent, nil)
			return
		}
	}
	reply(http.StatusNotFound, map[string]string{"message": "token not found"})
}

// over fails t unless nothing of the access is left.
func (k *keptGitea) over(t *testing.T, note string) {
	t.Helper()
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.locked || len(k.tokens) > 0 || len(k.repos) > 0 || k.note != note {
		t.Errorf("locked %v, tokens %v, repositories %v, note %q; want it locked, with none and %q", k.locked, k.tokens,
			k.repos, k.note, note)
	}
}

// breakingOff runs f with each call to Gitea breaking off once, before Gitea
// did it and after, until f makes no such call.
func breakingOff(t *testing.T, f func(t *testing.T, breakOff func(k *keptGitea), whole func(k *keptGitea) bool)) {
	t.Helper()
	for _, done := range []bool{false, true} {
		ended := false
		for at := 1; !ended; at++ {
			if at > 50 {
				t.Fatal("the calls don't end")
			}
			t.Run(fmt.Sprintf("call %d, done %v", at, done), func(t *testing.T) { //nolint:paralleltest // the next waits for its answer
				f(t, func(k *keptGitea) {
					k.mu.Lock()
					defer k.mu.Unlock()
					k.calls, k.breakAt, k.done = 0, at, done
				}, func(k *keptGitea) bool {
					k.mu.Lock()
					defer k.mu.Unlock()
					ended = k.calls < at
					k.breakAt = 0
					return ended
				})
			})
		}
	}
}

// An account that Gitea won't delete is over after one more call, wherever the
// first broke off, and its holder finds it for that, whether it is noted or an
// earlier release's.
func TestEndAgentAccessAfterABreak(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	holder := ports.AgentHolder{Name: "shop/api", Users: []string{keptAgent}}
	for name, notes := range map[string][2]string{
		"noted":                {agentHolderNote + holder.Name, agentEndedNote + "; " + agentHolderNote + holder.Name},
		"an earlier release's": {"", agentEndedNote},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			breakingOff(t, func(t *testing.T, breakOff func(*keptGitea), whole func(*keptGitea) bool) {
				k, p := newKeptGitea(t)
				k.note = notes[0]
				accounts, _ := p.(ports.AgentAccounts)
				repo := p.Repository("api")
				breakOff(k)
				err := p.RemoveAgentAccess(ctx, repo, keptAgent)
				if whole(k) != (err == nil) {
					t.Errorf("RemoveAgentAccess() = %v", err)
				}
				if user, err := accounts.FindAgentAccount(ctx, repo, holder); err != nil || user != keptAgent {
					t.Errorf("FindAgentAccount() = %q, %v; want it still", user, err)
				}
				for range 2 {
					if err := p.RemoveAgentAccess(ctx, repo, keptAgent); err != nil {
						t.Fatalf("RemoveAgentAccess() again = %v", err)
					}
					k.over(t, notes[1])
				}
			})
		})
	}
}

// An account whose access has ended, or half ended, works again with one new
// token on one repository, wherever a call before broke off.
func TestEnsureAgentAccessOpensAnEndedAccount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	holder := ports.AgentHolder{Name: "shop/api", Users: []string{keptAgent}}
	for name, locked := range map[string]bool{"half ended and open": false, "half ended and locked": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			breakingOff(t, func(t *testing.T, breakOff func(*keptGitea), whole func(*keptGitea) bool) {
				k, p := newKeptGitea(t)
				k.note, k.locked = agentEndedNote, locked
				accounts, _ := p.(ports.AgentAccounts)
				if user, live, err := accounts.ClaimAgentAccount(ctx, p.Repository("api"), holder,
					ports.Credentials{}); err != nil || user != keptAgent || live {
					t.Fatalf("ClaimAgentAccount() = %q, %v, %v", user, live, err)
				}
				if k.locked != locked || k.note != agentEndedNote+"; "+agentHolderNote+holder.Name {
					t.Errorf("claimed, the account is locked %v with note %q", k.locked, k.note)
				}
				breakOff(k)
				_, err := p.EnsureAgentAccess(ctx, p.Repository("api"), keptAgent)
				// Rotating a token looks at no answer: the token made next says it.
				if whole(k) && err != nil {
					t.Errorf("EnsureAgentAccess() = %v", err)
				}
				creds, err := p.EnsureAgentAccess(ctx, p.Repository("api"), keptAgent)
				if err != nil || creds.Token == "" {
					t.Fatalf("EnsureAgentAccess() again = %v", err)
				}
				if tokens := slices.Collect(maps.Values(k.tokens)); !slices.Equal(tokens, []string{agentTokenName}) ||
					k.made != slices.Max(slices.Collect(maps.Keys(k.tokens))) {
					t.Errorf("tokens = %v, want the last one made alone", k.tokens)
				}
				if !maps.Equal(k.repos, map[string]bool{keptRepo: true}) || k.locked ||
					k.note != agentHolderNote+holder.Name {
					t.Errorf("repositories %v, locked %v, note %q", k.repos, k.locked, k.note)
				}
			})
		})
	}
}

// Whatever Gitea answers the deletion with, the access ends. Only the refusal
// that no retry changes is no error.
func TestRemoveAgentAccessEndsItWhateverTheAnswer(t *testing.T) {
	t.Parallel()
	for status, wantErr := range map[int]bool{http.StatusUnprocessableEntity: false, http.StatusForbidden: true,
		http.StatusInternalServerError: true} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			t.Parallel()
			k, p := newKeptGitea(t)
			k.deleteStatus = status
			if err := p.RemoveAgentAccess(context.Background(), p.Repository("api"), keptAgent); (err != nil) != wantErr {
				t.Errorf("RemoveAgentAccess() = %v, want an error %v", err, wantErr)
			}
			k.over(t, agentEndedNote)
		})
	}
}

// An administrator's lock isn't the operator's to open.
func TestEnsureAgentAccessLeavesAnAdministratorsLock(t *testing.T) {
	t.Parallel()
	k, p := newKeptGitea(t)
	k.locked, k.note = true, agentHolderNote+"shop/api"
	if _, err := p.EnsureAgentAccess(context.Background(), p.Repository("api"), keptAgent); err == nil {
		t.Error("EnsureAgentAccess() of an account that an administrator locked = no error")
	}
	if !k.locked {
		t.Error("the operator opened an account that an administrator locked")
	}
}

// An account from before the limits gets them when its agents next run, and
// keeps its token.
func TestClaimAgentAccountSetsTheLimits(t *testing.T) {
	t.Parallel()
	for _, note := range []string{"", agentHolderNote + "shop/api"} {
		k, p := newKeptGitea(t)
		k.note = note
		accounts, _ := p.(ports.AgentAccounts)
		if user, _, err := accounts.ClaimAgentAccount(context.Background(), p.Repository("api"),
			ports.AgentHolder{Name: "shop/api", Users: []string{keptAgent}}, ports.Credentials{}); err != nil || user != keptAgent {
			t.Fatalf("ClaimAgentAccount() = %q, %v", user, err)
		}
		if want := map[string]any{"repositories": 0.0, "organizations": false}; !maps.Equal(k.limits, want) {
			t.Errorf("noted %q, the limits = %v, want %v", note, k.limits, want)
		}
		if len(k.tokens) != 2 || k.locked {
			t.Errorf("tokens %v, locked %v; want them as they were", k.tokens, k.locked)
		}
	}
}
