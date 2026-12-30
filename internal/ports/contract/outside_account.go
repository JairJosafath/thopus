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
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

// OutsideAccountsEnv builds what the OutsideAccounts suite runs on.
type OutsideAccountsEnv struct {
	// New returns the GitHost of a fresh owner and the host's OutsideAccounts.
	New func(t *testing.T) (ports.GitHost, ports.OutsideAccounts)
	// Code is the host as somebody sees it who has a code.
	Code func(t *testing.T) ports.CodeExchange
	// As is the host as the account of creds sees it.
	As func(t *testing.T, creds ports.Credentials) ports.OwnAccount
	// Name is a login nobody has, whose account goes when t ends.
	Name func(t *testing.T) string
	// Person makes a person's account, and returns its login.
	Person func(t *testing.T) string
	// Misuse uses the account name, while code works, for what `thopus
	// connect` doesn't do.
	Misuse func(t *testing.T, name, code string)
}

// OutsideAccounts states what the operator and `thopus connect` rely on of a
// host that makes the account of a person's AI: a code makes one token and is
// over then, a new code and a close end the token, and an account that isn't
// the Agent's is never touched.
func OutsideAccounts(t *testing.T, env OutsideAccountsEnv) {
	t.Helper()
	ctx, cancel := suiteContext()
	defer cancel()
	runSubtests(t, outsideSuite{ctx: ctx, env: env}, nil, []subtest[outsideSuite]{
		{"turns a code into one token", outsideSuite.oneToken},
		{"closes an account whose code nobody used", outsideSuite.unused},
		{"ends the token with a new code", outsideSuite.newCode},
		{"ends the token when it closes", outsideSuite.closes},
		{"moves to another name", outsideSuite.anotherName},
		{"refuses a name that is somebody else's", outsideSuite.taken},
		{"refuses an account used for something else", outsideSuite.misused},
		{"takes no short code", outsideSuite.shortCode},
	})
}

type outsideSuite struct {
	ctx context.Context
	env OutsideAccountsEnv
}

// newUID is a uid as Kubernetes makes them, in length and alphabet.
func newUID() string { return strings.ToLower(rand.Text() + "-" + rand.Text()[:9]) }

func newCode() string { return rand.Text() + rand.Text() }

// opened is a fresh Agent's account, waiting for its code.
func (s outsideSuite) opened(t *testing.T) (accounts ports.OutsideAccounts, uid, name, code string) {
	t.Helper()
	_, accounts = s.env.New(t)
	uid, name, code = newUID(), s.env.Name(t), newCode()
	s.is(t, accounts, uid, "", ports.OutsideAccountNone)
	noErr(t, "OpenOutsideAccount()", accounts.OpenOutsideAccount(s.ctx, uid, name, code))
	s.is(t, accounts, uid, name, ports.OutsideAccountWaiting)
	return accounts, uid, name, code
}

func noErr(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s = %v", what, err)
	}
}

// is fails t unless the Agent's account is name in state.
func (s outsideSuite) is(t *testing.T, accounts ports.OutsideAccounts, uid, name string,
	state ports.OutsideAccountState) {
	t.Helper()
	want := ports.OutsideAccount{Name: name, State: state}
	if got := must(accounts.OutsideAccount(s.ctx, uid))(t); got != want {
		t.Fatalf("OutsideAccount() = %+v, want %+v", got, want)
	}
}

func (s outsideSuite) connect(t *testing.T, name, code string) ports.Credentials {
	t.Helper()
	creds := must(s.env.Code(t).ConnectWithCode(s.ctx, name, code))(t)
	if creds.Username != name || creds.Token == "" || creds.Token == code {
		t.Fatalf("ConnectWithCode() = user %q with a token of %d characters", creds.Username, len(creds.Token))
	}
	s.works(t, creds)
	return creds
}

func (s outsideSuite) codeRefused(t *testing.T, name, code, when string) {
	t.Helper()
	_, err := s.env.Code(t).ConnectWithCode(s.ctx, name, code)
	if !errors.Is(err, ports.ErrCodeRefused) || strings.Contains(err.Error(), code) {
		t.Errorf("ConnectWithCode() %s: want ErrCodeRefused without the code in it, got %T", when, err)
	}
}

func (s outsideSuite) works(t *testing.T, creds ports.Credentials) {
	t.Helper()
	if _, err := s.env.As(t, creds).WritableRepositories(s.ctx); err != nil {
		t.Errorf("the token of %s doesn't work: %v", creds.Username, err)
	}
}

func (s outsideSuite) over(t *testing.T, creds ports.Credentials, when string) {
	t.Helper()
	if _, err := s.env.As(t, creds).WritableRepositories(s.ctx); err == nil {
		t.Errorf("the token of %s still works %s", creds.Username, when)
	}
}

func (s outsideSuite) seal(t *testing.T, accounts ports.OutsideAccounts, uid string, want bool) {
	t.Helper()
	for i := range 2 { // sealing again changes nothing
		if got := must(accounts.SealOutsideAccount(s.ctx, uid))(t); got != want {
			t.Fatalf("SealOutsideAccount() #%d = %v, want %v", i+1, got, want)
		}
	}
}

func (s outsideSuite) refusedErr(t *testing.T, what string, err error) {
	t.Helper()
	if refused, ok := errors.AsType[*ports.OutsideAccountRefused](err); !ok || refused.Message == "" {
		t.Errorf("%s = %v, want an OutsideAccountRefused", what, err)
	}
}

