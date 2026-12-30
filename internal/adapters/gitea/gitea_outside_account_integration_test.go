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
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
)

// as is the seeded Gitea as the account of token sees it.
func (e contractEnv) as(t *testing.T, token string) ports.OwnAccount {
	t.Helper()
	a, err := (Client{}).Account(ports.Config{URL: e.base, Credentials: ports.Credentials{Token: token}})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// tokenWith makes a token of login, signed in with password.
func (e contractEnv) tokenWith(t *testing.T, login, password, name string, scopes ...string) string {
	t.Helper()
	g, err := newGitea(ports.Config{URL: e.base, Owner: "-"}, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"name": name, "scopes": scopes})
	status, data, err := g.as(login, password).do(context.Background(), http.MethodPost, tokensPath(login), body)
	var token struct {
		SHA1 string `json:"sha1"`
	}
	if err != nil || status != http.StatusCreated || json.Unmarshal(data, &token) != nil {
		t.Fatalf("making a token of %s: HTTP %d, %v", login, status, err)
	}
	return token.SHA1
}

func TestOwnAccountContractIntegration(t *testing.T) {
	t.Parallel()
	e := newContractEnv(t)
	accounts := giteaAccounts(e.base, e.creds.Token)
	contract.OwnAccount(t, contract.OwnAccountEnv{
		New: func(t *testing.T) ports.GitHost { return e.provider(t) },
		Account: func(t *testing.T) (string, ports.OwnAccount) {
			login, password := accounts.Add(t, "own"), rand.Text()
			giteaJSON(t, e.base, e.creds.Token, http.MethodPatch, "/api/v1/admin/users/"+login,
				map[string]any{"login_name": "", "source_id": 0, "password": password}, nil)
			return login, e.as(t, e.tokenWith(t, login, password, "own",
				strings.Split(ports.ConnectTokenScopes, ",")...))
		},
		Refused: func(t *testing.T) ports.OwnAccount { return e.as(t, rand.Text()) },
		Read: func(t *testing.T, repo ports.Repository, login string) {
			giteaJSON(t, e.base, e.creds.Token, http.MethodPut,
				"/api/v1/repos/"+repoPath(repo)+"/collaborators/"+login, map[string]any{"permission": "read"}, nil)
		},
		Archive: func(t *testing.T, repo ports.Repository) {
			giteaJSON(t, e.base, e.creds.Token, http.MethodPatch, "/api/v1/repos/"+repoPath(repo),
				map[string]any{"archived": true}, nil)
		},
		Page: 50,
	})
}

func TestOutsideAccountsContractIntegration(t *testing.T) {
	t.Parallel()
	e := newContractEnv(t)
	accounts := giteaAccounts(e.base, e.creds.Token)
	contract.OutsideAccounts(t, contract.OutsideAccountsEnv{
		New: func(t *testing.T) (ports.GitHost, ports.OutsideAccounts) {
			p := e.provider(t)
			return p, p.(ports.OutsideAccounts)
		},
		Code: func(t *testing.T) ports.CodeExchange {
			c, err := (Client{}).CodeExchange(ports.Config{URL: e.base})
			if err != nil {
				t.Fatal(err)
			}
			return c
		},
		As: func(t *testing.T, creds ports.Credentials) ports.OwnAccount { return e.as(t, creds.Token) },
		Name: func(t *testing.T) string {
			name := fmt.Sprintf("ai-%d", time.Now().UnixNano())
			t.Cleanup(func() {
				req, _ := http.NewRequest(http.MethodDelete, e.base+"/api/v1/admin/users/"+name+"?purge=true", nil)
				req.Header.Set("Authorization", "token "+e.creds.Token)
				if resp, err := http.DefaultClient.Do(req); err == nil {
					_ = resp.Body.Close()
				}
			})
			return name
		},
		Person: func(t *testing.T) string { return accounts.Add(t, "person") },
		Misuse: func(t *testing.T, name, code string) { e.tokenWith(t, name, code, "another", "write:user") },
	})
}
