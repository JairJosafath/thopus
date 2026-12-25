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
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
)

// A whole round, as the operator drives it (docs/design.md, "At most three
// passes"): the plan, then its passes. What comes next, what a step may do
// and what is left as a question is internal/model's, which the operator asks too.

// planTries is the maxRounds of the chart's planner: how often a step may
// answer, each time with what was wrong.
const planTries = 3

// triesOf is how often a step may try, as in the operator.
func triesOf(step model.PassStep) int {
	if step == model.StepCorrect {
		return model.DefaultCorrectionTries
	}
	return planTries
}

// call is a step of a round: the plan itself, whose Step is empty, or a pass's.
type call struct {
	Step    model.PassStep `json:"step,omitempty"`
	USD     float64        `json:"usd"`
	Minutes float64        `json:"minutes"`
	// Refused are the reasons its earlier tries were sent back, and Failed the
	// last one when it ran out of them.
	Refused []string `json:"refused,omitempty"`
	Failed  string   `json:"failed,omitempty"`
	// RefusedFiles are what each try that was a right plan, and still refused,
	// had changed: without them nobody can tell whether a rule refuses too much (#820).
	RefusedFiles []map[string]string `json:"refusedFiles,omitempty"`
	// Gaps, LookedUp and Items are what it had to do; Closed is how many gaps a
	// step closed, and Found how much a reader found.
	Gaps     int `json:"gaps,omitempty"`
	LookedUp int `json:"lookedUp,omitempty"`
	Items    int `json:"items,omitempty"`
	Closed   int `json:"closed,omitempty"`
	Found    int `json:"found,omitempty"`
	// Findings are what a reader found: the plan keeps only the last reading's.
	Findings []model.Finding `json:"findings,omitempty"`
	// Said is the start of the agent's own account.
	Said string `json:"said,omitempty"`
}

// ownFiles are what the passes keep for themselves on a plan's branch. They
// are talk about the plan, so nobody scores or counts them.
var ownFiles = []string{model.PlanFindingsFile, model.PlanAnswersFile, model.PlanLookupsFile}

// withoutOwn is a plan without the passes' own files.
func withoutOwn(files map[string]string) map[string]string {
	out := maps.Clone(files)
	for _, name := range ownFiles {
		delete(out, name)
	}
	return out
}

// changedFiles are the files of after that are new or other than before.
func changedFiles(before, after map[string]string) map[string]string {
	out := maps.Clone(after)
	maps.DeleteFunc(out, func(name, text string) bool { was, ok := before[name]; return ok && was == text })
	return out
}

// passes takes the round's passes over its accepted plan.
func (w *worker) passes(ctx context.Context, i idea, origin string, p *planned, h *hold) error {
	files, from := p.Files, model.PlanBranch(1)
	state, err := model.ReadPassState(files)
	if err != nil {
		return err
	}
	facts := model.PassFacts{Typed: len(state.Changed()) > 0}
	if facts.Typed {
		p.First = files
	}
	var left model.Reading
	for {
		facts.Gaps, facts.Lookups = len(state.Gaps()), len(state.Lookups())
		step, over := model.NextPassStep(facts)
		if step == "" {
			p.Over = over
			break
		}
		c := call{Step: step}
		switch step {
		case model.StepClose:
			c.Gaps = facts.Gaps
		case model.StepLookUp:
			c.LookedUp = facts.Lookups
		case model.StepAsk:
			c.Items = facts.Items
		case model.StepCorrect:
			c.Items = facts.Wrong
		}
		after, err := w.step(ctx, i, origin, from, &c, h, func(after map[string]string) (string, error) {
			confirmed := files
			if step == model.StepLookUp {
				confirmed = after
			}
			if why := w.setup.refusals(i, after, confirmed); len(why) > 0 {
				return strings.Join(why, "\n"), nil
			}
			why, err := model.RefusePass(step, files, after)
			if why != "" {
				c.RefusedFiles = append(c.RefusedFiles, changedFiles(files, after))
			}
			return why, err
		})
		if errors.Is(err, errBudget) {
			// What is made so far is a plan, so it is kept.
			if len(c.Refused) > 0 {
				c.Failed = err.Error()
				p.add(c)
			}
			p.Over = fmt.Sprintf("-max-usd was reached before try %d of %s", len(c.Refused)+1, step)
			say(w.log, "%s, run %d: stopped, as %s", i.ID, p.Run, p.Over)
			break
		}
		if err != nil {
			return err
		}
		done := model.PassStepDone{Step: step, Failed: c.Failed != ""}
		if !done.Failed {
			is, err := model.ReadPassState(after)
			if err != nil {
				return err
			}
			done = model.PassDone(step, state, is)
			before := files
			state, files, from = is, after, model.PassBranch(1, step)
			facts.Items, facts.Wrong, left = 0, 0, model.Reading{}
			if step == model.StepCorrect {
				if left, err = state.LeftAfterCorrection(before, files); err != nil {
					return err
				}
			}
			if step.ReadsFresh() {
				items, reading, err := state.Items(files)
				if err != nil {
					return err
				}
				facts.Items, facts.Wrong, left = len(items), len(model.WrongItems(reading)), reading
				c.Findings = reading.Findings
				c.Found = len(reading.Findings) + len(reading.Unsaid())
			}
		}
		c.Closed = done.Closed
		facts.Done = append(facts.Done, done)
		p.add(c)
	}
	p.Files = w.leaveQuestions(i, files, state, left)
	return nil
}

