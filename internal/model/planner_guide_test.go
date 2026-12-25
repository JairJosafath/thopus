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
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// guideExample is a fenced block of PLANNER.md whose info string names a plan
// file, such as ```yaml plan/model.yaml.
var guideExample = regexp.MustCompile("(?ms)^```[a-z]+ (plan/\\S+)\n(.*?)^```$")

// guideExampleFiles returns the guide's example plan, by path.
func guideExampleFiles(t *testing.T, guide string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, m := range guideExample.FindAllStringSubmatch(guide, -1) {
		files[m[1]] = m[2]
	}
	for _, path := range []string{PlanModelFile, PlanChoicesFile, "plan/issues/01-web.md"} {
		if files[path] == "" {
			t.Fatalf("PLANNER.md has no example of %s", path)
		}
	}
	return files
}

// guideExampleCurrent is a first round's namespace: nothing yet, and a catalog
// with the entries the guide's example names. The round takes the idea, so
// it has a new prompt.
func guideExampleCurrent() CurrentModel {
	return CurrentModel{
		Namespace: "shop",
		Problem:   "shop",
		NewPrompt: true,
		Catalog: []CatalogEntry{
			{Side: SideFramework, Name: "react-site", SupportedTypes: []string{TypeStaticSite}},
			{Side: SideFramework, Name: "go-service", SupportedTypes: []string{TypeService}, ReadsOperations: true},
			{Side: SideStandard, Name: "web-standard", SupportedTypes: []string{TypeStaticSite},
				SupportedFrameworks: []string{"react-site"}},
			{Side: SideStandard, Name: "go-standard", SupportedTypes: []string{TypeService},
				SupportedFrameworks: []string{"go-service"}},
			{Side: SideCompute, Name: "k8s", SupportedTypes: []string{TypeService}},
			{Side: SideDeployment, Name: "helm", SupportedTypes: []string{TypeService}},
			{Side: SideConnector, Name: "postgres", SupportedTypes: []string{TypeService}},
			{Side: SideDomain, Name: "webshop", Description: "Sells things online."},
		},
		Bundles:     []Bundle{{Name: "react-web", Framework: "react-site", Standard: "web-standard"}},
		GitProvider: "gitea",
	}
}

// checkGuideExample returns why the example plan fails the plan check, or "".
func checkGuideExample(files map[string]string) string {
	plan, err := ParsePlan(files)
	if err != nil {
		return err.Error()
	}
	var reasons []string
	for _, r := range CheckPlan(plan, guideExampleCurrent()) {
		reasons = append(reasons, r.String())
	}
	return strings.Join(reasons, "\n")
}

// planSpecTags are the yaml field names of every plan spec type, the fields
// the plan check reads.
func planSpecTags() []string {
	var tags []string
	var walk func(reflect.Type)
	walk = func(t reflect.Type) {
		if t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct {
			return
		}
		for f := range t.Fields() {
			name, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
			if name != "" && !slices.Contains(tags, name) {
				tags = append(tags, name)
			}
			walk(f.Type)
		}
	}
	for _, spec := range []any{planText{}, planUnitSpec{}} {
		walk(reflect.TypeOf(spec))
	}
	return tags
}

func TestPlannerGuideExamplePassesThePlanCheck(t *testing.T) {
	t.Parallel()
	files := guideExampleFiles(t, plannerGuideText)
	if reason := checkGuideExample(files); reason != "" {
		t.Fatalf("the example plan of PLANNER.md is refused:\n%s", reason)
	}
	plan, _ := ParsePlan(files)
	for _, kind := range planKinds {
		if !slices.ContainsFunc(plan.Objects, func(o PlanObject) bool { return o.Kind == kind }) {
			t.Errorf("the example plan has no %s", kind)
		}
	}
}

func TestPlannerGuideExampleOrdersItsIssues(t *testing.T) {
	t.Parallel()
	plan, err := ParsePlan(guideExampleFiles(t, plannerGuideText))
	if err != nil {
		t.Fatal(err)
	}
	if got := IssueBlockers(plan.Issues, 3); !slices.Equal(got, []int{2}) {
		t.Fatalf("the web shop's order issue is after %v, want [2]", got)
	}
	order := make([]int, 0, len(plan.Issues))
	for _, issue := range FilingOrder(plan.Issues) {
		order = append(order, issue.N)
	}
	if slices.Index(order, 2) > slices.Index(order, 3) {
		t.Errorf("filing order %v files the order button before the service takes orders", order)
	}
	if !strings.Contains(plannerGuideText, "after: [2]") {
		t.Error("PLANNER.md doesn't show after:")
	}
}

