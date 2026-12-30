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
	"fmt"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/github/githubtest"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
)

func TestOwnAccountContract(t *testing.T) {
	t.Parallel()
	admin := rand.Text()
	gh := githubtest.New(t, "ada", admin)
	orgs, accounts := 0, githubAccounts(gh)
	as := func(t *testing.T, token string) ports.OwnAccount {
		t.Helper()
		a, err := (Client{}).Account(ports.Config{URL: gh.URL(), Credentials: ports.Credentials{Token: token}})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	contract.OwnAccount(t, contract.OwnAccountEnv{
		New: func(t *testing.T) ports.GitHost {
			orgs++
			org := fmt.Sprintf("own-%d", orgs)
			gh.AddOrg(org)
			h, err := (Client{}).GitHost(ports.Config{URL: gh.URL(), Owner: org,
				Credentials: ports.Credentials{Token: admin}})
			if err != nil {
				t.Fatal(err)
			}
			return h
		},
		Account: func(t *testing.T) (string, ports.OwnAccount) {
			login, token := accounts.Add(t, "own"), rand.Text()
			gh.SetToken(login, token)
			return login, as(t, token)
		},
		Refused: func(t *testing.T) ports.OwnAccount { return as(t, rand.Text()) },
		Accept:  accounts.Accept,
		Read: func(_ *testing.T, repo ports.Repository, login string) {
			gh.SetCollaborator(repo.Owner, repo.Name, login, "triage")
		},
		Archive: func(_ *testing.T, repo ports.Repository) { gh.SetArchived(repo.Owner, repo.Name) },
		Page:    ownPageSize,
	})
}

func TestAccountNeedsAToken(t *testing.T) {
	t.Parallel()
	if _, err := (Client{}).Account(ports.Config{URL: GitHubWebURL}); err == nil {
		t.Error("Account() without a token = no error")
	}
	if _, err := (Client{}).Account(ports.Config{URL: "://x", Credentials: ports.Credentials{Token: rand.Text()}}); err == nil {
		t.Error("Account() of an address that is none = no error")
	}
}
