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

// correctionPlan is a plan whose last reading found a sentence wrong (1), one
// missing (2) and another wrong (3).
func correctionPlan(t *testing.T) map[string]string {
	t.Helper()
	workspace, err := ProblemWorkspaceFiles(ProblemWorkspace{Problem: "bakery", Idea: "A bakery", GitProvider: "forge",
		Catalog: []CatalogEntry{{Side: SideFramework, Name: "go-cli", SupportedTypes: []string{TypeCLI}}}})
	if err != nil {
		t.Fatal(err)
	}
	files, err := StandInPlan(workspace)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := ParsePlan(files)
	if err != nil {
		t.Fatal(err)
	}
	unit := PlanContextUnits(plan, CurrentModel{})[0].Name
	typed := func(name, front, text string) {
		files[PlanContextDir+"/"+name+".md"] = "---\nname: " + name + "\nunits: [" + unit + "]\n" + front + "\n---\n" + text + "\n"
	}
	typed("loaf", "kind: Record\ncore: thing", "A loaf. It is kept for a year.\nIt is kept for a day.")
	typed("oven", "kind: Record\ncore: thing", "An oven that never gets warm.")
	files[PlanFindingsFile] = `{"told": {"what": "w", "people": "p", "cost": "c", "place": "p", "address": "a"}, "findings": [
{"places": ["loaf"], "kind": "wrong", "story": "A loaf is kept for a day and a year.", "change": "Keep it for a day."},
{"places": ["loaf"], "kind": "missing", "story": "Nobody bakes it.", "change": "Name the baker."},
{"places": ["oven"], "kind": "wrong", "story": "It never gets warm.", "change": "It gets warm."}]}`
	files[PlanAnswersFile] = "[]\n"
	return files
}

// The run after the last reading corrects or removes what was found wrong, and
// nothing else: nobody reads its work again (#820).
func TestCorrectionTouchesOnlyWhatIsWrong820(t *testing.T) {
	t.Parallel()
	before := correctionPlan(t)
	const loaf, oven = PlanContextDir + "/loaf.md", PlanContextDir + "/oven.md"
	issue := ""
	for name := range before {
		if strings.HasPrefix(name, planIssuesDir) {
			issue = name
		}
	}
	remove := strings.Replace(before[loaf], " It is kept for a year.", "", 1)
	const both = "- {to: \"1\", did: fixed, in: [plan/context/loaf.md]}\n- {to: \"3\", did: no, why: it needs a new rule}\n"
	for _, tc := range []struct {
		name, answers string
		files         map[string]string // "" takes one away
		want          string
	}{
		{"one sentence goes", both, map[string]string{loaf: remove}, ""},
		{"nothing is right to change", "- {to: \"1\", did: no, why: w}\n- {to: \"3\", did: no, why: w}\n", nil, ""},
		{"the issue says the same", strings.Replace(both, "loaf.md]", "loaf.md, "+issue+"]", 1),
			map[string]string{loaf: remove, issue: strings.TrimSpace(before[issue]) + " Keep it for a day.\n"}, ""},
		{"a finding is left out", "- {to: \"1\", did: fixed, in: [plan/context/loaf.md]}\n", map[string]string{loaf: remove}, "3: has no answer"},
		{"what is missing isn't its work", both + "- {to: \"2\", did: no, why: w}\n", map[string]string{loaf: remove}, "2: nothing wrong was found"},
		{"no other way to answer", strings.Replace(both, "did: no", "did: outside", 1), map[string]string{loaf: remove}, `"outside" is none of`},
		{"no change", both, nil, "which is as it was before"},
		{"a file no finding names", strings.Replace(both, "loaf.md]", "oven.md]", 1), map[string]string{oven: strings.Replace(before[oven], "never ", "", 1)},
			"corrects plan/context/oven.md, which it isn't about"},
		{"a change nobody answers for", both, map[string]string{loaf: remove, oven: strings.Replace(before[oven], "never ", "", 1)},
			"no answer says for which finding"},
		{"a new file", both, map[string]string{loaf: remove, PlanContextDir + "/baker.md": strings.ReplaceAll(before[oven], "oven", "baker")}, "adds no file"},
		{"a file less", both, map[string]string{loaf: remove, oven: ""}, "takes none away"},
		{"one more paragraph", both, map[string]string{loaf: remove + "\nBread.\n"}, "a new key, paragraph or list item"},
		{"one more list item", both, map[string]string{loaf: remove + "- Bread.\n"}, "a new key, paragraph or list item"},
		{"one more key", both, map[string]string{loaf: strings.Replace(remove, "core: thing", "core: thing\nhow: x", 1)}, "a new key, paragraph or list item"},
		{"it wraps onto more lines", both, map[string]string{loaf: strings.Replace(remove, "It is kept for a day.", "It is\nkept for\na day\nat most.", 1)}, ""},
		{"it takes more words than the proposal", both, map[string]string{
			loaf: strings.Replace(before[loaf], "a year.", "a day, as it is hard after that.", 1)}, ""},
		{"a long thought of its own", both, map[string]string{loaf: strings.Replace(before[loaf], "a year.", "a year, or two when it is cold and dry and nobody opens the door.", 1)},
			"got longer by 13 words, and its corrections may take 10"},
		{"a new subject", both, map[string]string{loaf: strings.Replace(before[loaf], "a year.", "a `freezer` year.", 1)}, "brings in `freezer`"},
		{"a name the finding gives", both, map[string]string{loaf: strings.Replace(before[loaf], "a year.", "a `day`.", 1)}, ""},
	} {
		after := maps.Clone(before)
		after[PlanAnswersFile] = tc.answers
		for name, text := range tc.files {
			if after[name] = text; text == "" {
				delete(after, name)
			}
		}
		got, err := RefusePass(StepCorrect, before, after)
		if err != nil {
			t.Fatal(err)
		}
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s: refused %q, want %q", tc.name, got, tc.want)
		}
	}
}

