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
	"slices"
	"strings"
)

// A plan that an agent outside the cluster wrote (#962;
// docs/plans/plan-with-your-own-ai.md, "What stands in for the reviewer of a
// plan"): every check of an inside plan and no pass, then a person's approval
// of exactly its commit. What only a pass can say, it can't.

// LossNoPasses is what a planner outside loses beside the losses of any outside
// agent.
const LossNoPasses = "NoPasses"

// OutsidePlanLosses are an outside planner's losses: OutsideLosses and the passes.
func OutsidePlanLosses() []OutsideLoss {
	return append(OutsideLosses(), OutsideLoss{LossNoPasses, "nobody closes the plan's gaps, looks its questions up or reads " +
		"it again: they stay open questions, each with what is built meanwhile"})
}

// OutsidePlanLossLine is OutsideLossLine for a plan's work order.
func OutsidePlanLossLine() string {
	return strings.TrimSuffix(OutsideLossLine(), ".") + ", " + LossNoPasses + "."
}

// PlannedOutside reports whether a plan has an outside run, from the harnesses
// its Task's runs are recorded with. One is enough: a later try goes on from
// what the branch holds. It never reads the Agent, whose edit would free a plan.
func PlannedOutside(harnesses []string) bool { return slices.Contains(harnesses, HarnessExternal) }

// PlanApproval is the record of who approved a plan, as its Task's status has it.
type PlanApproval struct {
	Require    string
	Commit     string
	ApprovedBy string
}

// PlanNotApproved says why the plan at commit may not be applied, "" when it may:
// one with an outside run needs the recorded approval of a person for exactly
// that commit, whatever its Task's phase says.
func PlanNotApproved(harnesses []string, commit string, a PlanApproval) string {
	switch {
	case !PlannedOutside(harnesses):
		return ""
	case commit == "" || a.Commit != commit || a.Require != ApprovalPerson || a.ApprovedBy == "":
		return fmt.Sprintf("an agent outside the cluster wrote the plan, and no person's approval of its commit %s is recorded",
			orUnknown(short(commit)))
	}
	return ""
}

// CheckOutsidePlan is CheckPlan for a plan an outside agent wrote. Nothing of it
// was confirmed by a look-up, whatever current says, so it can't newly call a
// fact checked, nor name a licence that no checked fact of main has.
func CheckOutsidePlan(plan Plan, current CurrentModel) []Refusal {
	current.Confirmed, current.InPasses = nil, false
	return CheckPlan(plan, current)
}

// OutsidePlan is the plan as its round goes on with it. It never has a template
// drafted: the round then ends with the planner's question and why. It also ends
// with a question when software that exists may do most of the idea, as an inside
// round does after its passes (PassState.AsksWhole, with planned and before).
func OutsidePlan(plan Plan, current CurrentModel, planned bool, before string) Plan {
	if need := plan.NeedsTemplate; need != nil {
		plan.NeedsTemplate = nil
		plan.NeedsInput = strings.TrimSpace(plan.NeedsInput + fmt.Sprintf(" No template is drafted for Framework %s: an agent outside "+
			"the cluster planned this, and only one inside drafts a template. Install it, or let another agent plan.", need.Template.Name))
	}
	if plan.NeedsInput != "" {
		return plan
	}
	if s, refusals := outsideState(plan, current); len(refusals) == 0 && s.AsksWhole("", planned, before) {
		plan.NeedsInput = s.NeedsWhole()
	}
	return plan
}

// OutsideLeftovers are the context files the operator adds to an outside plan, as
// to one whose passes the budget ended: its questions about the world, each
// saying that nobody looked it up. The proposal shows them, and applying the
// plan has to write the same.
func OutsideLeftovers(plan Plan, current CurrentModel) []ContextFile {
	s, refusals := outsideState(plan, current)
	if len(refusals) > 0 {
		return nil
	}
	return s.Leftovers(Reading{}, current.Round)
}

// outsideState is the plan as a pass would see it, over current's context.
func outsideState(plan Plan, current CurrentModel) (PassState, []Refusal) {
	after, refusals := ContextAfter(current.Context, plan.Context, plan.ContextChanges)
	return PassState{Plan: plan, Main: current.Context, After: after, Units: PlanContextUnits(plan, current)}, refusals
}