// leaveQuestions adds what the last reading found, and no pass worked in, as
// questions with an assumption, and marks the questions about the world nobody
// looked up, unless the plan would then be refused.
func (w *worker) leaveQuestions(i idea, files map[string]string, state model.PassState,
	left model.Reading) map[string]string {
	out := maps.Clone(files)
	for _, f := range state.Leftovers(left, 1) {
		out[model.PlanContextDir+"/"+f.Name+".md"] = f.Text
	}
	if len(w.setup.refusals(i, out, files)) > 0 {
		return files
	}
	return out
}

func (p *planned) add(c call) {
	p.Calls = append(p.Calls, c)
	p.USD += c.USD
	p.Minutes += c.Minutes
}

// step runs thopus-agent until refuse takes what it pushed, at most
// planTries times, and returns the plan's files. c.Failed says it never did.
// The error is one of this command, or its end, or errBudget when -max-usd
// leaves no room for another try.
func (w *worker) step(ctx context.Context, i idea, origin, from string, c *call, h *hold,
	refuse func(files map[string]string) (string, error)) (map[string]string, error) {
	feedback := ""
	for try := 1; ; try++ {
		most, err := w.room(h, tryPrices[c.Step])
		if err != nil {
			return nil, err
		}
		cost := c.USD
		said, why := w.agentRun(ctx, i, origin, from, feedback, most, c)
		w.paid(h, c.USD-cost)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var files map[string]string
		if why == "" {
			var err error
			if files, err = planFiles(ctx, origin, model.PassBranch(1, c.Step)); err != nil {
				return nil, err
			}
			if why, err = refuse(files); err != nil {
				return nil, err
			}
			feedback = "The Problem refused the plan:\n" + why
		} else {
			feedback = why
		}
		c.Said = said
		switch {
		case why == "":
			return files, nil
		case try == triesOf(c.Step) || w.o.oneCall:
			c.Failed = why
			return files, nil
		}
		c.Refused = append(c.Refused, why)
	}
}

