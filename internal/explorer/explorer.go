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

// Package explorer answers what the UI's explorer asks of a Problem's context
// (#818): the boxes and links to draw, what a picked one rests on and what may
// break, and what a change would do. All of it comes from internal/ontology;
// this package only turns the Problem's status into files the engine reads, and
// its answers into JSON. It reads nothing itself and writes nothing: a change
// is made by the operator, on the files.
package explorer

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// A Request is what the page asks: the context as the Problem's status has it,
// its Units, and what is picked and proposed.
type Request struct {
	Items []Item `json:"items"`
	Units []Unit `json:"units"`
	// Seen is status.contextSeen, and SeenTotal how many there are: of a list
	// that was cut nobody can say that a link was never seen.
	Seen      []Sighting `json:"seen,omitempty"`
	SeenTotal int        `json:"seenTotal,omitempty"`
	// Pick is the box, link or pin to trace, "" for none.
	Pick string `json:"pick,omitempty"`
	// Changes are the proposals to try.
	Changes []Change `json:"changes,omitempty"`
}

// An Item is one entry of status.context.
type Item struct {
	Kind     string     `json:"kind"`
	Name     string     `json:"name"`
	Core     string     `json:"core,omitempty"`
	Scope    string     `json:"scope,omitempty"`
	Standing string     `json:"standing,omitempty"`
	Origin   string     `json:"origin,omitempty"`
	Links    []ItemLink `json:"links,omitempty"`
	About    []string   `json:"about,omitempty"`
	Because  []string   `json:"because,omitempty"`
	Units    []string   `json:"units,omitempty"`
	Gaps     []Gap      `json:"gaps,omitempty"`
	Wrong    string     `json:"wrong,omitempty"`
}

// An ItemLink is one link of an Item.
type ItemLink struct {
	To       string `json:"to"`
	As       string `json:"as,omitempty"`
	When     string `json:"when,omitempty"`
	Effect   string `json:"effect,omitempty"`
	Verb     string `json:"verb,omitempty"`
	Affects  string `json:"affects,omitempty"`
	Sign     string `json:"sign,omitempty"`
	Standing string `json:"standing,omitempty"`
}

// A Gap is what nobody has said yet. Fill is the key that closes it, "" when no
// one key does.
type Gap struct {
	Key  string `json:"key"`
	Text string `json:"text"`
	Fill string `json:"fill,omitempty"`
}

// A Sighting is one entry of status.contextSeen.
type Sighting struct {
	About  string   `json:"about,omitempty"`
	Seen   string   `json:"seen"`
	Where  string   `json:"where"`
	At     string   `json:"at"`
	Commit string   `json:"commit,omitempty"`
	Run    string   `json:"run,omitempty"`
	ID     string   `json:"id,omitempty"`
	Say    string   `json:"say,omitempty"`
	Near   []string `json:"near,omitempty"`
}

// A Proof is what was seen of a link: when it last worked, and since when it
// fails.
type Proof struct {
	// Is is "never seen", "seen" or "fails now".
	Is     string    `json:"is"`
	Worked *Sighting `json:"worked,omitempty"`
	Fails  *Sighting `json:"fails,omitempty"`
}

// A Unit is one of the Problem's Units.
type Unit struct {
	Name string   `json:"name"`
	Uses []string `json:"uses,omitempty"`
}

// A Change is one proposal, as plan/changes.yaml has it.
type Change struct {
	Verb string `json:"verb"`
	On   string `json:"on"`
	To   string `json:"to,omitempty"`
	As   string `json:"as,omitempty"`
	Key  string `json:"key,omitempty"`
	// Value is what a set sets; "" takes the key away.
	Value string `json:"value,omitempty"`
	// More is what a link says besides.
	More map[string]string `json:"more,omitempty"`
	Why  string            `json:"why,omitempty"`
}

// An Answer is everything the page draws and says.
type Answer struct {
	Layers []Layer `json:"layers"`
	Boxes  []Box   `json:"boxes"`
	Links  []Link  `json:"links"`
	Pins   []Pin   `json:"pins"`
	// Words are the links a file may start, for each pair of layers.
	Words []Word `json:"words"`
	// Unplanned is what was seen and is in no plan.
	Unplanned []Sighting `json:"unplanned,omitempty"`
	Pick      *Pick      `json:"pick,omitempty"`
	Plan      *Plan      `json:"plan,omitempty"`
}

