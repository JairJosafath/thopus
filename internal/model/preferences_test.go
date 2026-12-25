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
	"reflect"
	"strings"
	"testing"
	"time"
)

// shopGit is the GitProvider of happyCurrent's Units.
var shopGit = happyCurrent().GitProvider

func TestLayoutDefaultsToMonorepo504(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ problem, project, want string }{
		{"", "", LayoutMonorepo},
		{"", LayoutMultirepo, LayoutMultirepo},
		{LayoutMonorepo, LayoutMultirepo, LayoutMonorepo},
		{LayoutMultirepo, "", LayoutMultirepo},
	} {
		if got := Layout(tc.problem, tc.project); got != tc.want {
			t.Errorf("Layout(%q, %q) = %q, want %q", tc.problem, tc.project, got, tc.want)
		}
	}
	stated, from := StatedPreferences(nil, []string{"Go."})
	if !reflect.DeepEqual(stated, []string{"Go."}) || from != "Project" {
		t.Errorf("the Project's preferences are the default: %v from %q", stated, from)
	}
	stated, from = StatedPreferences([]string{"Rust."}, []string{"Go."})
	if !reflect.DeepEqual(stated, []string{"Rust."}) || from != "Problem" {
		t.Errorf("the Problem's preferences win: %v from %q", stated, from)
	}
}

// unitDoc is a plan's Unit on go-service, with extra lines under spec.
func unitDoc(name, extra string) string {
	return "---\napiVersion: factory.thopus.io/v1beta1\nkind: Unit\nmetadata:\n  name: " + name +
		"\nspec:\n  type: service\n  gitProviderRef: {name: " + shopGit + "}\n  frameworkRef: {name: go-service}\n" + extra
}

func placesOf(plan Plan) map[string]*PlanPlace {
	out := map[string]*PlanPlace{}
	for _, o := range plan.Objects {
		out[o.Name] = o.Place
	}
	return out
}

func TestLayOutPlacesNewUnits504(t *testing.T) {
	t.Parallel()
	current := happyCurrent()
	current.Objects = append(current.Objects, PlanObject{Kind: KindUnit, Name: "orders", Problem: "shop",
		Type: TypeService, GitProvider: shopGit, Framework: "go-service", Standard: "go-standard",
		Place: &PlanPlace{Repository: "shop-core", Path: "orders"}})
	files := map[string]string{PlanChoicesFile: "- More\n", "plan/context/web-part.md": strings.NewReplacer(
		"[unit web]", "[unit web, unit stock, unit lone]", "units: [web]", "units: [web, stock, lone]").Replace(webPart), PlanModelFile: happyModel +
		unitDoc("orders", "  standardRef: {name: go-standard}\n") +
		unitDoc("stock", "  standardRef: {name: go-standard}\n") +
		unitDoc("lone", "")}
	plan, err := ParsePlan(files)
	if err != nil {
		t.Fatal(err)
	}

	monorepo := placesOf(LayOut(plan, current))
	for name, want := range map[string]*PlanPlace{
		"api":    nil, // an existing Unit keeps its place
		"orders": nil, // as the plan writes it: the namespace's stands
		"stock":  {Repository: "shop-core", Path: "stock"},
		"web":    {Repository: "shop", Path: "web"},
		// another stack than web's, which took shop first
		"lone": {Repository: "shop-lone", Path: "lone"},
	} {
		if got := monorepo[name]; !reflect.DeepEqual(got, want) {
			t.Errorf("monorepo: %s at %+v, want %+v", name, got, want)
		}
	}
	if refusals := CheckPlan(LayOut(plan, current), current); len(refusals) > 0 {
		t.Errorf("a laid-out plan is refused: %v", refusals)
	}

	current.Layout = LayoutMultirepo
	for name, got := range placesOf(LayOut(plan, current)) {
		if name != "orders" && got != nil {
			t.Errorf("multirepo: %s at %+v, want a repository of its own", name, got)
		}
	}

	By := func(problem string, objects ...PlanObject) map[string]*PlanPlace {
		c := happyCurrent()
		c.Problem, c.Objects = problem, objects
		p, err := ParsePlan(map[string]string{PlanChoicesFile: "- One\n", PlanModelFile: unitDoc("api", "")})
		if err != nil {
			t.Fatal(err)
		}
		return placesOf(LayOut(p, c))
	}
	if got := By("problem-x")["api"]; got.Repository != "units-problem-x" {
		t.Errorf("a repository named problem-* is a Problem's own: %+v", got)
	}
	if got := By("api")["api"]; got.Repository != "api" || got.Path != "api" {
		t.Errorf("a Unit named after its Problem goes in its folder: %+v", got)
	}
}

