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
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// A round may reshape what its Problem has (docs/plans/done/ontology.md, step 5;
// docs/plans/done/reshape.md): split a Unit, merge two, or move one to another
// place. The plan proposes it in plan/reshape.yaml, the Problem's autopilot
// gates it, and agents carry it out through the round's issues: the operator
// changes only Unit objects, makes a new place by scaffolding it as it
// scaffolds any Unit, and deletes a merged Unit once its issues are closed.

// PlanReshapeFile is where a plan proposes its reshapes.
const PlanReshapeFile = "plan/reshape.yaml"

// The kinds of a reshape, as Unit.spec.reshape.kind and
// Problem.status.reshapes[].kind name them.
const (
	ReshapeSplit = "Split"
	ReshapeMerge = "Merge"
	ReshapeMove  = "Move"
)

// The phases of a reshape the Problem records.
const (
	// ReshapeWaiting waits for the person's yes, under Needs you.
	ReshapeWaiting = "Waiting"
	// ReshapeCarrying is carried out: its Units are changed and its issues filed.
	ReshapeCarrying = "Carrying"
	// ReshapeDone has its issues closed, and a merge's Unit deleted.
	ReshapeDone = "Done"
)

// AttentionReshape is a Needs you entry's kind for a waiting reshape.
const AttentionReshape = "Reshape"

// MaxReshapes is how many reshapes a round proposes, and MaxReshapeRecords
// how many a Problem's status keeps, the done ones dropped oldest first.
const (
	MaxReshapes       = 3
	MaxReshapeRecords = 20
)

// The gate's decisions on a reshape.
const (
	// GateGo carries the reshape out in this round.
	GateGo = "Go"
	// GateWait records it for the person, and the round leaves it out.
	GateWait = "Wait"
	// GateRefuse fails the round: autopilot Off reshapes only when a prompt asks.
	GateRefuse = "Refuse"
)

// Reshape is one entry of plan/reshape.yaml.
type Reshape struct {
	// Kind is ReshapeSplit, ReshapeMerge or ReshapeMove.
	Kind string
	// Unit is the Unit split, merged away or moved.
	Unit string
	// Into is a split's new Unit, or the Unit a merge keeps.
	Into string
	// To is a move's new place.
	To *PlanPlace
	// Why is the planner's reason, for the person.
	Why string
}

// Same reports whether two reshapes ask for the same change, whatever their why.
func (r Reshape) Same(o Reshape) bool {
	return r.Kind == o.Kind && r.Unit == o.Unit && r.Into == o.Into &&
		(r.To == nil) == (o.To == nil) && (r.To == nil || *r.To == *o.To)
}

// Units are the Units the reshape changes: the one it names, and a split's
// or a merge's other.
func (r Reshape) Units() []string {
	if r.Into == "" {
		return []string{r.Unit}
	}
	return []string{r.Unit, r.Into}
}

// String says the reshape in a few words.
func (r Reshape) String() string {
	switch r.Kind {
	case ReshapeSplit:
		return fmt.Sprintf("split Unit %s, making Unit %s", r.Unit, r.Into)
	case ReshapeMerge:
		return fmt.Sprintf("merge Unit %s into Unit %s", r.Unit, r.Into)
	}
	to := "?"
	if r.To != nil {
		to = PlaceString(*r.To)
	}
	return fmt.Sprintf("move Unit %s to %s", r.Unit, to)
}

// PlaceString is a place as a person reads it: repository, or repository/path.
func PlaceString(p PlanPlace) string {
	if p.Path == "" {
		return p.Repository
	}
	return p.Repository + "/" + p.Path
}

// ReshapeRecord is a reshape as the Problem's status keeps it.
type ReshapeRecord struct {
	Reshape
	// Round proposed it (Waiting) or carries it out.
	Round int
	Phase string
	// Issues are the plan's numbers (n) of the round's issues that carry it out.
	Issues []int
	Since  time.Time
}

type reshapeFile struct {
	Reshapes []reshapeEntry `yaml:"reshapes"`
}

type reshapeEntry struct {
	Split string     `yaml:"split"`
	Merge string     `yaml:"merge"`
	Move  string     `yaml:"move"`
	Into  string     `yaml:"into"`
	To    *PlanPlace `yaml:"to"`
	Why   string     `yaml:"why"`
}