func (s outsideSuite) oneToken(t *testing.T) {
	h, _ := s.env.New(t)
	accounts, uid, name, code := s.opened(t)
	s.codeRefused(t, name, newCode(), "with another code")
	creds := s.connect(t, name, code)
	s.is(t, accounts, uid, name, ports.OutsideAccountCodeUsed)
	s.codeRefused(t, name, code, "a second time")
	s.seal(t, accounts, uid, true)
	s.is(t, accounts, uid, name, ports.OutsideAccountConnected)
	s.codeRefused(t, name, code, "once sealed")
	s.works(t, creds)

	repo := must(h.EnsureRepository(s.ctx, contractRepo, "the OutsideAccounts contract suite"))(t)
	noErr(t, "GiveWriteAccess()", h.GiveWriteAccess(s.ctx, repo, name))
	if got := must(s.env.As(t, creds).WritableRepositories(s.ctx))(t); !slices.Equal(got, []ports.Repository{repo}) {
		t.Errorf("the account may write %+v, want %+v alone", got, repo)
	}
}

func (s outsideSuite) unused(t *testing.T) {
	accounts, uid, name, code := s.opened(t)
	s.seal(t, accounts, uid, false)
	s.is(t, accounts, uid, name, ports.OutsideAccountClosed)
	s.codeRefused(t, name, code, "once its time is over")
}

func (s outsideSuite) newCode(t *testing.T) {
	accounts, uid, name, first := s.opened(t)
	creds := s.connect(t, name, first)
	s.seal(t, accounts, uid, true)
	second := newCode()
	noErr(t, "OpenOutsideAccount() again", accounts.OpenOutsideAccount(s.ctx, uid, name, second))
	s.over(t, creds, "after a new code")
	s.is(t, accounts, uid, name, ports.OutsideAccountWaiting)
	s.codeRefused(t, name, first, "with the code before")

	// A code nobody used is replaced too.
	third := newCode()
	noErr(t, "OpenOutsideAccount() again", accounts.OpenOutsideAccount(s.ctx, uid, name, third))
	s.codeRefused(t, name, second, "with the code before")
	creds = s.connect(t, name, third)
	s.seal(t, accounts, uid, true)
	s.works(t, creds)
}

func (s outsideSuite) closes(t *testing.T) {
	accounts, uid, name, code := s.opened(t)
	creds := s.connect(t, name, code)
	noErr(t, "CloseOutsideAccount() of another Agent", accounts.CloseOutsideAccount(s.ctx, newUID()))
	s.works(t, creds)
	for range 2 { // the second finds it closed
		noErr(t, "CloseOutsideAccount()", accounts.CloseOutsideAccount(s.ctx, uid))
		s.over(t, creds, "once closed")
		s.codeRefused(t, name, code, "once closed")
		s.is(t, accounts, uid, name, ports.OutsideAccountClosed)
	}
	s.seal(t, accounts, uid, false)
}

func (s outsideSuite) anotherName(t *testing.T) {
	accounts, uid, name, code := s.opened(t)
	creds := s.connect(t, name, code)
	next, code := s.env.Name(t), newCode()
	noErr(t, "OpenOutsideAccount() with another name", accounts.OpenOutsideAccount(s.ctx, uid, next, code))
	s.over(t, creds, "once the Agent has another account")
	s.is(t, accounts, uid, next, ports.OutsideAccountWaiting)
	s.connect(t, next, code)
}

func (s outsideSuite) taken(t *testing.T) {
	accounts, uid, name, code := s.opened(t)
	creds := s.connect(t, name, code)
	s.seal(t, accounts, uid, true)
	for what, theirs := range map[string]string{"a person's": s.env.Person(t), "another Agent's": name} {
		other, code := newUID(), newCode()
		s.refusedErr(t, "OpenOutsideAccount() of "+what, accounts.OpenOutsideAccount(s.ctx, other, theirs, code))
		s.codeRefused(t, theirs, code, "on "+what)
		s.is(t, accounts, other, "", ports.OutsideAccountNone)
	}
	s.works(t, creds)
	s.is(t, accounts, uid, name, ports.OutsideAccountConnected)

	// Closed, the name stays its Agent's: what it wrote is there under it.
	noErr(t, "CloseOutsideAccount()", accounts.CloseOutsideAccount(s.ctx, uid))
	s.refusedErr(t, "OpenOutsideAccount() of another Agent's closed one",
		accounts.OpenOutsideAccount(s.ctx, newUID(), name, newCode()))
}

func (s outsideSuite) misused(t *testing.T) {
	accounts, uid, name, code := s.opened(t)
	creds := s.connect(t, name, code)
	s.env.Misuse(t, name, code)
	_, err := accounts.OutsideAccount(s.ctx, uid)
	s.refusedErr(t, "OutsideAccount()", err)
	connected, err := accounts.SealOutsideAccount(s.ctx, uid)
	s.refusedErr(t, "SealOutsideAccount()", err)
	if connected {
		t.Error("SealOutsideAccount() = connected")
	}
	s.over(t, creds, "once refused")
	s.is(t, accounts, uid, name, ports.OutsideAccountClosed)
	s.refusedErr(t, "OpenOutsideAccount() of the name", accounts.OpenOutsideAccount(s.ctx, uid, name, newCode()))
	next, code := s.env.Name(t), newCode()
	noErr(t, "OpenOutsideAccount() of another name", accounts.OpenOutsideAccount(s.ctx, uid, next, code))
	s.connect(t, next, code)
}

func (s outsideSuite) shortCode(t *testing.T) {
	_, accounts := s.env.New(t)
	uid, code := newUID(), newCode()[:ports.MinCodeLength-1]
	err := accounts.OpenOutsideAccount(s.ctx, uid, s.env.Name(t), code)
	if err == nil || strings.Contains(err.Error(), code) {
		t.Error("OpenOutsideAccount() of a short code: want an error without the code in it")
	}
	s.is(t, accounts, uid, "", ports.OutsideAccountNone)
}