func TestCheckPlanRefusesPlacesThatBreakTheLayout504(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, layout, place, want string
	}{
		{"monorepo root", "", "  place: {repository: web, path: \"\"}\n",
			"Unit/web: place puts it at the root of repository web; the Problem's layout is monorepo"},
		{"monorepo other repository of the stack", LayoutMonorepo, "  place: {repository: elsewhere, path: web}\n",
			"Unit/web: place puts it in repository elsewhere, but Unit site of the same stack is in shop"},
		{"multirepo folder", LayoutMultirepo, "  place: {repository: shop, path: web}\n",
			"Unit/web: place puts it in folder web of repository shop; the Problem's layout is multirepo"},
		{"multirepo own root", LayoutMultirepo, "  place: {repository: web, path: \"\"}\n", ""},
		{"monorepo folder", LayoutMonorepo, "  place: {repository: shop, path: web}\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			current := happyCurrent()
			current.Layout = tc.layout
			current.Objects = append(current.Objects, PlanObject{Kind: KindUnit, Name: "site", Problem: "shop",
				Type: TypeStaticSite, GitProvider: shopGit, Framework: "react-site", Standard: "web-standard",
				Place: &PlanPlace{Repository: "shop", Path: "site"}})
			files := happyFiles()
			files[PlanModelFile] = strings.Replace(happyModel, "  uses:\n", tc.place+"  uses:\n", 1) +
				"---\napiVersion: factory.thopus.io/v1beta1\nkind: Unit\nmetadata:\n  name: site\nspec:\n" +
				"  type: static-site\n  gitProviderRef: {name: " + shopGit + "}\n  frameworkRef: {name: react-site}\n" +
				"  standardRef: {name: web-standard}\n"
			plan, err := ParsePlan(files)
			if err != nil {
				t.Fatal(err)
			}
			got := RefusalText(CheckPlan(plan, current))
			if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
				t.Errorf("refusals:\n%s\nwant %q", got, tc.want)
			}
		})
	}
}

func TestParsePlanPreferences504(t *testing.T) {
	t.Parallel()
	files := happyFiles()
	files[PlanPreferencesFile] = `propose:
  - name: small-changes
    sentence: "Keep pull
      requests small."
    evidence: Prompt 2 split a change.
answers:
  - name: test-first
    answer: yes
    why: Prompt 3 says yes.
  - name: no-docs
    answer: no
    why: Prompt 3 says no.
`
	plan, err := ParsePlan(files)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Preference{{Name: "small-changes", Sentence: "Keep pull requests small.",
		Evidence: "Prompt 2 split a change."}}; !reflect.DeepEqual(plan.Proposals, want) {
		t.Errorf("proposals %+v, want %+v", plan.Proposals, want)
	}
	if want := []PreferenceAnswer{{Name: "test-first", Yes: true, Why: "Prompt 3 says yes."},
		{Name: "no-docs", Why: "Prompt 3 says no."}}; !reflect.DeepEqual(plan.PreferenceAnswers, want) {
		t.Errorf("answers %+v, want %+v", plan.PreferenceAnswers, want)
	}
	for body, want := range map[string]string{
		"answers:\n  - {name: a, answer: maybe, why: x}\n": `answers: "a" has answer "maybe"; write yes or no`,
		"proposals: []\n": "field proposals not found",
	} {
		files[PlanPreferencesFile] = body
		if _, err := ParsePlan(files); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want %q", body, err, want)
		}
	}
}

