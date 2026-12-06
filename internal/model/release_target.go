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

import "fmt"

// A Problem's release target (docs/plans/done/problem-release-target.md): the Problem
// remembers on the Crew the target it last set, so it tells a change of its
// spec.releases entry from a change made on the Crew.

// TargetAction is what a Problem does with the release target of a Crew it made.
type TargetAction int

const (
	// TargetInSync leaves the Crew: it publishes where the entry says.
	TargetInSync TargetAction = iota
	// TargetWrite writes the entry to the Crew's spec and its mark.
	TargetWrite
	// TargetHold leaves the Crew's spec, which someone else changed, and
	// marks it with the entry if it has no mark yet: the Crew is held.
	TargetHold
)

// ReleaseTarget decides what a Problem does with the release target of a Crew
// it made, from its spec.releases entry, the target it last wrote on the Crew
// (mark, when marked) and the Crew's own, each in one canonical form; crew is
// empty when the Crew publishes nowhere. The newest act on the Problem wins: an
// entry other than the mark is written. An entry equal to the mark and a Crew
// other than both was changed on the Crew, and is held. A Crew from before
// the mark is adopted when it publishes nowhere or where the entry says, and
// held otherwise, as nobody can tell who set it.
func ReleaseTarget(entry, mark string, marked bool, crew string) TargetAction {
	switch {
	case marked && entry != mark:
		return TargetWrite
	case crew == entry && marked:
		return TargetInSync
	case !marked && (crew == "" || crew == entry):
		return TargetWrite
	default:
		return TargetHold
	}
}

// TargetDiffers is a Crew held because its release target differs from the
// one its Problem's spec.releases entry sets: the repositories each names, the
// Crew's empty when it publishes nowhere.
type TargetDiffers struct {
	Problem, Crew         string
	ProblemRepo, CrewRepo string
	SameRepository        bool
	PublishesNowhere      bool
}

// crewTarget says where the held Crew's spec.publishReleases points.
func (d TargetDiffers) crewTarget() string {
	switch {
	case d.PublishesNowhere:
		return "nowhere"
	case d.SameRepository:
		return d.CrewRepo + " with other settings"
	default:
		return d.CrewRepo
	}
}

// ReleaseTargetSetByProblem is the message of a Crew's ReleaseTarget condition
// while its Problem sets the target.
func ReleaseTargetSetByProblem(problem string) string {
	return fmt.Sprintf("Problem %s sets this in spec.releases; change it there", problem)
}

// ReleaseTargetDiffersMessage is the message of a held Crew's ReleaseTarget
// condition and Event: both targets and the two ways to settle it.
func ReleaseTargetDiffersMessage(d TargetDiffers) string {
	return fmt.Sprintf("The Crew's spec.publishReleases points to %s, but Problem %s's spec.releases entry for %s "+
		"says %s; nothing is published until they agree. Change the Problem's entry to the target wanted, or "+
		"put the Crew's spec.publishReleases back", d.crewTarget(), d.Problem, d.Crew, d.ProblemRepo)
}

// ReleaseTargetPublishMessage is the message of a held Crew's Published
// condition.
func ReleaseTargetPublishMessage(d TargetDiffers) string {
	return fmt.Sprintf("Not published: the Crew's target (%s) differs from Problem %s's (%s); see the "+
		"ReleaseTarget condition", d.crewTarget(), d.Problem, d.ProblemRepo)
}

// ReleaseTargetNeedsYou is the Problem's status.needsYou item of a held Crew.
// It recommends the Crew's target, the person's latest act; only a person
// knows which repository is right, so no autopilot answers it.
func ReleaseTargetNeedsYou(d TargetDiffers) NeedsYou {
	recommend := fmt.Sprintf("Change the Problem's spec.releases entry for %s to the Crew's target.", d.Crew)
	if d.PublishesNowhere {
		recommend = fmt.Sprintf("Remove the Problem's spec.releases entry for %s, or put the Crew's "+
			"spec.publishReleases back.", d.Crew)
	}
	return NeedsYou{Kind: AttentionCrew, Name: d.Crew,
		Question: fmt.Sprintf("Crew `%s` publishes its releases to %s, but the Problem says %s: where should "+
			"they go?", d.Crew, d.crewTarget(), d.ProblemRepo),
		Recommend: recommend,
		Why: fmt.Sprintf("The Crew was changed to %s but the Problem still says %s; nothing is published until "+
			"they agree.", d.crewTarget(), d.ProblemRepo)}
}