// What the correction of the blood bank and of the game needed, and was
// refused for (#820): names that the finding gives in words, a name that wraps, and a
// criterion that says what the finding asks for.
func TestCorrectionMaySayWhatTheFindingAsks820(t *testing.T) {
	t.Parallel()
	before := map[string]string{"plan/issues/01-a.md": "The game sends JSON to `/scores` of\n`the service`."}
	for _, tc := range []struct{ name, asked, text, want string }{
		{"in words", "a 'confirm different person' flag", "Sent with `confirmDifferentPerson: true`.", ""},
		{"an id for each round", "make one id for each round", "It has a `round_id`.", ""},
		{"partly the plan's", "from a small config file", "From `/config.json`.", ""},
		{"it wraps", "lock with `FOR UPDATE SKIP LOCKED`", "Take it `FOR UPDATE\nSKIP LOCKED`, or `FOR UPDATE` it.", ""},
		{"only the plan's words", "keep it for a day", "Put it in `game_service`.", "`game_service`"},
		{"a new subject", "make one id for each round", "Keep the `round_freezer`.", "`round_freezer`"},
		{"not over a paragraph", "nothing", "One ` here.\n\nOne ` there.", ""},
	} {
		if got := newName(tc.text, tc.asked, before); got != tc.want {
			t.Errorf("%s: newName() = %q, want %q", tc.name, got, tc.want)
		}
	}

	const was = "Text.\n\n- [ ] A donation without a unit is refused\n"
	const asked = "Require the lab-typed group, and warn when the donor's group differs."
	for _, tc := range []struct {
		name, file, is string
		asked          []string
		want           int
	}{
		{"it says what is asked", "plan/issues/01-a.md", was + "- [ ] A lab-typed group that differs from the donor's group gives a warning\n", []string{asked}, 1},
		{"one for each finding", "plan/issues/01-a.md", was + "- [ ] The lab-typed group is required\n- [ ] The donor's group differs: warn\n", []string{asked}, 1},
		{"something else", "plan/issues/01-a.md", was + "- [ ] The freezer reports its temperature\n", []string{asked}, 0},
		{"one that is said otherwise", "plan/issues/01-a.md", "- [ ] A donation without a unit, or without a group, is refused\n", []string{asked}, 0},
		{"no issue", "plan/choices.md", was + "- [ ] The lab-typed group is required\n", []string{asked}, 0},
	} {
		if got := askedCriteria(tc.file, was, tc.is, tc.asked); got != tc.want {
			t.Errorf("%s: %d criteria, want %d", tc.name, got, tc.want)
		}
	}
}

