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
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// The game of the tests below: one idea, a page that keeps the best scores.
const scoresIdea = "A web page where players send in their score and see the ten best. We have an AWS account you can use."

func routeFile(name, tells, answer, assume string) string {
	s := "---\nkind: Question\ncore: question\nname: " + name + "\ntells: " + tells + "\nabout: [scores]\nassume: " + assume + "\n"
	if answer != "" {
		s += "answer: " + answer + "\n"
	}
	return s + "---\nWhat about " + tells + "?\n"
}

func choiceText(name, decides, picks, over string, more ...string) string {
	unit := strings.Fields(decides)[1]
	return "---\nkind: Choice\ncore: rule\nname: " + name + "\ndecides: [" + decides + "]\npicks: " + picks + "\nover: [\"" + over + "\"]\n" +
		strings.Join(more, "\n") + "\nunits: [" + unit + "]\n---\nThis is how it is built.\n"
}

// scoresPlan is a first round's plan for the game, with one service on a
// Framework, and these files in plan/context/.
func scoresPlan(t *testing.T, framework string, files map[string]string) Plan {
	t.Helper()
	all := map[string]string{
		PlanModelFile:   strings.ReplaceAll(strings.TrimPrefix(unitDoc("scores", ""), "---\n"), "go-service", framework),
		PlanChoicesFile: "- One service\n", PlanSummaryFile: "One service.\n",
	}
	for name, text := range files {
		all[choiceFile(name)] = text
	}
	plan, err := ParsePlan(all)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func scoresCurrent(main map[string]string) CurrentModel {
	files := map[string]string{}
	for name, text := range main {
		files[ContextDir+"/"+name+".md"] = text
	}
	return CurrentModel{Namespace: "game", Problem: "shop", GitProvider: shopGit, NewPrompt: true, Said: []string{scoresIdea},
		Context: ReadContextDir(files, ContextDir), Catalog: []CatalogEntry{
			{Side: SideFramework, Name: "go-service", SupportedTypes: []string{TypeService}},
			{Side: SideFramework, Name: "aws-fargate-ts", SupportedTypes: []string{TypeService}, DeploysItself: true},
			{Side: SideConnector, Name: "postgres", SupportedTypes: []string{TypeService}},
		}}
}

func reasons(refusals []Refusal) string {
	all := make([]string, len(refusals))
	for i, r := range refusals {
		all[i] = r.String()
	}
	return strings.Join(all, "\n")
}

// #812: the same idea goes another way when one fact is another, and the plan
// check holds a plan to it: what is right for ten is refused for a million.
func TestOneIdeaTwoRoutes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ people, route, framework, other string }{
		{"10", ontology.RouteKubernetes, "go-service", "aws-fargate-ts"},
		{"a million", ontology.RouteAWS, "aws-fargate-ts", "go-service"},
	} {
		t.Run(tc.people, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"how-many": routeFile("how-many", ontology.TellsPeople, "", tc.people),
				"account":  routeFile("account", ontology.TellsAccount, "\"yes\"", "\"no\""),
			}
			graph := contextGraph(ReadContextDir(map[string]string{ContextDir + "/how-many.md": files["how-many"],
				ContextDir + "/account.md": files["account"]}, ContextDir), []ontology.Unit{{Name: "scores"}})
			advice := AdviseRoute(TypeService, graph.Told(), false, 0)
			if advice.Picks != tc.route || !slices.Contains(advice.On, "how-many") {
				t.Fatalf("AdviseRoute() = %+v, want %s because of how-many", advice, tc.route)
			}
			choose := func(picks, over string) map[string]string {
				all := maps.Clone(files)
				all["scores-route"] = choiceText("scores-route", "route scores", picks, over, "because: [account]", "assumes: [how-many]",
					`said: "we have an AWS account you can use"`)
				return all
			}
			if got := CheckPlan(scoresPlan(t, tc.framework, choose(tc.route, "the other: it fits less")), scoresCurrent(nil)); len(got) > 0 {
				t.Errorf("the plan that follows the answers is refused:\n%s", reasons(got))
			}
			other := ontology.RouteKubernetes
			if tc.route == other {
				other = ontology.RouteAWS
			}
			got := reasons(CheckPlan(scoresPlan(t, tc.other, choose(other, "nothing: it is fine")), scoresCurrent(nil)))
			if !strings.Contains(got, "the answers point at "+tc.route) {
				t.Errorf("the plan that goes the other way says no word of it, and is refused with: %q", got)
			}
			if got := CheckPlan(scoresPlan(t, tc.other, choose(other, tc.route+": the team knows the other")), scoresCurrent(nil)); len(got) > 0 {
				t.Errorf("the plan that goes the other way and says why is refused:\n%s", reasons(got))
			}
		})
	}
}