// A Layer is one plate of the stack.
type Layer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// A Box is one thing on a plate.
type Box struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Layer string `json:"layer"`
	// Kind is the planner's own word for it.
	Kind  string `json:"kind"`
	Scope string `json:"scope,omitempty"`
	// Standing is "" for a Unit and a note, of which nobody says.
	Standing string `json:"standing,omitempty"`
	Gaps     []Gap  `json:"gaps,omitempty"`
	Wrong    string `json:"wrong,omitempty"`
	// How is added, removed or changed by the proposals.
	How string `json:"how,omitempty"`
}

// A Link joins two boxes.
type Link struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
	// As is the word it has in its file, Word what the page writes on it, and
	// Say the whole link as a sentence.
	As       string `json:"as"`
	Word     string `json:"word"`
	Say      string `json:"say"`
	When     string `json:"when,omitempty"`
	Standing string `json:"standing,omitempty"`
	// Tell is what tells it from another between the same two.
	Tell map[string]string `json:"tell,omitempty"`
	How  string            `json:"how,omitempty"`
	// Proof is nil for a link no check can see work.
	Proof *Proof `json:"proof,omitempty"`
}

// A Pin is a rule, fact, question or example, and what it is about.
type Pin struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	About    []string `json:"about,omitempty"`
	Standing string   `json:"standing,omitempty"`
	Gaps     []Gap    `json:"gaps,omitempty"`
	Wrong    string   `json:"wrong,omitempty"`
	How      string   `json:"how,omitempty"`
}

// A Word is a link that may join two layers, and what it has to say besides.
type Word struct {
	From  string `json:"from"`
	To    string `json:"to"`
	As    string `json:"as"`
	Needs []Need `json:"needs,omitempty"`
}

// A Need is a key, with its values when only some are allowed.
type Need struct {
	Key   string   `json:"key"`
	OneOf []string `json:"oneOf,omitempty"`
}

// A Pick is what was asked of one box, link or pin.
type Pick struct {
	ID string `json:"id"`
	// Means says of a link what a change does to it, in sentences.
	Means        []string `json:"means,omitempty"`
	Breaks       []Step   `json:"breaks"`
	Rests        []Step   `json:"rests"`
	BreaksBeyond int      `json:"breaksBeyond,omitempty"`
	RestsBeyond  int      `json:"restsBeyond,omitempty"`
}

// A Step is one box a trace reached.
type Step struct {
	ID  string `json:"id"`
	Via string `json:"via,omitempty"`
	Far int    `json:"far"`
	// Again says that it won't break, and has to be looked at again.
	Again bool     `json:"again,omitempty"`
	When  []string `json:"when,omitempty"`
}

// A Plan is what the proposals would do.
type Plan struct {
	// Text is the proposals as spec.contextChanges takes them.
	Text string `json:"text"`
	// Says is each proposal in words, and Broken what stops them all.
	Says    []string `json:"says"`
	Broken  []string `json:"broken,omitempty"`
	Reaches []string `json:"reaches,omitempty"`
	Opens   []string `json:"opens,omitempty"`
	Closes  []string `json:"closes,omitempty"`
}

const (
	noteLayer = "note"
	folder    = "context/"
	// placeholder stands for what a file says and the status doesn't, so that the
	// engine knows it is there.
	placeholder = "in its file"
	originKey   = "origin"
	computed    = "computed"
	effectKey   = "effect"
	verbKey     = "verb"
)

// Explore answers one request.
func Explore(req Request) (Answer, error) {
	files, units, err := asFiles(req)
	if err != nil {
		return Answer{}, err
	}
	now, _ := ontology.OpenFiles(files, units)
	now = now.WithSeen(sightings(req.Seen))
	a := &answerer{items: map[string]Item{}, now: now, shown: now, how: map[string]string{}, cut: req.SeenTotal > len(req.Seen)}
	for _, it := range req.Items {
		a.items[it.Name] = it
	}
	var plan *Plan
	if len(req.Changes) > 0 {
		if plan, err = a.try(files, units, req.Changes); err != nil {
			return Answer{}, err
		}
	}
	out := a.draw()
	out.Plan = plan
	if req.Pick != "" {
		out.Pick = a.pick(req.Pick)
	}
	return out, nil
}