// One refused finding falls alone, in every file it touches (#820).
func TestSettleCorrection820(t *testing.T) {
	t.Parallel()
	const loaf, oven = PlanContextDir + "/loaf.md", PlanContextDir + "/oven.md"
	before := correctionPlan(t)
	before[PlanChoicesFile] = "- A loaf is kept for a year.\n- The oven never gets warm.\n"
	day, warm := strings.Replace(before[loaf], " It is kept for a year.", "", 1), strings.Replace(before[oven], "never gets", "gets", 1)
	answer := func(one, three string) string {
		return "- {to: \"1\", did: fixed, in: [" + one + "]}\n- {to: \"3\", did: fixed, in: [" + three + "]}\n"
	}
	both := answer(loaf+", "+PlanChoicesFile, oven+", "+PlanChoicesFile)
	const choices = "- A loaf is kept for a day.\n- The oven gets warm.\n"
	for _, tc := range []struct {
		name, answers string
		files, want   map[string]string
		fell          []string
	}{
		{"all of it stands", both, map[string]string{loaf: day, oven: warm, PlanChoicesFile: choices}, nil, nil},
		{"one falls, in the shared file too", both, map[string]string{loaf: day, oven: warm + "\nA new paragraph.\n", PlanChoicesFile: choices},
			map[string]string{loaf: day, oven: before[oven], PlanChoicesFile: "- A loaf is kept for a day.\n- The oven never gets warm.\n"}, []string{"3"}},
		{"a file nobody answers for goes", answer(loaf, oven),
			map[string]string{loaf: day, oven: warm + "\nA new paragraph.\n", PlanChoicesFile: choices},
			map[string]string{loaf: day, oven: before[oven], PlanChoicesFile: before[PlanChoicesFile]}, []string{"3"}},
		{"one without an answer falls", "- {to: \"1\", did: fixed, in: [" + loaf + "]}\n", map[string]string{loaf: day},
			map[string]string{loaf: day}, []string{"3"}},
		{"a sentence for both", both, map[string]string{loaf: day, oven: warm + "\nA new paragraph.\n", PlanChoicesFile: "Bread.\n"}, nil, nil},
		{"nothing would be left", answer(loaf, oven), map[string]string{loaf: day + "\nNew.\n", oven: warm + "\nNew.\n"}, nil, nil},
		{"answers nobody can read", "{", map[string]string{loaf: day}, nil, nil},
	} {
		after := maps.Clone(before)
		maps.Copy(after, tc.files)
		after[PlanAnswersFile] = tc.answers
		got, fell, err := SettleCorrection(before, after)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(fell, tc.fell) {
			t.Errorf("%s: %v fell, want %v", tc.name, fell, tc.fell)
		}
		if tc.want == nil {
			if !maps.Equal(got, after) {
				t.Errorf("%s: the correction isn't left as it was", tc.name)
			}
			continue
		}
		for file, want := range tc.want {
			if got[file] != want {
				t.Errorf("%s: %s is %q, want %q", tc.name, file, got[file], want)
			}
		}
		if why, err := RefusePass(StepCorrect, before, got); why != "" || err != nil {
			t.Errorf("%s: what is left is refused: %s, %v", tc.name, why, err)
		}
		state, err := ReadPassState(got)
		if err != nil {
			t.Fatal(err)
		}
		left, err := state.LeftAfterCorrection(before, got)
		if err != nil || !slices.ContainsFunc(left.Findings, func(f Finding) bool { return f.Kind == findingWrong && f.Places[0] == "oven" }) {
			t.Errorf("%s: what fell is no question: %+v, %v", tc.name, left.Findings, err)
		}
	}
}

