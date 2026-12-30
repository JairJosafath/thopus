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
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ports"
)

// The fake host's record of who labels an issue (ports.IssueLabelHistory).

var _ ports.IssueLabelHistory = (*Git)(nil)

// Reporter is the person AddIssue files an issue as, its labels with it: an
// account with write access to every repository.
const Reporter = "reporter"

// IssueLabelChanges returns the issue's label changes, oldest first.
func (g *Git) IssueLabelChanges(ctx context.Context, repo ports.Repository, number int) ([]ports.LabelChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	i, err := g.issueOf(repo, number)
	if err != nil {
		return nil, err
	}
	return slices.Clone(i.LabelChanges), nil
}

// LabelAs puts label on an issue as login, as another account would.
func (g *Git) LabelAs(owner, name string, number int, login, label string) {
	g.relabel(owner, name, number, func(s *issueStore, i *Issue) { s.addLabel(owner+"/"+name, i, label, login) })
}

// UnlabelAs takes label off an issue as login, as another account would.
func (g *Git) UnlabelAs(owner, name string, number int, login, label string) {
	g.relabel(owner, name, number, func(s *issueStore, i *Issue) {
		s.dropLabels(i, login, func(l string) bool { return l == label })
	})
}

// DeleteLabel deletes label from owner/name as a host may: the issue loses it,
// and the record of its changes goes with it.
func (g *Git) DeleteLabel(owner, name string, number int, label string) {
	g.relabel(owner, name, number, func(s *issueStore, i *Issue) {
		key := owner + "/" + name
		s.labels[key] = slices.DeleteFunc(s.labels[key], func(l string) bool { return l == label })
		i.Labels = slices.DeleteFunc(i.Labels, func(l string) bool { return l == label })
		i.LabelChanges = slices.DeleteFunc(i.LabelChanges, func(c ports.LabelChange) bool { return c.Label == label })
	})
}

// relabel changes an issue's labels and delivers the issue's event.
func (g *Git) relabel(owner, name string, number int, change func(*issueStore, *Issue)) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	s := g.s.issueState()
	if i := s.find(owner+"/"+name, number); i != nil {
		change(s, i)
		g.s.deliver(ports.Repository{Owner: owner, Name: name}, EventIssue, number)
	}
}

// addLabel puts label on i of the repository key as login; an exclusive one
// takes the others of its scope off. The caller holds the lock.
func (s *issueStore) addLabel(key string, i *Issue, label, login string) {
	scope, _, _ := strings.Cut(label, "/")
	if s.exclusive[key+" "+label] {
		s.dropLabels(i, login, func(l string) bool { return l != label && strings.HasPrefix(l, scope+"/") })
	}
	if slices.Contains(i.Labels, label) {
		return
	}
	i.Labels = append(i.Labels, label)
	i.LabelChanges = append(i.LabelChanges, ports.LabelChange{Label: label, By: login, At: s.clock()})
}

// dropLabels takes the labels gone says off i as login. The caller holds the
// lock.
func (s *issueStore) dropLabels(i *Issue, login string, gone func(string) bool) {
	i.Labels = slices.DeleteFunc(i.Labels, func(l string) bool {
		if !gone(l) {
			return false
		}
		i.LabelChanges = append(i.LabelChanges, ports.LabelChange{Label: l, Removed: true, By: login, At: s.clock()})
		return true
	})
}
