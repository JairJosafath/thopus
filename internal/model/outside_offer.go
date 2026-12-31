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
	"strconv"
	"strings"
	"time"
)

// An operator's offer to an outside agent (#310; docs/plans/done/external-agents.md,
// decision 14). The operator schedules and an outside agent only answers:
// thopus, told the operator's login, counts an offer only from it, and only
// one whose marker line names the agent's own account. The offer's line
// carries the lease and the grace the Agent's spec gives, in minutes, so
// the client reads them from the offer and not from its own settings.

// The keys an outside offer's line adds to OfferMarker's.
const (
	markerKeyAccount = "account"
	markerKeyLease   = "lease"
	markerKeyGrace   = "grace"
	// markerKeyTurn names the turn an operator's offer is (#308): the
	// round's restarts, review attempts and reruns, as a Sandbox's name has
	// them, so a turn offered again after a run ended is a run of its own.
	markerKeyTurn = "turn"
	// markerKeyBranch names the branch the work goes on, where it is not the
	// Task's own (TaskBranch): an earlier try's, which the Task continues.
	markerKeyBranch = "branch"
)

// The bounds of an external Agent's lease and grace, in minutes
// (docs/plans/done/external-agents.md, decision 10).
const (
	OutsideLeaseMin = 10
	OutsideLeaseMax = 1440
	OutsideGraceMin = 1
	OutsideGraceMax = 60
)

// OutsideOfferMarker is the first line of the operator's offer of round of
// task to role, played by agent through the Git account account, whose
// claim holds for lease past each claim or renew and grace past that. The
// work order (#266) follows it; the operator's comment also mentions the
// account, so the host tells its holder.
func OutsideOfferMarker(task string, round int, role, agent, account string, lease, grace time.Duration) (string,
	error) {
	return OutsideTurnMarker(task, round, "", role, agent, account, lease, grace)
}

// OutsideTurnMarker is OutsideOfferMarker for one turn of the round, named
// turn (empty names none): the operator's offer, which names each turn
// apart (#308).
func OutsideTurnMarker(task string, round int, turn, role, agent, account string, lease, grace time.Duration) (string,
	error) {
	if account == "" {
		return "", fmt.Errorf("an outside offer names the account it is for")
	}
	l, g := int(lease/time.Minute), int(grace/time.Minute)
	if l < OutsideLeaseMin || l > OutsideLeaseMax || lease%time.Minute != 0 {
		return "", fmt.Errorf("lease %s: whole minutes from %d to %d", lease, OutsideLeaseMin, OutsideLeaseMax)
	}
	if g < OutsideGraceMin || g > OutsideGraceMax || grace%time.Minute != 0 {
		return "", fmt.Errorf("grace %s: whole minutes from %d to %d", grace, OutsideGraceMin, OutsideGraceMax)
	}
	attrs := map[string]string{markerKeyTask: task, markerKeyRound: strconv.Itoa(round),
		markerKeyRole: role, markerKeyAgent: agent, markerKeyAccount: account,
		markerKeyLease: strconv.Itoa(l), markerKeyGrace: strconv.Itoa(g)}
	if turn != "" {
		attrs[markerKeyTurn] = turn
	}
	return MarkerLine(MarkerOffer, attrs)
}

// OnBranch is the offer's marker line with the branch its work goes on, for a
// Task that continues an earlier try's: the agent's client clones that one,
// and not the Task's own, which nobody made. The Task's own branch goes
// without saying.
func OnBranch(line, task, branch string) (string, error) {
	if branch == "" || branch == TaskBranch(task) {
		return line, nil
	}
	m, ok := ParseMarker(HostComment{Body: line})
	if !ok {
		return "", fmt.Errorf("%q is no marker line", line)
	}
	m.Attrs[markerKeyBranch] = branch
	return MarkerLine(m.Kind, m.Attrs)
}

// OutsideRules are the rules an outside run's markers count by: the
// operator's offers and endeds, the account's claims and answers, and the
// Agent's lease and grace (decision 3).
func OutsideRules(operator, account string, lease, grace time.Duration) ClaimRules {
	return ClaimRules{Lease: lease, Grace: grace, Claimants: []string{account}, Engine: []string{operator}}
}

// OutsideOffer is the operator's offer an issue's comments hold for one
// account, as the outside agent's client reads it.
type OutsideOffer struct {
	// Offer is the last offer counted from the operator; zero with none.
	Offer Marker
	// Named is whether that offer names the account: an offer for another
	// account, or for none, is not this client's to answer.
	Named bool
	// Rules are what the run's markers count by: the operator's offers and
	// endeds, the account's claims, and the offer's lease and grace.
	Rules ClaimRules
	// Claim is who holds the run, by Rules.
	Claim Claim
	// Answered is whether the holder's done, blocked or nothing came after
	// the offer, or an ended closed the run: nothing is claimed until the
	// operator offers the next round.
	Answered bool
}

