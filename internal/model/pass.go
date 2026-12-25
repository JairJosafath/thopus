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
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// The passes of a planning round (#809; docs/design.md, "At most three
// passes"). A round whose plan writes typed files has the operator make that
// ontology better in at most three passes before the plan is applied. The
// operator counts them and decides what comes next; no agent does.

// MaxPasses is how many passes a round has at most. It is no setting: a
// fourth would only read the third's mistakes.
const MaxPasses = 3

// A PassStep is one run of a pass.
type PassStep string

// The steps, in the only order they come.
const (
	// StepClose has the planner close what is missing.
	StepClose PassStep = "close"
	// StepLookUp has experts answer questions about the world (#810).
	StepLookUp PassStep = "look-up"
	// StepRead has a fresh agent read all of it.
	StepRead PassStep = "read"
	// StepAsk has the planner work in what was found, and leave one short list
	// of questions for the person.
	StepAsk PassStep = "ask"
	// StepReadAgain has a fresh agent read what the last pass changed, since
	// #805's last pass made a new contradiction that nobody read. What it finds
	// goes along as questions with an assumption, and to no further pass; only
	// what is wrong is corrected first.
	StepReadAgain PassStep = "read-again"
	// StepCorrect has the planner correct or remove the sentences that reading
	// found wrong, and nothing else (#820). Without one it doesn't run.
	StepCorrect PassStep = "correct"
)

type passStep struct {
	Step PassStep
	Pass int
}

// passSteps are the steps with the pass each is part of. NextPassStep only
// ever goes down this list, so nothing an agent says makes a round longer.
var passSteps = []passStep{{StepClose, 1}, {StepLookUp, 2}, {StepRead, 2}, {StepAsk, MaxPasses},
	{StepReadAgain, MaxPasses}, {StepCorrect, MaxPasses}}

// PassOf is the pass a step is part of, from 1.
func PassOf(step PassStep) int {
	for _, s := range passSteps {
		if s.Step == step {
			return s.Pass
		}
	}
	return 0
}

// ByAgent reports whether a step is one run of the planner's Agent.
func (s PassStep) ByAgent() bool { return PassOf(s) > 0 }

// ReadsFresh reports whether a step is the fresh reader's.
func (s PassStep) ReadsFresh() bool { return s == StepRead || s == StepReadAgain }

// A PassStepDone is a step that is over.
type PassStepDone struct {
	Step PassStep
	// Failed says it ran out of tries: the round goes on with the plan before it.
	Failed bool
	// Closed is how many gaps StepClose closed.
	Closed int
	// Changed says it left other typed files than it got.
	Changed bool
}

// PassFacts is what the next step depends on, as the operator sees it.
type PassFacts struct {
	// Done are the round's steps so far.
	Done []PassStepDone
	// Typed says the round's plan writes or changes a typed file, and
	// Gaps how many gaps it brings that are open.
	Typed bool
	Gaps  int
	// Lookups is how many questions there are to look up, 0 when nobody can.
	Lookups int
	// Items is how much the last pass has to work in (PassItems).
	Items int
	// Wrong is how much the last reading found wrong (WrongItems).
	Wrong int
	// NoMoney says the day's budget is spent. A pass doesn't wait for the next
	// day, as the plan it would make better is good enough to apply.
	NoMoney bool
}

// DefaultCorrectionTries is how often the planner may try to correct what the
// last reading found wrong, where nobody set it: once, and once more when the
// operator refused that.
const DefaultCorrectionTries = 2

