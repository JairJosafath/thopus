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

package ontology

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// What was seen working (#819). The caller says what was seen and where; the
// engine says of which links something can be seen, what that makes of each,
// and how a file holds it.

// Covers are the links that a passing check of a task's part has seen work, by
// id: the links the task is about, and those that start at a box it is about.
// Only links a program can show count, and of a box only those that stay within
// the part: that two parts work together has to be said by naming their link.
func (g *Graph) Covers(t Task) []string {
	var out []string
	add := func(l *Item, named bool) {
		if !g.runs(l) || slices.Contains(out, l.ID) {
			return
		}
		parts := g.ofLink(l)
		// A link that no part does or keeps is the task's to say.
		if len(parts) == 0 || slices.Contains(parts, t.Unit) && (named || len(parts) == 1) {
			out = append(out, l.ID)
		}
	}
	for _, id := range t.About {
		it, ok := g.byID[id]
		switch {
		case !ok:
		case it.Class == Link:
			add(it, true)
		case it.Class == Box && !isUnit(it):
			for _, l := range g.touching[id] {
				if l.From == id {
					add(l, false)
				}
			}
		}
	}
	return out
}

// runs reports whether a check can see a link work. A link with a note proves
// nothing.
func (g *Graph) runs(l *Item) bool {
	return l.Class == Link && !g.loose[l.ID] && linkKind(l.Kind) != nil && linkKind(l.Kind).Runs
}

// ofLink are the Units at a link's ends: the ends themselves, or those that do
// or keep them.
func (g *Graph) ofLink(l *Item) []string {
	var out []string
	for _, end := range []string{l.From, l.To} {
		of := g.parts(end)
		if isUnit(g.byID[end]) {
			of = []string{end}
		}
		for _, u := range of {
			if !slices.Contains(out, u) {
				out = append(out, u)
			}
		}
	}
	return out
}

// Proof is how a link stands with what was seen of it.
type Proof string

// A link that can't be seen working has no Proof, "".
const (
	// NeverSeen is planned, and nobody saw it work yet.
	NeverSeen Proof = "never seen"
	// SeenWorking worked the last time anybody looked.
	SeenWorking Proof = "seen"
	// FailsNow worked once, and what saw it fails now.
	FailsNow Proof = "fails now"
)

// Proved is what was seen of a link: the last time it worked, and since when it
// doesn't. Where places differ, one where it fails now counts first.
func (g *Graph) Proved(id string) (p Proof, worked, fails Sighting) {
	it, ok := g.byID[id]
	if !ok || !g.runs(it) {
		return "", worked, fails
	}
	p = NeverSeen
	places := map[string]bool{}
	for _, s := range g.o.Seen {
		if s.About != id || places[s.Where] {
			continue
		}
		places[s.Where] = true
		last := g.Look(id, View{where: s.Where})
		ok := g.lastConfirmed(id, s.Where)
		switch {
		case ok.About == "":
			// It never worked there, so there is nothing to lose.
		case last.Seen != Confirmed && p != FailsNow:
			p, worked, fails = FailsNow, ok, last
		case last.Seen == Confirmed && p != FailsNow && (p == NeverSeen || later(ok, worked)):
			p, worked = SeenWorking, ok
		}
	}
	return p, worked, fails
}

func (g *Graph) lastConfirmed(id, where string) Sighting {
	var out Sighting
	for _, s := range g.o.Seen {
		if s.About == id && s.Where == where && s.Seen == Confirmed && (out.About == "" || !later(out, s)) {
			out = s
		}
	}
	return out
}

func later(a, b Sighting) bool {
	x, _ := parseMoment(a.At)
	y, _ := parseMoment(b.At)
	return x.compare(y) > 0
}

// Unplanned are the things seen that nobody planned and that no rule or
// question has closed.
func (g *Graph) Unplanned() []Sighting {
	return slices.DeleteFunc(slices.Clone(g.o.Seen), func(s Sighting) bool {
		if s.Seen != unplanned || len(s.Near) == 0 {
			return true
		}
		return g.settle(Gap{About: s.Near[0], Key: UnplannedKey(s.ID)}, s.Near[1:]...).State != StateOpen
	})
}

// UnplannedKey is what a rule or question says in closes to close something
// unplanned.
func UnplannedKey(id string) string { return detail(unplanned, id) }

// ClosesUnplanned are the ids of the unplanned things its pins close, each with
// the pin's.
func (g *Graph) ClosesUnplanned() map[string]string {
	out := map[string]string{}
	for _, it := range g.o.Items {
		for _, key := range it.List(closesField) {
			if check, id, _ := strings.Cut(key, " "); it.Class == Pin && check == unplanned {
				out[id] = it.ID
			}
		}
	}
	return out
}

// WithSeen is the same graph with what was seen. What is about something that
// isn't there says nothing and is left out.
func (g *Graph) WithSeen(seen []Sighting) *Graph {
	o := clone(g.o)
	o.Seen, o.Unlooked = nil, false
	for _, s := range seen {
		if s.Near = slices.DeleteFunc(slices.Clone(s.Near), func(id string) bool { return g.byID[id] == nil }); len(s.Near) == 0 {
			s.Near = nil
		}
		if g.byID[s.About] != nil || s.Seen == unplanned && s.Near != nil {
			o.Seen = append(o.Seen, s)
		}
	}
	return build(o)
}

