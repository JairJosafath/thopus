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
	"strings"
	"testing"
)

// #962: an outside plan can't say what only a pass can: that a fact was
// checked, and so which licence something has, even where a caller hands over
// facts as confirmed.
func TestCheckOutsidePlan962(t *testing.T) {
	t.Parallel()
	asked, looked := modelledScores(), lookedUp(modelledScores())
	for _, tc := range []struct {
		name        string
		files, main map[string]string
		choices     string
		want        string
	}{
		{name: "what nobody checked, said so", files: asked},
		{name: "a fact it calls checked", files: looked, want: "nobody can say that of their own work"},
		{name: "a fact an earlier round had checked", main: looked, files: map[string]string{
			"scores-software": looked["scores-software"] + "It is enough.\n"}},
		{name: "a licence", files: asked, choices: "- Leaderkeep, under the MIT licence", want: "MIT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			plan, current := scoresPlan(t, "go-service", tc.files), scoresCurrent(tc.main)
			if tc.choices != "" {
				plan.Choices = []string{tc.choices}
			}
			current.Confirmed, current.InPasses = plan.Context, true
			got := reasons(CheckOutsidePlan(plan, current))
			if (got == "") != (tc.want == "") || !strings.Contains(got, tc.want) {
				t.Errorf("#962 refused with %q, want %q", got, tc.want)
			}
		})
	}
}

// #962: an outside round has no template drafted, and one whose plan asks
// whether software that exists will do builds nothing: both end by asking.
func TestOutsidePlan962(t *testing.T) {
	t.Parallel()
	needs := Plan{NeedsInput: "The scores need a Rust service.", NeedsTemplate: &TemplateNeed{Template: TemplateWanted{Name: "rust-service"}}}
	got := OutsidePlan(needs, scoresCurrent(nil), false, "")
	if got.NeedsTemplate != nil {
		t.Error("#962 a template would be drafted")
	}
	for _, want := range []string{"The scores need a Rust service.", "rust-service", "Install it"} {
		if !strings.Contains(got.NeedsInput, want) {
			t.Errorf("#962 asks %q without %q", got.NeedsInput, want)
		}
	}

	whole := scoresPlan(t, "go-service", modelledScores())
	small := maps.Clone(modelledScores())
	small["which-software"] = strings.Replace(small["which-software"], "whole: true\n", "", 1)
	for _, tc := range []struct {
		name    string
		plan    Plan
		planned bool
		before  string
		asks    bool
	}{
		{"a question about the whole", whole, false, "", true},
		{"after something was planned", whole, true, "", false},
		{"asked before", whole, false, WholeAsked, false},
		{"a question about a part", scoresPlan(t, "go-service", small), false, "", false},
	} {
		if got := OutsidePlan(tc.plan, scoresCurrent(nil), tc.planned, tc.before).NeedsInput; strings.HasPrefix(got, WholeAsked) != tc.asks {
			t.Errorf("#962 %s: asks %q", tc.name, got)
		}
	}
}

// #962: applying asks again. A plan with one outside run is applied only with a
// person's recorded approval of exactly its commit.
func TestPlanNotApproved962(t *testing.T) {
	t.Parallel()
	const sha = "0123456789abcdef"
	yes := PlanApproval{Require: ApprovalPerson, Commit: sha, ApprovedBy: "ada"}
	outside, mixed, inside := []string{HarnessExternal}, []string{HarnessExternal, "claude-code"}, []string{"claude-code", ""}
	for _, tc := range []struct {
		name      string
		harnesses []string
		commit    string
		approval  PlanApproval
		refused   bool
	}{
		{"approved", outside, sha, yes, false},
		{"no approval", outside, sha, PlanApproval{}, true},
		{"nobody approved yet", outside, sha, PlanApproval{Require: ApprovalPerson, Commit: sha}, true},
		{"another commit", outside, "fedcba9876543210", yes, true},
		{"the commit cut short", outside, sha[:7], yes, true},
		{"a reviewer's", outside, sha, PlanApproval{Require: ApprovalReviewer, Commit: sha, ApprovedBy: "ada"}, true},
		{"no commit at all", outside, "", PlanApproval{Require: ApprovalPerson, ApprovedBy: "ada"}, true},
		{"a try inside after one outside", mixed, sha, PlanApproval{}, true},
		{"planned inside", inside, sha, PlanApproval{}, false},
		{"no run recorded", nil, sha, PlanApproval{}, false},
	} {
		if got := PlanNotApproved(tc.harnesses, tc.commit, tc.approval); (got != "") != tc.refused {
			t.Errorf("#962 %s: refused %q, want refused %v", tc.name, got, tc.refused)
		}
	}
}