func TestPlannerGuideShowsUses(t *testing.T) {
	t.Parallel()
	for _, want := range []string{"uses: [cel-lens-core]", "go get it at that version.",
		"npm install --save-exact", "uv add"} {
		if !strings.Contains(plannerGuideText, want) {
			t.Errorf("PLANNER.md doesn't show %q", want)
		}
	}
	// #1233: the guide's lines are the operator's, one per ecosystem.
	for _, line := range []string{
		UsesLine(UsedPackage{Ecosystem: EcosystemGo, Name: "thopus.local/<project>/cel-lens-core", Version: "v0.1.0"}),
		UsesLine(UsedPackage{Ecosystem: EcosystemNpm, Name: "<scope>/cel-lens-core", Version: "0.1.0"}),
		UsesLine(UsedPackage{Ecosystem: EcosystemPyPI, Name: "cel-lens-core", Version: "0.1.0", Index: "<index>"}),
	} {
		if !strings.Contains(plannerGuideText, line) {
			t.Errorf("PLANNER.md doesn't show the operator's line %q", line)
		}
	}
}

func TestPlannerGuideExampleHasEveryField(t *testing.T) {
	t.Parallel()
	model := guideExampleFiles(t, plannerGuideText)[PlanModelFile]
	for _, tag := range planSpecTags() {
		if !regexp.MustCompile(`(?m)^\s+` + tag + `:|[{,] ?` + tag + `:`).MatchString(model) {
			t.Errorf("the example plan never writes %s", tag)
		}
	}
}

func TestPlannerGuideExampleWithARenamedFieldIsRefused(t *testing.T) {
	t.Parallel()
	files := guideExampleFiles(t, plannerGuideText)
	for _, tag := range planSpecTags() {
		renamed := maps.Clone(files)
		field := regexp.MustCompile(`\b` + tag + `:`)
		renamed[PlanModelFile] = field.ReplaceAllString(files[PlanModelFile], tag+"Ref:")
		if tag == "name" {
			// metadata.name is a field too; rename only the spec's.
			renamed[PlanModelFile] = strings.ReplaceAll(renamed[PlanModelFile], "metadata:\n  nameRef:", "metadata:\n  name:")
		}
		if checkGuideExample(renamed) == "" {
			t.Errorf("a guide that writes %sRef for %s still passes the plan check", tag, tag)
		}
	}
}

func TestPlannerGuideGivesAgentsOnlyCriteriaTheyCanMeet(t *testing.T) {
	t.Parallel()
	guide := strings.Join(strings.Fields(plannerGuideText), " ")
	for _, rule := range []string{
		"**Give agents only criteria they can meet.**",
		"each criterion is one an agent can meet there and a reviewer can check there",
		"A screenshot of a desktop app no listed environment has, a recording, a run on a phone or other device",
		"labelled `kind/by-hand`",
		// docs/plans/done/test-environments.md, T13: what an environment has is an agent's.
		"What needs a tool one of `model/test-environments.yaml`'s environments has",
		"label its issue with that environment's `label`, such as `env/browser`",
		"Where a text sample serves, ask the agent for that instead",
	} {
		if !strings.Contains(guide, rule) {
			t.Errorf("PLANNER.md doesn't say %q", rule)
		}
	}
	plan, err := ParsePlan(guideExampleFiles(t, plannerGuideText))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(plan.Issues, func(i PlanIssue) bool { return IsByHand(i.Labels) && len(i.After) > 0 }) {
		t.Error("the example plan has no kind/by-hand issue after the agents' work it shows")
	}
}

func TestPlannerGuideAsksForNoTestThatStartsADesktopApp(t *testing.T) {
	t.Parallel()
	guide := strings.Join(strings.Fields(plannerGuideText), " ")
	for _, rule := range []string{
		"**No test starts a desktop app.**",
		"`@vscode/test-electron`",
		"can't run in `make check`, and no criterion asks for one",
		"An extension's tests run without a VS Code window",
		"trying it in a real editor is a `kind/by-hand` issue",
		"unless the project has a test environment with a display",
	} {
		if !strings.Contains(guide, rule) {
			t.Errorf("PLANNER.md doesn't say %q", rule)
		}
	}
}

// TestPlannerGuideSaysWhatIsBigger: the guide says what ships at once under
// a cadence, how to mark it, and that a tending round marks nothing
// (docs/plans/done/release-cadence.md, C8, C9).
func TestPlannerGuideSaysWhatIsBigger(t *testing.T) {
	t.Parallel()
	guide := strings.Join(strings.Fields(plannerGuideText), " ")
	for _, rule := range []string{
		"`release: now` (rule 9)",
		"**Mark only what is bigger `release: now`**",
		"a fix of something broken in the latest release that users hit",
		"or a feature a prompt asks to ship now",
		"A fix of work not yet released, a test, docs or a refactor is never bigger.",
		"now: true # take only: bigger, it ships at once (rule 9)",
		"and never on a skip",
		"mark no issue `release: now`",
		"the factory gives a day of fixes the next patch version",
	} {
		if !strings.Contains(guide, rule) {
			t.Errorf("PLANNER.md doesn't say %q", rule)
		}
	}
}

