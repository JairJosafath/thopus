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

package fake_test

import (
	"crypto/rand"
	"fmt"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
	"github.com/JairJosafath/thopus/internal/ports/fake"
)

// viewOf is g as the account of token sees it.
func viewOf(g *fake.Git, token string) *fake.Git {
	return g.For(ports.Config{URL: "http://host.test", Credentials: ports.Credentials{Token: token}})
}

func TestOwnAccountContract(t *testing.T) {
	t.Parallel()
	g, owners, accounts := fake.New(), 0, fakeAccounts(fake.New())
	contract.OwnAccount(t, contract.OwnAccountEnv{
		New: func(*testing.T) ports.GitHost { return newOwner(g, &owners) },
		Account: func(t *testing.T) (string, ports.OwnAccount) {
			login, token := accounts.Add(t, "own"), rand.Text()
			g.AddAccount(login)
			g.SetLogin(token, login)
			return login, viewOf(g, token)
		},
		Refused: func(*testing.T) ports.OwnAccount { return viewOf(g, rand.Text()) },
		Read: func(_ *testing.T, repo ports.Repository, login string) {
			g.SetAccess(repo.Owner, repo.Name, login, "read")
		},
		Archive: func(_ *testing.T, repo ports.Repository) { g.SetArchived(repo.Owner, repo.Name) },
		Page:    1,
	})
}

func TestOutsideAccountsContract(t *testing.T) {
	t.Parallel()
	g, owners, names := fake.New(), 0, 0
	name := func(*testing.T) string {
		names++
		return fmt.Sprintf("ai-%d", names)
	}
	contract.OutsideAccounts(t, contract.OutsideAccountsEnv{
		New: func(*testing.T) (ports.GitHost, ports.OutsideAccounts) {
			h := newOwner(g, &owners)
			return h, h
		},
		Code: func(*testing.T) ports.CodeExchange { return viewOf(g, "") },
		As:   func(_ *testing.T, creds ports.Credentials) ports.OwnAccount { return viewOf(g, creds.Token) },
		Name: name,
		Person: func(t *testing.T) string {
			login := name(t)
			g.AddAccount(login)
			return login
		},
		Misuse: func(_ *testing.T, name, _ string) { g.MisuseOutsideAccount(name, "was signed in to in a browser") },
	})
}
