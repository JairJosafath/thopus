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
	"path"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// Changing the context (docs/design.md, "Changing it"): a round takes a file
// away, renames it or edits it in place by saying so in plan/changes.yaml,
// each with its why, and writes new and rewritten files in plan/context/. What
// a change does to the files, and which rules it breaks, is the engine's to
// say (internal/ontology); who may change what is said here.

// PlanChangesFile holds the changes a round makes to files main has.
const PlanChangesFile = "plan/changes.yaml"

// contextAsk is a round's say on the context as the engine takes it.
func contextAsk(round []ContextFile, changes []ontology.Proposal) ontology.Ask {
	return ontology.Ask{Proposals: changes, Files: contextTexts(round)}
}

func contextTexts(context []ContextFile) ontology.Files {
	files := ontology.Files{}
	for _, f := range context {
		files[ContextFilePath(f.Name)] = f.Text
	}
	return files
}

// ContextAfter is main's context as a round leaves it, sorted by name: its
// changes made, then its files over it. It says why the round can't be made
// so; its meaning is checkPlanContext's to judge.
func ContextAfter(main, round []ContextFile, changes []ontology.Proposal) ([]ContextFile, []Refusal) {
	files, errs := ontology.Rewrite(contextTexts(main), contextAsk(round, changes))
	if len(errs) > 0 {
		return nil, contextRefusals(errs, round)
	}
	out, err := ParseContextDir(files, ContextDir)
	if err != nil {
		subject, reason, _ := strings.Cut(err.Error(), ": ")
		return nil, []Refusal{{planContextPath(subject, round), reason}}
	}
	for i, f := range out {
		out[i].Path = planContextPath(f.Path, round)
	}
	return out, nil
}

// planContextPath is where the round wrote the file it leaves at p on main, or
// p for a file main has already.
func planContextPath(p string, round []ContextFile) string {
	name := strings.TrimSuffix(path.Base(p), ".md")
	if path.Dir(p) == ContextDir && slices.ContainsFunc(round, func(f ContextFile) bool { return f.Name == name }) {
		return PlanContextDir + "/" + path.Base(p)
	}
	return p
}

func contextRefusals(errs ontology.Errors, round []ContextFile) []Refusal {
	out := make([]Refusal, len(errs))
	for i, e := range errs {
		// Line 1 of a context file is the file as a whole.
		if e.Place.File != PlanChangesFile && e.Place.Line == 1 {
			e.Place.Line = 0
		}
		e.Place.File = planContextPath(e.Place.File, round)
		out[i] = Refusal{e.Place.String(), e.Text}
	}
	return out
}

// checkPlanContext checks the context a plan leaves, against the plan's
// Units: what the round changes and writes over main's.
func checkPlanContext(plan Plan, current CurrentModel, refuse func(string, string, ...any)) {
	if n := len(plan.Context); n > MaxPlanContextFiles {
		refuse(PlanContextDir+"/", "has %d files; a round writes at most %d, so keep the rest for a later round",
			n, MaxPlanContextFiles)
	}
	refuseAll := func(refusals []Refusal) {
		for _, r := range refusals {
			refuse(r.Subject, "%s", r.Reason)
		}
	}
	after, refusals := ContextAfter(current.Context, plan.Context, plan.ContextChanges)
	if len(refusals) > 0 {
		refuseAll(refusals)
		return
	}
	units := PlanContextUnits(plan, current)
	outcome := ontology.Plan(contextTexts(current.Context), units, contextAsk(plan.Context, plan.ContextChanges))
	checkVouched(outcome, after, current.Confirmed, refuse)
	if !current.NewPrompt {
		for _, name := range outcome.Stated {
			refuse(PlanChangesFile, "changes %s, which the person said themselves (standing: stated); only a round with "+
				"a new prompt may, so leave it as it is", name)
		}
	}
	names := make([]string, len(units))
	for i, u := range units {
		names[i] = u.Name
	}
	// Both find a wrong link. The engine tells it of a typed file, with the
	// line, and CheckContext of a note, whose words it knows.
	typed := map[string]bool{}
	for _, f := range after {
		typed[f.Path] = f.Typed
	}
	own := CheckContext(after, names)
	broken := slices.DeleteFunc(slices.Clone(outcome.Broken), func(e ontology.Error) bool {
		p := planContextPath(e.Place.File, plan.Context)
		return !typed[p] && slices.ContainsFunc(own, func(r Refusal) bool { return r.Subject == p })
	})
	refuseAll(contextRefusals(broken, plan.Context))
	refuseAll(slices.DeleteFunc(own, func(r Refusal) bool {
		return typed[r.Subject] && slices.ContainsFunc(broken, func(e ontology.Error) bool {
			return planContextPath(e.Place.File, plan.Context) == r.Subject
		})
	}))
}

// PlanContextUnits are the Units the context of a plan may name: the plan's,
// and those a merge took or takes away, whose code lives on in the one it went
// into.
func PlanContextUnits(plan Plan, current CurrentModel) []ontology.Unit {
	return contextUnits(plan.Objects, append(mergingAway(plan, current), formerUnits(current)...))
}

func contextUnits(objects []PlanObject, former []string) []ontology.Unit {
	var units []ontology.Unit
	for _, o := range objects {
		if o.Kind != KindUnit {
			continue
		}
		u := ontology.Unit{Name: o.Name}
		for _, used := range o.Uses {
			u.Uses = append(u.Uses, used.Unit)
		}
		units = append(units, u)
	}
	for _, name := range former {
		if !slices.ContainsFunc(units, func(u ontology.Unit) bool { return u.Name == name }) {
			units = append(units, ontology.Unit{Name: name})
		}
	}
	return units
}

// ContextWhys are the changes a round says, one line each with its why, for
// the commit that makes them: the history of the context is Git's.
func ContextWhys(changes []ontology.Proposal) string {
	var b strings.Builder
	for _, p := range changes {
		fmt.Fprintf(&b, "- %s: %s\n", p, p.Why)
	}
	return b.String()
}
