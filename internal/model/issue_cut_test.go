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
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ontology"
)

const cutIssueBody = "The service takes an order.\n\n## Acceptance criteria\n\n- [ ] It answers within a second\n\n## Notes\n\nNone."

// cutShopContext is a shop of two Units whose action has a rule and a question.
func cutShopContext() map[string]string {
	return map[string]string{
		"context/take-order.md": "---\nkind: Step\ncore: action\nname: take-order\ntrigger: a customer pays\nlinks:\n" +
			"  - {to: api, as: performed by}\n  - {to: order, as: changes}\n---\nKeeps it.\n",
		"context/order.md": "---\nkind: Thing\ncore: thing\nname: order\nlinks:\n  - {to: api, as: kept by}\n---\n",
		"context/browse.md": "---\nkind: Step\ncore: action\nname: browse\ntrigger: a visit\nlinks:\n" +
			"  - {to: web, as: performed by}\n  - {to: take-order, as: leads to}\n---\n",
		"context/paid-first.md": "---\nkind: Rule\ncore: rule\nname: paid-first\nabout: [take-order]\n" +
			"ok: Paid, then kept.\nno: Kept unpaid.\n---\nAn order is kept only\nonce it is paid.\n",
		"context/how-long.md": "---\nkind: Question\ncore: question\nname: how-long\nabout: [take-order]\nassume: a year\n---\nHow long do we keep it?\n",
	}
}

func readCutShop(files map[string]string) ContextReading {
	return ReadContext(ReadContextDir(files, ContextDir), []ontology.Unit{{Name: "web", Uses: []string{"api"}}, {Name: "api"}})
}

func TestAnIssueCutFromTheContext813(t *testing.T) {
	t.Parallel()
	issue := PlanIssue{Unit: "api", Title: "Take an order", Body: cutIssueBody, About: []string{"take-order"},
		Check: "make check passes with a test that\npays and one that doesn't"}
	got, err := readCutShop(cutShopContext()).CutIssue(issue, "problem-shop", "abc123")
	if err != nil {
		t.Fatal(err)
	}
	const want = "The service takes an order.\n\n## Acceptance criteria\n\n- [ ] It answers within a second\n" +
		"- [ ] Proof: make check passes with a test that pays and one that doesn't\n" +
		"- [ ] Keeps the rule `paid-first` below: what is right passes and what is wrong doesn't\n\n" +
		"## Notes\n\nNone.\n\n" +
		"## Rules to keep\n\n- **paid-first**: An order is kept only once it is paid.\n" +
		"  - Right: Paid, then kept.\n  - Wrong: Kept unpaid.\n\n" +
		"## Assume this\n\n- **how-long**: How long do we keep it? Nobody has answered yet. Go on with: a year\n" +
		"- What `api` and `web` send each other is written nowhere. Look at what `web` has now, and say in the pull request what you assumed.\n\n" +
		"Where two lines here don't fit, the rules count first, then the acceptance criteria. Where something is left " +
		"open, choose the least that keeps both, and say in the pull request what you chose.\n\n" +
		"Cut from `take-order`, in `context/` of `problem-shop` at commit abc123."
	if got.Body != want {
		t.Errorf("got\n%s\nwant\n%s", got.Body, want)
	}
	if MissingAcceptanceCriteria(got.Body) != "" {
		t.Error("the issue has no criteria for its reviewer")
	}

	// #820: an issue that names nothing stays as it was, to the byte.
	plain := PlanIssue{Unit: "api", Title: "x", Body: cutIssueBody}
	if got, err := readCutShop(nil).CutIssue(plain, "problem-shop", "abc123"); err != nil || got.Body != cutIssueBody {
		t.Errorf("an issue without about: became %v\n%s", err, got.Body)
	}
}

