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
	"time"
)

// The reshape tests (docs/plans/done/ontology.md, step 5; #503) work on a
// one-unit webshop: Unit shop in folder shop of repository webshop.

func shopUnit(name, path string) PlanObject {
	return PlanObject{Kind: KindUnit, Name: name, Problem: "webshop", Type: TypeService, GitProvider: "forge",
		Framework: "go-service", Place: &PlanPlace{Repository: "webshop", Path: path}}
}

const shopModel = `apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata:
  name: shop
spec:
  type: service
  gitProviderRef: {name: forge}
  frameworkRef: {name: go-service}
  place: {repository: webshop, path: shop}
`

const paymentsModel = `---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata:
  name: payments
spec:
  type: service
  gitProviderRef: {name: forge}
  frameworkRef: {name: go-service}
  place: {repository: webshop, path: payments}
`

const splitReshape = `reshapes:
  - split: shop
    into: payments
    why: Payments ship on their own and keep card data apart.
`

func reshapeIssue(title string, after string) string {
	front := "title: " + title + "\nlabels: [kind/chore]\n"
	if after != "" {
		front += "after: [" + after + "]\n"
	}
	return "---\n" + front + "---\n## Goal\n\n" + title + ".\n\n## Acceptance criteria\n\n- [ ] Done as the title says\n"
}

// splitFiles is the plan that splits payments out of shop.
func splitFiles() map[string]string {
	return map[string]string{
		PlanModelFile:                shopModel + paymentsModel,
		PlanReshapeFile:              splitReshape,
		PlanChoicesFile:              "- Split payments out of the shop\n",
		"plan/issues/01-payments.md": reshapeIssue("Bring the payment code in from shop/", ""),
		"plan/issues/02-shop.md":     reshapeIssue("Remove the payment code payments took", "1"),
	}
}

func webshopCurrent(mode string, newPrompt bool) CurrentModel {
	c := happyCurrent()
	c.Problem, c.Namespace = "webshop", "webshop"
	c.Objects = []PlanObject{shopUnit("shop", "shop")}
	c.GitProvider = "forge"
	c.Autopilot, c.NewPrompt, c.Round = mode, newPrompt, 2
	return c
}

func checkFiles(t *testing.T, files map[string]string, current CurrentModel) string {
	t.Helper()
	plan, err := ParsePlan(files)
	if err != nil {
		t.Fatalf("ParsePlan: %v", err)
	}
	return RefusalText(CheckPlan(plan, current))
}

func TestParseReshapes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, file, want string
		kinds            []string
	}{
		{name: "empty", file: "", kinds: nil},
		{name: "all three", file: splitReshape + "  - merge: legacy\n    into: shop\n    why: One codebase.\n" +
			"  - move: shop\n    to: {repository: shop}\n    why: It grew.\n",
			kinds: []string{ReshapeSplit, ReshapeMerge, ReshapeMove}},
		{name: "two kinds", file: "reshapes:\n  - split: a\n    merge: b\n    into: c\n    why: x\n",
			want: "names 2 of split, merge and move"},
		{name: "move without to", file: "reshapes:\n  - move: a\n    why: x\n", want: "give it to:"},
		{name: "split without into", file: "reshapes:\n  - split: a\n    why: x\n", want: "names into:"},
		{name: "no why", file: "reshapes:\n  - split: a\n    into: b\n", want: "why is empty"},
		{name: "unknown key", file: "reshapes:\n  - split: a\n    into: b\n    why: x\n    keep: y\n",
			want: "field keep not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseReshapes(tc.file)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("err = %v, want %q", err, tc.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var kinds []string
			for _, r := range got {
				kinds = append(kinds, r.Kind)
			}
			if strings.Join(kinds, ",") != strings.Join(tc.kinds, ",") {
				t.Fatalf("kinds = %v, want %v", kinds, tc.kinds)
			}
		})
	}
}

