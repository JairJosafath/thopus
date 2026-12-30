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

package contract

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

// OwnAccountEnv builds what the OwnAccount suite runs on.
type OwnAccountEnv struct {
	// New returns the GitHost of a fresh owner that holds no repository.
	New func(t *testing.T) ports.GitHost
	// Account makes a fresh account with a token and no repository to write,
	// and returns its login and the host as it sees it.
	Account func(t *testing.T) (string, ports.OwnAccount)
	// Refused is the host as a credential sees it that the host doesn't take.
	Refused func(t *testing.T) ports.OwnAccount
	// Accept accepts login's invitation to repo; nil on a host that gives
	// access without one.
	Accept func(t *testing.T, repo ports.Repository, login string)
	// Read gives login read access to repo and no more.
	Read func(t *testing.T, repo ports.Repository, login string)
	// Archive archives repo.
	Archive func(t *testing.T, repo ports.Repository)
	// Page is how many repositories the host lists at once.
	Page int
}

// OwnAccount states what `thopus` relies on of every OwnAccount: it lists each
// repository its account may write, whoever owns it, and no other.
func OwnAccount(t *testing.T, env OwnAccountEnv) {
	t.Helper()
	ctx, cancel := suiteContext()
	defer cancel()
	runSubtests(t, ownSuite{ctx: ctx, env: env}, nil, []subtest[ownSuite]{
		{"lists what the account may write, of every owner", ownSuite.lists},
		{"leaves out what it may only read, an archived one and one taken away", ownSuite.leavesOut},
		{"reads every page", ownSuite.everyPage},
		{"fails on a credential the host refuses", ownSuite.refused},
	})
}

type ownSuite struct {
	ctx context.Context
	env OwnAccountEnv
}

// repo is a repository of h that login may write.
func (s ownSuite) repo(t *testing.T, h ports.GitHost, name, login string) ports.Repository {
	t.Helper()
	repo := must(h.EnsureRepository(s.ctx, name, "the OwnAccount contract suite"))(t)
	if err := h.GiveWriteAccess(s.ctx, repo, login); err != nil {
		t.Fatal(err)
	}
	if s.env.Accept != nil {
		s.env.Accept(t, repo, login)
	}
	return repo
}

func (s ownSuite) listed(t *testing.T, account ports.OwnAccount, when string, want ...ports.Repository) {
	t.Helper()
	if got := must(account.WritableRepositories(s.ctx))(t); !slices.Equal(got, want) {
		t.Errorf("WritableRepositories() %s =\n%+v, want\n%+v", when, got, want)
	}
}

func (s ownSuite) lists(t *testing.T) {
	first, second := s.env.New(t), s.env.New(t)
	login, account := s.env.Account(t)
	s.listed(t, account, "of a fresh account")
	other := must(first.EnsureRepository(s.ctx, "other", "not the account's"))(t)
	if s.env.Accept != nil {
		if err := first.GiveWriteAccess(s.ctx, other, login); err != nil {
			t.Fatal(err)
		}
		s.listed(t, account, "while an invitation waits")
	}
	b, a := s.repo(t, first, "b", login), s.repo(t, first, "a", login)
	c := s.repo(t, second, "a", login)
	want := []ports.Repository{a, b, c}
	if c.Owner < a.Owner {
		want = []ports.Repository{c, a, b}
	}
	s.listed(t, account, "of two owners", want...)
}

func (s ownSuite) leavesOut(t *testing.T) {
	h := s.env.New(t)
	login, account := s.env.Account(t)
	kept := s.repo(t, h, "kept", login)
	taken := s.repo(t, h, "taken", login)
	archived := s.repo(t, h, "archived", login)
	s.env.Read(t, must(h.EnsureRepository(s.ctx, "read", "read only"))(t), login)
	s.listed(t, account, "before", archived, kept, taken)
	s.env.Archive(t, archived)
	if err := h.RemoveAccountAccess(s.ctx, taken, login); err != nil {
		t.Fatal(err)
	}
	s.listed(t, account, "after", kept)
}

func (s ownSuite) everyPage(t *testing.T) {
	h := s.env.New(t)
	login, account := s.env.Account(t)
	want := make([]ports.Repository, 0, s.env.Page+1)
	for i := range s.env.Page + 1 {
		want = append(want, s.repo(t, h, fmt.Sprintf("r%03d", i), login))
	}
	s.listed(t, account, "past a page", want...)
}

func (s ownSuite) refused(t *testing.T) {
	if got, err := s.env.Refused(t).WritableRepositories(s.ctx); err == nil {
		t.Errorf("WritableRepositories() = %v, want an error", got)
	}
}