func TestCheckPlanPreferences504(t *testing.T) {
	t.Parallel()
	waiting := Preference{Name: "small-changes", Sentence: "Keep pull requests small.", Evidence: "Prompt 2."}
	refused := Preference{Name: "no-docs", Sentence: "Skip the docs.", Evidence: "Prompt 1 dropped the docs issue."}
	learned := Preference{Name: "test-first", Sentence: "Write the test first.", Evidence: "Prompt 1."}
	for _, tc := range []struct {
		name      string
		file      string
		newPrompt bool
		want      []string
	}{
		{name: "a new proposal", file: "propose:\n  - {name: go, sentence: Go for services., evidence: Prompt 3.}\n"},
		{name: "a yes in a round with a new prompt", newPrompt: true,
			file: "answers:\n  - {name: small-changes, answer: yes, why: Prompt 3 says yes.}\n"},
		{name: "a yes in a round with no new prompt",
			file: "answers:\n  - {name: small-changes, answer: yes, why: Prompt 3 says yes.}\n",
			want: []string{"small-changes: is answered in a round with no new prompt"}},
		{name: "an answer to no waiting proposal", newPrompt: true,
			file: "answers:\n  - {name: go, answer: yes, why: x}\n  - {name: go, answer: no}\n",
			want: []string{"go: is not a proposal waiting for the person", "go: is answered twice",
				"go: has no why"}},
		{name: "a proposal on refused evidence",
			file: "propose:\n  - {name: lean-docs, sentence: Keep docs short., evidence: prompt 1 dropped the docs  issue.}\n",
			want: []string{"lean-docs: rests on the evidence the person refused no-docs on"}},
		{name: "a proposal that says what is stated, learned or waiting", file: "propose:\n" +
			"  - {name: a, sentence: python for services., evidence: x}\n" +
			"  - {name: b, sentence: Write the test first., evidence: x}\n" +
			"  - {name: test-first, sentence: Keep pull requests small., evidence: y}\n",
			want: []string{"a: is a preference the person stated already",
				"b: says what a learned or waiting preference says", "test-first: is the name of a learned preference"}},
		{name: "too many and malformed", file: "propose:\n" +
			"  - {name: A_b, sentence: x, evidence: y}\n  - {name: c, evidence: y}\n" +
			"  - {name: d, sentence: x2}\n  - {name: e, sentence: x3, evidence: y3}\n",
			want: []string{"proposes 4 preferences; a round proposes at most 3", `A_b: proposal name "A_b"`,
				"c: has no sentence", "d: has no evidence"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := happyFiles()
			files[PlanPreferencesFile] = tc.file
			plan, err := ParsePlan(files)
			if err != nil {
				t.Fatal(err)
			}
			current := happyCurrent()
			current.NewPrompt = tc.newPrompt
			current.Preferences = Preferences{Stated: []string{"Python for services."},
				Learned: []Preference{learned}, Waiting: []Preference{waiting}, Refused: []Preference{refused}}
			got := RefusalText(CheckPlan(plan, current))
			if len(tc.want) == 0 && got != "" {
				t.Errorf("refused:\n%s", got)
			}
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("refusals:\n%s\nwant %q", got, want)
				}
			}
		})
	}
}