// NextPassStep is the step a round takes next, or "" when its passes are over,
// and then why.
func NextPassStep(f PassFacts) (step PassStep, over string) {
	at := 0
	if len(f.Done) > 0 {
		last := f.Done[len(f.Done)-1]
		at = 1 + slices.IndexFunc(passSteps, func(s passStep) bool { return s.Step == last.Step })
		switch {
		case last.Failed:
			return "", fmt.Sprintf("pass %d failed, so the plan stays as it was before it", PassOf(last.Step))
		case last.Step == StepClose && last.Closed == 0:
			return "", "the first pass closed nothing"
		}
	}
	if !f.Typed {
		return "", "the plan writes no typed file"
	}
	for _, s := range passSteps[at:] {
		wants := false
		switch s.Step {
		case StepClose:
			wants = f.Gaps > 0
		case StepLookUp:
			wants = f.Lookups > 0
		case StepRead:
			wants = true
		case StepAsk:
			wants = f.Items > 0
		case StepReadAgain:
			wants = len(f.Done) > 0 && f.Done[len(f.Done)-1].Step == StepAsk && f.Done[len(f.Done)-1].Changed
		case StepCorrect:
			wants = len(f.Done) > 0 && f.Done[len(f.Done)-1].Step == StepReadAgain && f.Wrong > 0
		}
		switch {
		case wants && f.NoMoney:
			return "", "the day's budget is spent"
		case wants:
			return s.Step, ""
		}
	}
	if len(f.Done) > 0 && PassOf(f.Done[len(f.Done)-1].Step) == MaxPasses {
		return "", "three passes are the most"
	}
	return "", "the reader found nothing a builder would trip over"
}

// ChangedTyped are the names of the typed files that are new or other than
// before, sorted; one that went isn't there to name.
func ChangedTyped(before, after []ContextFile) []string {
	was := map[string]string{}
	for _, f := range before {
		was[f.Name] = f.Text
	}
	var out []string
	for _, f := range typedFiles(after) {
		if text, ok := was[f.Name]; !ok || text != f.Text {
			out = append(out, f.Name)
		}
	}
	slices.Sort(out)
	return out
}

// PassGap is a gap a round brings, with the three ways out of it.
type PassGap struct{ About, Key, Text string }

// RoundGaps are the open gaps a round brings to main's context. What was
// missing before it is not its to answer for, and a question isn't a gap here.
func RoundGaps(main, after []ContextFile, units []ontology.Unit) []PassGap {
	older := map[PassGap]bool{}
	for _, g := range contextGaps(main, units) {
		older[g] = true
	}
	return slices.DeleteFunc(contextGaps(after, units), func(g PassGap) bool { return older[g] })
}

func contextGaps(context []ContextFile, units []ontology.Unit) []PassGap {
	graph := contextGraph(context, units)
	if graph == nil {
		return nil
	}
	var out []PassGap
	for _, g := range graph.OpenGaps(ontology.View{}) {
		if g.Sort == ontology.SortGap {
			out = append(out, PassGap{About: g.About, Key: g.Key, Text: oneParagraph(g.Text)})
		}
	}
	return out
}

// MaxQuestions is how many questions a round leaves for the person: one short list.
const MaxQuestions = 7

// leftoverPrefix starts the name of a question the operator makes of a
// finding no pass worked in.
const leftoverPrefix = "read-"

// QuestionsForPerson are the open questions of a context as Needs you
// entries, the planner's own before those left of a reading, at most
// MaxQuestions, and how many there are in all. None blocks anything: each says
// what the plan goes on. A question about the world is none of them: a source
// answers it, not the person (#820).
func QuestionsForPerson(context []ContextFile, units []ontology.Unit) ([]NeedsYou, int) {
	graph := contextGraph(context, units)
	if graph == nil {
		return nil, 0
	}
	return questionsForPerson(graph)
}

// Questions are the same of a context that was read.
func (r ContextReading) Questions() []NeedsYou {
	out, _ := questionsForPerson(r.graph)
	return out
}

func questionsForPerson(graph *ontology.Graph) ([]NeedsYou, int) {
	all := slices.DeleteFunc(graph.Questions(), func(q ontology.Question) bool { return q.World })
	slices.SortStableFunc(all, func(a, b ontology.Question) int {
		left := func(q ontology.Question) int {
			switch {
			case q.ID == countryQuestion: // look-ups wait for it
				return -1
			case strings.HasPrefix(q.ID, leftoverPrefix):
				return 1
			}
			return 0
		}
		return cmp.Compare(left(a), left(b))
	})
	out := make([]NeedsYou, 0, min(len(all), MaxQuestions))
	for _, q := range all[:min(len(all), MaxQuestions)] {
		n := NeedsYou{Kind: AttentionQuestion, Name: q.ID, Question: oneParagraph(q.Text),
			Why: "Nothing waits for it. Answer when it should be otherwise."}
		if q.Assume != "" {
			n.Recommend = "We go on with: " + oneParagraph(q.Assume)
		}
		out = append(out, n)
	}
	return out, len(all)
}
