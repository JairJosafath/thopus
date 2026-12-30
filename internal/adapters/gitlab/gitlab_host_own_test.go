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

package gitlab

import (
	"crypto/rand"
	"fmt"
	"testing"

	"github.com/JairJosafath/thopus/internal/adapters/gitlab/gitlabtest"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/contract"
)

func TestOwnAccountContract(t *testing.T) {
	t.Parallel()
	admin := rand.Text()
	// Under a path, and in subgroups: a project's owner is all before its name.
	gl := gitlabtest.NewHostUnder(t, "/gitlab", hostLogin, admin)
	as := func(t *testing.T, token string) ports.OwnAccount {
		t.Helper()
		a, err := (Client{}).Account(ports.Config{URL: gl.URL(), Credentials: ports.Credentials{Token: token}})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	n := 0
	contract.OwnAccount(t, contract.OwnAccountEnv{
		New: func(t *testing.T) ports.GitHost {
			group := fmt.Sprintf("group-%d/sub", groups.Add(1))
			gl.AddGroup(group)
			h, err := (Client{}).Host(ports.Config{URL: gl.URL(), Owner: group,
				Credentials: ports.Credentials{Token: admin}})
			if err != nil {
				t.Fatal(err)
			}
			return h
		},
		Account: func(t *testing.T) (string, ports.OwnAccount) {
			n++
			login, token := fmt.Sprintf("own-%d", n), rand.Text()
			gl.AddUser(login, token)
			return login, as(t, token)
		},
		Refused: func(t *testing.T) ports.OwnAccount { return as(t, rand.Text()) },
		Read: func(_ *testing.T, repo ports.Repository, login string) {
			gl.SetMember(repo.Owner+"/"+repo.Name, login, 20)
		},
		Archive: func(_ *testing.T, repo ports.Repository) { gl.SetArchived(repo.Owner + "/" + repo.Name) },
		Page:    pageSize,
	})
	if calls := gl.Unserved(); len(calls) > 0 {
		t.Errorf("the adapter made calls the fake GitLab doesn't serve: %q", calls)
	}
}