func TestPlannerGuideLeavesReleasingToTheFactory(t *testing.T) {
	t.Parallel()
	guide := strings.Join(strings.Fields(plannerGuideText), " ")
	for _, rule := range []string{
		"**The factory makes the releases; plan only what goes in them.**",
		"the Crew tags `<folder>/vX.Y.Z`, or `vX.Y.Z` for a Unit at its repository's root", // #662
		"the release workflow builds the release's files on those tags",
		"as `" + ReleaseTag("<prefix>", "vX.Y.Z") + "` with the operator's token",
		"no issue asks agents to tag or publish a release",
		"to change which tags start the release workflow",
		"to put a GitHub token in CI",
		"say in `choices.md` that the factory does it",
	} {
		if !strings.Contains(guide, rule) {
			t.Errorf("PLANNER.md doesn't say %q", rule)
		}
	}
}

// TestPlannerGuideSaysAnOutsideSystemIsNoUnit: the guide tells the planner
// that a system someone else runs is no Unit, which the factory never builds
// (#1150), and how a round names the Problem's Domains (#1760).
func TestPlannerGuideSaysAnOutsideSystemIsNoUnit(t *testing.T) {
	t.Parallel()
	for _, want := range []string{"is no Unit: the factory builds nothing for it",
		"write `plan/domains.yaml`", "A Problem's Domains are picked once"} {
		if !strings.Contains(strings.Join(strings.Fields(plannerGuideText), " "), want) {
			t.Errorf("PLANNER.md doesn't say %q", want)
		}
	}
}

// #1622: the guide tells the planner to prefer a Bundle of catalog.yaml, and
// its example plan has a Unit on one and one on the sides.
func TestPlannerGuidePrefersABundle(t *testing.T) {
	t.Parallel()
	for _, want := range []string{"**Use only the listed catalog, and prefer a Bundle.**",
		"Its `bundles` list the namespace's", "`bundleRef` and none of `frameworkRef`",
		"either `bundleRef` (rule 2) or `frameworkRef`", "never both"} {
		if !strings.Contains(plannerGuideText, want) {
			t.Errorf("PLANNER.md doesn't say %q", want)
		}
	}
	plan, err := ParsePlan(guideExampleFiles(t, plannerGuideText))
	if err != nil {
		t.Fatal(err)
	}
	var onBundle, onSides bool
	for _, o := range plan.Objects {
		if o.Kind != KindUnit {
			continue
		}
		switch {
		case o.Bundle != "" && o.Framework == "" && o.Standard == "" && o.Compute == "" && o.Deployment == "":
			onBundle = true
		case o.Bundle == "" && o.Framework != "":
			onSides = true
		}
	}
	if !onBundle || !onSides {
		t.Errorf("the example plan's Units: on a Bundle %v, on the sides %v; want both", onBundle, onSides)
	}
}

// The guide's example writes context the plan check takes (#501).
func TestPlannerGuideShowsContext(t *testing.T) {
	t.Parallel()
	plan, err := ParsePlan(guideExampleFiles(t, plannerGuideText))
	if err != nil || len(plan.Context) == 0 {
		t.Fatalf("PLANNER.md's example plan has no context: %v", err)
	}
	for _, want := range []string{"plan/context/<name>.md", "`context/`", "reads none of them"} {
		if !strings.Contains(plannerGuideText, want) {
			t.Errorf("PLANNER.md lacks %q", want)
		}
	}
}

// The guide shows a rule the engine takes and finds nothing missing in, and
// names every core there is and nothing else (#807).
func TestPlannerGuideShowsATypedRule(t *testing.T) {
	t.Parallel()
	plan, err := ParsePlan(guideExampleFiles(t, plannerGuideText))
	if err != nil {
		t.Fatal(err)
	}
	status := ReadContext(plan.Context, PlanContextUnits(plan, CurrentModel{})).Status()
	rules := slices.DeleteFunc(slices.Clone(status.Items), func(i ContextItem) bool { return i.Core != coreRule })
	if len(rules) < 2 || status.Wrong > 0 || slices.ContainsFunc(rules, func(i ContextItem) bool { return len(i.Gaps) > 0 }) {
		t.Errorf("PLANNER.md's example rule and choice: %+v", status)
	}
	var cores []string
	for line := range strings.SplitSeq(ontology.Vocabulary(), "\n") {
		if core := vocabularyCore.FindStringSubmatch(line); core != nil && core[1] != "unit" {
			cores = append(cores, "`"+core[1]+"`")
		}
	}
	last := len(cores) - 1
	want := strings.Join(cores[:last], ", ") + " or " + cores[last]
	if guide := strings.Join(strings.Fields(plannerGuideText), " "); len(cores) != 8 || !strings.Contains(guide, want) {
		t.Errorf("PLANNER.md doesn't name %s", want)
	}
}