// #812: how many people one cluster is good for is the user's to set. Another
// number sends the same idea another way, in the plan check and in what the
// planner reads; without one, it is as it was.
func TestTheClusterIsAsLargeAsTheUserSays(t *testing.T) {
	t.Parallel()
	const people = 50_000
	for _, tc := range []struct {
		set, good int
		route     string
	}{
		{0, 10_000, ontology.RouteAWS},
		{DefaultClusterPeople, 10_000, ontology.RouteAWS},
		{people, people, ontology.RouteKubernetes}, // as many as it is good for still fit
		{people - 1, people - 1, ontology.RouteAWS},
	} {
		t.Run(strconv.Itoa(tc.set), func(t *testing.T) {
			t.Parallel()
			told := map[string]ontology.Told{ontology.TellsPeople: {By: "how-many", Value: strconv.Itoa(people)}}
			if got := AdviseRoute(TypeService, told, true, tc.set); got.Picks != tc.route {
				t.Errorf("AdviseRoute() = %+v, want %s", got, tc.route)
			}
			for route, framework := range map[string]string{ontology.RouteKubernetes: "go-service", ontology.RouteAWS: "aws-fargate-ts"} {
				current := scoresCurrent(nil)
				current.AWSAccount, current.ClusterPeople = true, tc.set
				got := reasons(CheckPlan(scoresPlan(t, framework, map[string]string{
					"how-many": routeFile("how-many", ontology.TellsPeople, "", strconv.Itoa(people))}), current))
				if refused := strings.Contains(got, "the answers point at "+tc.route); refused != (route != tc.route) {
					t.Errorf("a plan on %s is refused with %q, and %s is right", route, got, tc.route)
				}
			}
			md := renderProblem(ProblemWorkspace{Problem: "shop", ClusterPeople: tc.set, AWSAccount: true})
			for _, want := range []string{fmt.Sprintf("good for about %d people", tc.good), fmt.Sprintf("context route -aws -people %d TYPE", tc.good)} {
				if !strings.Contains(md, want) {
					t.Errorf("problem.md doesn't say %q:\n%s", want, md)
				}
			}
		})
	}
}

func TestAdviseRoute(t *testing.T) {
	t.Parallel()
	said := func(value string) ontology.Told { return ontology.Told{By: "q-" + plainWords(value), Value: value} }
	guess := func(value string) ontology.Told { return ontology.Told{By: "q", Value: value, Assumed: true} }
	for name, tc := range map[string]struct {
		typ     string
		told    map[string]ontology.Told
		account bool
		picks   string
		never   string
		asks    bool
	}{
		"nothing is known":              {typ: TypeService, picks: ontology.RouteKubernetes},
		"a command":                     {typ: TypeCLI, account: true, picks: ontology.RouteDevice},
		"an account and few people":     {typ: TypeService, account: true, picks: ontology.RouteKubernetes, told: map[string]ontology.Told{"people": said("200")}},
		"an account and a crowd":        {typ: TypeService, account: true, picks: ontology.RouteAWS, told: map[string]ontology.Told{"people": said("1,000,000")}},
		"a crowd and no word of one":    {typ: TypeService, picks: ontology.RouteKubernetes, asks: true, told: map[string]ontology.Told{"people": said("2m")}},
		"an account is only assumed":    {typ: TypeService, picks: ontology.RouteKubernetes, asks: true, told: map[string]ontology.Told{"people": said("2m"), "account": guess("yes")}},
		"no account":                    {typ: TypeService, picks: ontology.RouteKubernetes, never: ontology.RouteAWS, told: map[string]ontology.Told{"people": said("2m"), "account": said("No.")}},
		"an account and no cluster":     {typ: TypeWorker, picks: ontology.RouteAWS, never: ontology.RouteKubernetes, told: map[string]ontology.Told{"account": said("yes, ours"), "cluster": said("no")}},
		"it stays inside":               {typ: TypeService, account: true, picks: ontology.RouteKubernetes, never: ontology.RouteAWS, told: map[string]ontology.Told{"people": said("2m"), "inside": said("yes")}},
		"it stays inside, we think":     {typ: TypeService, account: true, picks: ontology.RouteKubernetes, told: map[string]ontology.Told{"inside": guess("yes")}},
		"an answer that says no number": {typ: TypeService, account: true, picks: ontology.RouteKubernetes, told: map[string]ontology.Told{"people": said("our members")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := AdviseRoute(tc.typ, tc.told, tc.account, 0)
			if got.Picks != tc.picks || got.Never != tc.never || (got.Ask != "") != tc.asks || got.Why == "" {
				t.Errorf("AdviseRoute() = %+v", got)
			}
		})
	}
}

