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

package fake

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/JairJosafath/thopus/internal/ports"
)

var (
	_ ports.OutsideAccounts = (*Git)(nil)
	_ ports.CodeExchange    = (*Git)(nil)
)

// outsideAccount is an account OpenOutsideAccount made: whose it is, how far
// it is, and the code and the token that work.
type outsideAccount struct {
	uid, name   string
	state       ports.OutsideAccountState
	code, token string
	// misused says what was done with the account that `thopus connect` doesn't
	// do (MisuseOutsideAccount).
	misused string
}

// MisuseOutsideAccount makes the account name one that was used for what, such
// as "was signed in to in a browser".
func (g *Git) MisuseOutsideAccount(name, what string) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	if a := g.s.accountState().outside[name]; a != nil {
		a.misused = what
	}
}

// BackUpOutsideAccount keeps the account name as it is, and returns what puts it
// back, as a host restored from a backup has it.
func (g *Git) BackUpOutsideAccount(name string) (restore func()) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	kept := *g.s.accountState().outside[name]
	return func() {
		g.s.mu.Lock()
		defer g.s.mu.Unlock()
		back := kept
		g.s.accountState().outside[name] = &back
		if back.token != "" {
			g.s.logins[back.token] = name
		}
	}
}

// outsideOf is the Agent's account that isn't closed, else a closed one, else nil.
// g.s.mu is held.
func (g *Git) outsideOf(uid string) *outsideAccount {
	var closed *outsideAccount
	for _, a := range g.s.accountState().outside {
		if a.uid != uid {
			continue
		}
		if a.state != ports.OutsideAccountClosed {
			return a
		}
		closed = a
	}
	return closed
}

func (g *Git) OpenOutsideAccount(_ context.Context, uid, name, code string) error {
	if len(code) < ports.MinCodeLength {
		return errors.New("fake: the one-time code is too short")
	}
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	s := g.s.accountState()
	if a := g.outsideOf(uid); a != nil {
		g.closeOutside(a)
	}
	a := s.outside[name]
	if _, bot := g.s.agentState().tokens[name]; a == nil && (s.known[name] || bot || name == Reporter) ||
		a != nil && (a.uid != uid || a.misused != "") {
		return &ports.OutsideAccountRefused{Message: "The Git host can't give this AI the account " + name +
			": the name is somebody else's. Nothing was changed there; choose another name"}
	}
	s.known[name] = true
	s.outside[name] = &outsideAccount{uid: uid, name: name, state: ports.OutsideAccountWaiting, code: code}
	return nil
}

func (g *Git) OutsideAccount(_ context.Context, uid string) (ports.OutsideAccount, error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	a := g.outsideOf(uid)
	if a == nil {
		return ports.OutsideAccount{}, nil
	}
	return ports.OutsideAccount{Name: a.name, State: a.state}, a.refused()
}

func (a *outsideAccount) refused() error {
	if a.misused == "" || a.state == ports.OutsideAccountClosed {
		return nil
	}
	return &ports.OutsideAccountRefused{Message: fmt.Sprintf("The Git host's account %s %s, so it isn't as the operator "+
		"left it. Connect the AI again, with a new code", a.name, a.misused)}
}

func (g *Git) SealOutsideAccount(_ context.Context, uid string) (bool, error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	a := g.outsideOf(uid)
	if a == nil || a.state == ports.OutsideAccountClosed {
		return false, nil
	}
	if err := a.refused(); err != nil || a.token == "" {
		g.closeOutside(a)
		return false, err
	}
	a.state, a.code = ports.OutsideAccountConnected, ""
	return true, nil
}

func (g *Git) CloseOutsideAccount(_ context.Context, uid string) error {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	if a := g.outsideOf(uid); a != nil {
		g.closeOutside(a)
	}
	return nil
}

func (g *Git) closeOutside(a *outsideAccount) {
	delete(g.s.logins, a.token)
	a.state, a.code, a.token = ports.OutsideAccountClosed, "", ""
}

// ConnectWithCode implements ports.CodeExchange: one token for a code.
func (g *Git) ConnectWithCode(_ context.Context, account, code string) (ports.Credentials, error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	a := g.s.accountState().outside[account]
	if a == nil || a.state != ports.OutsideAccountWaiting || code == "" || a.code != code {
		return ports.Credentials{}, fmt.Errorf("account %s: %w", account, ports.ErrCodeRefused)
	}
	a.state, a.token = ports.OutsideAccountCodeUsed, rand.Text()
	if g.s.logins == nil {
		g.s.logins = map[string]string{}
	}
	g.s.logins[a.token] = account
	return ports.Credentials{Username: account, Token: a.token}, nil
}