// What was corrected is no question any more; the rest stays one.
func TestLeftAfterCorrection820(t *testing.T) {
	t.Parallel()
	files := correctionPlan(t)
	files[PlanAnswersFile] = "- {to: \"1\", did: fixed, in: [plan/context/loaf.md]}\n- {to: \"3\", did: no, why: w}\n"
	state, err := ReadPassState(files)
	if err != nil {
		t.Fatal(err)
	}
	left, err := state.LeftAfterCorrection(correctionPlan(t), files)
	if err != nil || len(left.Findings) != 2 || left.Findings[0].Kind != "missing" || left.Findings[1].Places[0] != "oven" {
		t.Errorf("left are %+v, %v; want what is missing, and the oven", left.Findings, err)
	}
}

// Only what is wrong starts the run, so a plan without it, or a tiny one, pays nothing.
func TestCorrectOnlyWhatIsWrong820(t *testing.T) {
	t.Parallel()
	read := []PassStepDone{{Step: StepAsk, Changed: true}, {Step: StepReadAgain}}
	for _, tc := range []struct {
		name string
		f    PassFacts
		want PassStep
	}{
		{"something is wrong", PassFacts{Typed: true, Items: 5, Wrong: 1, Done: read}, StepCorrect},
		{"nothing is wrong", PassFacts{Typed: true, Items: 5, Done: read}, ""},
		{"no money left today", PassFacts{Typed: true, Wrong: 1, NoMoney: true, Done: read}, ""},
		{"it was corrected", PassFacts{Typed: true, Wrong: 1, Done: append(read[:2:2], PassStepDone{Step: StepCorrect, Changed: true})}, ""},
		{"the first reading's is the last pass's work", PassFacts{Typed: true, Items: 1, Wrong: 1, Done: []PassStepDone{{Step: StepRead}}}, StepAsk},
		{"a tiny idea", PassFacts{Wrong: 1}, ""},
	} {
		if step, _ := NextPassStep(tc.f); step != tc.want {
			t.Errorf("%s: the next step is %q, want %q", tc.name, step, tc.want)
		}
	}
	items := WrongItems(Reading{Findings: []Finding{{Kind: "missing"}, {Kind: "wrong", Story: "s"}}})
	if len(items) != 1 || items[0].ID != "2" {
		t.Errorf("to correct are %+v, want only the second finding, by its number", items)
	}
	if prompt := PassPrompt(StepCorrect, nil, items); !strings.Contains(prompt, "`left:`") || !strings.Contains(prompt, "# Pass 3 of at most 3") || !strings.Contains(prompt, "- **2**: wrong") {
		t.Errorf("the prompt lacks the finding:\n%s", prompt)
	}
}

// A question for the world the last pass writes comes after the look-ups: it
// says so, and isn't put to the person (#820).
func TestQuestionNobodyLookedUp820(t *testing.T) {
	t.Parallel()
	files := correctionPlan(t)
	question := func(name, more string) {
		files[PlanContextDir+"/"+name+".md"] = "---\nkind: Question\ncore: question\nname: " + name + "\nabout: [loaf]\nassume: a day\n" + more + "\n---\nHow long?\n"
	}
	question("law", "ask: world")
	question("tried", "ask: world\nlooked: no good source found")
	question("known", "ask: world\nanswer: a day")
	question("taste", "ask: person")
	state, err := ReadPassState(files)
	if err != nil {
		t.Fatal(err)
	}
	marked := state.NotLookedUp()
	if len(marked) != 1 || marked[0].Name != "law" || !strings.Contains(marked[0].Text, notLookedUp) ||
		!strings.Contains(marked[0].Text, "How long?") || marked[0].Path != PlanContextDir+"/law.md" {
		t.Fatalf("marked are %+v, want only law, with its text", marked)
	}
	files[marked[0].Path] = marked[0].Text
	if state, err = ReadPassState(files); err != nil || len(state.NotLookedUp()) != 0 {
		t.Errorf("the marked question reads as %v, and is marked again: %v", err, state.NotLookedUp())
	}
	asked, all := QuestionsForPerson(state.After, state.Units)
	if all != 1 || len(asked) != 1 || asked[0].Name != "taste" {
		t.Errorf("the person is asked %+v, want only taste", asked)
	}
}