func TestPeopleIn(t *testing.T) {
	t.Parallel()
	for s, want := range map[string]float64{"10": 10, "about 200 a day": 200, "1,000,000": 1e6, "1.000.000": 1e6, "1.5 million": 1.5e6,
		"20k": 20000, "a million": 1e6, "ten": 10, "thousands": 1000, "50 to 100": 100, "our members": -1, "": -1} {
		if got, ok := peopleIn(s); ok != (want >= 0) || ok && got != want {
			t.Errorf("peopleIn(%q) = %v, %v, want %v", s, got, ok, want)
		}
	}
}

func TestCheckPlanChecksChoices(t *testing.T) {
	t.Parallel()
	const consent = `said: "you can use"`
	yes := routeFile("account", ontology.TellsAccount, "\"yes\"", "\"no\"")
	for name, tc := range map[string]struct {
		framework string
		files     map[string]string
		main      map[string]string
		change    func(*CurrentModel)
		want      string
	}{
		"a small idea needs no choice": {framework: "go-service"},
		"AWS and nobody said yes":      {framework: "aws-fargate-ts", want: "takes an account"},
		"AWS and the project ships there": {framework: "aws-fargate-ts",
			change: func(c *CurrentModel) { c.AWSAccount = true }},
		"AWS and the person's words": {framework: "aws-fargate-ts",
			files: map[string]string{"r": choiceText("r", "route scores", "aws", "kubernetes: they asked", consent)}},
		"AWS and words nobody wrote": {framework: "aws-fargate-ts", want: "not in the idea or a prompt",
			files: map[string]string{"r": choiceText("r", "route scores", "aws", "kubernetes: they asked", `said: "please spend it"`)}},
		"AWS and an answer on main": {framework: "aws-fargate-ts", main: map[string]string{"account": yes},
			files: map[string]string{"account": yes, "r": choiceText("r", "route scores", "aws", "kubernetes: they asked", "because: [account]")}},
		"AWS and an answer the plan gives itself": {framework: "aws-fargate-ts", want: "takes an account",
			files: map[string]string{"account": yes, "r": choiceText("r", "route scores", "aws", "kubernetes: they asked", "because: [account]")}},
		"an answer in a round without the person": {framework: "go-service", want: "answers for the person",
			change: func(c *CurrentModel) { c.NewPrompt = false },
			files:  map[string]string{"account": yes, "r": choiceText("r", "route scores", "kubernetes", "aws: too much", "because: [account]")}},
		"it needs money": {framework: "go-service", want: "only the person can say yes",
			files: map[string]string{"account": routeFile("account", "account", "", "\"no\""),
				"d": choiceText("d", "data scores", "a paid store", "a file: too slow", "needs: money", "assumes: [account]")}},
		"the choice and the Framework differ": {framework: "go-service", want: "make them say the same",
			files: map[string]string{"r": choiceText("r", "route scores", "aws", "kubernetes: they asked", consent)}},
		"the choice and the Connectors differ": {framework: "go-service", want: "connectorRefs",
			files: map[string]string{"d": choiceText("d", "data scores", "postgres", "a file: it gets lost", consent)}},
		"it doesn't say what it rests on": {framework: "go-service", want: "rests on account",
			files: map[string]string{"account": routeFile("account", "account", "\"no\"", "\"no\""),
				"r": choiceText("r", "route scores", "kubernetes", "aws: too much", consent)}},
		"the answer rules it out": {framework: "aws-fargate-ts", want: "rules that out", change: func(c *CurrentModel) { c.AWSAccount = true },
			files: map[string]string{"in": routeFile("in", "inside", "\"yes\"", "\"no\"")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			current := scoresCurrent(tc.main)
			if tc.change != nil {
				tc.change(&current)
			}
			got := reasons(CheckPlan(scoresPlan(t, tc.framework, tc.files), current))
			if (got == "") != (tc.want == "") || !strings.Contains(got, tc.want) {
				t.Errorf("refused with %q, want %q", got, tc.want)
			}
		})
	}
}

