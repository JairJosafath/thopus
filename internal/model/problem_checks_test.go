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
	"strings"
	"testing"
)

// withChecks is happyFiles with checks set on a Unit of model.yaml;
// api exists in happyCurrent, web is new.
func withChecks(t *testing.T, unit, checks string, onBundle ...bool) Plan {
	t.Helper()
	files := happyFiles()
	if checks != "" {
		anchor := "  frameworkRef: {name: go-service}\n"
		if unit == "web" {
			anchor = "  standardRef: {name: web-standard}\n"
		}
		files[PlanModelFile] = strings.Replace(files[PlanModelFile], anchor, anchor+"  checks: "+checks+"\n", 1)
	}
	if len(onBundle) > 0 && onBundle[0] {
		files[PlanModelFile] = webOnBundle(files[PlanModelFile])
	}
	plan, err := ParsePlan(files)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func planUnit(plan Plan, name string) PlanObject {
	o, _ := findObject(plan.Objects, Ref{KindUnit, name})
	return o
}

func TestParsePlanChecks(t *testing.T) {
	t.Parallel()
	plan := withChecks(t, "api", "BeforeRelease")
	if got := planUnit(plan, "api").Checks; got != ChecksBeforeRelease {
		t.Errorf("api's checks = %q, want %q", got, ChecksBeforeRelease)
	}
	if got := planUnit(plan, "web").Checks; got != "" {
		t.Errorf("web's checks = %q, want it empty: model.yaml leaves it out", got)
	}
}

func TestCheckPlanChecks(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		unit      string
		checks    string // "" leaves checks out
		before    string // api's spec.checks in the namespace
		notMine   bool   // the Problem didn't make api
		newPrompt bool
		changed   bool     // api is among PlanDiff's changed
		refused   []string // what each refusal says, in order
	}{
		{name: "left out"},
		{name: "left out keeps a hand-set value", before: ChecksBeforeRelease},
		{name: "left out on a Unit the Problem didn't make", before: ChecksBeforeRelease, notMine: true},
		{name: "a new prompt sets an existing one", unit: "api", checks: "BeforeRelease", newPrompt: true,
			changed: true},
		{name: "a new prompt sets it back", unit: "api", checks: "EveryChange", before: ChecksBeforeRelease,
			newPrompt: true, changed: true},
		{name: "unchanged needs no prompt", unit: "api", checks: "BeforeRelease", before: ChecksBeforeRelease},
		{name: "EveryChange is the unset default", unit: "api", checks: "EveryChange"},
		{name: "a new Unit's", unit: "web", checks: "BeforeRelease", newPrompt: true},
		{name: "a new Unit's default needs no prompt", unit: "web", checks: "EveryChange"},
		{name: "no new prompt", unit: "api", checks: "BeforeRelease", changed: true,
			refused: []string{"sets checks: BeforeRelease in a round with no new prompt"}},
		{name: "a new Unit's, no new prompt", unit: "web", checks: "BeforeRelease",
			refused: []string{"in a round with no new prompt"}},
		{name: "not the Problem's", unit: "api", checks: "BeforeRelease", notMine: true, newPrompt: true,
			changed: true, refused: []string{"the Problem didn't make this Unit"}},
		{name: "an invalid value", unit: "api", checks: "Nightly", newPrompt: true, changed: true,
			refused: []string{`checks is "Nightly"; write EveryChange or BeforeRelease`}},
		{name: "lowercase is invalid", unit: "web", checks: "beforeRelease", newPrompt: true,
			refused: []string{`checks is "beforeRelease"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			plan := withChecks(t, tc.unit, tc.checks)
			current := happyCurrent()
			current.Objects[0].Checks = tc.before
			current.NewPrompt = tc.newPrompt
			if !tc.notMine {
				current.ProblemUnits = []string{"api"}
			}
			_, changed := PlanDiff(plan, current)
			if got := len(changed) > 0; got != tc.changed {
				t.Errorf("changed = %v, want api changed %v", changed, tc.changed)
			}
			refusals := CheckPlan(plan, current)
			if len(refusals) != len(tc.refused) {
				t.Fatalf("refusals = %v, want %d saying %q", refusals, len(tc.refused), tc.refused)
			}
			for i, r := range refusals {
				subject := "Unit/" + tc.unit
				if r.Subject != subject || !strings.Contains(r.Reason, tc.refused[i]) {
					t.Errorf("refusal %d = %s, want one about %s saying %q", i, r, subject, tc.refused[i])
				}
			}
		})
	}
}

func TestChecksNotes(t *testing.T) {
	t.Parallel()
	catalog := happyCurrent().Catalog // web-standard can't run the full check only before a release
	for _, tc := range []struct {
		name   string
		unit   string
		checks string
		can    bool // web-standard has checksBeforeRelease
		bundle bool // web names the Bundle react-web (react-site, web-standard) instead of the sides
		want   string
	}{
		{name: "left out"},
		{name: "EveryChange", unit: "web", checks: "EveryChange"},
		{name: "the Standard can", unit: "web", checks: "BeforeRelease", can: true},
		{name: "the Standard can't", unit: "web", checks: "BeforeRelease",
			want: "web asks for checks BeforeRelease, but its Standard web-standard can't run the full check " +
				"only before a release, so its CI runs it on every change."},
		{name: "no Standard", unit: "api", checks: "BeforeRelease",
			want: "api asks for checks BeforeRelease, but has no Standard, so its CI runs no full check to move."},
		// #1622: a Unit on a Bundle has the Bundle's Standard.
		{name: "the Bundle's Standard can", unit: "web", checks: "BeforeRelease", can: true, bundle: true},
		{name: "the Bundle's Standard can't", unit: "web", checks: "BeforeRelease", bundle: true,
			want: "web asks for checks BeforeRelease, but its Standard web-standard can't run the full check " +
				"only before a release, so its CI runs it on every change."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			plan := withChecks(t, tc.unit, tc.checks, tc.bundle)
			entries := append([]CatalogEntry(nil), catalog...)
			for i := range entries {
				if entries[i].Name == "web-standard" {
					entries[i].ChecksBeforeRelease = tc.can
				}
			}
			got := strings.Join(ChecksNotes(plan, entries, happyCurrent().Bundles), " ")
			if got != tc.want {
				t.Errorf("ChecksNotes = %q, want %q", got, tc.want)
			}
			summary := AppliedRoundSummary(plan, entries, happyCurrent().Bundles)
			if want := strings.TrimSpace(RoundSummary(plan) + " " + tc.want); summary != want {
				t.Errorf("AppliedRoundSummary = %q, want %q", summary, want)
			}
		})
	}
}

// A long summary is clipped so the notes still fit the history.
func TestAppliedRoundSummaryKeepsTheNotes(t *testing.T) {
	t.Parallel()
	plan := withChecks(t, "web", "BeforeRelease")
	plan.Summary = strings.Repeat("The shop grows a lot. ", 100)
	got := AppliedRoundSummary(plan, happyCurrent().Catalog, nil)
	if len(got) > maxRoundSummary {
		t.Errorf("summary is %d bytes, more than %d", len(got), maxRoundSummary)
	}
	if !strings.HasSuffix(got, "so its CI runs it on every change.") {
		t.Errorf("summary drops the note: %q", got)
	}
}

// The planner reads each Unit's checks and each Standard's say in
// units.yaml and catalog.yaml; model.yaml leaves checks out, so a copy
// of it keeps a Unit's setting.
func TestProblemWorkspaceShowsChecks(t *testing.T) {
	t.Parallel()
	current := happyCurrent()
	current.Objects[0].Checks = ChecksBeforeRelease
	catalog := current.Catalog
	catalog[3].ChecksBeforeRelease = true // go-standard
	ws := ProblemWorkspace{Problem: "shop", Idea: "A shop.", Namespace: "shop", GitProvider: "gitea",
		Objects: current.Objects, Catalog: catalog,
		Units: []WorkspaceUnit{{Name: "api", Repository: "https://git/api", Checks: ChecksBeforeRelease},
			{Name: "web", Repository: "https://git/web"}}}
	files, err := ProblemWorkspaceFiles(ws)
	if err != nil {
		t.Fatal(err)
	}
	if model := files[WorkspaceModelFile]; strings.Contains(model, "checks") {
		t.Errorf("%s says checks:\n%s", WorkspaceModelFile, model)
	}
	units := files[WorkspaceUnitsFile]
	for _, want := range []string{"checks: BeforeRelease", "checks: EveryChange"} {
		if !strings.Contains(units, want) {
			t.Errorf("%s doesn't say %q:\n%s", WorkspaceUnitsFile, want, units)
		}
	}
	if cat := files[WorkspaceCatalogFile]; strings.Count(cat, "checksBeforeRelease: true") != 1 {
		t.Errorf("%s doesn't say go-standard alone has checksBeforeRelease:\n%s", WorkspaceCatalogFile, cat)
	}
}

func TestPlannerGuideNamesChecks(t *testing.T) {
	t.Parallel()
	for _, want := range []string{"checks: BeforeRelease", "checksBeforeRelease", "(`checks`)"} {
		if !strings.Contains(plannerGuideText, want) {
			t.Errorf("PLANNER.md doesn't say %q", want)
		}
	}
}