// The trial's own case (#820): the gateway no longer goes by `until`, and
// another file still says that it does. Called fixed, it was no question any
// more. Now what still says the old thing stays one that names the files.
func TestCorrectionLeavesNoLooseEnd820(t *testing.T) {
	t.Parallel()
	const dir = PlanContextDir + "/"
	base := correctionPlan(t)
	_, unit, _ := strings.Cut(base[dir+"loaf.md"], "units: [")
	unit, _, _ = strings.Cut(unit, "]")
	file := func(name, front, text string) {
		base[dir+name+".md"] = "---\nname: " + name + "\nunits: [" + unit + "]\n" + front + "\n---\n" + text + "\n"
	}
	file("gateway", "kind: Actor\ncore: actor\norigin: outside\nwhy: It is the grower's.",
		"When a fetched command's `until` passes without a new one, it goes to the safe state.")
	file("command", "kind: Thing\ncore: thing",
		"The wanted state of one actuator, with `until`, the time after which the gateway goes to the safe state.")
	file("command-expires", "kind: Rule\ncore: rule\nabout: [command]\nok: a\nno: b",
		"Every command has an `until` 2 minutes after it was decided, so a silent controller is noticed.")
	file("lamp", "kind: Thing\ncore: thing", "It has an `until` of its own, and nothing to do with this.")
	base[PlanFindingsFile] = `{"told": {}, "findings": [{"places": ["command-expires", "gateway"], "kind": "wrong",
"story": "The two clocks differ.", "change": "Count from the fetch."}]}`
	corrected := maps.Clone(base)
	corrected[dir+"gateway.md"] = strings.Replace(base[dir+"gateway.md"], "When a fetched command's `until` passes without a new one, it",
		"When it has fetched nothing for 2 minutes, it", 1)
	corrected[dir+"command-expires.md"] = strings.Replace(base[dir+"command-expires.md"], "so a silent controller is noticed", "to notice it", 1)
	const fixed = "- {to: \"1\", did: fixed, in: [plan/context/gateway.md, plan/context/command-expires.md]"
	for _, tc := range []struct {
		name, answers string
		files         map[string]string
		story         []string // of each question that stays
	}{
		{"another file says the old thing", fixed + "}\n", nil, []string{"may still be in `context/command.md`."}},
		{"every file says the new thing", fixed + "}\n", map[string]string{
			dir + "command.md": strings.Replace(base[dir+"command.md"], ", with `until`, the time after which the gateway goes to the safe state", "", 1)}, nil},
		{"it says itself what is left", fixed + ", left: Dry soil has no limit.}\n", nil,
			[]string{"Still open: Dry soil has no limit. The two clocks differ.", "`context/command.md`."}},
	} {
		after := maps.Clone(corrected)
		maps.Copy(after, tc.files)
		after[PlanAnswersFile] = tc.answers
		state, err := ReadPassState(after)
		if err != nil {
			t.Fatal(err)
		}
		left, err := state.LeftAfterCorrection(base, after)
		if err != nil || len(left.Findings) != len(tc.story) {
			t.Errorf("%s: left are %+v, %v; want %d", tc.name, left.Findings, err, len(tc.story))
			continue
		}
		for i, want := range tc.story {
			if !strings.Contains(left.Findings[i].Story, want) {
				t.Errorf("%s: question %d says %q, want %q", tc.name, i+1, left.Findings[i].Story, want)
			}
		}
		if len(tc.story) == 0 {
			continue
		}
		last := state.Leftovers(left, 1)
		if text := last[len(tc.story)-1].Text; !strings.Contains(text, "command, ") && !strings.Contains(text, "about: [command") {
			t.Errorf("%s: the question isn't about the file: %s", tc.name, text)
		}
	}
}

