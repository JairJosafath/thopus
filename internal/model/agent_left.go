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
	"time"
)

// Work whose outside Agent its Crew stopped naming (#985). A Task keeps its
// Agent for life, so the work can't change hands inside the Task: it waits
// the Agent's grace, for a slip in a form to be put right, then ends, and the
// Crew starts the issue again with the Agent it names now, which goes on from
// the pull request or the branch. What the Agent handed in before the drop is
// checked, reviewed and merged as any: that needs nothing more of it.

// ReasonAgentLeftCrew is the reason of a Task whose outside Agent no Crew
// names any more: of its wait for the Agent to be named again, and of its end,
// which costs its issue no try.
const ReasonAgentLeftCrew = "AgentLeftCrew"

// EndLeft is why the engine ends a run whose Agent no Crew names any more. It
// closes the run at once, whoever's claim still holds (replayMarkers).
const EndLeft = "left"

// CostsNoTry reports whether a Task that failed for reason costs its issue no
// try: its CI runner's fault, or its outside Agent taken out of the Crew.
func CostsNoTry(reason string) bool { return RunnerFault(reason) || reason == ReasonAgentLeftCrew }

// AgentLeftFacts is what becomes of a Task whose outside Agent no Crew
// names depends on.
type AgentLeftFacts struct {
	Phase string
	// Stuck means nothing of the Task can go on, handed in or not: its Agent
	// was deleted, or may not have the job any more.
	Stuck bool
	// Answered means the Agent answered its run before the drop.
	Answered bool
	// Since is when the operator first saw the drop, and Grace how long the
	// Task waits from then for the Agent to be named again.
	Since time.Time
	Grace time.Duration
	Now   time.Time
}

// AgentLeftStep is what a Task does once no Crew names its outside Agent.
type AgentLeftStep string

const (
	// AgentLeftGoOn: the work is handed in, and goes on to its merge.
	AgentLeftGoOn AgentLeftStep = "GoOn"
	// AgentLeftWait: the Agent may be named again until the grace is past.
	AgentLeftWait AgentLeftStep = "Wait"
	// AgentLeftEnd: the Task ends, and its issue goes back to the Crew.
	AgentLeftEnd AgentLeftStep = "End"
)

// NextAgentLeft decides the step. Only a Task that needs its Agent to write
// waits and ends: one not started, or whose round is the Agent's.
func NextAgentLeft(f AgentLeftFacts) AgentLeftStep {
	writes := f.Phase == TaskPending || f.Phase == TaskImplementing
	switch {
	case !f.Stuck && (!writes || f.Answered):
		return AgentLeftGoOn
	case f.Now.Before(f.Since.Add(f.Grace)):
		return AgentLeftWait
	}
	return AgentLeftEnd
}

// spotJob is a spot as a person reads it.
func spotJob(spot Spot) string {
	if spot == SpotSpecWriter {
		return "spec writer"
	}
	return string(spot)
}

// AgentLeftGoesOn says on the Task that no Crew names its Agent, whose work is
// handed in.
func AgentLeftGoesOn(unit string, spot NamedSpot) string {
	return fmt.Sprintf("No Crew of Unit %s names Agent %s as its %s any more; what it handed in goes on",
		unit, spot.Agent, spotJob(spot.Spot))
}

// AgentLeftWaits is the wait's message: what stopped, how long the work is
// kept, and how to keep it.
func AgentLeftWaits(unit string, spot NamedSpot, until time.Time) string {
	return fmt.Sprintf("No Crew of Unit %s names Agent %s as its %s any more, so its work stands still. Name it "+
		"there again before %s and the work goes on; after that this Task ends and the Crew starts the work again "+
		"with the agent it names now", unit, spot.Agent, spotJob(spot.Spot), until.UTC().Format("15:04 UTC"))
}

// AgentLeftEnds is why the Task ended, on the Task, its issue and its pull
// request. pull is the address of its open pull request and branch the
// branch it worked on, empty for none; again whether a Crew starts the work
// again by itself.
func AgentLeftEnds(unit string, spot NamedSpot, pull, branch string, again bool) string {
	s := fmt.Sprintf("No Crew of Unit %s names Agent %s as its %s any more, so its work ended here.",
		unit, spot.Agent, spotJob(spot.Spot))
	kept := ""
	switch {
	case pull != "":
		kept = " Its pull request " + pull + " stays"
	case branch != "":
		kept = " What it pushed stays on branch " + branch
	}
	switch {
	case again && kept != "":
		s += kept + ", and the agent the Crew names now goes on from there."
	case again:
		s += " The Crew starts it again with the agent it names now."
	case kept != "":
		s += kept + ", for the next try to go on from."
	}
	return s + " This doesn't count as a try."
}

// LeftBranchFeedback is what the try that goes on from a left Agent's branch
// is told in its first round.
func LeftBranchFeedback(agent string) string {
	return fmt.Sprintf("Agent %s began this work and left it unfinished: its commits, if it pushed any, are on this "+
		"branch and nobody has reviewed them. Read them first, keep what is right, and finish the issue.", agent)
}

// LeftTry is an issue's earlier try whose branch a new one may go on from.
type LeftTry struct {
	Name    string
	Created int64
	// Left means it ended AgentLeftCrew, Branch the branch it worked on.
	Left   bool
	Branch string
}

// LeftBranch is the try whose branch the try task, made at created, goes on
// from: the newest of the issue's earlier tries, when its Agent left it. A
// later try that ended another way had its own go at the issue, so nothing
// older is taken up.
func LeftBranch(task string, created int64, tries []LeftTry) (LeftTry, bool) {
	var newest LeftTry
	for _, t := range tries {
		before := t.Created < created || t.Created == created && t.Name < task
		if t.Name == task || !before {
			continue
		}
		if newest.Name == "" || t.Created > newest.Created || t.Created == newest.Created && t.Name > newest.Name {
			newest = t
		}
	}
	return newest, newest.Left && newest.Branch != ""
}