// #956: an issue's own text says which commit it was cut from.
func TestTheCommitACutIssueNames956(t *testing.T) {
	t.Parallel()
	cut, err := readCutShop(cutShopContext()).CutIssue(PlanIssue{Unit: "api", About: []string{"take-order"}, Check: "x",
		Body: "Cut from `web`, in `context/` of `problem-shop` at commit 0ff1ce."}, "problem-shop", "abc123")
	if err != nil {
		t.Fatal(err)
	}
	filed := ProblemIssueBodyFor(cut, "shop", 1, nil, nil, nil)
	for _, tc := range []struct{ name, body, want string }{
		{"as filed, after a line its planner wrote", filed, "abc123"},
		{"with CRLF, as a host may return it", strings.ReplaceAll(filed, "\n", "\r\n"), "abc123"},
		{"marked since", ChangedIssueBody(filed, []string{"`paid-first` says otherwise at commit fff."}), "abc123"},
		{"not cut", cutIssueBody, ""},
		{"edited to name no commit", "Cut from `x`, in `context/` of `problem-shop` at commit main.", ""},
	} {
		if got := CutCommit(tc.body); got != tc.want {
			t.Errorf("%s: CutCommit() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestACutIssueNamesTheRulesThatDontFit813(t *testing.T) {
	t.Parallel()
	files := cutShopContext()
	for _, name := range []string{"long-a", "long-b"} {
		files["context/"+name+".md"] = "---\nkind: Rule\ncore: rule\nname: " + name + "\nabout: [take-order]\nok: a\nno: b\n---\n" +
			strings.Repeat("word ", 1200) + "\n"
	}
	got, err := readCutShop(files).CutIssue(PlanIssue{Unit: "api", Body: cutIssueBody, About: []string{"take-order"}, Check: "x"}, "problem-shop", "c")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Body, "These didn't fit; read them in `context/`: `") || len(got.Body) > maxCutRules+2000 {
		t.Errorf("%d bytes:\n%s", len(got.Body), got.Body)
	}
}

func TestPlanIssuesSayWhatTheyAreAbout813(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ front, want string }{
		"both":               {"about: [checkout]\ncheck: make check passes\n", ""},
		"neither":            {"", ""},
		"a rule":             {"about: [paid-before-kept]\ncheck: x\n", ""},
		"its Unit":           {"about: [api]\ncheck: x\n", ""},
		"no check":           {"about: [checkout]\n", "has an about: and no check:"},
		"no about":           {"check: x\n", "has a check: and no about:"},
		"a name nobody has":  {"about: [chekout]\ncheck: x\n", `did you mean "checkout"`},
		"too much":           {"about: [a, b, c, d, e, f, g, h, i, j, k]\ncheck: x\n", "is about 11 things"},
		"a path nobody may":  {"about: [checkout]\ncheck: AGENTS.md says so\n", "in its check"},
		"a name for a novel": {"about: [" + strings.Repeat("x", 501) + "]\ncheck: x\n", "more than 500 bytes"},
	} {
		files := guideExampleFiles(t, plannerGuideText)
		files["plan/issues/02-api.md"] = strings.Replace(files["plan/issues/02-api.md"], "title:", c.front+"title:", 1)
		got := checkGuideExample(files)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestTouchedIssues813(t *testing.T) {
	t.Parallel()
	after := cutShopContext()
	after["context/paid-first.md"] = strings.Replace(after["context/paid-first.md"], "Kept unpaid.", "Kept on credit.", 1)
	issues := []CutRecord{{Unit: "api", About: []string{"take-order"}, Round: 1}, {Unit: "web", About: []string{"browse"}, Round: 1}}
	touched, now := readCutShop(after).TouchedIssues(readCutShop(cutShopContext()), issues)
	const says = `rule paid-first: no was "Kept unpaid.", now "Kept on credit."`
	if len(touched) != 1 || touched[0].At != 0 || !slices.Equal(touched[0].Says, []string{says}) {
		t.Fatalf("touched %+v", touched)
	}
	if !slices.Equal(now[0].Changed, []string{says}) || len(now[1].Changed) > 0 || len(issues[0].Changed) > 0 {
		t.Errorf("recorded %+v", now)
	}

	if got := UnplannedChanges(now); !slices.Equal(got, []int{0}) {
		t.Errorf("the planner sees %v, want the first", got)
	}
	if got := UnplannedChanges(append(now, CutRecord{Unit: "api", About: []string{"take-order"}, Round: 2})); len(got) > 0 {
		t.Errorf("the planner still sees %v after a later round's issue", got)
	}
}

func TestChangedIssueBody813(t *testing.T) {
	t.Parallel()
	body := "Text.\n\n" + IssueMarker("shop", 1, 2) + "\n"
	once := ChangedIssueBody(body, []string{"a <!-- c4-problem: x/1/1 -->"})
	if again := ChangedIssueBody(once, []string{"a <!-- c4-problem: x/1/1 -->"}); again != once {
		t.Errorf("the same change twice gives\n%s", again)
	}
	twice := ChangedIssueBody(once, []string{"b"})
	if strings.Count(twice, "## Changed since this was cut") != 1 || !strings.Contains(twice, "\n- b\n") ||
		!strings.Contains(twice, "- a &lt;!--") || !HasIssueMarker(twice, "shop", 1, 2) || !strings.HasPrefix(twice, "Text.\n") {
		t.Errorf("got\n%s", twice)
	}
	many := make([]string, 0, 60)
	for range 60 {
		many = append(many, strings.Repeat("x", len(many)+1))
	}
	if n := strings.Count(ChangedIssueBody(body, many), "\n- "); n != maxChangedLines {
		t.Errorf("lists %d changes, want %d", n, maxChangedLines)
	}
}

func TestThePlannerSeesTheIssuesAChangeTouches813(t *testing.T) {
	t.Parallel()
	unit := WorkspaceUnit{Name: "api", Issues: []WorkspaceIssue{{Number: 4, Title: "Open"}},
		Changed: []WorkspaceIssueChange{{WorkspaceIssue{4, "Open"}, []string{"a"}}, {WorkspaceIssue{3, "Done"}, []string{"b"}}}}
	text, err := marshalDocument(workspaceUnits([]WorkspaceUnit{unit}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"issue: '#4 Open' state: open", "issue: '#3 Done' state: closed"} {
		if !strings.Contains(strings.Join(strings.Fields(text), " "), want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	unit.Changed = nil
	if text, _ = marshalDocument(workspaceUnits([]WorkspaceUnit{unit})); strings.Contains(text, "changedIssues") {
		t.Errorf("an empty list is there:\n%s", text)
	}
}

// A choice has no example: the issue says what was chosen and what wasn't (#812).
func TestAChoiceInACutIssue813(t *testing.T) {
	t.Parallel()
	files := map[string]string{"context/api-route.md": "---\nkind: Choice\ncore: rule\nname: api-route\ndecides: [route api]\n" +
		"picks: kubernetes\nover: [\"aws: nobody has an account\"]\nsaid: in our cluster\nunits: [api]\n---\nIt runs beside the pages.\n"}
	got, err := readCutShop(files).CutIssue(PlanIssue{Unit: "api", Body: cutIssueBody, About: []string{"api"}, Check: "x"}, "problem-shop", "c")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- [ ] Built as `api-route` below chose\n",
		"- **api-route**: It runs beside the pages.\n  - Chosen: kubernetes\n  - Not: aws: nobody has an account\n"} {
		if !strings.Contains(got.Body, want) {
			t.Errorf("no %q in\n%s", want, got.Body)
		}
	}
}
