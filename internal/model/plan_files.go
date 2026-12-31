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
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The check that `thopus check` makes of a plan before it is handed in (#962;
// docs/plans/done/plan-with-your-own-ai.md, "The client"), from the files of the
// planning repository alone. The operator checks it again, and it knows more;
// so where the files don't tell, nothing is refused here.

// PlanFileCheck is what the files say of a plan.
type PlanFileCheck struct {
	// Refusals are why the operator would refuse it, as far as the files tell.
	Refusals []Refusal
	// Asks is what the plan asks the person, "" when it asks nothing: the
	// round then ends with the question, and nothing else of it is checked.
	Asks string
}

// CheckPlanFiles checks the plan of round in files, a planning repository's by
// path. An error is a repository without the operator's own files.
func CheckPlanFiles(files map[string]string, round int) (PlanFileCheck, error) {
	current, err := readCurrentModel(files)
	if err != nil {
		return PlanFileCheck{}, err
	}
	current.Round = round
	plan, err := ParsePlan(files)
	if err != nil {
		return PlanFileCheck{Refusals: []Refusal{{PlanDir + "/", err.Error()}}}, nil
	}
	if plan.NeedsInput != "" {
		return PlanFileCheck{Asks: OutsidePlan(plan, current, false, "").NeedsInput}, nil
	}
	// What was seen and is in no plan is in the Problem's status alone.
	if after, refusals := ContextAfter(current.Context, plan.Context, plan.ContextChanges); len(refusals) == 0 {
		for id := range contextGraph(after, PlanContextUnits(plan, current)).ClosesUnplanned() {
			current.Unplanned = append(current.Unplanned, id)
		}
	}
	answers, err := checkAnswerFiles(files, plan)
	if err != nil {
		return PlanFileCheck{}, err
	}
	return PlanFileCheck{Refusals: append(CheckOutsidePlan(plan, current), answers...)}, nil
}

// checkAnswerFiles checks the plan's answers against the operator's lists. A
// list that is full may be cut, so an answer to what it doesn't have passes.
func checkAnswerFiles(files map[string]string, plan Plan) ([]Refusal, error) {
	var suggested []suggestionOut
	var failed []failedOut
	var requested []requestOut
	for _, f := range []struct {
		path string
		into any
	}{{WorkspaceSuggestionsFile, &suggested}, {WorkspaceFailedFile, &failed}, {WorkspaceRequestsFile, &requested}} {
		if err := yaml.Unmarshal([]byte(files[f.path]), f.into); err != nil {
			return nil, fmt.Errorf("%s: %w", f.path, err)
		}
	}
	waiting := make([]Suggestion, 0, len(suggested))
	for _, s := range suggested {
		waiting = append(waiting, Suggestion{Unit: s.Unit, Repository: s.Repository, Number: s.Issue, Title: s.Title,
			URL: s.URL, Criteria: s.Criteria})
	}
	if len(suggested) >= MaxWorkspaceSuggestions {
		for _, a := range plan.Answers {
			if a.Answer != AnswerMissing && !slices.ContainsFunc(waiting, func(s Suggestion) bool {
				return s.Unit == a.Unit && s.Number == a.Issue
			}) {
				waiting = append(waiting, Suggestion{Unit: a.Unit, Number: a.Issue, Criteria: true})
			}
		}
	}
	handed := make([]FailedIssue, 0, len(failed))
	for _, f := range failed {
		handed = append(handed, FailedIssue{Unit: f.Unit, Number: f.Issue, Title: f.Title, Kind: f.Kind, Reason: f.Reason,
			Tries: f.Tries, Body: f.Body})
	}
	answered := plan.FailedAnswers
	if len(failed) >= MaxFailedIssues {
		answered = slices.DeleteFunc(slices.Clone(answered), func(a FailedAnswer) bool {
			return !slices.ContainsFunc(handed, func(f FailedIssue) bool { return f.Unit == a.Unit && f.Number == a.Issue })
		})
	}
	took := make([]string, 0, len(requested))
	for _, r := range requested {
		took = append(took, r.Request)
	}
	return slices.Concat(CheckAnswers(plan.Answers, waiting), CheckFailedAnswers(answered, handed),
		CheckRequestAnswers(plan.Requests, took, took, plan.Issues)), nil
}

// What readCurrentModel reads of problem.md, as renderProblem writes it.
var (
	problemTitle     = regexp.MustCompile(`(?m)\A# Problem (\S+)$`)
	problemNamespace = regexp.MustCompile("(?m)^## Namespace\n\nThe Problem's namespace is `([^`]*)`\\.$")
	problemGit       = regexp.MustCompile("(?m)^Every new Unit names `gitProviderRef: \\{name: ([^}]+)\\}`\\.$")
	problemPeople    = regexp.MustCompile(`good for about (\d+) people at the same moment\.(?: (AWS too:))?`)
	problemParallel  = regexp.MustCompile(`(?m)^Each Crew of the Problem builds up to (\d+) issues at once, set on the Problem`)
	problemMode      = regexp.MustCompile(`(?m)^The Problem's autopilot is (On|Off|Ask):`)
	problemPersons   = regexp.MustCompile(`(?m)^The Problem's Git host takes no change to (.+) from an agent\.`)
	inCode           = regexp.MustCompile("`([^`]+)`")
)

// readCurrentModel is the CurrentModel of a planning repository's files, as the
// operator wrote them before the round (ProblemWorkspaceFiles).
func readCurrentModel(files map[string]string) (CurrentModel, error) {
	text := files[ProblemFile]
	// The person's words come first, and may hold anything: the last heading
	// is the operator's.
	at := problemNamespace.FindAllStringSubmatchIndex(text, -1)
	title := problemTitle.FindStringSubmatch(text)
	if title == nil || at == nil {
		return CurrentModel{}, fmt.Errorf("%s isn't as the operator writes it: this is no planning repository, or the file "+
			"was changed; take it from main again", ProblemFile)
	}
	last := at[len(at)-1]
	said, rest := text[:last[0]], text[last[0]:]
	have, err := ReadInstalled(files)
	if err != nil {
		return CurrentModel{}, err
	}
	first := func(re *regexp.Regexp) string {
		if m := re.FindStringSubmatch(rest); m != nil {
			return m[1]
		}
		return ""
	}
	// The file may have been changed since: a number too large for the field
	// counts as none.
	number := func(re *regexp.Regexp) int32 {
		n, err := strconv.ParseInt(first(re), 10, 32)
		if err != nil {
			return 0
		}
		return int32(n)
	}
	idea, prompts, _ := strings.CutLast(said, "\n## Prompts\n\nOldest first. ")
	current := CurrentModel{Problem: title[1], Namespace: text[last[2]:last[3]], GitProvider: first(problemGit),
		Catalog: have.Catalog, Bundles: have.Bundles, Said: []string{idea, prompts},
		NewPrompt:     !slices.Contains(strings.Split(rest, "\n"), TendingHeading) && strings.Contains(said, "(**new**)"),
		SpecParallel:  number(problemParallel),
		ClusterPeople: int(number(problemPeople)), Autopilot: AutopilotMode(first(problemMode)),
		Context: ReadContextDir(files, ContextDir)}
	if m := problemPeople.FindStringSubmatch(rest); m != nil {
		current.AWSAccount = m[2] != ""
	}
	for _, m := range inCode.FindAllStringSubmatch(first(problemPersons), -1) {
		current.PersonPaths = append(current.PersonPaths, m[1])
	}
	for line := range strings.Lines(rest) {
		if names, ok := strings.CutPrefix(strings.TrimSpace(line), DomainsLine+" "); ok {
			current.Domains = strings.Split(strings.TrimSuffix(names, "."), ", ")
		}
	}
	return current, readWorkspaceModel(files, &current)
}

// readWorkspaceModel reads what the operator's files in model/ say into current.
func readWorkspaceModel(files map[string]string, current *CurrentModel) error {
	var units []unitFileOut
	var prefs workspacePreferences
	var reshapes struct {
		Reshapes []workspaceReshape `yaml:"reshapes"`
	}
	var err error
	if current.Objects, err = parsePlanModel(files[WorkspaceModelFile]); err != nil {
		err = fmt.Errorf("%s: %w", WorkspaceModelFile, err)
	}
	for _, f := range []struct {
		path string
		into any
	}{{WorkspaceUnitsFile, &units}, {WorkspacePreferencesFile, &prefs}, {WorkspaceReshapesFile, &reshapes}} {
		if bad := yaml.Unmarshal([]byte(files[f.path]), f.into); bad != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", f.path, bad))
		}
	}
	if err != nil {
		return err
	}
	for _, o := range current.Objects {
		current.ProblemUnits = append(current.ProblemUnits, o.Name)
	}
	for _, u := range units {
		if u.Released {
			current.Released = append(current.Released, u.Name)
		}
		if !slices.Contains(current.ProblemUnits, u.Name) {
			current.OtherUnits = append(current.OtherUnits, u.Name)
		}
	}
	current.Layout = prefs.Layout
	current.Preferences = Preferences(prefs)
	for _, w := range reshapes.Reshapes {
		r := ReshapeRecord{Reshape: Reshape{Into: w.Into, To: w.To, Why: w.Why}, Round: w.Round, Phase: w.Phase}
		switch {
		case w.Split != "":
			r.Kind, r.Unit = ReshapeSplit, w.Split
		case w.Merge != "":
			r.Kind, r.Unit = ReshapeMerge, w.Merge
		default:
			r.Kind, r.Unit = ReshapeMove, w.Move
		}
		current.Reshapes = append(current.Reshapes, r)
	}
	return nil
}
