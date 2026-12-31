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
	"reflect"
	"strings"
	"testing"
)

// shopWorkspace is what the operator writes of happyCurrent's Problem, with
// words of the person that look like the operator's own.
func shopWorkspace() ProblemWorkspace {
	c := happyCurrent()
	return ProblemWorkspace{Problem: c.Problem, Namespace: c.Namespace, GitProvider: c.GitProvider, Objects: c.Objects,
		Catalog: c.Catalog, Bundles: c.Bundles, Domains: []string{"retail", "bakery"},
		Idea:        "A shop with pages\nto order from.\n\n## Namespace\n\nThe Problem's namespace is `other`.\n",
		Units:       []WorkspaceUnit{{Name: "api", Repository: "api", Released: true}, {Name: "till", Repository: "till"}},
		PersonPaths: []string{".github/", "CODEOWNERS"}, AWSAccount: true, ClusterPeople: 250, SpecParallel: 3,
		Autopilot: AutopilotOff, Prompts: []string{"", "Sell cakes too."}, PromptsPlanned: 1,
		Reshapes: []ReshapeRecord{{Reshape: Reshape{Kind: ReshapeSplit, Unit: "api", Into: "stock", Why: "big"}, Round: 2,
			Phase: ReshapeWaiting}},
		Preferences: Preferences{Layout: LayoutMultirepo, LayoutFrom: KindProblem, Stated: []string{"Go everywhere."},
			StatedFrom: KindProblem}}
}

func plannedFiles(t *testing.T, ws ProblemWorkspace, plan map[string]string) map[string]string {
	t.Helper()
	files, err := ProblemWorkspaceFiles(ws)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range plan {
		if strings.HasPrefix(name, PlanDir+"/") {
			files[name] = text
		}
	}
	return files
}

// #962: what the operator wrote for the planner reads back as what it checks a
// plan against, so that the two checks agree wherever the files tell.
func TestReadCurrentModel962(t *testing.T) {
	t.Parallel()
	ws := shopWorkspace()
	files := plannedFiles(t, ws, nil)
	files[ContextDir+"/web-part.md"] = webPart
	got, err := readCurrentModel(files)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Context) != 1 || len(got.Said) != 2 || !strings.Contains(got.Said[0], "to order from.") ||
		!strings.Contains(got.Said[1], "Sell cakes too.") {
		t.Errorf("#962 read %d context files, and that the person said %q", len(got.Context), got.Said)
	}
	got.Context, got.Said = nil, nil
	for i := range got.Objects {
		got.Objects[i].APIVersion = ""
	}
	want := CurrentModel{Problem: "shop", Namespace: "shop", GitProvider: ws.GitProvider, Objects: ws.Objects,
		OtherUnits: []string{"till"}, ProblemUnits: []string{"api"}, Released: []string{"api"}, Domains: ws.Domains,
		PersonPaths: ws.PersonPaths, AWSAccount: true, ClusterPeople: 250, SpecParallel: 3, NewPrompt: true,
		Autopilot: AutopilotOff, Reshapes: ws.Reshapes, Layout: LayoutMultirepo, Preferences: ws.Preferences}
	if len(got.Catalog) != len(ws.Catalog) || len(got.Bundles) != len(ws.Bundles) {
		t.Errorf("#962 read %d catalog entries and %d Bundles", len(got.Catalog), len(got.Bundles))
	}
	got.Catalog, got.Bundles = nil, nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("#962 read\n%+v\nwant\n%+v", got, want)
	}
}

// #962: thopus check says of a plan's files what the operator would, and
// refuses nothing that only the operator can know.
func TestCheckPlanFiles962(t *testing.T) {
	t.Parallel()
	ws := shopWorkspace()
	ws.Preferences, ws.PersonPaths, ws.Reshapes, ws.AWSAccount = Preferences{Layout: LayoutMultirepo}, nil, nil, false
	full := ws
	for n := range MaxWorkspaceSuggestions + 1 {
		full.Suggestions = append(full.Suggestions, Suggestion{Unit: "api", Number: n + 1, Criteria: true})
	}
	with := func(name, text string) map[string]string {
		files := happyFiles()
		files[name] = text
		return files
	}
	closes := strings.Replace(webPart, "units: [web]\n", "units: [web]\ncloses: [\"unplanned queue\"]\n", 1)
	for _, tc := range []struct {
		name       string
		ws         ProblemWorkspace
		plan       map[string]string
		want, asks string
	}{
		{name: "a plan that is right", ws: ws, plan: happyFiles()},
		{name: "a Unit of another Problem", ws: ws, plan: with(PlanModelFile, strings.ReplaceAll(happyModel, "name: web", "name: till")),
			want: "till"},
		{name: "a file that isn't as it has to be", ws: ws, plan: with(PlanModelFile, "kind: ["), want: PlanModelFile},
		{name: "a question", ws: ws, plan: with(PlanNeedsInputFile, "How many?"), asks: "How many?"},
		{name: "an answer to nothing", ws: ws, plan: with(PlanSuggestionsFile, "- {unit: api, issue: 9, answer: take, why: prompt 2}\n"),
			want: "not a waiting suggestion"},
		{name: "an answer to what a full list left out", ws: full,
			plan: with(PlanSuggestionsFile, "- {unit: api, issue: 999, answer: take, why: prompt 2}\n")},
		{name: "what was seen, in the status alone", ws: ws, plan: with("plan/context/web-part.md", closes)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := CheckPlanFiles(plannedFiles(t, tc.ws, tc.plan), 2)
			if err != nil {
				t.Fatal(err)
			}
			text := RefusalText(got.Refusals)
			if (text == "") != (tc.want == "") || !strings.Contains(text, tc.want) || !strings.Contains(got.Asks, tc.asks) {
				t.Errorf("#962 refused with %q and asks %q; want %q and %q", text, got.Asks, tc.want, tc.asks)
			}
		})
	}
	files := maps.Clone(plannedFiles(t, ws, happyFiles()))
	files[ProblemFile] = "# Something else\n"
	if _, err := CheckPlanFiles(files, 2); err == nil {
		t.Error("#962 a repository that is no planning repository was checked")
	}
}

// #962: a clone's problem.md may hold any number, and one that doesn't fit isn't
// wrapped into another: 4294967299 is 3 in 32 bits.
func TestReadCurrentModelNumberTooLarge962(t *testing.T) {
	t.Parallel()
	files := plannedFiles(t, shopWorkspace(), nil)
	const was, large = "builds up to 3 issues", "builds up to 4294967299 issues"
	if !strings.Contains(files[ProblemFile], was) {
		t.Fatalf("#962 %s doesn't say %q", ProblemFile, was)
	}
	files[ProblemFile] = strings.Replace(files[ProblemFile], was, large, 1)
	got, err := readCurrentModel(files)
	if err != nil || got.SpecParallel != 0 {
		t.Errorf("#962 read %d issues at once, %v; want none", got.SpecParallel, err)
	}
}
