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
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// ContextChange is a change a person sends to the open context, as the
// Problem's spec has it.
type ContextChange struct {
	ID string
	// Read is the commit of main they saw the context at.
	Read string
	// Text is a list in the form of plan/changes.yaml.
	Text string
	// By is who the client says sent it. Nothing is decided on it.
	By string
}

// contextChangeFile is what a refusal calls the text of a person's change.
const contextChangeFile = "change"

// ChangeContext makes a person's change to the context on main: planned on the
// context they read, and once more on main's as it is now. It gives the
// context it leaves and what changed, with the whys, or why it is refused, and
// then nothing is made. A person may change what they stated themselves.
func ChangeContext(read, main []ContextFile, units []ontology.Unit, text string) (after []ContextFile, whys, did, refusal string) {
	refuse := func(why string) ([]ContextFile, string, string, string) { return nil, "", "", why }
	changes, err := ontology.ParseProposals(contextChangeFile, text)
	if err != nil {
		return refuse(err.Error())
	}
	if len(changes) == 0 {
		return refuse("it says no change; write a list in the form of " + PlanChangesFile)
	}
	ask := ontology.Ask{Proposals: changes}
	now := contextTexts(main)
	outcome, err := ontology.Apply(now, units, ask, ontology.Plan(contextTexts(read), units, ask))
	if err != nil {
		// What changed since tells more than the rule that this broke.
		if diff := outdated(contextTexts(read), now, units, ask); diff != "" {
			return refuse(diff)
		}
		return refuse(err.Error())
	}
	after, refusals := ContextAfter(main, nil, changes)
	refusals = append(refusals, mistakesOf(ReadContext(main, units), ReadContext(after, units), nil, changes)...)
	if len(refusals) > 0 {
		return refuse(RefusalText(refusals))
	}
	did = outcome.String()
	if again := markAgain(main, after, units); len(again) > 0 {
		marked, refusals := ContextAfter(after, nil, again)
		if len(refusals) > 0 {
			return refuse(RefusalText(refusals))
		}
		after, changes = marked, append(changes, again...)
		did += "\nThe next round looks again at " + joinAnd(namesOf(again)) + ", and leaves the other choices as they are.\n"
	}
	return after, ContextWhys(changes), did, ""
}

func namesOf(changes []ontology.Proposal) []string {
	out := make([]string, len(changes))
	for i, p := range changes {
		out[i] = p.On
	}
	return out
}

// outdated says what changed since the context was read, when the change could
// be made then and can't now.
func outdated(read, now ontology.Files, units []ontology.Unit, ask ontology.Ask) string {
	then := ontology.Plan(read, units, ask)
	if len(then.Broken) > 0 {
		return ""
	}
	return then.Differs(ontology.Plan(now, units, ask))
}

// Commit is the message of the commit that makes the change: what and why, who
// sent it, and the change it is.
func (c ContextChange) Commit(problem, whys string) string {
	by := oneLine(c.By)
	if by == "" {
		by = "somebody who gave no name"
	}
	return "Change the context of Problem " + problem + "\n\n" + whys + "\nSent by: " + by + "\n" + c.Marker() + "\n"
}

// Marker is the line of the commit that names the change, so that an operator
// that stopped before it wrote the answer doesn't make it twice.
func (c ContextChange) Marker() string {
	sum := sha256.Sum256([]byte(c.Read + "\n" + c.Text))
	return "Context-change: " + c.ID + " " + hex.EncodeToString(sum[:8])
}

// MadeBy reports whether a commit with this message made the change.
func (c ContextChange) MadeBy(message string) bool {
	return slices.Contains(strings.Split(message, "\n"), c.Marker())
}
