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
)

// A label an approval rule names spares a change what a stricter rule after
// it asks only when a person put it on (docs/design.md, "Approval rules").

// operatorLabels are the labels only the operator gives, by its own rules, to
// the issues it files itself for what a person set up: a bump, a release's
// prepare issue, a schedule's, an onboarding, an alert's. A plan can't give
// them (ProblemIssueLabels), so one the operator put on counts as a person's.
var operatorLabels = []string{LabelBump, LabelRelease, LabelSchedule, LabelOnboarding, LabelMonitor}

// SparingLabels are the labels on the issue that rules asking for less than a
// person name, each once: who put them on decides whether they count.
func SparingLabels(rules []ApprovalRule, onIssue []string) []string {
	var out []string
	for _, r := range rules {
		if r.Require == ApprovalPerson {
			continue
		}
		for _, l := range r.Labels {
			if slices.Contains(onIssue, l) && !slices.Contains(out, l) {
				out = append(out, l)
			}
		}
	}
	return out
}

// LabelsNoPersonPut are those of labels, all on the issue, that no person put
// on, each with the account that did, or "" when the host doesn't say. By the
// host's changes, oldest first, the last change of a label says who; may
// reports whether an account is a person with write access, and operator
// whether it is the operator's, whose own labels count (operatorLabels).
func LabelsNoPersonPut(labels []string, changes []LabelChange, may, operator func(by string) bool) map[string]string {
	out := map[string]string{}
	for _, label := range labels {
		by := ""
		for _, c := range slices.Backward(changes) {
			if c.Label == label {
				if !c.Removed {
					by = c.By
				}
				break
			}
		}
		if by == "" || !may(by) && (!operator(by) || !slices.Contains(operatorLabels, label)) {
			out[label] = by
		}
	}
	return out
}

// byPerson reports whether the rule is for the change whoever labelled its
// issue: it names no label, or a person put one of its labels on.
func (r ApprovalRule) byPerson(c ApprovalChange) bool {
	return len(r.Labels) == 0 || slices.ContainsFunc(r.Labels, func(l string) bool {
		_, no := c.NoPersonPut[l]
		return !no && slices.Contains(c.Labels, l)
	})
}

// sparesNothing says, for a rule that is for the change only by labels no
// person put on, why a stricter one after it holds.
func (r ApprovalRule) sparesNothing(c ApprovalChange) string {
	for _, l := range r.Labels {
		by, no := c.NoPersonPut[l]
		switch {
		case !no:
		case by == "":
			return fmt.Sprintf("the label %s spares it nothing, as the Git host doesn't say who put it on", l)
		default:
			return fmt.Sprintf("the label %s spares it nothing, as %s put it on, not a person with write access", l, by)
		}
	}
	return "its label is no longer on the issue"
}

// fileNeed is what rules ask of one file of change c: what the first rule
// that is for the change and matches the file asks, or the reviewer. A rule
// that is for the change only by labels no person put on doesn't end the
// search: a stricter one after it holds.
func fileNeed(rules []ApprovalRule, c ApprovalChange, file string) ApprovalNeed {
	need := ApprovalNeed{Require: ApprovalReviewer, Why: "no approval rule matches " + file}
	found, spared := false, ""
	for i, rule := range rules {
		if !rule.isFor(c) || !rule.matches(file) {
			continue
		}
		if !found || approvalRank(rule.Require) > approvalRank(need.Require) {
			need = ApprovalNeed{Require: rule.Require, Rule: i + 1,
				Why: fmt.Sprintf("approval rule %d %s %s", i+1, rule.describe(), asks(rule.Require))}
			if len(rule.Paths) > 0 {
				need.Why += " for " + file
			}
			need.Why += rule.labelGone(c) + spared
		}
		if rule.byPerson(c) {
			return need
		}
		if !found {
			found, spared = true, "; "+rule.sparesNothing(c)
		}
	}
	if found && approvalRank(need.Require) < approvalRank(ApprovalReviewer) {
		return ApprovalNeed{Require: ApprovalReviewer, Why: "no other approval rule matches " + file + spared}
	}
	return need
}