type answerer struct {
	items map[string]Item
	// now is the context as it is, and shown with the proposals in it.
	now, shown *ontology.Graph
	how        map[string]string
	// cut says that not all that was seen is known here.
	cut bool
}

func sightings(seen []Sighting) []ontology.Sighting {
	out := make([]ontology.Sighting, len(seen))
	for i, s := range seen {
		out[i] = ontology.Sighting{About: s.About, Seen: s.Seen, Where: s.Where, At: s.At, Commit: s.Commit, Run: s.Run,
			ID: s.ID, Say: s.Say, Near: s.Near}
	}
	return out
}

func sighting(s ontology.Sighting) *Sighting {
	return &Sighting{About: s.About, Seen: s.Seen, Where: s.Where, At: s.At, Commit: s.Commit, Run: s.Run,
		ID: s.ID, Say: s.Say, Near: s.Near}
}

func (a *answerer) proof(id string) *Proof {
	is, worked, fails := a.shown.Proved(id)
	switch {
	case is == "", is == ontology.NeverSeen && a.cut:
		return nil
	case is == ontology.NeverSeen:
		return &Proof{Is: string(is)}
	case is == ontology.SeenWorking:
		return &Proof{Is: string(is), Worked: sighting(worked)}
	}
	return &Proof{Is: string(is), Worked: sighting(worked), Fails: sighting(fails)}
}

// try works out what the proposals do. When nothing is broken, they are in
// what is shown.
func (a *answerer) try(files ontology.Files, units []ontology.Unit, changes []Change) (*Plan, error) {
	proposals := make([]ontology.Proposal, len(changes))
	plan := &Plan{}
	for i, c := range changes {
		proposals[i] = c.proposal()
		plan.Says = append(plan.Says, a.says(c))
	}
	var err error
	if plan.Text, err = ontology.WriteProposals(proposals); err != nil {
		return nil, err
	}
	outcome := ontology.Plan(files, units, ontology.Ask{Proposals: proposals})
	for _, e := range outcome.Broken {
		text := e.Text
		if e.Place.File != "" {
			text = strings.TrimSuffix(strings.TrimPrefix(e.Place.File, folder), ".md") + ": " + text
		}
		plan.Broken = append(plan.Broken, text)
	}
	if len(plan.Broken) > 0 {
		return plan, nil
	}
	// A renamed file keeps its kind and its gaps.
	for _, c := range changes {
		if ontology.Verb(c.Verb) == ontology.Rename {
			a.items[c.To] = a.items[c.On]
		}
	}
	after := maps.Clone(files)
	for _, f := range outcome.Files {
		if f.After == "" {
			delete(after, f.Path)
		} else {
			after[f.Path] = f.After
		}
	}
	a.shown, _ = ontology.OpenFiles(after, units)
	a.shown = a.shown.WithSeen(outcome.Carry(a.now.Seen()))
	for _, c := range outcome.Changes {
		if c.ID != "" {
			a.how[c.ID] = c.How
		}
	}
	for _, s := range outcome.Affected {
		if name := a.name(s.ID); !slices.Contains(plan.Reaches, name) {
			plan.Reaches = append(plan.Reaches, name)
		}
	}
	for _, g := range outcome.NewGaps {
		plan.Opens = append(plan.Opens, a.name(g.About)+": "+oneLine(g.Text))
	}
	for _, g := range outcome.ClosedGaps {
		// One the status doesn't list was closed already, in a way it doesn't say.
		if it, listed := a.items[g.About]; listed && !slices.ContainsFunc(it.Gaps, func(is Gap) bool { return is.Key == g.Key }) {
			continue
		}
		plan.Closes = append(plan.Closes, a.name(g.About)+": "+oneLine(g.Text))
	}
	return plan, nil
}

