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

	"github.com/JairJosafath/thopus/internal/ports"
)

func (g *Git) DisableCI(_ context.Context, repo ports.Repository) error {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	key := repo.Owner + "/" + repo.Name
	if g.s.repos[key] == nil {
		return fmt.Errorf("turning CI off in %s: %w", key, ports.ErrRepositoryNotFound)
	}
	s := g.s.accountState()
	if err := s.ciStays[key]; err != nil {
		return err
	}
	s.ciOff[key] = true
	return nil
}

// RunsCI reports whether owner/name runs CI: every repository does until
// DisableCI.
func (g *Git) RunsCI(owner, name string) bool {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	return !g.s.accountState().ciOff[owner+"/"+name]
}

// EnableCI turns owner/name's CI on again, as whoever administers it may.
func (g *Git) EnableCI(owner, name string) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	delete(g.s.accountState().ciOff, owner+"/"+name)
}

// FailDisableCI makes every DisableCI of owner/name fail with err, as a host that
// refuses it would; nil lets them through again.
func (g *Git) FailDisableCI(owner, name string, err error) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	g.s.accountState().ciStays[owner+"/"+name] = err
}