// Task is the Task the offer names.
func (o OutsideOffer) Task() string { return o.Offer.Attrs[markerKeyTask] }

// Role is the role the offer names.
func (o OutsideOffer) Role() string { return o.Offer.Attrs[markerKeyRole] }

// Agent is the Agent the offer names.
func (o OutsideOffer) Agent() string { return o.Offer.Attrs[markerKeyAgent] }

// Branch is the branch the offered work goes on: the one the offer names,
// else the Task's own.
func (o OutsideOffer) Branch() string {
	if b := o.Offer.Attrs[markerKeyBranch]; b != "" {
		return b
	}
	return TaskBranch(o.Task())
}

// Round is the round the offer names, 0 when it names none.
func (o OutsideOffer) Round() int {
	n, _ := strconv.Atoi(o.Offer.Attrs[markerKeyRound])
	return n
}

// WorkOrder is the offer's text after its marker line.
func (o OutsideOffer) WorkOrder() string { return markerText(o.Offer) }

// Open reports whether the offer is the account's to claim at the client's
// time now: named, unanswered, and held by no live claim, one whose lease
// and grace are not yet past. The time only says whether a claim is worth
// posting; whether it counts is the host's stamps'.
func (o OutsideOffer) Open(now time.Time) bool {
	return o.Named && o.Claim.Offered && !o.Answered &&
		(o.Claim.Session == "" || !now.Before(o.Claim.Until.Add(o.Rules.Grace)))
}

// ReadOutsideOffer reads comments for account, against the operator's login
// operator. Only an offer and an ended from operator count, and only a
// claim, renew, release, done, blocked or nothing from account; the lease
// and the grace are the last counted offer's, else the defaults.
func ReadOutsideOffer(comments []HostComment, operator, account string) OutsideOffer {
	rules := ClaimRules{Lease: ClaimLease, Grace: ClaimGrace, Claimants: []string{account},
		Engine: []string{operator}}
	if operator == "" || account == "" {
		return OutsideOffer{Rules: rules}
	}
	// The counted offer doesn't hang on the lease; the claims after it do.
	offer := replayMarkers(comments, rules).claim.Offer
	rules.Lease = offerMinutes(offer, markerKeyLease, ClaimLease, OutsideLeaseMin, OutsideLeaseMax)
	rules.Grace = offerMinutes(offer, markerKeyGrace, ClaimGrace, OutsideGraceMin, OutsideGraceMax)
	r := replayMarkers(comments, rules)
	return OutsideOffer{Offer: r.claim.Offer, Rules: rules, Claim: r.claim,
		Named:    r.claim.Offered && strings.EqualFold(r.claim.Offer.Attrs[markerKeyAccount], account),
		Answered: r.claim.Closed || r.done != nil}
}

// OfferedAccounts are the accounts the operators' offers on an issue name,
// lower case: each worked on the issue from outside, whatever its Crew names
// now, so none's review of the work is a person's.
func OfferedAccounts(comments []HostComment, operators ...string) []string {
	var out []string
	for _, c := range comments {
		m, ok := ParseMarker(c)
		if !ok || m.Kind != MarkerOffer || !loginIn(operators, c.Author) {
			continue
		}
		if a := strings.ToLower(m.Attrs[markerKeyAccount]); a != "" && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// offerMinutes is offer's key in minutes, or def when it has none or one
// outside min to max.
func offerMinutes(offer Marker, key string, def time.Duration, minimum, maximum int) time.Duration {
	n, err := strconv.Atoi(offer.Attrs[key])
	if err != nil || n < minimum || n > maximum {
		return def
	}
	return time.Duration(n) * time.Minute
}

// PlanNotOffered says why a Plan Task's run is never offered outside, "" when it
// may be: only the plan of a prompt's round is, as a person approves that one
// (docs/plans/done/plan-with-your-own-ai.md). step is the Task's, "" for the round's
// own plan.
func PlanNotOffered(tending bool, step PassStep) string {
	switch {
	case tending:
		return "a tending round decides failed issues with no person after it, so it isn't offered outside the cluster"
	case step.Drafts() || step.Proves():
		return "a template is drafted and proven only inside the cluster"
	case step != "":
		return "a pass over a plan runs only inside the cluster: nobody can show that a reader outside starts fresh"
	}
	return ""
}

// TendMode is the autopilot a Problem's failed issues are tended by: Off when its
// planner is outside, whatever the Problem says, so they wait for the person.
func TendMode(mode string, plannerOutside bool) string {
	if plannerOutside {
		return AutopilotOff
	}
	return AutopilotMode(mode)
}