func (c Change) proposal() ontology.Proposal {
	p := ontology.Proposal{Verb: ontology.Verb(c.Verb), On: c.On, To: c.To, As: c.As, Key: c.Key, Why: oneLine(c.Why)}
	if c.Value != "" {
		p.Value = text(c.Value)
	}
	for _, key := range sorted(c.More) {
		p.More = append(p.More, text(key), text(c.More[key]))
	}
	return p
}

func (a *answerer) says(c Change) string {
	on := a.name(c.On)
	switch ontology.Verb(c.Verb) {
	case ontology.Set:
		if c.Value == "" {
			return fmt.Sprintf("Take the %s away from “%s”", c.Key, on)
		}
		return fmt.Sprintf("Set the %s of “%s” to “%s”", c.Key, on, oneLine(c.Value))
	case ontology.AddLink:
		return "Add: " + sentence(on, word(c.As, c.More[verbKey], ""), a.name(c.To), c.More[effectKey], c.More["when"])
	case ontology.Unlink:
		return "Take away: " + sentence(on, word(c.As, c.More[verbKey], ""), a.name(c.To), c.More[effectKey], "")
	case ontology.Rename:
		return fmt.Sprintf("Call “%s” “%s”", on, spaced(c.To))
	case ontology.Remove:
		return fmt.Sprintf("Remove “%s”", on)
	}
	return c.Verb
}

// name is what a person calls an item, in what is shown or in what was.
func (a *answerer) name(id string) string {
	for _, g := range []*ontology.Graph{a.shown, a.now} {
		it, ok := g.Get(id)
		switch {
		case !ok:
		case it.Class == ontology.Link:
			return a.say(it)
		case a.isUnit(it):
			return it.ID
		}
	}
	return spaced(id)
}

func (a *answerer) isUnit(it ontology.Item) bool {
	layers := ontology.Layers()
	return it.Kind == layers[len(layers)-1].ID
}

func (a *answerer) say(l ontology.Item) string {
	return sentence(a.name(l.From), word(l.Kind, l.Text(verbKey), l.Text("sign")), a.name(l.To), l.Text(effectKey), l.Text("when"))
}

func sentence(from, word, to, effect, when string) string {
	s := fmt.Sprintf("%s %s %s", from, word, to)
	if effect != "" {
		s += " (" + oneLine(effect) + ")"
	}
	if when != "" {
		s += ", only when " + oneLine(when)
	}
	return s
}

// word is a link's word so that it reads in a sentence.
func word(as, verb, sign string) string {
	switch {
	case sign == "hurts":
		return sign
	case verb != "":
		return oneLine(verb)
	case strings.HasSuffix(as, " by"), strings.HasSuffix(as, " from"):
		return "is " + as
	case as == "":
		return "is linked to"
	}
	return as
}

func (a *answerer) draw() Answer {
	out := Answer{Layers: []Layer{}, Boxes: []Box{}, Links: []Link{}, Pins: []Pin{}, Words: []Word{}}
	for _, l := range ontology.Layers() {
		out.Layers = append(out.Layers, Layer(l))
	}
	for _, w := range ontology.LinkWords() {
		one := Word{From: w.From, To: w.To, As: w.As}
		for _, n := range w.Needs {
			one.Needs = append(one.Needs, Need(n))
		}
		out.Words = append(out.Words, one)
	}
	notes := false
	add := func(it ontology.Item, how string) {
		file := a.items[it.ID]
		gaps, standing := gapsOf(file), it.Standing()
		switch it.Class {
		case ontology.Box:
			box := Box{ID: it.ID, Name: a.name(it.ID), Layer: it.Kind, Kind: file.Kind, Scope: it.Scope(),
				Standing: standing, Gaps: gaps, Wrong: file.Wrong, How: how}
			if it.Kind == noteLayer {
				notes, box.Standing = true, ""
			}
			if a.isUnit(it) {
				box.Standing = ""
			}
			out.Boxes = append(out.Boxes, box)
		case ontology.Link:
			l := Link{ID: it.ID, From: it.From, To: it.To, As: it.Kind, Word: word(it.Kind, it.Text(verbKey), it.Text("sign")),
				Say: a.say(it), When: oneLine(it.Text("when")), Standing: a.standing(it), How: how, Proof: a.proof(it.ID)}
			for _, key := range []string{effectKey, verbKey} {
				if v := it.Text(key); v != "" {
					l.Tell = map[string]string{key: v}
				}
			}
			out.Links = append(out.Links, l)
		case ontology.Pin:
			out.Pins = append(out.Pins, Pin{ID: it.ID, Name: a.name(it.ID), Kind: it.Kind, About: it.About,
				Standing: standing, Gaps: gaps, Wrong: file.Wrong, How: how})
		}
	}
	for _, it := range a.shown.Ontology().Items {
		add(it, a.how[it.ID])
	}
	if a.shown != a.now {
		for _, it := range a.now.Ontology().Items {
			if _, stays := a.shown.Get(it.ID); !stays {
				add(it, ontology.Removed)
			}
		}
	}
	out.Links = append(out.Links, a.unread(out.Links)...)
	for _, s := range a.shown.Unplanned() {
		out.Unplanned = append(out.Unplanned, *sighting(s))
	}
	if notes {
		out.Layers = append(out.Layers, Layer{noteLayer, "Notes"})
	}
	return out
}

