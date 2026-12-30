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
	"fmt"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ports"
)

var _ ports.OwnAccount = (*Git)(nil)

// SetArchived archives owner/name, as its administrator does.
func (g *Git) SetArchived(owner, name string) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	g.s.accountState().archived[owner+"/"+name] = true
}

// WritableRepositories implements ports.OwnAccount for the account that the
// view's token is of (SetLogin, ConnectWithCode).
func (g *Git) WritableRepositories(context.Context) ([]ports.Repository, error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	token := g.cfg.Credentials.Token
	me, known := g.s.logins[token]
	if !known || g.s.refused[token] {
		return nil, fmt.Errorf("fake: listing the account's repositories: %w", &ports.CredentialRefusedError{Status: 401})
	}
	s := g.s.accountState()
	var out []ports.Repository
	for key := range g.s.repos {
		word := s.words[key][me]
		writes := s.granted[key][me] || word != "" && rank(ports.AccessOf(word)) >= rank(ports.AccessWrite)
		if !writes || s.archived[key] {
			continue
		}
		owner, name, _ := strings.Cut(key, "/")
		cfg := g.cfg
		cfg.Owner = owner
		out = append(out, g.For(cfg).Repository(name))
	}
	slices.SortFunc(out, func(a, b ports.Repository) int {
		return strings.Compare(a.Owner+"/"+a.Name, b.Owner+"/"+b.Name)
	})
	return out, nil
}
