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
	"maps"
	"slices"
	"strings"
	"testing"
)

func gameNeed() TemplateNeed {
	return TemplateNeed{
		Template: TemplateWanted{Name: "godot-web", For: "game", What: "A 2D game.",
			Over: map[string]string{"react-vite": "It has no game loop."}},
		Parts: []Part{{Name: "game", Type: TypeStaticSite, Framework: "godot-web"}},
	}
}

func TestCheckTemplateNeed814(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		edit func(*TemplateNeed)
		want string
	}{
		"a need": {func(*TemplateNeed) {}, ""},
		"no DNS label": {func(n *TemplateNeed) { n.Template.Name, n.Parts[0].Framework = "Godot", "Godot" },
			"is not a DNS label"},
		"no room for its repository": {func(n *TemplateNeed) {
			n.Template.Name = strings.Repeat("g", 60)
			n.Parts[0].Framework = n.Template.Name
		}, "at most 54 characters"},
		"nothing said":         {func(n *TemplateNeed) { n.Template.What = " " }, "template.what is empty"},
		"too much said":        {func(n *TemplateNeed) { n.Template.What = strings.Repeat("w", 2001) }, "at most 2000 fit"},
		"installed":            {func(n *TemplateNeed) { n.Template.Name = "react-vite" }, "Framework react-vite is installed"},
		"no part":              {func(n *TemplateNeed) { n.Template.For = "shop" }, `names "shop", which is no part`},
		"another framework":    {func(n *TemplateNeed) { n.Parts[0].Framework = "react-vite" }, `has framework "react-vite"`},
		"one that fits":        {func(n *TemplateNeed) { n.Template.Over = nil }, "Framework react-vite is installed for a static-site"},
		"one that isn't there": {func(n *TemplateNeed) { n.Template.Over["svelte"] = "No." }, "names svelte, which is no installed"},
	} {
		need := gameNeed()
		tt.edit(&need)
		got := strings.Join(CheckTemplateNeed(need, partsInstalled()), "\n")
		if (got == "") != (tt.want == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s: %q, want %q", name, got, tt.want)
		}
	}
}

// TestNeedsTemplateFile814: the file a planner is shown is one the operator
// takes, and it never stands alone.
func TestNeedsTemplateFile814(t *testing.T) {
	t.Parallel()
	_, text, _ := strings.Cut(needsTemplateText, "```yaml\n")
	text, _, _ = strings.Cut(text, "```")
	files := map[string]string{PlanNeedsTemplateFile: text, PlanNeedsInputFile: "No Framework for a game.\n", PlanChoicesFile: "- A game.\n"}
	plan, err := ParsePlan(files)
	if err != nil || plan.NeedsTemplate == nil {
		t.Fatalf("ParsePlan() = %+v, %v", plan, err)
	}
	if wrong := CheckTemplateNeed(*plan.NeedsTemplate, partsInstalled()); len(wrong) > 0 {
		t.Error(wrong)
	}
	for name, edit := range map[string]func(){
		"no needs-input.md": func() { delete(files, PlanNeedsInputFile) },
		"an unknown key":    func() { files[PlanNeedsTemplateFile] = "template: {title: x}\n" },
		"an empty file":     func() { files[PlanNeedsTemplateFile] = "" },
		"no parts":          func() { files[PlanNeedsTemplateFile] = "template: {name: x}\n" },
	} {
		edit()
		if _, err := ParsePlan(files); err == nil || !strings.Contains(err.Error(), PlanNeedsTemplateFile) {
			t.Errorf("%s: %v", name, err)
		}
		files[PlanNeedsInputFile] = "No Framework for a game.\n"
	}
	for drafts, want := range map[bool]bool{true: true, false: false} {
		ws := workspaceFiles(t, ProblemWorkspace{TemplateDrafts: drafts})
		if strings.Contains(ws[ProblemFile], PlanNeedsTemplateFile) != want {
			t.Errorf("drafts %t: %s is told the wrong thing", drafts, ProblemFile)
		}
	}
}

func TestNextDraftStep814(t *testing.T) {
	t.Parallel()
	ok := func(s PassStep) DraftStepDone { return DraftStepDone{Step: s} }
	no := func(s PassStep) DraftStepDone { return DraftStepDone{Step: s, Failed: true} }
	for name, tt := range map[string]struct {
		done   []DraftStepDone
		next   PassStep
		proven bool
	}{
		"nothing yet":           {nil, "draft-1", false},
		"a draft is proven":     {[]DraftStepDone{ok("draft-1")}, "prove-1", false},
		"a proof that holds":    {[]DraftStepDone{ok("draft-1"), ok("prove-1")}, "", true},
		"a proof that doesn't":  {[]DraftStepDone{ok("draft-1"), no("prove-1")}, "draft-2", false},
		"a refused draft":       {[]DraftStepDone{no("draft-1")}, "draft-2", false},
		"the last try":          {[]DraftStepDone{ok("draft-3")}, "prove-3", false},
		"the last try's proof":  {[]DraftStepDone{ok("draft-3"), no("prove-3")}, "", false},
		"the last try, refused": {[]DraftStepDone{no("draft-3")}, "", false},
	} {
		if next, proven := NextDraftStep(tt.done); next != tt.next || proven != tt.proven {
			t.Errorf("%s: %q, %t", name, next, proven)
		}
	}
	for _, s := range []PassStep{"draft-0", "draft-4", "draft-10", "draft-", "prove-1x", "close", ""} {
		if s.Drafts() || s.Proves() || s.Try() != 0 {
			t.Errorf("%q counts as a step of a draft", s)
		}
	}
}

// TestDrafterGuide814: every CI system has its own workflow in the guide, and
// only that one.
func TestDrafterGuide814(t *testing.T) {
	t.Parallel()
	for _, ci := range slices.Sorted(maps.Keys(ciSystems)) {
		guide, err := DrafterGuide(ci)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(guide, ".thopus/ci/") != 1 || !strings.Contains(guide, ".thopus/ci/"+ci+"/") {
			t.Errorf("%s: the guide has the wrong workflow", ci)
		}
	}
	if _, err := DrafterGuide("jenkins"); err == nil {
		t.Error("a CI system the guide doesn't know")
	}
}

// A person reads where a shared template is from before a yes (#816).
func TestTemplateNeedsYou816(t *testing.T) {
	t.Parallel()
	w := WaitingTemplate{Part: "game", Framework: "godot-web", Digest: "sha256:1", List: "https://git.example/" + strings.Repeat("l", 2000)}
	if q := TemplateNeedsYou(w).Question; !strings.Contains(q, "An agent drafted it") {
		t.Errorf("a draft asks %q", q)
	}
	w.Listed = "browser-game@v1.2.0"
	n := TemplateNeedsYou(w)
	for _, want := range []string{"browser-game@v1.2.0", "https://git.example/", "nobody of this project wrote it"} {
		if !strings.Contains(n.Question, want) {
			t.Errorf("the question %q lacks %q", n.Question, want)
		}
	}
	if strings.Contains(n.Question, "drafted") || len(n.Question) > 1000 {
		t.Errorf("the question is %q", n.Question)
	}
}