// parseReshapes reads plan/reshape.yaml strictly: each entry names exactly
// one of split, merge and move, with into for a split or a merge and to for
// a move. An absent or empty file reshapes nothing.
func parseReshapes(s string) ([]Reshape, error) {
	var f reshapeFile
	dec := yaml.NewDecoder(strings.NewReader(s))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w; the file holds reshapes: [{split|merge|move: unit, into: unit, to: "+
			"{repository, path}, why: sentence}]", err)
	}
	out := make([]Reshape, 0, len(f.Reshapes))
	for i, e := range f.Reshapes {
		r := Reshape{Into: e.Into, To: e.To, Why: strings.Join(strings.Fields(e.Why), " ")}
		named := 0
		for _, k := range []struct{ kind, unit string }{
			{ReshapeSplit, e.Split}, {ReshapeMerge, e.Merge}, {ReshapeMove, e.Move},
		} {
			if k.unit != "" {
				r.Kind, r.Unit = k.kind, k.unit
				named++
			}
		}
		entry := fmt.Sprintf("entry %d", i+1)
		switch {
		case named != 1:
			return nil, fmt.Errorf("%s names %d of split, merge and move; name exactly one", entry, named)
		case r.Kind == ReshapeMove && (r.To == nil || r.Into != ""):
			return nil, fmt.Errorf("%s moves Unit %s: give it to: {repository, path} and no into", entry, r.Unit)
		case r.Kind != ReshapeMove && (r.Into == "" || r.To != nil):
			return nil, fmt.Errorf("%s: a %s names into: the other Unit, and no to", entry, strings.ToLower(r.Kind))
		case r.Why == "":
			return nil, fmt.Errorf("%s: why is empty; say in a sentence why the Problem is better reshaped", entry)
		}
		out = append(out, r)
	}
	return out, nil
}

// ReshapeGate is what decides whether a round's reshape goes ahead: the
// Problem's autopilot, whether the round takes a new prompt, and what earlier
// rounds proposed or carry out.
type ReshapeGate struct {
	Mode      string
	NewPrompt bool
	Round     int
	Records   []ReshapeRecord
}

// Decide gates one reshape (docs/plans/done/reshape.md, decision 2). Autopilot On
// carries it out. Ask records it for the person, and carries it out in a
// later round that takes a new prompt, the person's answer, and proposes it
// again. Off refuses it unless the round takes a new prompt. A reshape this
// round already carries out (a restart of its apply) goes on.
func (g ReshapeGate) Decide(r Reshape) string {
	if slices.ContainsFunc(g.Records, func(rec ReshapeRecord) bool {
		return rec.Phase == ReshapeCarrying && rec.Round == g.Round && rec.Same(r)
	}) {
		return GateGo
	}
	switch AutopilotMode(g.Mode) {
	case AutopilotOn:
		return GateGo
	case AutopilotOff:
		if g.NewPrompt {
			return GateGo
		}
		return GateRefuse
	}
	if g.NewPrompt && slices.ContainsFunc(g.Records, func(rec ReshapeRecord) bool {
		return rec.Phase == ReshapeWaiting && rec.Round < g.Round && rec.Same(r)
	}) {
		return GateGo
	}
	return GateWait
}

// Gated splits a plan's reshapes by the gate: those that go ahead and those
// that wait. The refused ones CheckPlan refuses.
func (g ReshapeGate) Gated(reshapes []Reshape) (goes, waits []Reshape) {
	for _, r := range reshapes {
		switch g.Decide(r) {
		case GateGo:
			goes = append(goes, r)
		case GateWait:
			waits = append(waits, r)
		}
	}
	return goes, waits
}

// gate is current's gate for the plan's round.
func (c CurrentModel) gate() ReshapeGate {
	return ReshapeGate{Mode: c.Autopilot, NewPrompt: c.NewPrompt, Round: c.Round, Records: c.Reshapes}
}

// GoingReshapes are the plan's reshapes that the round carries out.
func GoingReshapes(plan Plan, current CurrentModel) []Reshape {
	goes, _ := current.gate().Gated(plan.Reshapes)
	return goes
}