// The trial's own case (#820): the humidity warning went from 90 % to 85 %, and
// the person's list of choices kept 90 %. The corrected file still has 90 %,
// as the line for mould, so looking for the number alone found nothing.
func TestCorrectionComparesAmountsPerSubject820(t *testing.T) {
	t.Parallel()
	const dir = PlanContextDir + "/"
	base := correctionPlan(t)
	_, unit, _ := strings.Cut(base[dir+"loaf.md"], "units: [")
	unit, _, _ = strings.Cut(unit, "]")
	file := func(name, front, text string) {
		base[dir+name+".md"] = "---\nname: " + name + "\nunits: [" + unit + "]\n" + front + "\n---\n" + text + "\n"
	}
	file("alert", "kind: Thing\ncore: thing", "One warning.")
	file("warn-before-harm", "kind: Rule\ncore: rule\nabout: [alert]\nok: a\nno: b",
		"An alert opens at `air_too_hot` 32 °C or more (harm 35 °C), `air_too_humid` at 90 % or more (mould 90 %).")
	base[PlanFindingsFile] = `{"told": {"what": "w", "people": "p", "cost": "c", "place": "p", "address": "a"}, "findings": [{"places": ["warn-before-harm"], "kind": "wrong",
"story": "It warns when it is too late.", "change": "Warn at 85 %, with mould at 90 %."}]}`
	const choice = "- The warning lines (32 °C, 12 °C, 90 % humidity, dry substrate) sit before the lines of harm.\n"
	base[PlanChoicesFile] += choice
	corrected := maps.Clone(base)
	corrected[dir+"warn-before-harm.md"] = strings.Replace(base[dir+"warn-before-harm.md"], "at 90 % or more", "at 85 % or more", 1)
	for _, tc := range []struct {
		name, file, text string
		in               string
		want             string // the file the question names, "" for no question
	}{
		{name: "the choices keep the old amount", want: "choices.md"},
		{name: "the choices are corrected too", file: PlanChoicesFile, text: strings.Replace(base[PlanChoicesFile], "90 %", "85 %", 1),
			in: ", plan/choices.md"},
		{name: "the summary says a third amount", file: PlanSummaryFile, text: "It warns at 88 % humidity.", want: "summary.md"},
		{name: "another subject has the same amount", file: PlanChoicesFile,
			text: strings.Replace(base[PlanChoicesFile], choice, "- The tank is filled up to 90 % of its height.\n", 1)},
		{name: "nothing says what the amount is of", file: PlanChoicesFile,
			text: strings.Replace(base[PlanChoicesFile], choice, "- It is at 90 %.\n", 1), want: "choices.md"},
	} {
		after := maps.Clone(corrected)
		if tc.file != "" {
			after[tc.file] = tc.text
			if tc.file == PlanSummaryFile {
				after[PlanChoicesFile] = strings.Replace(after[PlanChoicesFile], choice, "", 1)
			}
		}
		after[PlanAnswersFile] = "- {to: \"1\", did: fixed, in: [plan/context/warn-before-harm.md" + tc.in + "]}\n"
		before := maps.Clone(after)
		before[dir+"warn-before-harm.md"] = base[dir+"warn-before-harm.md"]
		if tc.in != "" {
			before[tc.file] = base[tc.file]
			if refused, err := RefusePass(StepCorrect, before, after); err != nil || refused != "" {
				t.Errorf("%s: refused %q, %v", tc.name, refused, err)
			}
		}
		state, err := ReadPassState(after)
		if err != nil {
			t.Fatal(err)
		}
		left, err := state.LeftAfterCorrection(before, after)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case tc.want == "" && len(left.Findings) > 0:
			t.Errorf("%s: asks %+v", tc.name, left.Findings)
		case tc.want != "" && (len(left.Findings) != 1 || !strings.Contains(left.Findings[0].Story, "`"+tc.want+"`")):
			t.Errorf("%s: left are %+v, want a question on %s", tc.name, left.Findings, tc.want)
		case tc.want != "" && len(state.Leftovers(left, 1)) != 1:
			t.Errorf("%s: the finding makes no question", tc.name)
		}
	}
}