func TestReshapeGate(t *testing.T) {
	t.Parallel()
	split := Reshape{Kind: ReshapeSplit, Unit: "shop", Into: "payments", Why: "x"}
	waiting := []ReshapeRecord{{Reshape: split, Round: 1, Phase: ReshapeWaiting}}
	for _, tc := range []struct {
		name      string
		mode      string
		newPrompt bool
		records   []ReshapeRecord
		want      string
	}{
		{"On goes", AutopilotOn, false, nil, GateGo},
		{"Off refuses without a prompt", AutopilotOff, false, nil, GateRefuse},
		{"Off goes when a prompt asks", AutopilotOff, true, nil, GateGo},
		{"Ask waits for the person", AutopilotAsk, true, nil, GateWait},
		{"Ask, the default, waits", "", false, nil, GateWait},
		{"Ask waits on without a prompt", AutopilotAsk, false, waiting, GateWait},
		{"Ask goes once a prompt answers what waits", AutopilotAsk, true, waiting, GateGo},
		{"a restart of the round goes on", AutopilotOff, false,
			[]ReshapeRecord{{Reshape: split, Round: 2, Phase: ReshapeCarrying}}, GateGo},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := ReshapeGate{Mode: tc.mode, NewPrompt: tc.newPrompt, Round: 2, Records: tc.records}
			if got := g.Decide(split); got != tc.want {
				t.Fatalf("Decide = %s, want %s", got, tc.want)
			}
		})
	}
}

// #503: the round that splits a one-unit webshop in two is a plan of Units
// and issues; nothing in it is code the operator writes.
func TestCheckPlanSplitsAOneUnitWebshop503(t *testing.T) {
	t.Parallel()
	if got := checkFiles(t, splitFiles(), webshopCurrent(AutopilotOn, true)); got != "" {
		t.Fatalf("the split is refused: %s", got)
	}
	plan, _ := ParsePlan(splitFiles())
	current := webshopCurrent(AutopilotOn, true)
	targets := ReshapeTargets(GoingReshapes(plan, current), current.Objects, current.Round)
	want := ObjectReshape{Round: 2, Kind: ReshapeSplit,
		From: ReshapeSource{Unit: "shop", Place: PlanPlace{Repository: "webshop", Path: "shop"}}}
	if len(targets) != 1 || targets["payments"] != want {
		t.Fatalf("targets = %+v, want payments: %+v", targets, want)
	}
	records := NextReshapes(nil, plan, current, time.Unix(0, 0))
	if len(records) != 1 || records[0].Phase != ReshapeCarrying || len(records[0].Issues) != 2 {
		t.Fatalf("records = %+v, want the split carrying with both issues", records)
	}
}

func TestCheckPlanReshapes(t *testing.T) {
	t.Parallel()
	on := webshopCurrent(AutopilotOn, true)
	twoUnits := webshopCurrent(AutopilotOn, true)
	twoUnits.Objects = append(twoUnits.Objects, shopUnit("legacy", "legacy"))
	waiting := webshopCurrent(AutopilotAsk, false)
	for _, tc := range []struct {
		name    string
		edit    func(map[string]string)
		current CurrentModel
		want    string
	}{
		{name: "off without a prompt", current: webshopCurrent(AutopilotOff, false),
			want: "autopilot is Off"},
		{name: "a split with no issue taking the code out", current: on,
			edit: func(f map[string]string) { delete(f, "plan/issues/02-shop.md") },
			want: "file an issue on Unit shop that removes the code"},
		{name: "a take-out issue not after the bring-in", current: on,
			edit: func(f map[string]string) { f["plan/issues/02-shop.md"] = reshapeIssue("Remove it", "") },
			want: "after: the issue that brings it in"},
		{name: "a split into the same place", current: on,
			edit: func(f map[string]string) {
				f[PlanModelFile] = shopModel + strings.Replace(paymentsModel, "path: payments", "path: shop", 1)
			},
			want: "needs a place of its own"},
		{name: "a split into a Unit that exists", current: twoUnits,
			edit: func(f map[string]string) {
				f[PlanReshapeFile] = strings.Replace(splitReshape, "into: payments", "into: legacy", 1)
			},
			want: "Unit legacy exists already"},
		{name: "a waiting split the plan carries out anyway", current: waiting,
			want: "leaves Unit payments out of plan/model.yaml"},
		{name: "a waiting split the plan leaves out", current: waiting,
			edit: func(f map[string]string) {
				f[PlanModelFile] = shopModel
				delete(f, "plan/issues/01-payments.md")
				delete(f, "plan/issues/02-shop.md")
			}},
		{name: "a Unit reshaped twice in a round", current: on,
			edit: func(f map[string]string) {
				f[PlanReshapeFile] = splitReshape + "  - move: shop\n    to: {repository: webshop, path: store}\n    why: x\n"
			},
			want: "reshape a Unit once a round"},
		{name: "a Unit still being reshaped", current: func() CurrentModel {
			c := webshopCurrent(AutopilotOn, true)
			c.Reshapes = []ReshapeRecord{{Reshape: Reshape{Kind: ReshapeMove, Unit: "shop",
				To: &PlanPlace{Repository: "webshop", Path: "shop"}}, Round: 1, Phase: ReshapeCarrying}}
			return c
		}(), want: "is still being reshaped"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := splitFiles()
			if tc.edit != nil {
				tc.edit(files)
			}
			got := checkFiles(t, files, tc.current)
			if tc.want == "" {
				if got != "" {
					t.Fatalf("refused: %s", got)
				}
				return
			}
			if !strings.Contains(got, tc.want) {
				t.Fatalf("refusals = %s\nwant %q", got, tc.want)
			}
		})
	}
}