func TestApplyPreferencesLearnsOnlyAYes504(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	a := Preference{Name: "a", Sentence: "A.", Evidence: "1."}
	b := Preference{Name: "b", Sentence: "B.", Evidence: "2."}
	c := Preference{Name: "c", Sentence: "C.", Evidence: "3."}
	prefs := Preferences{Waiting: []Preference{a, b, c}}
	plan := Plan{PreferenceAnswers: []PreferenceAnswer{{Name: "a", Yes: true}, {Name: "b"}},
		Proposals: []Preference{{Name: "d", Sentence: "D.", Evidence: "4."}}}
	got := ApplyPreferences(prefs, plan, 3, now)
	if !reflect.DeepEqual(got.Learned, []Preference{a}) || !reflect.DeepEqual(got.Refused, []Preference{b}) {
		t.Errorf("learned %+v, refused %+v", got.Learned, got.Refused)
	}
	if want := []Preference{c, {Name: "d", Sentence: "D.", Evidence: "4.", Round: 3, Since: now}}; !reflect.DeepEqual(got.Waiting, want) {
		t.Errorf("waiting %+v, want %+v", got.Waiting, want)
	}
	n := PreferenceNeedsYou(got.Waiting[1])
	if n.Kind != AttentionPreference || n.Name != "d" || n.Why != "4." || !n.Since.Equal(now) ||
		!strings.Contains(n.Question, `"D."`) {
		t.Errorf("needs you = %+v", n)
	}
	many := Preferences{}
	for i := range MaxRefusedPreferences {
		many.Refused = append(many.Refused, Preference{Name: string(rune('a' + i%26))})
	}
	many.Waiting = []Preference{{Name: "last"}}
	got = ApplyPreferences(many, Plan{PreferenceAnswers: []PreferenceAnswer{{Name: "last"}}}, 4, now)
	if len(got.Refused) != MaxRefusedPreferences || got.Refused[len(got.Refused)-1].Name != "last" {
		t.Errorf("the newest %d refused are kept: %d, last %+v", MaxRefusedPreferences, len(got.Refused),
			got.Refused[len(got.Refused)-1])
	}
}

func TestWorkspaceGivesThePlannerItsPreferences504(t *testing.T) {
	t.Parallel()
	ws := ProblemWorkspace{Problem: "shop", Idea: "A shop.", GitProvider: shopGit,
		Preferences: Preferences{Layout: LayoutMultirepo, LayoutFrom: "Problem", Stated: []string{"Go."},
			StatedFrom: "Project", Waiting: []Preference{{Name: "small", Sentence: "Small PRs.", Evidence: "x", Round: 2}}},
		Objects: []PlanObject{{Kind: KindUnit, Name: "api", Problem: "shop", Type: TypeService, GitProvider: shopGit,
			Framework: "go-service", Place: &PlanPlace{Repository: "shop", Path: "api"}}}}
	files, err := ProblemWorkspaceFiles(ws)
	if err != nil {
		t.Fatal(err)
	}
	prefs := files[WorkspacePreferencesFile]
	for _, want := range []string{"layout: multirepo\n", "layoutFrom: Problem\n", "stated:\n    - Go.\n",
		"statedFrom: Project\n", "waiting:\n    - name: small\n      sentence: Small PRs.\n      evidence: x\n      round: 2\n"} {
		if !strings.Contains(prefs, want) {
			t.Errorf("%s lacks %q:\n%s", WorkspacePreferencesFile, want, prefs)
		}
	}
	if !strings.Contains(files[ProblemFile], "The layout is **multirepo**") {
		t.Errorf("problem.md doesn't say the layout:\n%s", files[ProblemFile])
	}
	if !strings.Contains(files[WorkspaceModelFile], "place:\n        repository: shop\n        path: api\n") {
		t.Errorf("model.yaml doesn't show the Unit's place:\n%s", files[WorkspaceModelFile])
	}
	empty, err := ProblemWorkspaceFiles(ProblemWorkspace{Problem: "shop"})
	if err != nil {
		t.Fatal(err)
	}
	if got := empty[WorkspacePreferencesFile]; got != "layout: monorepo\nlayoutFrom: default\n" {
		t.Errorf("no preferences: %q", got)
	}
}
