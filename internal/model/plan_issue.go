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
	"strings"
)

// The issue a round's plan is offered on (#962;
// docs/plans/done/plan-with-your-own-ai.md, step 6): one a round in the Problem's
// planning repository, whose comments are the outside run. The plan's files are
// on the round's branch, and the words that decide are on the Task, never here.

// PlanIssueTitle is the title of a round's issue.
func PlanIssueTitle(round int) string { return fmt.Sprintf("Plan round %d", round) }

// planIssueMarker is the line that ties an issue to its round, so one that the
// operator opened and had no time to record is found again.
func planIssueMarker(problem string, round int) string {
	return fmt.Sprintf("<!-- thopus-plan: %s/%d -->", problem, round)
}

// IsPlanIssueBody reports whether body is the one the operator gives the round's
// issue, whole: one that somebody else wrote around the marker is not taken for it,
// as the agent reads what is there.
func IsPlanIssueBody(body, problem string, round int) bool {
	return strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n")) == strings.TrimSpace(PlanIssueBody(problem, round))
}

// PlanIssueBody is the body of a round's issue.
func PlanIssueBody(problem string, round int) string {
	return fmt.Sprintf("Round %d of %s is planned by an agent outside the cluster. thopus offers it the work in a "+
		"comment here, and the agent answers with `thopus`. The plan is on branch `%s`.\n\nA person reads the plan and "+
		"approves it, or asks for changes, on the app's page in thopus. A comment or a review here decides nothing, and "+
		"thopus closes this issue when the plan is done.\n\n%s\n", round, problem, PlanBranch(round),
		planIssueMarker(problem, round))
}

// PlannerFacts is what decides whether a round's Plan Task still fits the planner
// its Problem names.
type PlannerFacts struct {
	// Phase is the Task's, and Fixed whether it is no plan of a prompt's round:
	// a tending round, a pass or a draft, which stays with its Agent.
	Phase string
	Fixed bool
	// Agent and Issue are what the Task names.
	Agent string
	Issue int
	// Approved is whether a person's approval of its plan is recorded.
	Approved bool
	// Planner is the Agent the Problem names, whether it is Outside, and whether
	// it is Missing.
	Planner          string
	Outside, Missing bool
	// OpenIssue is the round's issue that the Problem has on record, 0 for none.
	OpenIssue int
}

// ReplacesPlanner reports whether the round starts again with the planner the
// Problem names now (*Let another agent plan*): the Task's run is one outside, or
// the new planner is, as a Task keeps its Agent and its issue for life. Between
// two planners inside the cluster nothing changes: the round's Task finishes. A
// plan that waits for a person is dropped with its Task, unless they approved it
// already. A planner that is missing replaces nobody.
func ReplacesPlanner(f PlannerFacts) bool {
	switch {
	case f.Phase == TaskMerged, f.Phase == TaskFailed, f.Fixed, f.Missing, f.Approved:
		return false
	case f.Issue == 0:
		return f.Outside
	}
	return !f.Outside || f.Agent != f.Planner || f.Issue != f.OpenIssue
}