// mergingAway are the Units a merge carries away, in this plan or a round
// before it, until each is deleted: a plan may leave them out of
// model.yaml and still file their issues.
func mergingAway(plan Plan, current CurrentModel) []string {
	var out []string
	for _, r := range GoingReshapes(plan, current) {
		if r.Kind == ReshapeMerge {
			out = append(out, r.Unit)
		}
	}
	for _, rec := range current.Reshapes {
		if rec.Kind == ReshapeMerge && rec.Phase == ReshapeCarrying && !slices.Contains(out, rec.Unit) {
			out = append(out, rec.Unit)
		}
	}
	return out
}

// formerUnits are the Units merges took away: the context may still name
// them, as the Unit they went into holds their code.
func formerUnits(current CurrentModel) []string {
	var out []string
	for _, rec := range current.Reshapes {
		if rec.Kind == ReshapeMerge && rec.Phase != ReshapeWaiting {
			out = append(out, rec.Unit)
		}
	}
	return out
}

// UnitPlaceOf is where a Unit's code lives: its place, or the root of a
// repository named after it.
func UnitPlaceOf(o PlanObject) PlanPlace {
	if o.Place == nil {
		return PlanPlace{Repository: o.Name}
	}
	p := *o.Place
	if p.Repository == "" {
		p.Repository = o.Name
	}
	return p
}

// checkReshapes checks plan/reshape.yaml against the gate and what the plan
// does: a reshape that goes ahead is carried out by the plan's Units and
// issues, one that waits leaves them as they are.
func checkReshapes(plan Plan, current CurrentModel, refuse func(string, string, ...any)) {
	if n := len(plan.Reshapes); n > MaxReshapes {
		refuse(PlanReshapeFile, "proposes %d reshapes; a round proposes at most %d, so keep the rest for later",
			n, MaxReshapes)
	}
	gate := current.gate()
	busy := map[string]string{}
	for _, rec := range current.Reshapes {
		if rec.Phase == ReshapeCarrying && rec.Round != current.Round {
			for _, u := range rec.Units() {
				busy[u] = rec.String()
			}
		}
	}
	taken := map[string]bool{}
	for _, r := range plan.Reshapes {
		subject := PlanReshapeFile
		for _, u := range r.Units() {
			if was, ok := busy[u]; ok {
				refuse(subject, "%s: Unit %s is still being reshaped (%s); propose it once that is done", r, u, was)
			}
			if taken[u] {
				refuse(subject, "%s: Unit %s is in another reshape of this round; reshape a Unit once a round", r, u)
			}
			taken[u] = true
		}
		switch gate.Decide(r) {
		case GateRefuse:
			refuse(subject, "%s: the Problem's autopilot is Off, which reshapes only when a new prompt asks; "+
				"leave it out, and say in %s that you would", r, PlanChoicesFile)
		case GateWait:
			checkWaitingReshape(plan, current, r, refuse)
		default:
			checkGoingReshape(plan, current, r, refuse)
		}
	}
}

// existed reports whether the Problem has the Unit now.
func existed(current CurrentModel, name string) (PlanObject, bool) {
	return findObject(current.Objects, Ref{KindUnit, name})
}

// carrying reports whether this round already carries the reshape out: a
// restart of its apply finds its Units changed.
func carrying(current CurrentModel, r Reshape) bool {
	return slices.ContainsFunc(current.Reshapes, func(rec ReshapeRecord) bool {
		return rec.Phase == ReshapeCarrying && rec.Round == current.Round && rec.Same(r)
	})
}

// checkWaitingReshape refuses a waiting reshape the plan already carries out:
// it waits for the person, so the round leaves its Units as they are.
func checkWaitingReshape(plan Plan, current CurrentModel, r Reshape, refuse func(string, string, ...any)) {
	why := "it waits for the person's yes (autopilot Ask), so this round proposes it and leaves "
	if _, ok := existed(current, r.Unit); !ok {
		refuse(PlanReshapeFile, "%s: there is no Unit %s in the Problem", r, r.Unit)
		return
	}
	switch r.Kind {
	case ReshapeSplit:
		if _, ok := existed(current, r.Into); !ok {
			if _, inPlan := findObject(plan.Objects, Ref{KindUnit, r.Into}); inPlan {
				refuse(PlanReshapeFile, "%s: %sUnit %s out of %s and its issues for a later round", r, why,
					r.Into, PlanModelFile)
			}
		}
	case ReshapeMerge:
		if _, ok := findObject(plan.Objects, Ref{KindUnit, r.Unit}); !ok {
			refuse(PlanReshapeFile, "%s: %sUnit %s in %s as it is", r, why, r.Unit, PlanModelFile)
		}
	case ReshapeMove:
		before, _ := existed(current, r.Unit)
		if o, ok := findObject(plan.Objects, Ref{KindUnit, r.Unit}); ok && o.Place != nil &&
			UnitPlaceOf(o) != UnitPlaceOf(before) {
			refuse(PlanReshapeFile, "%s: %sUnit %s's place as it is", r, why, r.Unit)
		}
	}
}