// Seen is a copy of what was seen.
func (g *Graph) Seen() []Sighting { return clone(g.o).Seen }

// SeenText says of every link that can be seen working how it stands, and what
// was seen that nobody planned, a line each.
func (g *Graph) SeenText() string {
	lines := map[Proof][]string{}
	for i := range g.o.Items {
		id := g.o.Items[i].ID
		p, worked, fails := g.Proved(id)
		line := id
		switch p {
		case "":
			continue
		case SeenWorking:
			line += ": worked in " + worked.when()
		case FailsNow:
			line += ": worked in " + worked.when() + ", and fails in " + fails.when()
		case NeverSeen:
		}
		lines[p] = append(lines[p], line)
	}
	for _, s := range g.Unplanned() {
		lines[unplanned] = append(lines[unplanned], fmt.Sprintf("%s, near %s: %s, in %s [%s]", s.ID,
			strings.Join(s.Near, ", "), oneLine(s.Say), s.when(), UnplannedKey(s.ID)))
	}
	var b strings.Builder
	for _, one := range []struct {
		is    Proof
		title string
	}{{FailsNow, "Worked before, and fails now"}, {unplanned, "Seen, and in no plan"},
		{NeverSeen, "Planned, and never seen working"}, {SeenWorking, "Seen working"}} {
		if len(lines[one.is]) > 0 {
			fmt.Fprintf(&b, "%s:\n  %s\n", one.title, strings.Join(lines[one.is], "\n  "))
		}
	}
	if b.Len() == 0 {
		return "It has no link that a check can see work.\n"
	}
	return b.String()
}

func (f Sighting) when() string {
	s := f.Where + " at " + f.At
	if f.Commit != "" {
		s += ", commit " + f.Commit[:min(len(f.Commit), 12)]
	}
	return s
}

// sightingFile is one sighting as a file has it.
type sightingFile struct {
	About   string   `yaml:"about,omitempty"`
	ID      string   `yaml:"id,omitempty"`
	Say     string   `yaml:"say,omitempty"`
	Near    []string `yaml:"near,omitempty"`
	Seen    string   `yaml:"seen"`
	Where   string   `yaml:"where"`
	At      string   `yaml:"at"`
	Commit  string   `yaml:"commit,omitempty"`
	Run     string   `yaml:"run,omitempty"`
	Value   string   `yaml:"value,omitempty"`
	Because string   `yaml:"because,omitempty"`
}

// ReadSeen reads what was seen from files, by path. One about something that is
// gone is no mistake. A file with a mistake gives nothing, and says so: half
// of what was seen would look like the rest was not.
func ReadSeen(files Files) ([]Sighting, Errors) {
	var out []Sighting
	var wrong Errors
	for _, p := range sortedKeys(files) {
		if path.Ext(p) != ".yaml" {
			continue
		}
		var list []yaml.Node
		if err := yaml.Unmarshal([]byte(files[p]), &list); err != nil {
			wrong.add(Place{File: p}, "is no list of what was seen: %v", err)
			continue
		}
		var of []Sighting
		var errs Errors
		for _, n := range list {
			var f sightingFile
			if err := n.Decode(&f); err != nil {
				errs.add(Place{File: p, Line: n.Line}, "%v", err)
				continue
			}
			of = append(of, Sighting{About: f.About, ID: f.ID, Say: f.Say, Near: f.Near, Seen: f.Seen, Where: f.Where,
				At: f.At, Commit: f.Commit, Run: f.Run, Value: f.Value, Because: f.Because, Place: Place{File: p, Line: n.Line}})
		}
		checkSeen(&errs, of)
		if wrong = append(wrong, errs...); len(errs) == 0 {
			out = append(out, of...)
		}
	}
	return out, wrong
}

// WriteSeen is the text of a file with what was seen, in an order that doesn't
// depend on the list's.
func WriteSeen(head string, seen []Sighting) (string, error) {
	seen = slices.Clone(seen)
	slices.SortStableFunc(seen, func(a, b Sighting) int {
		return cmp.Or(strings.Compare(a.About, b.About), strings.Compare(a.ID, b.ID),
			strings.Compare(a.Where, b.Where), strings.Compare(a.At, b.At))
	})
	list := make([]sightingFile, len(seen))
	for i, s := range seen {
		list[i] = sightingFile{About: s.About, ID: s.ID, Say: s.Say, Near: s.Near, Seen: s.Seen, Where: s.Where, At: s.At,
			Commit: s.Commit, Run: s.Run, Value: s.Value, Because: s.Because}
	}
	raw, err := yaml.Marshal(list)
	if err != nil {
		return "", err
	}
	return head + string(raw), nil
}

// NewUnplanned is a sighting of something nobody planned, near what the plan has.
func NewUnplanned(id, say string, near ...string) Sighting {
	return Sighting{ID: id, Say: say, Near: near, Seen: unplanned}
}