// unread are the links the status has and the engine can't read, as in a status
// from before it said a link's verb: they are drawn, and carry nothing.
func (a *answerer) unread(drawn []Link) []Link {
	has := map[string]bool{}
	for _, l := range drawn {
		has[l.From+"/"+l.As+"/"+l.To] = true
	}
	var out []Link
	for _, name := range sorted(a.items) {
		for _, l := range a.items[name].Links {
			id := name + "/" + l.As + "/" + l.To
			_, from := a.now.Get(name)
			_, to := a.now.Get(l.To)
			_, stays := a.shown.Get(name)
			if has[id] || !from || !to || !stays {
				continue
			}
			has[id] = true
			w := word(l.As, l.Verb, l.Sign)
			out = append(out, Link{ID: id, From: name, To: l.To, As: l.As, Word: w,
				Say: sentence(a.name(name), w, a.name(l.To), l.Effect, l.When), When: l.When})
		}
	}
	return out
}

// standing is a link's own, or else its file's; "" for one the Units make.
func (a *answerer) standing(l ontology.Item) string {
	if s := l.Text("standing"); s != "" {
		return s
	}
	for _, g := range []*ontology.Graph{a.shown, a.now} {
		if from, ok := g.Get(l.From); ok {
			if a.isUnit(from) || from.Kind == noteLayer {
				return ""
			}
			return from.Standing()
		}
	}
	return ""
}

func gapsOf(it Item) []Gap {
	out := slices.Clone(it.Gaps)
	for i := range out {
		out[i].Fill = ontology.Fills(it.Core, out[i].Key)
	}
	return out
}

func (a *answerer) pick(id string) *Pick {
	g := a.shown
	it, ok := g.Get(id)
	if !ok {
		if it, ok = a.now.Get(id); !ok {
			return nil
		}
		g = a.now
	}
	steps := func(d ontology.Direction) []Step {
		trace := g.Trace(id, d, ontology.DefaultDepth)
		out := make([]Step, 0, len(trace))
		for _, s := range trace {
			out = append(out, Step{ID: s.ID, Via: s.Via, Far: s.Far, Again: s.How == ontology.LookAgain, When: s.When})
		}
		return out
	}
	p := &Pick{ID: id, Breaks: steps(ontology.Breaks), Rests: steps(ontology.Rests),
		BreaksBeyond: g.Beyond(id, ontology.Breaks, ontology.DefaultDepth),
		RestsBeyond:  g.Beyond(id, ontology.Rests, ontology.DefaultDepth)}
	if it.Class != ontology.Link {
		return p
	}
	for _, s := range p.Breaks {
		if s.Far == 1 && !s.Again {
			cause := it.From
			if s.ID == it.From {
				cause = it.To
			}
			p.Means = append(p.Means, fmt.Sprintf("When “%s” changes, “%s” may break.", a.name(cause), a.name(s.ID)))
		}
	}
	if len(p.Means) == 0 {
		p.Means = []string{"A change of one doesn’t break the other, as far as anyone has said."}
	}
	return p
}