// checkGoingReshape checks a reshape the round carries out: its Units are as
// the reshape says in model.yaml, and the round's issues carry the code.
func checkGoingReshape(plan Plan, current CurrentModel, r Reshape, refuse func(string, string, ...any)) {
	subject := PlanReshapeFile
	before, ok := existed(current, r.Unit)
	if !ok {
		refuse(subject, "%s: there is no Unit %s in the Problem; reshape only its Units", r, r.Unit)
		return
	}
	again := carrying(current, r)
	switch r.Kind {
	case ReshapeSplit:
		if _, exists := existed(current, r.Into); exists && !again {
			refuse(subject, "%s: Unit %s exists already; a split makes a new Unit, so name a new one", r, r.Into)
		}
		into, inPlan := findObject(plan.Objects, Ref{KindUnit, r.Into})
		if !inPlan {
			refuse(subject, "%s: write the new Unit %s in %s, with its place", r, r.Into, PlanModelFile)
		} else if UnitPlaceOf(into) == UnitPlaceOf(before) {
			refuse(subject, "%s: Unit %s needs a place of its own, not Unit %s's", r, r.Into, r.Unit)
		}
		checkReshapeIssues(plan, r, r.Into, r.Unit, refuse)
	case ReshapeMerge:
		if _, exists := existed(current, r.Into); !exists {
			refuse(subject, "%s: there is no Unit %s in the Problem; a merge keeps a Unit it has", r, r.Into)
		}
		if _, inPlan := findObject(plan.Objects, Ref{KindUnit, r.Unit}); inPlan {
			refuse(subject, "%s: leave Unit %s out of %s: the merge deletes it once its issues are closed",
				r, r.Unit, PlanModelFile)
		}
		if _, inPlan := findObject(plan.Objects, Ref{KindUnit, r.Into}); !inPlan {
			refuse(subject, "%s: keep Unit %s in %s", r, r.Into, PlanModelFile)
		}
		checkReshapeIssues(plan, r, r.Into, r.Unit, refuse)
	case ReshapeMove:
		checkMove(plan, current, r, before, again, refuse)
		if len(IssuesFor(plan.Issues, r.Unit)) == 0 {
			refuse(subject, "%s: file an issue on Unit %s that copies its code to %s and removes it from %s",
				r, r.Unit, PlaceString(*r.To), PlaceString(UnitPlaceOf(before)))
		}
	}
}

// checkReshapeIssues checks the issues of a split or a merge: one on the Unit
// that takes the code in, and one on the Unit it comes from, after it, that
// takes it out.
func checkReshapeIssues(plan Plan, r Reshape, in, out string, refuse func(string, string, ...any)) {
	ins := IssuesFor(plan.Issues, in)
	if len(ins) == 0 {
		refuse(PlanReshapeFile, "%s: file an issue on Unit %s that brings its part of Unit %s's code in", r, in, out)
		return
	}
	for _, issue := range IssuesFor(plan.Issues, out) {
		if slices.ContainsFunc(ins, func(i PlanIssue) bool { return slices.Contains(issue.After, i.N) }) {
			return
		}
	}
	refuse(PlanReshapeFile, "%s: file an issue on Unit %s that removes the code Unit %s took, after: the issue "+
		"that brings it in (%s)", r, out, in, ins[0].File)
}