// #812: fewest parts first. All Units but one need a reason, whatever the order
// they were made in, as a restart checks a plan that is half made.
func TestAPartMoreNeedsAReason(t *testing.T) {
	t.Parallel()
	files := happyFiles()
	delete(files, "plan/context/web-part.md")
	check := func(files map[string]string, objects []PlanObject) string {
		plan, err := ParsePlan(files)
		if err != nil {
			t.Fatal(err)
		}
		current := happyCurrent()
		current.Objects = objects
		return reasons(CheckPlan(plan, current))
	}
	api := happyCurrent().Objects
	if got := check(files, api); !strings.Contains(got, "Unit/web: is a part more") {
		t.Errorf("a second part without a reason is refused with %q", got)
	}
	if got := check(happyFiles(), api); got != "" {
		t.Errorf("a second part with a reason is refused: %s", got)
	}
	plan, _ := ParsePlan(happyFiles())
	if got := check(happyFiles(), plan.Objects[1:]); got != "" {
		t.Errorf("the first part is refused once the second is there: %s", got)
	}
}

// #812: overruling a choice leaves all others that don't rest on it.
func TestOverrulingAChoice(t *testing.T) {
	t.Parallel()
	const over = "none: there has to be one"
	main := map[string]string{
		"store": choiceText("store", "data scores", "a file", "postgres: more to run", `said: "their score"`),
		"words": choiceText("words", "language scores", "go", over, "because: [store]"),
		"why":   choiceText("why", "unit scores", "a part", over, "because: [words]"),
		"alone": choiceText("alone", "route scores", "kubernetes", "aws: too much", `said: "a web page"`),
	}
	current := scoresCurrent(main)
	objects := scoresPlan(t, "go-service", nil).Objects
	current.Objects = objects
	again := func(files map[string]string, change func(*CurrentModel)) string {
		c := current
		if change != nil {
			change(&c)
		}
		return reasons(CheckPlan(scoresPlan(t, "go-service", files), c))
	}
	prompt := func(c *CurrentModel) { c.Said = append(slices.Clone(c.Said), "Put the scores in a real database.") }
	overruled := choiceText("store", "data scores", "a database", "a file: they want more", `said: "a real database"`)

	if got := again(map[string]string{"store": choiceText("store", "data scores", "a database", "a file: better", `said: "their score"`),
		"words": main["words"]}, nil); !strings.Contains(got, "while nothing it rests on changed") {
		t.Errorf("a change without a reason is refused with %q", got)
	}
	got := again(map[string]string{"store": overruled}, prompt)
	if !strings.Contains(got, "words.md: rests on store") || strings.Contains(got, "why.md") || strings.Contains(got, "alone.md") {
		t.Errorf("only words rests on store itself, and it says %q", got)
	}
	still := strings.Replace(main["words"], "picks: go", "picks: go\nlooked: a database is as easy from go", 1)
	if got := again(map[string]string{"store": overruled, "words": still}, prompt); got != "" {
		t.Errorf("a round that looked again is refused: %s", got)
	}

	// The same by the person's own hand, between two rounds.
	units := []ontology.Unit{{Name: "scores"}}
	after, _, did, refusal := ChangeContext(current.Context, current.Context, units,
		`- {set: store, key: picks, value: a database, why: "I want one"}`)
	if refusal != "" {
		t.Fatal(refusal)
	}
	marked := []string{}
	for _, f := range after {
		if strings.Contains(f.Text, "again: [store]") {
			marked = append(marked, f.Name)
		}
	}
	if !slices.Equal(marked, []string{"words"}) || !strings.Contains(did, "looks again at words") {
		t.Errorf("marked %v for another look, want words alone; it says %q", marked, did)
	}
	if gaps := fmt.Sprint(contextGraph(after, units).OpenGaps(ontology.View{})); !strings.Contains(gaps, "look-again store") {
		t.Errorf("the gaps don't say it: %s", gaps)
	}
}