// vocabularyCore is a line of the engine's vocabulary that starts a core.
var vocabularyCore = regexp.MustCompile(`^  ([a-z]+)(?: \([^)]*\))?: `)

// reshapeExample is PLANNER.md's example of plan/reshape.yaml.
var reshapeExample = regexp.MustCompile("(?ms)^```yaml\n(reshapes:\n.*?)^```$")

// #503: the guide shows a split, a merge and a move in the form the
// operator reads, and says how each goes ahead.
func TestPlannerGuideShowsReshape503(t *testing.T) {
	t.Parallel()
	m := reshapeExample.FindStringSubmatch(plannerGuideText)
	if m == nil {
		t.Fatal("PLANNER.md has no example of plan/reshape.yaml")
	}
	reshapes, err := parseReshapes(m[1])
	if err != nil {
		t.Fatalf("PLANNER.md's plan/reshape.yaml: %v", err)
	}
	kinds := make([]string, 0, len(reshapes))
	for _, r := range reshapes {
		kinds = append(kinds, r.Kind)
	}
	if strings.Join(kinds, ",") != "Split,Merge,Move" {
		t.Fatalf("the example reshapes %v, want a split, a merge and a move", kinds)
	}
	for _, want := range []string{"`plan/reshape.yaml`", "`model/reshapes.yaml`", "`Ask` (the default)",
		"`Off` only when a new prompt", "never by the operator"} {
		if !strings.Contains(plannerGuideText, want) {
			t.Errorf("PLANNER.md lacks %q", want)
		}
	}
}

// #502: the guide tells the planner to start lean and gives the two reference
// sizes, the first-app sample (one Unit) and the webshop (several).
func TestPlannerGuideStartsLean(t *testing.T) {
	t.Parallel()
	guide := strings.Join(strings.Fields(plannerGuideText), " ")
	for _, want := range []string{"## Start lean",
		"**The first round makes one Unit** unless the idea names parts that need more",
		"**Add Domains, test environments and `uses` only when the idea or a later round shows a need,**",
		"**The two reference sizes.**", "the first-app sample, is one Unit",
		"The webshop sample's idea", "is several",
		"Say in `choices.md` how many Units the round starts with and why."} {
		if !strings.Contains(guide, want) {
			t.Errorf("PLANNER.md doesn't say %q", want)
		}
	}
	if strings.Index(guide, "## Start lean") > strings.Index(guide, "## The rules") {
		t.Error("PLANNER.md says to start lean after its rules, want it before them")
	}
}

// The first rerun of the baseline (#820) had a page that counts down to a date
// go from 4 files to 20 and take every pass: the guide asked for each rule as
// a file, and never said that a small idea has none.
func TestPlannerGuideKeepsASmallIdeaWithoutFiles820(t *testing.T) {
	t.Parallel()
	guide := strings.Join(strings.Fields(plannerGuideText), " ")
	small := strings.Index(guide, "A small idea gets no context file at all")
	rules := strings.Index(guide, "as a file of its own with `core: rule`")
	if small < 0 || rules < 0 || small > rules {
		t.Errorf("the guide says a small idea has no file at %d, and asks for a file for each rule at %d: want the first before the second",
			small, rules)
	}
	// #812: nor does choosing how it is built give it one.
	if !strings.Contains(guide, "A small idea (rule 18) in the cluster gets none of this: no choice, and no question about where it runs.") {
		t.Error("the guide doesn't keep a small idea without a choice")
	}
}

// The first plans after #809 (#820) said less about the world than those
// before: the greenhouse lost its note on humidity and mould, and what a source could
// answer, such as how long blood keeps, was asked of the person, so nobody
// looked it up.
func TestPlannerGuideAsksTheWorldInTheFirstPlan820(t *testing.T) {
	t.Parallel()
	guide := strings.Join(strings.Fields(plannerGuideText), " ")
	for _, want := range []string{
		"**Write down what the subject demands.**",
		"what somebody who works in it would miss in your plan",
		"A question that a law, a standard or a handbook answers is `ask: world`, not the person's",
		"Write it in this first plan: a later pass adds questions, and nobody looks those up",
	} {
		if !strings.Contains(guide, want) {
			t.Errorf("PLANNER.md doesn't say %q", want)
		}
	}
}
