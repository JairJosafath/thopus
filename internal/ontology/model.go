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

// Package ontology holds one graph of what is understood about a problem, and
// answers questions about it: get, find, trace, slice, compare, and what is
// missing (#807). It uses no network and knows nothing about thopus or
// Kubernetes; `make lint` holds it to that.
//
// The graph has boxes, each on one layer (why, who, what happens, what exists,
// what we build), links between them, and pins stuck on either: rules, facts,
// questions and examples. Which layers, links, fields and checks there are is
// data, all of it in schema.go. Reading files (read.go) is apart from the model
// they fill. docs/dev/ontology.md describes both.
package ontology

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Class is what an item is: a box, a link or a pin.
type Class string

// The three classes of item.
const (
	Box  Class = "box"
	Link Class = "link"
	Pin  Class = "pin"
)

// An Item is a box, a link or a pin.
type Item struct {
	Class Class
	ID    string
	// Kind is what a file says in core (goal, actor, action, thing, rule, fact,
	// question, example), or unit, or note for a file without core; and for a link its word.
	Kind string
	// From and To are the boxes a link joins, or a pin when a note is at the
	// other end.
	From, To string
	// About is what a pin is stuck on.
	About []string
	// Fields holds the rest: a string, a []string or a bool by field name.
	Fields map[string]any
	// Place is where a file says it.
	Place Place
	// lines are the lines of its fields in that file.
	lines map[string]int
	// broken is a note that its file didn't mean to be.
	broken bool
}

// A Place is a line in a file; the zero Place is nowhere.
type Place struct {
	File string
	Line int
}

func (p Place) String() string {
	if p.Line == 0 {
		return p.File
	}
	return fmt.Sprintf("%s:%d", p.File, p.Line)
}

// Text is a field's text, "" when the item doesn't say.
func (i Item) Text(field string) string {
	switch v := i.Fields[field].(type) {
	case string:
		return v
	case bool:
		return fmt.Sprint(v)
	case []string:
		return strings.Join(v, ", ")
	}
	return ""
}

// List is a field's list, nil when the item doesn't say.
func (i Item) List(field string) []string {
	v, _ := i.Fields[field].([]string)
	return v
}

// Name is what a person calls it: its own name, or else its id.
func (i Item) Name() string { return cmp.Or(i.Text(nameField), i.ID) }

// Scope is the scope it is at home in, "" for none.
func (i Item) Scope() string { return i.Text(scopeField) }

// Standing says how sure we are: assumed, unless the item says otherwise.
func (i Item) Standing() string { return cmp.Or(i.Text("standing"), assumed) }

func (i Item) is(c is) bool {
	says := i.Text(c.Field)
	return c.Field != "" && (says == c.Value || c.Value == anything && says != "")
}

// A Sighting is what was seen at one place and moment: of a planned box or
// link, or of something nobody planned. One about what is no longer there
// says nothing, so a rewired link starts unseen.
type Sighting struct {
	// About is the box or link, "" for something unplanned.
	About string
	// Where is the place it was seen in, such as test or live.
	Where string
	// At is when: a step (3) or a date (2026-12-25, or with a time, RFC 3339).
	At string
	// Seen is confirmed, missing, unexpected or unplanned.
	Seen           string
	Value, Because string
	// Say is what was seen that nobody planned, Near the boxes and links it is
	// about, and ID its name, so that a rule or question can close it.
	ID, Say string
	Near    []string
	// Commit is the version of the code it was seen on, and Run where to look:
	// both are the caller's, and say nothing to the engine.
	Commit string `json:",omitempty"`
	Run    string `json:",omitempty"`
	Place  Place
}

// Ontology is the plain content of one version, as files hold it.
type Ontology struct {
	Items []Item
	Seen  []Sighting
	// Unlooked says that the caller didn't say what was seen, so that a pin
	// closing something unplanned can't be held against it.
	Unlooked bool `json:"-"`
}

// Graph is one version of an ontology that passed every rule of its form. It
// never changes, so the same question always has the same answer; callers
// don't write to what it returns.
type Graph struct {
	o        Ontology
	byID     map[string]*Item
	touching map[string][]*Item // a box's links
	pinned   map[string][]*Item // what is stuck on an item
	loose    map[string]bool    // the links that touch a note
	version  string
}