func TestCheckPlanMerge(t *testing.T) {
	t.Parallel()
	current := webshopCurrent(AutopilotOn, true)
	current.Objects = append(current.Objects, shopUnit("payments", "payments"))
	files := map[string]string{
		PlanModelFile:                shopModel,
		PlanReshapeFile:              "reshapes:\n  - merge: payments\n    into: shop\n    why: Too small alone.\n",
		PlanChoicesFile:              "- Merge payments into the shop\n",
		"plan/issues/01-shop.md":     reshapeIssue("Bring the payment code into shop/", ""),
		"plan/issues/02-payments.md": reshapeIssue("Remove the code shop took", "1"),
	}
	if got := checkFiles(t, files, current); got != "" {
		t.Fatalf("the merge is refused: %s", got)
	}
	files[PlanModelFile] = shopModel + paymentsModel
	if got := checkFiles(t, files, current); !strings.Contains(got, "leave Unit payments out") {
		t.Fatalf("a merge that keeps the Unit it deletes: %s", got)
	}
	files[PlanModelFile] = shopModel
	delete(files, PlanReshapeFile)
	if got := checkFiles(t, files, current); !strings.Contains(got, "a plan deletes nothing") {
		t.Fatalf("a Unit left out with no merge: %s", got)
	}

	By := "a later round, while the merge is carried out, may leave the Unit out too"
	current.Reshapes = []ReshapeRecord{{Reshape: Reshape{Kind: ReshapeMerge, Unit: "payments", Into: "shop"},
		Round: 1, Phase: ReshapeCarrying}}
	files = map[string]string{PlanModelFile: shopModel, PlanChoicesFile: "- Nothing new\n"}
	if got := checkFiles(t, files, current); got != "" {
		t.Fatalf("%s: %s", By, got)
	}
}

func TestCheckPlanMove(t *testing.T) {
	t.Parallel()
	moveTo := func(repo, path string) map[string]string {
		place := "{repository: " + repo + ", path: \"" + path + "\"}"
		return map[string]string{
			PlanModelFile:            strings.Replace(shopModel, "{repository: webshop, path: shop}", place, 1),
			PlanReshapeFile:          "reshapes:\n  - move: shop\n    to: " + place + "\n    why: It grew.\n",
			PlanChoicesFile:          "- Move the shop\n",
			"plan/issues/01-shop.md": reshapeIssue("Copy the code to its new place and remove the old", ""),
		}
	}
	alone := webshopCurrent(AutopilotOn, true)
	shared := webshopCurrent(AutopilotOn, true)
	shared.Objects = append(shared.Objects, shopUnit("payments", "payments"))
	for _, tc := range []struct {
		name    string
		files   map[string]string
		current CurrentModel
		want    string
	}{
		{name: "to another folder of its repository", current: shared, files: func() map[string]string {
			f := moveTo("webshop", "store")
			f[PlanModelFile] += paymentsModel
			return f
		}()},
		{name: "to its own repository, alone in the old one", files: moveTo("shop", ""), current: alone},
		{name: "out of a repository it shares", files: moveTo("shop", ""), current: shared,
			want: "shares repository webshop with Unit payments"},
		{name: "to the root of its repository", files: moveTo("webshop", ""), current: alone,
			want: "has it to itself"},
		{name: "to where it is", files: moveTo("webshop", "shop"), current: alone, want: "is there already"},
		{name: "with the old place in model.yaml", current: alone, files: func() map[string]string {
			f := moveTo("shop", "")
			f[PlanModelFile] = shopModel
			return f
		}(), want: "write Unit shop in plan/model.yaml with place"},
		{name: "with no issue", current: alone, files: func() map[string]string {
			f := moveTo("shop", "")
			delete(f, "plan/issues/01-shop.md")
			return f
		}(), want: "file an issue on Unit shop that copies its code"},
		{name: "a place changed with no move", current: alone, files: func() map[string]string {
			f := moveTo("shop", "")
			delete(f, PlanReshapeFile)
			return f
		}(), want: "place can't change"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := checkFiles(t, tc.files, tc.current)
			if tc.want == "" {
				if got != "" {
					t.Fatalf("refused: %s", got)
				}
				return
			}
			if !strings.Contains(got, tc.want) {
				t.Fatalf("refusals = %s\nwant %q", got, tc.want)
			}
		})
	}
}