// checkMove checks a move's new place: written on the Unit in model.yaml, not
// the old one, and one an agent can carry the code to (decision 4).
func checkMove(plan Plan, current CurrentModel, r Reshape, before PlanObject, again bool,
	refuse func(string, string, ...any)) {
	subject := PlanReshapeFile
	to := *r.To
	if to.Repository == "" {
		refuse(subject, "%s: to names no repository", r)
		return
	}
	if reason := CheckDNSLabel(to.Repository); reason != "" {
		refuse(subject, "%s: to.repository %s", r, reason)
	}
	if strings.HasPrefix(to.Repository, ProblemRepository("")) {
		refuse(subject, "%s: to.repository can't start with problem-: that is where the planner works", r)
	}
	o, ok := findObject(plan.Objects, Ref{KindUnit, r.Unit})
	if !ok || o.Place == nil || UnitPlaceOf(o) != to {
		refuse(subject, "%s: write Unit %s in %s with place %s", r, r.Unit, PlanModelFile, placeYAML(to))
	}
	from := UnitPlaceOf(before)
	if again {
		return
	}
	if from == to {
		refuse(subject, "%s: Unit %s is there already", r, r.Unit)
		return
	}
	if from.Repository == to.Repository && (from.Path == "" || to.Path == "") {
		refuse(subject, "%s: a Unit at a repository's root has it to itself; move it to another repository, "+
			"or between two folders of one", r)
	}
	if from.Repository != to.Repository && from.Path != "" {
		for _, other := range current.Objects {
			if other.Name != r.Unit && UnitPlaceOf(other).Repository == from.Repository {
				refuse(subject, "%s: Unit %s shares repository %s with Unit %s, and an agent can't remove its "+
					"folder from another repository; split it into a new Unit there and merge it away instead",
					r, r.Unit, from.Repository, other.Name)
				break
			}
		}
	}
}

func placeYAML(p PlanPlace) string {
	return fmt.Sprintf("{repository: %s, path: %q}", p.Repository, p.Path)
}

// ReshapeSource is where a reshape's code comes from, for the Unit that takes it.
type ReshapeSource struct {
	Unit  string
	Place PlanPlace
}

// ObjectReshape is a reshape as one Unit of it records it (Unit.spec.reshape).
type ObjectReshape struct {
	Round int
	Kind  string
	From  ReshapeSource
}

// ReshapeTargets are the Units a round's going reshapes change, by name: the
// split's new Unit, the merge's Unit that keeps, the moved Unit, each with
// where its code comes from. objects are the Problem's Units before the round.
func ReshapeTargets(goes []Reshape, objects []PlanObject, round int) map[string]ObjectReshape {
	out := map[string]ObjectReshape{}
	for _, r := range goes {
		from, ok := findObject(objects, Ref{KindUnit, r.Unit})
		if !ok {
			continue
		}
		target := r.Into
		if r.Kind == ReshapeMove {
			target = r.Unit
		}
		out[target] = ObjectReshape{Round: round, Kind: r.Kind,
			From: ReshapeSource{Unit: r.Unit, Place: UnitPlaceOf(from)}}
	}
	return out
}

// NextReshapes is the Problem's reshapes once a round applies: what goes ahead
// is Carrying with the round's issues on its Units, what waits is Waiting (an
// earlier proposal of the same keeps its round and since), and a waiting one
// a round with a new prompt didn't propose again is dropped, as the person
// answered it. Done ones past MaxReshapeRecords go, oldest first.
func NextReshapes(records []ReshapeRecord, plan Plan, current CurrentModel, now time.Time) []ReshapeRecord {
	goes, waits := current.gate().Gated(plan.Reshapes)
	var out []ReshapeRecord
	for _, rec := range records {
		switch {
		case rec.Phase != ReshapeWaiting:
			if rec.Phase != ReshapeCarrying || rec.Round != current.Round {
				out = append(out, rec)
			}
		case slices.ContainsFunc(waits, rec.Same):
			out = append(out, rec)
		case !current.NewPrompt && !slices.ContainsFunc(goes, rec.Same):
			out = append(out, rec)
		}
	}
	for _, r := range goes {
		rec := ReshapeRecord{Reshape: r, Round: current.Round, Phase: ReshapeCarrying, Since: now}
		if i := slices.IndexFunc(records, func(x ReshapeRecord) bool {
			return x.Phase == ReshapeCarrying && x.Round == current.Round && x.Same(r)
		}); i >= 0 {
			rec.Since = records[i].Since
		}
		for _, issue := range plan.Issues {
			if slices.Contains(r.Units(), issue.Unit) {
				rec.Issues = append(rec.Issues, issue.N)
			}
		}
		out = append(out, rec)
	}
	for _, r := range waits {
		if !slices.ContainsFunc(out, func(x ReshapeRecord) bool { return x.Phase == ReshapeWaiting && x.Same(r) }) {
			out = append(out, ReshapeRecord{Reshape: r, Round: current.Round, Phase: ReshapeWaiting, Since: now})
		}
	}
	for len(out) > MaxReshapeRecords {
		i := max(slices.IndexFunc(out, func(x ReshapeRecord) bool { return x.Phase == ReshapeDone }), 0)
		out = slices.Delete(out, i, i+1)
	}
	return out
}

