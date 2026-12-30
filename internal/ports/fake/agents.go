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
	"fmt"
	"maps"
	"slices"

	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// The fake host's agent access: a bot user per repository, with a fresh
// token each time that replaces the last, as the host rotates it.

// AgentUser returns the bot user given write access to owner/name last.
func (g *Git) AgentUser(owner, name string) string {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	return g.s.agentState().agents[owner+"/"+name]
}

// FailAgentRemoval makes deleting bot user fail with err from now on.
func (g *Git) FailAgentRemoval(user string, err error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	g.s.agentState().removeErrs[user] = err
}

// KeepAgentAccount makes the host refuse to delete bot user from now on, as one
// that something there belongs to: its access ends all the same.
func (g *Git) KeepAgentAccount(user string) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	g.s.agentState().kept[user] = true
}

// RefuseAgentAccount makes every call about the account user fail with err from
// now on, as for an account the operator didn't make; nil ends it.
func (g *Git) RefuseAgentAccount(user string, err error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	g.s.agentState().accountErrs[user] = err
}

// HasAgentAccount reports whether user is a bot user EnsureAgentAccess made.
func (g *Git) HasAgentAccount(_ context.Context, user string) (bool, error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	_, there := g.s.agentState().tokens[user]
	return there, g.s.agentState().accountErrs[user]
}

// ClaimAgentAccount returns the bot user holder has already, else its first
// name nobody else has.
func (g *Git) ClaimAgentAccount(_ context.Context, repo ports.Repository, holder ports.AgentHolder,
	current ports.Credentials) (string, bool, error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	s := g.s.agentState()
	user := s.accountOf(holder)
	for _, name := range holder.Users {
		if user != "" {
			break
		}
		if err := s.accountErrs[name]; err != nil {
			return "", false, err
		}
		if s.holders[name] == "" {
			user = name
			s.holders[name] = holder.Name
			if _, there := s.tokens[name]; !there {
				s.tokens[name] = ""
			}
		}
	}
	if user == "" {
		return "", false, fmt.Errorf("no account name of %s is free", holder.Name)
	}
	live := current.Token != "" && current.Username == user && s.tokens[user] == current.Token &&
		s.writers[repo.Owner+"/"+repo.Name][user]
	return user, live, nil
}

// FindAgentAccount returns the bot user ClaimAgentAccount gave holder, "" for
// none.
func (g *Git) FindAgentAccount(_ context.Context, _ ports.Repository, holder ports.AgentHolder) (string, error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	s := g.s.agentState()
	user := s.accountOf(holder)
	if user == "" && len(holder.Users) > 0 {
		return "", s.accountErrs[holder.Users[0]]
	}
	return user, s.accountErrs[user]
}

// accountOf is the bot user holder has, "" for none.
func (s *agentStore) accountOf(holder ports.AgentHolder) string {
	for _, name := range holder.Users {
		if s.holders[name] == holder.Name && s.accountErrs[name] == nil {
			return name
		}
	}
	return ""
}

func (g *Git) EnsureAgentAccess(_ context.Context, repo ports.Repository, user string) (ports.Credentials, error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	if err := g.s.agentState().accountErrs[user]; err != nil {
		return ports.Credentials{}, err
	}
	token := rand.Text()
	key := repo.Owner + "/" + repo.Name
	g.s.agentState().agents[key] = user
	if g.s.agentState().writers[key] == nil {
		g.s.agentState().writers[key] = map[string]bool{}
	}
	g.s.agentState().writers[key][user] = true
	g.s.agentState().tokens[user] = token
	return ports.Credentials{Username: user, Token: token}, nil
}

func (g *Git) RemoveAgentAccess(_ context.Context, _ ports.Repository, user string) error {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	if err := g.s.agentState().accountErrs[user]; err != nil {
		return err
	}
	if err := g.s.agentState().removeErrs[user]; err != nil {
		return err
	}
	// Deleting the user takes it off every repository, and so does locking it.
	maps.DeleteFunc(g.s.agentState().agents, func(_, u string) bool { return u == user })
	for _, writers := range g.s.agentState().writers {
		delete(writers, user)
	}
	if _, there := g.s.agentState().tokens[user]; there && g.s.agentState().kept[user] {
		g.s.agentState().tokens[user] = ""
		return nil
	}
	delete(g.s.agentState().tokens, user)
	delete(g.s.agentState().holders, user)
	return nil
}

func (g *Git) RevokeOldAgentTokens(_ context.Context, user string) error {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	if err := g.s.agentState().accountErrs[user]; err != nil {
		return err
	}
	g.s.agentState().revoked[user]++
	return nil
}

// PushAs pushes files onto base as branch of repo with the credential as, as
// an agent's sandbox pushes, and returns the new head. The host refuses a
// token that isn't a bot's current one, a bot pushing to a repository it
// wasn't given, and a bot pushing to a protected branch, which only the
// operator may push to.
func (g *Git) PushAs(ctx context.Context, as ports.Credentials, repo ports.Repository, base, branch string,
	files scaffold.Tree) (string, error) {
	g.s.mu.Lock()
	s := g.s.agentState()
	key := repo.Owner + "/" + repo.Name
	var err error
	switch {
	case as.Token == "" || s.tokens[as.Username] != as.Token:
		err = fmt.Errorf("push to %s as %s: authentication failed", key, as.Username)
	case !s.writers[key][as.Username]:
		err = fmt.Errorf("push to %s as %s: repository not found", key, as.Username)
	case slices.Contains(s.protected[key], branch):
		err = fmt.Errorf("push to %s of %s as %s: the branch is protected", branch, key, as.Username)
	}
	g.s.mu.Unlock()
	if err != nil {
		return "", err
	}
	author := ports.Signature{Name: as.Username}
	if branch == ports.DefaultBranch {
		return g.PushDefaultBranch(ctx, repo, base, files, nil, "Push as "+as.Username, author)
	}
	return g.PushBranch(ctx, repo, base, branch, files, nil, "Push as "+as.Username, author)
}

// Revocations is how often the operator revoked user's old tokens.
func (g *Git) Revocations(user string) int {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	return g.s.agentState().revoked[user]
}
