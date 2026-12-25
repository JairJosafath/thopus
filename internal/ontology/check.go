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
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// An Error is one thing wrong with the form of an ontology.
type Error struct {
	Place Place
	Text  string
}

func (e Error) Error() string {
	if e.Place == (Place{}) {
		return e.Text
	}
	return e.Place.String() + ": " + e.Text
}

// Errors is everything wrong with it, so that one round can fix it all.
type Errors []Error

func (e Errors) Error() string {
	lines := make([]string, len(e))
	for i, one := range e {
		lines[i] = one.Error()
	}
	return strings.Join(lines, "\n")
}

func (e *Errors) add(p Place, format string, args ...any) {
	*e = append(*e, Error{p, fmt.Sprintf(format, args...)})
}

var goodID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)

// check says what is wrong with an ontology's form. It judges the model, so an
// ontology made in memory answers to the same rules as one read from files.
func check(o Ontology) Errors {
	var errs Errors
	scopes := map[string]bool{}
	scopeIDs := make([]string, 0, len(o.Scopes))
	for _, s := range o.Scopes {
		if !goodID.MatchString(s.ID) || strings.TrimSpace(s.Name) == "" {
			errs.add(s.Place, "scope %q needs an id (letters, digits and . _ / -) and a name", s.ID)
		}
		if scopes[s.ID] {
			errs.add(s.Place, "scope %q is there twice", s.ID)
		}
		scopes[s.ID] = true
		scopeIDs = append(scopeIDs, s.ID)
	}
	byID := map[string]*Item{}
	for i := range o.Items {
		it := &o.Items[i]
		if !goodID.MatchString(it.ID) {
			errs.add(it.Place, "a %s has the id %q; it needs one of letters, digits and . _ / -", it.Class, it.ID)
			continue
		}
		if first, taken := byID[it.ID]; taken {
			errs.add(it.Place, "the id %q is taken by a %s%s; every box, link and pin needs its own", it.ID, first.Class, at(first.Place))
			continue
		}
		byID[it.ID] = it
	}
	for i := range o.Items {
		it := &o.Items[i]
		if s := it.Scope(); s != "" && !scopes[s] && it.Class == Box {
			errs.add(it.Place, "%s is in scope %q, which doesn't exist%s; scopes: %s", it.label(), s, didYouMean(s, scopeIDs), orNone(scopeIDs))
		}
		if checkKind(&errs, it) {
			checkFields(&errs, it)
			checkEnds(&errs, it, o.Items, byID)
			checkAbout(&errs, it, byID)
		}
	}
	checkFacts(&errs, o.Facts, byID)
	return errs
}

func (i Item) label() string { return fmt.Sprintf("%s %q", i.Class, i.ID) }

func at(p Place) string {
	if p == (Place{}) {
		return ""
	}
	return " at " + p.String()
}

// kinds are the names an item of a class may have as its kind.
func kinds(c Class) (what string, names []string) {
	switch c {
	case Box:
		for _, l := range layers {
			names = append(names, l.ID)
		}
		return "plane", names
	case Link:
		for _, k := range links {
			names = append(names, k.Name)
		}
		return "kind of link", names
	default:
		for _, k := range pins {
			names = append(names, k.Name)
		}
		return "kind of pin", names
	}
}

func checkKind(errs *Errors, it *Item) bool {
	what, names := kinds(it.Class)
	if slices.Contains(names, it.Kind) {
		return true
	}
	if it.Kind == "" {
		errs.add(it.Place, "%s doesn't say its %s; use one of: %s", it.label(), what, strings.Join(names, ", "))
	} else {
		errs.add(it.Place, "%s: %q is no %s%s; use one of: %s", it.label(), it.Kind, what, didYouMean(it.Kind, names), strings.Join(names, ", "))
	}
	return false
}

// fieldsOf are the fields an item of a class and kind may have, besides those
// that make it that class.
func fieldsOf(c Class, kind string) []fieldDef {
	var own, shared []fieldDef
	switch c {
	case Box:
		shared = boxFields
		if l := layer(kind); l != nil {
			own = l.Fields
		}
	case Link:
		shared = linkFields
		if k := linkKind(kind); k != nil {
			own = k.Fields
		}
	case Pin:
		shared = pinFields
		if k := pinKind(kind); k != nil {
			own = k.Fields
		}
	}
	return slices.Concat(shared, own)
}

func checkFields(errs *Errors, it *Item) {
	defs := fieldsOf(it.Class, it.Kind)
	names := make([]string, len(defs))
	for i, d := range defs {
		names[i] = d.Name
	}
	for _, name := range sortedKeys(it.Fields) {
		i := slices.Index(names, name)
		if i < 0 {
			errs.add(it.Place, "%s has an unknown field %q%s; %s may have: %s", it.label(), name,
				didYouMean(name, names), kindOf(it), strings.Join(names, ", "))
			continue
		}
		checkValue(errs, it, defs[i])
	}
	for _, d := range defs {
		if _, has := it.Fields[d.Name]; d.Must && !has {
			errs.add(it.Place, "%s needs a %s", it.label(), d.Name)
		}
	}
}

func kindOf(it *Item) string {
	if it.Class == Box {
		return fmt.Sprintf("a box on %q", it.Kind)
	}
	return fmt.Sprintf("a %s of kind %q", it.Class, it.Kind)
}