// ReshapesNeedYou are the waiting reshapes, as Needs you entries.
func ReshapesNeedYou(records []ReshapeRecord) []NeedsYou {
	var out []NeedsYou
	for _, rec := range records {
		if rec.Phase != ReshapeWaiting {
			continue
		}
		out = append(out, NeedsYou{Kind: AttentionReshape, Name: rec.Unit,
			Question: fmt.Sprintf("Round %d proposes to %s.", rec.Round, rec.Reshape),
			Recommend: "Say yes in a prompt and the next round carries it out through issues; say no, or " +
				"nothing about it in a prompt, and it is dropped.",
			Why: sentence(rec.Why, "The planner gave no reason."), Since: rec.Since})
	}
	return out
}

// ReshapeIssue is one issue a reshape waits for: its Unit and whether it is closed.
type ReshapeIssue struct {
	N      int
	Filed  bool
	Closed bool
}

// ReshapeFinished reports whether a carrying reshape is done: each of its issues
// is filed and closed.
func ReshapeFinished(issues []ReshapeIssue) bool {
	for _, i := range issues {
		if !i.Filed || !i.Closed {
			return false
		}
	}
	return true
}

// workspaceReshape is one reshape as the planner reads it in
// model/reshapes.yaml.
type workspaceReshape struct {
	Split string     `yaml:"split,omitempty"`
	Merge string     `yaml:"merge,omitempty"`
	Move  string     `yaml:"move,omitempty"`
	Into  string     `yaml:"into,omitempty"`
	To    *PlanPlace `yaml:"to,omitempty"`
	Why   string     `yaml:"why,omitempty"`
	Round int        `yaml:"round"`
	Phase string     `yaml:"phase"`
}

// WorkspaceReshapes is model/reshapes.yaml: the Problem's reshapes, in
// reshape.yaml's form with their round and phase, "" when there are none.
func WorkspaceReshapes(records []ReshapeRecord) (string, error) {
	if len(records) == 0 {
		return "reshapes: []\n", nil
	}
	var out struct {
		Reshapes []workspaceReshape `yaml:"reshapes"`
	}
	for _, rec := range records {
		w := workspaceReshape{Into: rec.Into, To: rec.To, Why: rec.Why, Round: rec.Round, Phase: rec.Phase}
		switch rec.Kind {
		case ReshapeSplit:
			w.Split = rec.Unit
		case ReshapeMerge:
			w.Merge = rec.Unit
		default:
			w.Move = rec.Unit
		}
		out.Reshapes = append(out.Reshapes, w)
	}
	b, err := yaml.Marshal(out)
	return string(b), err
}

// renderReshapes is problem.md's section on reshaping: how the Problem's
// autopilot gates a reshape, and how many wait or are carried out.
func renderReshapes(ws ProblemWorkspace) string {
	var gate string
	switch AutopilotMode(ws.Autopilot) {
	case AutopilotOn:
		gate = "is On: a reshape you propose goes ahead in its round"
	case AutopilotOff:
		gate = "is Off: reshape only when a **new** prompt asks for it"
	default:
		gate = "is Ask: a reshape you propose waits for the person's yes, so propose it alone first, and " +
			"carry it out in the round whose **new** prompt says yes"
	}
	waiting, carrying := 0, 0
	for _, rec := range ws.Reshapes {
		switch rec.Phase {
		case ReshapeWaiting:
			waiting++
		case ReshapeCarrying:
			carrying++
		}
	}
	s := fmt.Sprintf("\n## Reshaping\n\nThe Problem's autopilot %s (rule 20).", gate)
	if waiting+carrying > 0 {
		s += fmt.Sprintf(" %s wait for the person and %s are carried out, listed in `%s`.",
			count(waiting, "reshape"), count(carrying, "reshape"), WorkspaceReshapesFile)
	}
	return s + "\n"
}
