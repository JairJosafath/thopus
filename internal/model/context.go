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

package model

import (
	"fmt"
	"strings"
)

// ContextUnit is a Unit as an agent is told about it.
type ContextUnit struct {
	Name        string
	DisplayName string
	Description string
	// Type is the Unit's type.
	Type string
}

func (e ContextUnit) title() string {
	if e.DisplayName != "" {
		return e.DisplayName
	}
	return e.Name
}

// ContextUse is a Unit the Unit an agent works on uses.
type ContextUse struct {
	Unit ContextUnit
	// Bundles says the Unit ships a pinned release of it.
	Bundles bool
	// RepositoryURL is the used Unit's repository, which the agent may read.
	RepositoryURL string
}

// UnitContext is what an agent is told about the Unit it works on: the
// Unit, and the Units it uses with their repositories. It reads nothing of
// the Unit's Problem: what an agent needs of that reaches it as files.
type UnitContext struct {
	Unit ContextUnit
	Uses []ContextUse
	// Reshape is the reshape the Unit takes part in now, nil for none.
	Reshape *ContextReshape
}

// ContextReshape is a reshape of its Problem the Unit takes part in: where
// the code it takes comes from (docs/plans/done/reshape.md).
type ContextReshape struct {
	// Kind is ReshapeSplit, ReshapeMerge or ReshapeMove.
	Kind string
	// From is the Unit the code comes from; Place where it is.
	From  string
	Place PlanPlace
	// Shared says the code is in the Unit's own repository: the agent's
	// clone holds it.
	Shared bool
	// RepositoryURL is the repository the code is in, when it is another.
	RepositoryURL string
}

// relatedName is the name the source's repository is cloned under.
func (r ContextReshape) relatedName() string {
	if r.Kind == ReshapeMove {
		return r.From + "-before-move"
	}
	return r.From
}

// text says the reshape to the agent in a sentence.
func (r ContextReshape) text() string {
	where := PlaceString(r.Place)
	switch {
	case r.Shared && r.Place.Path != "":
		where = r.Place.Path + "/ of this repository"
	case r.RepositoryURL != "":
		where += ", cloned read-only beside this one as " + r.relatedName()
	}
	switch r.Kind {
	case ReshapeSplit:
		return fmt.Sprintf("This application was split out of Unit %s, whose code is in %s: an issue "+
			"brings its part over, and an issue on %s takes it out there.", r.From, where, r.From)
	case ReshapeMerge:
		return fmt.Sprintf("Unit %s is being merged into this application; its code is in %s: an issue "+
			"brings it over, and %s is deleted once its issues are closed.", r.From, where, r.From)
	}
	return fmt.Sprintf("This application is moving here from %s: an issue copies its code over and takes "+
		"it out there.", where)
}

// Text is the context as agents read it.
func (c UnitContext) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Application: %s (%s)", c.Unit.title(), c.Unit.Type)
	if c.Unit.Description != "" {
		fmt.Fprintf(&b, " — %s", c.Unit.Description)
	}
	if len(c.Uses) > 0 {
		b.WriteString("\nUses:")
	}
	for _, use := range c.Uses {
		fmt.Fprintf(&b, "\n- %s (Unit %s", use.Unit.title(), use.Unit.Name)
		if use.Unit.Type != "" {
			fmt.Fprintf(&b, ", %s", use.Unit.Type)
		}
		b.WriteString(")")
		if use.Unit.Description != "" {
			fmt.Fprintf(&b, ": %s", strings.TrimSuffix(use.Unit.Description, "."))
		}
		if use.Bundles {
			b.WriteString("; this application ships a pinned release of it")
		}
		b.WriteString(".")
		if use.RepositoryURL != "" {
			fmt.Fprintf(&b, " Repository: %s", use.RepositoryURL)
		}
	}
	if c.Reshape != nil {
		b.WriteString("\nReshape: " + c.Reshape.text())
	}
	return b.String()
}

// RelatedRepositories are the repositories of the Units the Unit uses, by
// Unit name: agents may read them.
func (c UnitContext) RelatedRepositories() map[string]string {
	repos := map[string]string{}
	for _, use := range c.Uses {
		if use.RepositoryURL != "" {
			repos[use.Unit.Name] = use.RepositoryURL
		}
	}
	if r := c.Reshape; r != nil && !r.Shared && r.RepositoryURL != "" {
		repos[r.relatedName()] = r.RepositoryURL
	}
	return repos
}