func TestNextReshapes(t *testing.T) {
	t.Parallel()
	split := Reshape{Kind: ReshapeSplit, Unit: "shop", Into: "payments", Why: "apart"}
	at := time.Unix(100, 0)
	waitingPlan, _ := ParsePlan(map[string]string{PlanModelFile: shopModel, PlanReshapeFile: splitReshape,
		PlanChoicesFile: "- x\n"})

	ask := webshopCurrent(AutopilotAsk, false)
	got := NextReshapes(nil, waitingPlan, ask, at)
	if len(got) != 1 || got[0].Phase != ReshapeWaiting || got[0].Round != 2 {
		t.Fatalf("a proposal under Ask = %+v, want it waiting", got)
	}
	needs := ReshapesNeedYou(got)
	if len(needs) != 1 || needs[0].Kind != AttentionReshape ||
		!strings.Contains(needs[0].Question, "split Unit shop, making Unit payments") ||
		!strings.Contains(needs[0].Why, "Payments ship on their own") {
		t.Fatalf("Needs you = %+v", needs)
	}

	again := NextReshapes(got, waitingPlan, webshopCurrent(AutopilotAsk, false), at.Add(time.Hour))
	if len(again) != 1 || !again[0].Since.Equal(at) {
		t.Fatalf("proposed again = %+v, want the one record, since the first time", again)
	}

	nothing, _ := ParsePlan(map[string]string{PlanModelFile: shopModel, PlanChoicesFile: "- x\n"})
	if kept := NextReshapes(got, nothing, webshopCurrent(AutopilotAsk, false), at); len(kept) != 1 {
		t.Fatalf("a round with no prompt drops what waits: %+v", kept)
	}
	if dropped := NextReshapes(got, nothing, webshopCurrent(AutopilotAsk, true), at); len(dropped) != 0 {
		t.Fatalf("a prompt that doesn't say yes keeps it waiting: %+v", dropped)
	}

	yes := webshopCurrent(AutopilotAsk, true)
	yes.Reshapes = []ReshapeRecord{{Reshape: split, Round: 1, Phase: ReshapeWaiting}}
	plan, _ := ParsePlan(splitFiles())
	if refusals := CheckPlan(plan, yes); len(refusals) > 0 {
		t.Fatalf("the person's yes is refused: %s", RefusalText(refusals))
	}
	carried := NextReshapes(yes.Reshapes, plan, yes, at)
	if len(carried) != 1 || carried[0].Phase != ReshapeCarrying || carried[0].Round != 2 {
		t.Fatalf("after the yes = %+v, want it carried out", carried)
	}
}

func TestReshapeFinished(t *testing.T) {
	t.Parallel()
	if ReshapeFinished([]ReshapeIssue{{N: 1, Filed: true, Closed: true}, {N: 2, Filed: true}}) {
		t.Fatal("finished with an issue open")
	}
	if ReshapeFinished([]ReshapeIssue{{N: 1}}) {
		t.Fatal("finished with an issue not filed")
	}
	if !ReshapeFinished([]ReshapeIssue{{N: 1, Filed: true, Closed: true}}) {
		t.Fatal("not finished with every issue closed")
	}
}

func TestWorkspaceReshapes(t *testing.T) {
	t.Parallel()
	out, err := WorkspaceReshapes([]ReshapeRecord{{Reshape: Reshape{Kind: ReshapeSplit, Unit: "shop",
		Into: "payments", Why: "apart"}, Round: 2, Phase: ReshapeWaiting}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"split: shop", "into: payments", "phase: Waiting", "round: 2"} {
		if !strings.Contains(out, want) {
			t.Fatalf("model/reshapes.yaml = %q, want %q", out, want)
		}
	}
	if empty, _ := WorkspaceReshapes(nil); empty != "reshapes: []\n" {
		t.Fatalf("no reshapes = %q", empty)
	}
}