// New checks an ontology and opens it. The error is Errors: everything that is
// wrong, each with its place and what is allowed.
func New(o Ontology) (*Graph, error) {
	if errs, _ := check(o); len(errs) > 0 {
		return nil, errs
	}
	return build(o), nil
}

func build(o Ontology) *Graph {
	g := &Graph{o: clone(o), byID: map[string]*Item{}, touching: map[string][]*Item{}, pinned: map[string][]*Item{}, loose: map[string]bool{}}
	for i := range g.o.Items {
		it := &g.o.Items[i]
		g.byID[it.ID] = it
		if choosing(it) && len(it.About) == 0 {
			// A choice is about the Units it decides something of.
			for _, d := range decidedBy(it) {
				if !slices.Contains(it.About, d.Unit) {
					it.About = append(it.About, d.Unit)
				}
			}
		}
		switch it.Class {
		case Link:
			g.touching[it.From] = append(g.touching[it.From], it)
			if it.To != it.From {
				g.touching[it.To] = append(g.touching[it.To], it)
			}
		case Pin:
			for _, id := range it.About {
				g.pinned[id] = append(g.pinned[id], it)
			}
		}
	}
	for _, it := range g.o.Items {
		if it.Class == Link && (g.byID[it.From].Kind == note || g.byID[it.To].Kind == note) {
			g.loose[it.ID] = true
		}
	}
	g.version = version(g.o)
	return g
}

func clone(o Ontology) Ontology {
	o.Items, o.Seen = slices.Clone(o.Items), slices.Clone(o.Seen)
	for i := range o.Seen {
		o.Seen[i].Near = slices.Clone(o.Seen[i].Near)
	}
	for i := range o.Items {
		it := &o.Items[i]
		it.About, it.Fields = slices.Clone(it.About), maps.Clone(it.Fields)
		for k, v := range it.Fields {
			if l, ok := v.([]string); ok {
				it.Fields[k] = slices.Clone(l)
			}
		}
	}
	return o
}

// Ontology is a copy of the content.
func (g *Graph) Ontology() Ontology { return clone(g.o) }

// Version names the content: two graphs that say the same have the same
// version, however their files are laid out.
func (g *Graph) Version() string { return g.version }

func version(o Ontology) string {
	o = clone(o)
	for i := range o.Items {
		o.Items[i].Place = Place{}
	}
	for i := range o.Seen {
		o.Seen[i].Place = Place{}
	}
	slices.SortFunc(o.Items, func(a, b Item) int { return strings.Compare(a.ID, b.ID) })
	slices.SortStableFunc(o.Seen, func(a, b Sighting) int {
		return cmp.Or(strings.Compare(a.About, b.About), strings.Compare(a.Where, b.Where), strings.Compare(a.At, b.At))
	})
	raw, err := json.Marshal(o)
	if err != nil {
		panic(err) // strings, lists of them and booleans always marshal
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:6])
}

// Get is the item with an id.
func (g *Graph) Get(id string) (Item, bool) {
	it, ok := g.byID[id]
	if !ok {
		return Item{}, false
	}
	return *it, true
}