func checkValue(errs *Errors, it *Item, d fieldDef) {
	v := it.Fields[d.Name]
	switch d.Type {
	case flagType:
		if _, ok := v.(bool); !ok {
			errs.add(it.Place, "%s: %s must be true or false", it.label(), d.Name)
		}
	case listType:
		l, ok := v.([]string)
		if !ok || len(l) == 0 || slices.ContainsFunc(l, blank) {
			errs.add(it.Place, "%s: %s must be a list of texts, none of them empty", it.label(), d.Name)
		}
	default:
		s, ok := v.(string)
		switch {
		case !ok || blank(s):
			errs.add(it.Place, "%s: %s must be a text, and not an empty one", it.label(), d.Name)
		case len(d.OneOf) > 0 && !slices.Contains(d.OneOf, s):
			errs.add(it.Place, "%s: %s is %q%s; use one of: %s", it.label(), d.Name, s, didYouMean(s, d.OneOf), strings.Join(d.OneOf, ", "))
		}
	}
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func checkEnds(errs *Errors, it *Item, all []Item, byID map[string]*Item) {
	if it.Class != Link {
		return
	}
	k := linkKind(it.Kind)
	good := true
	for i, end := range []struct{ word, id string }{{"from", it.From}, {"to", it.To}} {
		if b := byID[end.id]; b != nil && b.Class == Box {
			continue
		}
		good = false
		var on, may []string
		for _, e := range k.Ends {
			on = append(on, e[i])
		}
		for _, b := range all {
			if b.Class == Box && slices.Contains(on, b.Kind) {
				may = append(may, b.ID)
			}
		}
		errs.add(it.Place, "%s goes %s %q, which is no box%s; %q goes %s a box on %s: %s", it.label(), end.word, end.id,
			didYouMean(end.id, may), it.Kind, end.word, strings.Join(on, " or "), some(may))
	}
	if !good {
		return
	}
	from, to := byID[it.From], byID[it.To]
	if !slices.Contains(k.Ends, [2]string{from.Kind, to.Kind}) {
		var may []string
		for _, e := range k.Ends {
			may = append(may, fmt.Sprintf("from %s to %s", e[0], e[1]))
		}
		errs.add(it.Place, "%s: %q goes %s, but %q is on %s and %q on %s", it.label(), it.Kind, strings.Join(may, " or "),
			from.ID, from.Kind, to.ID, to.Kind)
	}
}

func checkAbout(errs *Errors, it *Item, byID map[string]*Item) {
	if it.Class != Pin {
		return
	}
	k := pinKind(it.Kind)
	if len(it.About) == 0 {
		errs.add(it.Place, "%s needs an about: the ids of what it is about", it.label())
	}
	may := "boxes and links"
	if len(k.OnPins) > 0 {
		may += " and pins of kind " + strings.Join(k.OnPins, ", ")
	}
	var closable []string
	ids, unsure := sortedKeys(byID), false
	for _, id := range it.About {
		on := byID[id]
		switch {
		case on == nil:
			unsure = true
			errs.add(it.Place, "%s is about %q, which doesn't exist%s; it may be about %s", it.label(), id, didYouMean(id, ids), may)
		case on.Class == Pin && !slices.Contains(k.OnPins, on.Kind):
			errs.add(it.Place, "%s is about %q, a pin of kind %q; it may be about %s", it.label(), id, on.Kind, may)
		default:
			_, names := kinds(on.Class)
			unsure = unsure || !slices.Contains(names, on.Kind)
			closable = append(closable, gapKeys(on, byID)...)
		}
	}
	for _, key := range it.List(closesField) {
		// Until what it is about is right, nobody knows which gaps that has.
		if !unsure && !slices.Contains(closable, key) {
			errs.add(it.Place, "%s closes %q, which is no gap of what it is about%s; use one of: %s", it.label(), key,
				didYouMean(key, closable), orNone(closable))
		}
	}
}

func checkFacts(errs *Errors, facts []Fact, byID map[string]*Item) {
	seen := make([]string, 0, len(sightings))
	for _, s := range sightings {
		seen = append(seen, s.Seen)
	}
	var first *moment
	for _, f := range facts {
		if it := byID[f.About]; it == nil || it.Class == Pin {
			errs.add(f.Place, "a fact is about %q, which is no box or link", f.About)
		}
		if blank(f.Where) {
			errs.add(f.Place, "the fact about %q needs a where: the place it was seen in, such as test or live", f.About)
		}
		if !slices.Contains(seen, f.Seen) {
			errs.add(f.Place, "the fact about %q: seen is %q%s; use one of: %s", f.About, f.Seen, didYouMean(f.Seen, seen), strings.Join(seen, ", "))
		}
		m, err := parseMoment(f.At)
		if err != nil {
			errs.add(f.Place, "the fact about %q: at: %v", f.About, err)
			continue
		}
		if first == nil {
			first = &m
		}
		if first.dated != m.dated {
			errs.add(f.Place, "the fact about %q is at %q, but the first fact is at %q; use steps or dates, not both", f.About, f.At, facts[0].At)
		}
	}
}

// didYouMean suggests the nearest of the names, when one is near.
func didYouMean(name string, names []string) string {
	best, near := "", max(1, len(name)/3)+1
	for _, n := range slices.Sorted(slices.Values(names)) {
		if d := distance(strings.ToLower(name), strings.ToLower(n)); d < near {
			best, near = n, d
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf(" (did you mean %q?)", best)
}

// distance counts the letters to add, drop or change to turn a into b.
func distance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diagonal := row[0]
		row[0] = i + 1
		for j := range len(b) {
			cost := 1
			if a[i] == b[j] {
				cost = 0
			}
			diagonal, row[j+1] = row[j+1], min(row[j+1]+1, row[j]+1, diagonal+cost)
		}
	}
	return row[len(b)]
}

// some lists names, and says how many it leaves out of a long list.
func some(names []string) string {
	const most = 20
	if len(names) > most {
		return fmt.Sprintf("%s and %d more", strings.Join(names[:most], ", "), len(names)-most)
	}
	return orNone(names)
}

func orNone(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}