// #962: a planner outside loses what any outside agent does, and the passes.
func TestOutsidePlanLosses962(t *testing.T) {
	t.Parallel()
	all, others := OutsidePlanLosses(), OutsideLosses()
	if len(all) != len(others)+1 || all[len(all)-1].Reason != "NoPasses" {
		t.Errorf("#962 losses %+v", all)
	}
	if got, want := OutsidePlanLossLine(), strings.TrimSuffix(OutsideLossLine(), ".")+", NoPasses."; got != want {
		t.Errorf("#962 the line is %q, want %q", got, want)
	}
}

// taxedScores are files whose leftovers are a mark in each open question about
// the world and the operator's own question for the country.
func taxedScores() map[string]string {
	files := modelledScores()
	files["how-taxed"] = "---\nkind: Question\ncore: question\nname: how-taxed\nask: world\nfield: law\nwhere: the player's country\nabout: [score]\n" +
		"assume: not at all\notherwise: we add it\nunits: [scores]\n---\nIs a prize taxed?\n"
	return files
}

// #962: applying writes the operator's own files with the approved plan, the
// same at each try, so that a restart knows the plan again on main and never
// makes its changes twice.
func TestOutsidePlanFiles962(t *testing.T) {
	t.Parallel()
	plan := map[string]string{PlanSummaryFile: "One service.\n", PlanChoicesFile: "- One service\n",
		PlanModelFile: strings.TrimPrefix(unitDoc("scores", ""), "---\n")}
	for name, text := range taxedScores() {
		plan[choiceFile(name)] = text
	}
	parsed, err := ParsePlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	current := scoresCurrent(nil)
	files, merged := OutsidePlanFiles(plan, map[string]string{PlanSummaryFile: "An older round.\n"}, parsed, current)
	if merged {
		t.Fatal("#962 main holds another plan, and it counts as merged")
	}
	country := choiceFile(countryQuestion)
	if !strings.Contains(files[choiceFile("which-software")], notLookedUp) || !strings.Contains(files[choiceFile("how-taxed")], waitsLookedUp) ||
		files[country] == "" {
		t.Errorf("#962 the operator's files are missing from %v", files)
	}
	if files[PlanSummaryFile] != plan[PlanSummaryFile] || files[choiceFile("score")] != plan[choiceFile("score")] {
		t.Error("#962 a file of the plan changed that the operator adds nothing to")
	}

	after := scoresCurrent(nil)
	after.Context = nil
	for p, text := range files {
		if name, ok := strings.CutPrefix(p, PlanContextDir+"/"); ok {
			after.Context = append(after.Context, ContextFile{Name: strings.TrimSuffix(name, ".md"), Path: ContextDir + "/" + name, Text: text})
		}
	}
	again, merged := OutsidePlanFiles(plan, files, parsed, after)
	if !merged || !maps.Equal(again, files) {
		t.Errorf("#962 a restart doesn't know the plan it merged: merged %v, %v", merged, again)
	}
	for name, change := range map[string]func(map[string]string){
		"another summary":        func(m map[string]string) { m[PlanSummaryFile] = "Two services.\n" },
		"a file the plan hasn't": func(m map[string]string) { m[choiceFile("more")] = "More.\n" },
		"a file it lacks":        func(m map[string]string) { delete(m, choiceFile("score")) },
		"another question":       func(m map[string]string) { m[choiceFile("which-software")] += "Or none?\n" },
	} {
		main := maps.Clone(files)
		change(main)
		if _, merged := OutsidePlanFiles(plan, main, parsed, after); merged {
			t.Errorf("#962 main with %s counts as this plan", name)
		}
	}
}

// #962: what the person reads while a plan waits says whose word it needs, on
// what, and why.
func TestPlanWaitMessage962(t *testing.T) {
	t.Parallel()
	got := PlanWaitMessage("shop", 2, "0123456789abcdef")
	for _, want := range []string{"round 2", "Problem shop", "0123456", "outside the cluster", "approve"} {
		if !strings.Contains(got, want) {
			t.Errorf("#962 %q doesn't say %q", got, want)
		}
	}
	if strings.Contains(got, "pull request") {
		t.Errorf("#962 %q names a pull request, and a plan has none", got)
	}
}
