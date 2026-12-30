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
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// earlierAccounts are two Units whose agents' first name is the same, api of
// one project and x-api of another, on a Gitea an earlier release's operator
// worked on: the accounts it made say nothing of whose they are.
type earlierAccounts struct {
	e       contractEnv
	p       ports.Provider
	access  ports.AgentAccounts
	holders [2]ports.AgentHolder
	repos   [2]ports.Repository
	// shared is the name both have.
	shared string
}

func newEarlierAccounts(ctx context.Context, t *testing.T) *earlierAccounts {
	t.Helper()
	out := &earlierAccounts{e: newContractEnv(t)}
	out.p = out.e.provider(t)
	out.access, _ = out.p.(ports.AgentAccounts)
	project := fmt.Sprintf("n%d", time.Now().UnixNano()%1e12)
	for i, unit := range [2][2]string{{project + "-x", "api"}, {project, "x-api"}} {
		out.holders[i] = ports.AgentHolder{Name: model.AgentHolder(unit[0], unit[1]),
			Users: model.AgentUsernames(unit[0], unit[1])}
		repo, err := out.p.EnsureRepository(ctx, unit[1], "whose account an agent gets")
		if err != nil {
			t.Fatal(err)
		}
		out.repos[i] = repo
		t.Cleanup(func() {
			for _, user := range out.holders[i].Users {
				_ = out.p.RemoveAgentAccess(context.Background(), repo, user)
			}
		})
	}
	out.shared = out.holders[0].Users[0]
	if out.shared != out.holders[1].Users[0] {
		t.Fatalf("the holders are %v, want their first name the same", out.holders)
	}
	return out
}

// mint gives the i-th Unit the account of the shared name, as every release
// until v0.34.1 did whoever else had it.
func (a *earlierAccounts) mint(ctx context.Context, t *testing.T, i int) ports.Credentials {
	t.Helper()
	creds, err := a.p.EnsureAgentAccess(ctx, a.repos[i], a.shared)
	if err != nil {
		t.Fatal(err)
	}
	return creds
}

// claim is ClaimAgentAccount of the i-th Unit, which must give it want.
func (a *earlierAccounts) claim(ctx context.Context, t *testing.T, i int, current ports.Credentials, want string,
	wantLive bool) {
	t.Helper()
	user, live, err := a.access.ClaimAgentAccount(ctx, a.repos[i], a.holders[i], current)
	if err != nil || user != want || live != wantLive {
		t.Fatalf("ClaimAgentAccount() of %s = %q, live %v, %v; want %q, live %v", a.holders[i].Name, user, live, err, want,
			wantLive)
	}
}

func (a *earlierAccounts) id(t *testing.T, user string) int64 {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	giteaJSON(t, a.e.base, a.e.creds.Token, http.MethodGet, "/api/v1/users/"+user, nil, &out)
	return out.ID
}

// The Unit that worked as the account before the upgrade keeps it with its
// token, whichever comes first, and the other gets one of its own.
func TestGiteaAgentNamesApartIntegration(t *testing.T) {
	t.Parallel()

	t.Run("an earlier release's account stays its Unit's", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		a := newEarlierAccounts(ctx, t)
		creds := a.mint(ctx, t, 0)
		id := a.id(t, a.shared)
		a.claim(ctx, t, 1, ports.Credentials{}, a.holders[1].Users[1], false)
		a.claim(ctx, t, 0, creds, a.shared, true)
		if now := a.id(t, a.shared); now != id {
			t.Errorf("the account's ID = %d, want %d still", now, id)
		}
		if user, err := a.access.FindAgentAccount(ctx, a.repos[1], a.holders[1]); err != nil ||
			user != a.holders[1].Users[1] {
			t.Errorf("FindAgentAccount() of the other = %q, %v; want its own", user, err)
		}
	})

	t.Run("an earlier release's account is found before it is claimed", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		a := newEarlierAccounts(ctx, t)
		a.mint(ctx, t, 0)
		for i, want := range []string{a.shared, ""} {
			if user, err := a.access.FindAgentAccount(ctx, a.repos[i], a.holders[i]); err != nil || user != want {
				t.Errorf("FindAgentAccount() of %s = %q, %v; want %q", a.holders[i].Name, user, err, want)
			}
		}
	})

	t.Run("two Units that worked as one account get apart", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		a := newEarlierAccounts(ctx, t)
		first := a.mint(ctx, t, 0)
		second := a.mint(ctx, t, 1) // which ends the first's token
		a.claim(ctx, t, 0, first, a.shared, false)
		a.claim(ctx, t, 1, second, a.holders[1].Users[1], false)

		first, err := a.p.EnsureAgentAccess(ctx, a.repos[0], a.shared)
		if err != nil {
			t.Fatal(err)
		}
		own, err := a.p.EnsureAgentAccess(ctx, a.repos[1], a.holders[1].Users[1])
		if err != nil {
			t.Fatal(err)
		}
		a.claim(ctx, t, 0, first, a.shared, true)
		a.claim(ctx, t, 1, own, a.holders[1].Users[1], true)
		g, _ := a.p.(*gitea)
		for i, creds := range []ports.Credentials{first, own} {
			for j, repo := range a.repos {
				if writes, err := g.tokenWrites(ctx, repo, creds); err != nil || writes != (i == j) {
					t.Errorf("%s writes to %s: %v, %v; want %v", creds.Username, repo.Name, writes, err, i == j)
				}
			}
		}
	})

	t.Run("two Units that ask at once get two accounts", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		a := newEarlierAccounts(ctx, t)
		a.mint(ctx, t, 0)
		a.mint(ctx, t, 1)
		var got [2]string
		var wg sync.WaitGroup
		for i := range got {
			wg.Go(func() {
				user, _, err := a.access.ClaimAgentAccount(ctx, a.repos[i], a.holders[i], ports.Credentials{})
				if err != nil {
					t.Errorf("ClaimAgentAccount() = %v", err)
				}
				got[i] = user
			})
		}
		wg.Wait()
		if got[0] == got[1] {
			t.Errorf("both Units work as %s", got[0])
		}
	})

	t.Run("an agent can't change whose its account is", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		a := newEarlierAccounts(ctx, t)
		a.claim(ctx, t, 0, ports.Credentials{}, a.shared, false)
		creds := a.mint(ctx, t, 0)
		g, _ := a.p.(*gitea)
		as := &gitea{base: g.base, owner: g.owner, http: g.http, basic: &creds}
		status, _, err := as.do(ctx, http.MethodPatch, "/api/v1/user/settings",
			[]byte(`{"description":"`+agentHolderNote+a.holders[1].Name+`"}`))
		if err != nil || status != http.StatusForbidden {
			t.Errorf("changing the description as the agent: HTTP %d, %v; want 403", status, err)
		}
		a.claim(ctx, t, 0, creds, a.shared, true)
	})
}