// Scopes are the scopes its files name, in order.
func (g *Graph) Scopes() []string {
	var out []string
	for _, it := range g.o.Items {
		if s := it.Scope(); s != "" {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Links are the links that touch a box.
func (g *Graph) Links(id string) []Item { return values(g.touching[id]) }

// Pins are the rules, facts, questions and examples stuck on an item.
func (g *Graph) Pins(id string) []Item { return values(g.pinned[id]) }

func values(ps []*Item) []Item {
	out := make([]Item, len(ps))
	for i, p := range ps {
		out[i] = *p
	}
	return out
}

// Query asks for items; an empty field asks for nothing in particular.
type Query struct {
	Class Class
	// Kind is as an Item's.
	Kind     string
	Scope    string
	Standing string
	// Words must all be in what the item says, in any case.
	Words string
}

// Find returns the items that answer every part of a query, in file order. A
// class, kind, scope or standing that can't exist is an error, not an empty
// answer.
func (g *Graph) Find(q Query) ([]Item, error) {
	if err := g.known(q); err != nil {
		return nil, err
	}
	var out []Item
	words := strings.Fields(strings.ToLower(q.Words))
	for _, it := range g.o.Items {
		if q.Class != "" && it.Class != q.Class || q.Kind != "" && it.Kind != q.Kind ||
			q.Scope != "" && it.Scope() != q.Scope || q.Standing != "" && it.Standing() != q.Standing {
			continue
		}
		says := strings.ToLower(g.Line(it.ID))
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(says, w) }) {
			out = append(out, it)
		}
	}
	return out, nil
}

func (g *Graph) known(q Query) error {
	classes, every := []string{string(Box), string(Link), string(Pin)}, []string{}
	for _, c := range classes {
		if q.Class == "" || string(q.Class) == c {
			_, names := kinds(Class(c))
			every = append(every, names...)
		}
	}
	for _, one := range []struct {
		what, name string
		may        []string
	}{{"class", string(q.Class), classes}, {"kind", q.Kind, every}, {scopeField, q.Scope, g.Scopes()}, {"standing", q.Standing, standing.OneOf}} {
		if one.name != "" && !slices.Contains(one.may, one.name) {
			return fmt.Errorf("%q is no %s%s; use one of: %s", one.name, one.what, didYouMean(one.name, one.may), orNone(one.may))
		}
	}
	return nil
}

// Resolve turns what a person or agent calls something into its id: the id
// itself, a box's name, or part of just one box's name. It never picks
// between two.
func (g *Graph) Resolve(name string) (string, error) {
	if _, ok := g.byID[name]; ok {
		return name, nil
	}
	want := strings.ToLower(strings.TrimSpace(name))
	var exact, part, all []string
	for _, it := range g.o.Items {
		if it.Class != Box {
			continue
		}
		has := strings.ToLower(it.Name())
		all = append(all, it.Name())
		if has == want {
			exact = append(exact, it.ID)
		}
		if want != "" && strings.Contains(has, want) {
			part = append(part, it.ID)
		}
	}
	for _, found := range [][]string{exact, part} {
		if len(found) == 1 {
			return found[0], nil
		}
		if len(found) > 1 {
			return "", fmt.Errorf("%q can be more than one: %s; use the id", name, g.names(found))
		}
	}
	return "", fmt.Errorf("nothing is called %q%s; find <word> searches", name, didYouMean(name, all))
}

func (g *Graph) names(ids []string) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = fmt.Sprintf("%s (%s)", g.Name(id), id)
	}
	return strings.Join(out, ", ")
}

// A View is a place and a moment to look at what was seen. The zero View
// looks at the plan alone.
type View struct {
	where string
	until *moment
}

// View makes the view of one place up to a moment; "" is up to now.
func (g *Graph) View(where, until string) (View, error) {
	var places []string
	for _, f := range g.o.Seen {
		if !slices.Contains(places, f.Where) {
			places = append(places, f.Where)
		}
	}
	if !slices.Contains(places, where) {
		return View{}, fmt.Errorf("nothing was seen in %q%s; places: %s", where, didYouMean(where, places), orNone(places))
	}
	v := View{where: where}
	if until != "" {
		m, err := parseMoment(until)
		if err != nil {
			return View{}, err
		}
		if first, err := parseMoment(g.o.Seen[0].At); err == nil && first.dated != m.dated {
			return View{}, fmt.Errorf("%q can't be compared with the moments it was looked at, such as %q", until, g.o.Seen[0].At)
		}
		v.until = &m
	}
	return v, nil
}

// has says whether a sighting is in the view, and when it was.
func (v View) has(s Sighting) (moment, bool) {
	m, err := parseMoment(s.At)
	return m, err == nil && s.Where == v.where && (v.until == nil || m.compare(*v.until) <= 0)
}

// Planned is what Look says of something nobody has seen yet.
const Planned = "planned"

// Look is the last thing seen of an item in a view; Seen is Planned when that
// is nothing. It is worked out, never stored.
func (g *Graph) Look(id string, v View) Sighting {
	last, at := Sighting{About: id, Where: v.where, Seen: Planned}, moment{}
	for _, f := range g.o.Seen {
		m, in := v.has(f)
		if !in || f.About != id {
			continue
		}
		if last.Seen == Planned || m.compare(at) >= 0 {
			last, at = f, m
		}
	}
	return last
}
