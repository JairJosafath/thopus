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

// The check of the fence (docs/plans/done/fence-noticed.md, #778): a cluster
// whose network plugin ignores NetworkPolicies takes the agents' policy
// without a word. So the operator asks the cluster itself, with two pods that
// dial a third: one without a policy, the control, and one under the agents'.
// What the answers mean, when to ask again and what a person reads is here.

// DialResult is what one of the check's pods found at the end of its time.
// The pod writes it as its termination message.
type DialResult string

// Dial results. A pod that ended without one of them told nothing ("").
const (
	// DialReached: the last tries all reached the listener.
	DialReached DialResult = "reached"
	// DialRefused: none of the last tries did.
	DialRefused DialResult = "refused"
	// DialMixed: some did.
	DialMixed DialResult = "mixed"
)

// FenceState is what the operator knows about the cluster's fence.
type FenceState string

// Fence states.
const (
	// FenceUnknown: no check has answered yet, or too many in a row couldn't.
	FenceUnknown FenceState = ""
	// FenceEnforced: the policy stopped the fenced pod, and nothing else did.
	FenceEnforced FenceState = "Enforced"
	// FenceOpen: the fenced pod reached what its policy forbids.
	FenceOpen FenceState = "Open"
)

// JudgeFence is what the two pods' results say of the fence. A fenced pod
// that got through proves it open, whatever the control found. One that was
// refused proves nothing alone: only a control that got through says that
// the policy refused it. FenceUnknown comes with why.
func JudgeFence(control, fenced DialResult) (FenceState, string) {
	switch {
	case fenced == DialReached:
		return FenceOpen, ""
	case fenced == DialRefused && control == DialReached:
		return FenceEnforced, ""
	case fenced == DialRefused && control == DialRefused:
		return FenceUnknown, "a pod without a policy couldn't reach the listening pod either, so the refusal proves nothing"
	case fenced == "" || control == "":
		return FenceUnknown, "a pod of the check ended without an answer"
	}
	return FenceUnknown, "the connections came and went, so they prove nothing"
}

// When the operator checks the fence again.
const (
	// DefaultFenceInterval is how long an answer is good for: nothing in the
	// API says that a network plugin was replaced, so it asks now and then.
	DefaultFenceInterval = time.Hour
	// FenceTries is how many checks in a row may fail before thopus says that
	// it doesn't know: an image pull or a full node is no news.
	FenceTries = 3
	// fenceTryAgain is the wait after a check that couldn't tell, until
	// FenceTries.
	fenceTryAgain = time.Minute
	// fenceOpenAgain is the wait while the fence is open or unknown, so a
	// person who repaired it sees it soon.
	fenceOpenAgain = 5 * time.Minute
	// fenceNodesAgain is the least time between two checks that a change of
	// the nodes asks for: an autoscaler adds them all day.
	fenceNodesAgain = 10 * time.Minute
)

// FenceCheck is what the operator remembers between checks.
type FenceCheck struct {
	State FenceState
	// Failed is how many checks in a row couldn't tell, and Why what the last
	// one says.
	Failed int
	Why    string
	// At is when the last check ended, zero before the first; Nodes is what
	// the cluster's nodes were then.
	At    time.Time
	Nodes string
}

// After is the memory once a check answered. One that couldn't tell keeps the
// last answer: an open fence until a check finds it closed, an enforced one
// for FenceTries checks.
func (c FenceCheck) After(state FenceState, why string, at time.Time, nodes string) FenceCheck {
	if state != FenceUnknown {
		return FenceCheck{State: state, At: at, Nodes: nodes}
	}
	c.Failed, c.Why, c.At, c.Nodes = c.Failed+1, why, at, nodes
	if c.State == FenceEnforced && c.Failed >= FenceTries {
		c.State = FenceUnknown
	}
	return c
}

// Due reports whether to check now. nodes is what the cluster's nodes are,
// and fits whether an agent could run on one of them: without one the check
// would only wait, or have an autoscaler add a node for it, so an answer
// stands until there is one.
func (c FenceCheck) Due(now time.Time, interval time.Duration, nodes string, fits bool) bool {
	if c.At.IsZero() {
		return true
	}
	if !fits && c.State != FenceUnknown {
		return false
	}
	since := now.Sub(c.At)
	switch {
	case c.Failed > 0 && c.Failed < FenceTries:
		return since >= fenceTryAgain
	case c.State != FenceEnforced:
		return since >= min(fenceOpenAgain, interval)
	case nodes != c.Nodes && since >= fenceNodesAgain:
		return true
	}
	return since >= interval
}

// The reasons of a Project's FenceEnforced condition.
const (
	ReasonFenceEnforced  = "Enforced"
	ReasonFenceOpen      = "NotEnforced"
	ReasonFenceChecking  = "Checking"
	ReasonFenceUnchecked = "CouldNotCheck"
	ReasonFenceCheckOff  = "CheckOff"
)

// ReasonFenceNotEnforced is the reason of a Task that waits because the
// install holds agents without a proven fence, and of a Task's Fenced
// condition after one ran without.
const ReasonFenceNotEnforced = "FenceNotEnforced"

// FenceReason is the condition's reason for what the operator remembers.
func (c FenceCheck) FenceReason() string {
	switch {
	case c.State == FenceEnforced:
		return ReasonFenceEnforced
	case c.State == FenceOpen:
		return ReasonFenceOpen
	case c.Failed >= FenceTries:
		return ReasonFenceUnchecked
	}
	return ReasonFenceChecking
}

// FenceMessage is the condition's message for a reason: what is so, what it
// means for the agents and what to do. hold says that the install holds
// agents without a proven fence.
func FenceMessage(reason, why string, hold bool) string {
	agents := "Agents still run."
	if hold {
		agents = "No agent starts until a check finds the policies enforced."
	}
	switch reason {
	case ReasonFenceEnforced:
		return "The cluster enforces NetworkPolicies: a pod under the agents' policy couldn't reach a pod " +
			"that one without a policy reached"
	case ReasonFenceOpen:
		if !hold {
			agents = "Agents still run, and can reach the cluster's own services."
		}
		return "The cluster ignores NetworkPolicies: a pod under the agents' policy reached a pod it must not. " +
			agents + " Install a network plugin that enforces them, such as Calico or Cilium; thopus checks again " +
			"within minutes"
	case ReasonFenceUnchecked:
		return fmt.Sprintf("thopus couldn't check whether the cluster enforces NetworkPolicies: %s. %s It tries again "+
			"every few minutes", why, agents)
	case ReasonFenceCheckOff:
		return "Nobody checks whether the cluster enforces NetworkPolicies: the check is off (fenceCheck.enabled in the chart)"
	}
	message := "thopus is checking whether the cluster enforces NetworkPolicies"
	if why != "" {
		message += "; the last check couldn't tell: " + why
	}
	if hold {
		message += ". " + agents
	}
	return message
}
