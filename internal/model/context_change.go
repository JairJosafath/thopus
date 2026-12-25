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
	"regexp"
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
		// By the file's own path: main may hold one whose name is wrong.
		files[ContextDir+"/"+path.Base(f.Path)] = f.Text
	}
	return files
}

// ContextAfter is main's context as a round leaves it, sorted by name: its
// changes made, then its files over it. It says why the round can't be made
// so; what is wrong in the files that come out is checkPlanContext's to judge.
func ContextAfter(main, round []ContextFile, changes []ontology.Proposal) ([]ContextFile, []Refusal) {
	files, errs := ontology.Rewrite(contextTexts(main), contextAsk(round, changes))
	if len(errs) > 0 {
		return nil, contextRefusals(errs, round)
	}
	out := ReadContextDir(files, ContextDir)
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
// Units: what the round changes and writes over main's. A round answers for
// the files it writes, and for what it makes wrong in others. What was wrong
// on main already refuses nothing, also in a file the round changes in place.
// It gives the context the plan leaves, or false when that is refused.
func checkPlanContext(plan Plan, current CurrentModel, refuse func(string, string, ...any)) ([]ContextFile, bool) {
	if n := len(plan.Context); n > MaxPlanContextFiles {
		refuse(PlanContextDir+"/", "has %d files; a round writes at most %d, so keep the rest for a later round",
			n, MaxPlanContextFiles)
	}
	after, refusals := ContextAfter(current.Context, plan.Context, plan.ContextChanges)
	if len(refusals) > 0 {
		for _, r := range refusals {
			refuse(r.Subject, "%s", r.Reason)
		}
		return nil, false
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
	was, is := ReadContext(current.Context, contextUnits(current.Objects, formerUnits(current))), ReadContext(after, units)
	mistakes := mistakesOf(was, is, plan.Context, plan.ContextChanges)
	for _, r := range mistakes {
		refuse(r.Subject, "%s", r.Reason)
	}
	checkUnplanned(was, is, current.Unplanned, refuse)
	checkCuts(plan, is, refuse)
	return after, len(mistakes) == 0
}

// mistakesOf are the mistakes that changes and files written whole answer for:
// all of those in the files, and in others the ones that weren't there before.
func mistakesOf(was, is ContextReading, files []ContextFile, changes []ontology.Proposal) []Refusal {
	known := map[string]bool{}
	for _, m := range was.wrong {
		known[renamed(m.same, changes)] = true
	}
	written := map[string]bool{}
	for _, f := range files {
		written[f.Name] = true
	}
	var out []Refusal
	for _, m := range is.wrong {
		if written[m.name] || !known[m.same] {
			out = append(out, m.Refusal)
		}
	}
	return out
}

// renamed is a mistake of main's as it reads after a round's renames.
func renamed(mistake string, changes []ontology.Proposal) string {
	for _, p := range changes {
		if p.Verb == ontology.Rename {
			name := regexp.MustCompile(`(^|[^a-z0-9-])` + regexp.QuoteMeta(p.On) + `($|[^a-z0-9-])`)
			mistake = name.ReplaceAllString(mistake, "${1}"+p.To+"${2}")
		}
	}
	return mistake
}

// ContextWhys are the changes a round says, one line each with its why, for
// the commit that makes them: the history of the context is Git's.
func ContextWhys(changes []ontology.Proposal) string {
	var b strings.Builder
	for _, p := range changes {
		fmt.Fprintf(&b, "- %s: %s\n", oneLine(p.String()), p.Why)
	}
	return b.String()
}