// front is a file's front matter, as the engine reads it.
type front struct {
	Kind     string              `yaml:"kind"`
	Core     string              `yaml:"core,omitempty"`
	Name     string              `yaml:"name"`
	Scope    string              `yaml:"scope,omitempty"`
	Standing string              `yaml:"standing,omitempty"`
	Origin   string              `yaml:"origin,omitempty"`
	How      string              `yaml:"how,omitempty"`
	Why      string              `yaml:"why,omitempty"`
	OK       string              `yaml:"ok,omitempty"`
	About    []string            `yaml:"about,omitempty"`
	Because  []string            `yaml:"because,omitempty"`
	Units    []string            `yaml:"units,omitempty"`
	Links    []map[string]string `yaml:"links,omitempty"`
	Filled   map[string]string   `yaml:",inline"`
}

// asFiles writes the context as files the engine reads. The status has no file's
// text, so what the engine needs to find there gets a placeholder: first what a
// file can't do without, and then what would be missing and the status doesn't
// list as missing.
func asFiles(req Request) (ontology.Files, []ontology.Unit, error) {
	units := make([]ontology.Unit, len(req.Units))
	for i, u := range req.Units {
		units[i] = ontology.Unit{Name: u.Name, Uses: u.Uses}
	}
	files, fronts := ontology.Files{}, map[string]*front{}
	for _, it := range req.Items {
		if it.Name == "" || strings.ContainsAny(it.Name, "/\\") {
			return nil, nil, errors.New("an item has no name that a file can have")
		}
		f := it.front()
		fronts[it.Name] = f
		if err := f.write(files, it.Name); err != nil {
			return nil, nil, err
		}
	}
	missing := map[string]bool{}
	for _, it := range req.Items {
		for _, g := range it.Gaps {
			missing[it.Name+"\n"+g.Key] = true
		}
	}
	g, _ := ontology.OpenFiles(files, units)
	for _, gap := range g.OpenGaps(ontology.View{}) {
		it, _ := g.Get(gap.About)
		f, key := fronts[gap.About], ontology.Fills(it.Kind, gap.Key)
		if f == nil || key == "" || missing[gap.About+"\n"+gap.Key] {
			continue
		}
		f.Filled[key] = placeholder
		if err := f.write(files, gap.About); err != nil {
			return nil, nil, err
		}
	}
	return files, units, nil
}

func (it Item) front() *front {
	f := &front{Kind: it.Kind, Name: it.Name, Units: it.Units, Filled: map[string]string{}}
	typed := it.Core != "" && it.Core != noteLayer
	if typed {
		f.Core, f.Scope, f.Standing, f.Origin = it.Core, it.Scope, it.Standing, it.Origin
		f.About, f.Because = it.About, it.Because
		switch it.Origin {
		case computed:
			f.How = placeholder
		case string(ontology.StateOutside):
			f.Why = placeholder
		}
		if it.Core == "example" {
			f.OK = placeholder
		}
	}
	for _, l := range it.Links {
		one := map[string]string{"to": l.To}
		for key, v := range map[string]string{"as": l.As, "when": l.When, effectKey: l.Effect, verbKey: l.Verb,
			"affects": l.Affects, "sign": l.Sign, "standing": l.Standing} {
			if v != "" && (typed || key == "as") {
				one[key] = v
			}
		}
		f.Links = append(f.Links, one)
	}
	return f
}

func (f *front) write(files ontology.Files, name string) error {
	raw, err := yaml.Marshal(f)
	if err != nil {
		return err
	}
	files[folder+name+".md"] = "---\n" + string(raw) + "---\n" + placeholder + "\n"
	return nil
}

func text(s string) *yaml.Node {
	n := &yaml.Node{}
	n.SetString(s)
	return n
}

func sorted[T any](m map[string]T) []string { return slices.Sorted(maps.Keys(m)) }

// spaced is a file's name in words: reserve-stock is Reserve stock.
func spaced(name string) string {
	s := strings.ReplaceAll(name, "-", " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