// Vulnerability response (#820): the correction could not touch a file beside
// the finding's, so it said what it left and the plan kept the old sentence.
func TestCorrectionReachesWhatIsAround820(t *testing.T) {
	t.Parallel()
	before := correctionPlan(t)
	const loaf, rule = PlanContextDir + "/loaf.md", PlanContextDir + "/fresh.md"
	front, _, _ := strings.Cut(before[loaf], "kind: Record")
	before[rule] = strings.Replace(front, "loaf", "fresh", 1) + "kind: Rule\ncore: rule\nabout: [loaf]\nok: a\nno: b\n---\nA loaf is sold for a year.\n"
	after := maps.Clone(before)
	after[loaf] = strings.Replace(before[loaf], " It is kept for a year.", "", 1)
	after[rule] = strings.Replace(before[rule], "a year", "a day", 1)
	after[PlanAnswersFile] = "- {to: \"1\", did: fixed, in: [plan/context/loaf.md, plan/context/fresh.md]}\n- {to: \"3\", did: no, why: w}\n"
	if got, err := RefusePass(StepCorrect, before, after); err != nil || got != "" {
		t.Errorf("a rule on the same thing can't be corrected: %q, %v", got, err)
	}
}

// What thopus finds between two plans goes to the correction, and what that
// doesn't settle is one question (#820).
func TestContradictionsOfAPass820(t *testing.T) {
	t.Parallel()
	const loaf = PlanContextDir + "/loaf.md"
	before := correctionPlan(t)
	before[loaf] = strings.Replace(before[loaf], "A loaf. It is kept for a year.\nIt is kept for a day.",
		"Without a fresh loaf the baker, the oven and the shop window keep their state.", 1)
	before[PlanChoicesFile] += "- Without a fresh loaf, the shop keeps the oven, the baker and the window as they are.\n"
	after := maps.Clone(before)
	after[loaf] = strings.Replace(before[loaf], "keep their state", "are closed", 1)
	state, err := ReadPassState(after)
	if err != nil {
		t.Fatal(err)
	}
	if r := state.AddContradictions(Reading{}, after, after); len(r.Findings) != 0 {
		t.Errorf("nothing changed, and it finds %+v", r.Findings)
	}
	read := Finding{Kind: "missing", Places: []string{"oven"}, Story: "s", Change: "c", Files: []string{PlanSummaryFile}}
	r := state.AddContradictions(Reading{Told: map[string]string{"what": "w"}, Findings: []Finding{read}}, before, after)
	if len(r.Findings) != 2 || r.Findings[0].Files != nil || strings.Join(r.Findings[1].Files, " ") != PlanChoicesFile || len(WrongItems(r)) != 1 {
		t.Fatalf("found %+v; want the reader's without files, and the choices", r.Findings)
	}
	if after[PlanFindingsFile], err = WriteFindings(r); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, answer string
		left         int
	}{
		{"nobody corrected it", "[]\n", 2},
		{"somebody read it, and it is fine", "- {to: \"2\", did: no, why: it says the same}\n", 1},
		{"it is corrected", "- {to: \"2\", did: fixed, in: [plan/choices.md]}\n", 1},
		{"it corrects another file and says nothing of this one", "- {to: \"2\", did: fixed, in: [plan/summary.md]}\n", 2},
	} {
		is := maps.Clone(after)
		is[PlanAnswersFile] = tc.answer
		left, err := state.LeftAfterCorrection(after, is)
		if err != nil || len(left.Findings) != tc.left {
			t.Errorf("%s: left are %+v, %v; want %d", tc.name, left.Findings, err, tc.left)
		}
	}
	if q := state.Leftovers(r, 1); len(q) != 2 || !strings.Contains(q[1].Text, "The operator found this") {
		t.Errorf("the questions are %+v", q)
	}
}