// agentRun is one run of thopus-agent, in a folder of its own, away from the
// repository, and why it pushed nothing. It adds what it cost to c. most is what
// Claude Code may spend in it.
func (w *worker) agentRun(ctx context.Context, i idea, origin, from, feedback string, most float64,
	c *call) (said, failed string) {
	dir, err := os.MkdirTemp(w.dir, "run-")
	if err != nil {
		return "", err.Error()
	}
	ctx, cancel := context.WithTimeout(ctx, w.o.timeout)
	defer cancel()
	result := filepath.Join(dir, "result.json")
	repo := filepath.Join(dir, "repo")
	cmd := exec.CommandContext(ctx, w.agent, "-result", result, "-workdir", repo) //nolint:gosec // our own program
	cmd.Dir = dir
	// The planner's guide has it call thopus-agent, which is on the PATH of a sandbox.
	path := w.dir + string(os.PathListSeparator) + os.Getenv("PATH")
	task := i.ID + "-plan-1"
	// The Git identity is made up: the repository is a folder, and takes any.
	extra := []string{agentrunner.EnvRole + "=" + agentrunner.RolePlan, agentrunner.EnvRepoURL + "=" + origin,
		agentrunner.EnvProblem + "=" + i.ID, agentrunner.EnvProject + "=" + project,
		agentrunner.EnvRound + "=1", fmt.Sprintf("%s=%d", agentrunner.EnvMaxRounds, triesOf(c.Step)),
		agentrunner.EnvGitUsername + "=" + project, agentrunner.EnvGitToken + "=none",
		agentrunner.EnvModel + "=" + w.o.planner}
	if c.Step != "" {
		task += "-" + string(c.Step)
		extra = append(extra, agentrunner.EnvPlanStep+"="+string(c.Step), agentrunner.EnvPlanFrom+"="+from)
	}
	command := w.o.command
	if claudeCode(command) {
		// A try that turns out dearer than the last ones ends here itself.
		command = fmt.Sprintf("%s --max-budget-usd %.2f", command, most)
	}
	if feedback != "" {
		extra = append(extra, agentrunner.EnvFeedback+"="+feedback)
	}
	if c.Step == model.StepLookUp {
		// thopus-agent looks nothing up with a command it doesn't know, as it can't
		// tell whether that can be held to the web. So this one is called claude.
		bin, err := heldClaude(dir, w.o.command, most)
		if err != nil {
			return "", err.Error()
		}
		path = bin + string(os.PathListSeparator) + path
	} else {
		extra = append(extra, agentrunner.EnvAgentCommand+"="+command)
	}
	if w.o.standIn {
		extra = append(extra, agentrunner.EnvAgentFake+"=true")
	}
	cmd.Env = environ(append(extra, agentrunner.EnvTask+"="+task, "PATH="+path)...)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = time.Minute
	began := time.Now()
	out, runErr := cmd.CombinedOutput()
	c.Minutes += time.Since(began).Minutes()
	data, err := os.ReadFile(result) //nolint:gosec // in our own folder
	if err != nil {
		return "", fmt.Sprintf("thopus-agent left no result: %v: %s", errors.Join(runErr, err), tail(string(out)))
	}
	var r agentrunner.Result
	if err := json.Unmarshal(data, &r); err != nil {
		return "", fmt.Sprintf("thopus-agent's result: %v", err)
	}
	if r.CostMilliUSD != nil {
		c.USD += float64(*r.CostMilliUSD) / 1000
	}
	return r.Summary, tail(r.Error)
}

// claudeCode says whether a command is Claude Code, which takes --max-budget-usd.
func claudeCode(command string) bool {
	words := strings.Fields(command)
	return len(words) > 0 && filepath.Base(words[0]) == "claude"
}

// heldScript is what heldClaude writes: its folder, the command and its limit.
const heldScript = `#!/bin/sh
for a do
  shift
  [ "$a" = --dangerously-skip-permissions ] || set -- "$@" "$a"
done
bin='%s' && left=$(cat "$bin/left") || exit 1
if [ "$left" = 0.00 ]; then
  echo '{"type":"result","subtype":"success","total_cost_usd":0,' \
    '"result":"{\\"unknown\\": \\"-max-usd leaves nothing for it\\"}"}'
  exit 0
fi
echo 0.00 > "$bin/left"
%s "$@"%s > "$bin/out"
code=$?
cat "$bin/out"
cost=$(sed -n 's/.*"total_cost_usd": *\([0-9.eE+-]*\).*/\1/p' "$bin/out" | tail -n 1)
if [ -n "$cost" ]; then
  awk -v l="$left" -v c="$cost" 'BEGIN {
    r = int((l - c) * 100 + 0.000001) / 100
    if (r < 0) r = 0
    printf "%%.2f", r
  }' > "$bin/left"
fi
exit $code
`

// heldClaude writes a program named claude in dir that runs the planner's
// command with the flags thopus-agent gives Claude Code, but for the one that
// skips its permission checks: this machine is no sandbox. A look-up runs it
// once after the other, and together they may spend most (#820): each gets what
// the ones before it left, all of it gone when one doesn't say what it cost. With
// nothing left it answers that it found nothing, and calls no model.
func heldClaude(dir, command string, most float64) (string, error) {
	words := strings.Fields(command)
	path, err := exec.LookPath(words[0])
	if err != nil {
		return "", err
	}
	words[0] = path
	for n, word := range words {
		words[n] = "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
	}
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o750); err != nil {
		return "", err
	}
	left, limit := filepath.Join(bin, "left"), ""
	if claudeCode(command) {
		limit = ` --max-budget-usd "$left"`
	}
	// In whole cents, rounded down.
	if err := os.WriteFile(left, fmt.Appendf(nil, "%.2f", math.Floor(most*100)/100), 0o600); err != nil {
		return "", err
	}
	script := fmt.Sprintf(heldScript, bin, strings.Join(words, " "), limit)
	return bin, os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o700) //nolint:gosec // a program to run
}