// The fact checker (#820): the limit went from an hour to a day, and an open
// point found before that still told the builder to count an hour.
func TestOpenPointGivesWayToALaterCorrection820(t *testing.T) {
	t.Parallel()
	before := correctionPlan(t)
	after := maps.Clone(before)
	after[PlanContextDir+"/loaf.md"] = strings.Replace(before[PlanContextDir+"/loaf.md"], " It is kept for a year.", "", 1)
	after[PlanAnswersFile] = "- {to: \"1\", did: fixed, in: [plan/context/loaf.md]}\n- {to: \"3\", did: no, why: w}\n"
	state, err := ReadPassState(after)
	if err != nil {
		t.Fatal(err)
	}
	left, err := state.LeftAfterCorrection(before, after)
	if err != nil || len(left.Findings) != 2 {
		t.Fatalf("left are %+v, %v", left.Findings, err)
	}
	if got := left.Findings[0].Change; got != "As far as it fits what `context/loaf.md` says now, which was corrected after this was found: Name the baker." {
		t.Errorf("the open point on the corrected file says %q", got)
	}
	if got := left.Findings[1].Change; got != "It gets warm." {
		t.Errorf("what is wrong and nobody corrected holds as it is, not %q", got)
	}
}

// Payroll and the blood bank (#820): four look-ups hung on a country nobody
// had named. They wait, and the person is asked once.
func TestLookupsWaitForTheCountry820(t *testing.T) {
	t.Parallel()
	const dir, law = PlanContextDir + "/", "\nfield: law"
	plan := func(where, field, person string) PassState {
		files := correctionPlan(t)
		head, _, _ := strings.Cut(files[dir+"loaf.md"], "kind: Record")
		add := func(name, front, text string) {
			files[dir+name+".md"] = strings.Replace(head, "loaf", name, 1) + front + "\n---\n" + text + "\n"
		}
		add("keep-short", "kind: Rule\ncore: rule\nabout: [loaf]\nok: a\nno: b", "Short.")
		for _, name := range []string{"how-long", "how-warm"} {
			add(name, "kind: Question\ncore: question\nabout: [loaf]\nask: world\ndecides: [rule keep-short]\nassume: a day\notherwise: a week\nwhere: "+where+field, "How much?")
		}
		if person != "" {
			add("asked", "kind: Question\ncore: question\nabout: [oven]\nassume: x", person)
		}
		s, err := ReadPassState(files)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, tc := range []struct {
		name, where, field, person string
		lookups, asks              int
	}{
		{"nobody named it", "the country the bakery is in", law, "", 0, 1},
		{"each country", "In each country it sells in.", law, "", 0, 1},
		{"the plan asks already", "the country the bakery is in", law, "Which country is it in?", 0, 0},
		{"it is named", "the country it is in, Belgium", law, "", 2, 0},
		{"it isn't about a country", "the oven's manual", "", "", 2, 0},
		{"what a tomato needs is the same everywhere", "the country it is used in", "", "", 2, 0},
	} {
		s := plan(tc.where, tc.field, tc.person)
		if got := len(s.Lookups()); got != tc.lookups {
			t.Errorf("%s: %d look-ups, want %d", tc.name, got, tc.lookups)
		}
		asks := 0
		for _, f := range s.Leftovers(Reading{}, 1) {
			switch {
			case f.Name == countryQuestion:
				asks++
				if !strings.Contains(f.Text, "`how-long`, `how-warm`") {
					t.Errorf("%s: it doesn't say what waits: %s", tc.name, f.Text)
				}
			case tc.lookups == 0 && !strings.Contains(f.Text, "nobody named it yet"):
				t.Errorf("%s: %s doesn't say what it waits for", tc.name, f.Name)
			}
		}
		if asks != tc.asks {
			t.Errorf("%s: asks %d times for the country, want %d", tc.name, asks, tc.asks)
		}
	}
}
