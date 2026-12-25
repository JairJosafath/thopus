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
// It also says which items, by their place in the list, are the wrong ones.
func check(o Ontology) (Errors, map[int]bool) {
	var errs Errors
	bad := map[int]bool{}
	byID := map[string]*Item{}
	for i := range o.Items {
		it := &o.Items[i]
		// A link's id is made of its ends and its word, which may have spaces.
		if it.Class == Link && (blank(it.ID) || oneLine(it.ID) != it.ID) || it.Class != Link && !goodID.MatchString(it.ID) {
			errs.add(it.Place, "a %s has the id %q; it needs one of letters, digits and . _ / -", it.Class, it.ID)
			bad[i] = true
			continue
		}
		if first, taken := byID[it.ID]; taken {
			errs.add(it.Place, "%q is already a %s%s; every box, link and pin is there once", it.ID, first.nameKind(), at(first.Place))
			bad[i] = true
			continue
		}
		byID[it.ID] = it
	}
	for i := range o.Items {
		it, before := &o.Items[i], len(errs)
		if s := it.Scope(); s != "" && !goodWord.MatchString(s) {
			errs.add(it.at(scopeField), "%s: scope %q is not one word: letters, digits and dashes, starting with a letter", it.label(), s)
		}
		if checkKind(&errs, it, byID) {
			checkFields(&errs, it, byID)
			checkEnds(&errs, it, o.Items, byID)
			checkAbout(&errs, it, byID, o)
		}
		bad[i] = bad[i] || len(errs) > before
	}
	checkNeeds(&errs, o.Items, bad)
	checkChoices(&errs, o.Items, bad, byID)
	checkCircles(&errs, o.Items, bad)
	checkSeen(&errs, o.Seen)
	return errs, bad
}

// goodWord is a kind or a scope: one word.
var goodWord = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)

func (i Item) label() string { return fmt.Sprintf("%s %q", i.nameKind(), i.ID) }

// nameKind is what an item is in the words of a file.
func (i Item) nameKind() string {
	if _, names := kinds(i.Class); i.Class != Link && slices.Contains(names, i.Kind) {
		return i.Kind
	}
	return string(i.Class)
}

// at is the place of one of its fields.
func (i Item) at(field string) Place {
	p := i.Place
	if line, ok := i.lines[field]; ok {
		p.Line = line
	}
	return p
}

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
		return "core", append(names, note)
	case Link:
		for _, k := range links {
			names = append(names, k.Name)
		}
		return "word for a link", names
	default:
		for _, k := range pins {
			names = append(names, k.Name)
		}
		return "core", names
	}
}

func checkKind(errs *Errors, it *Item, byID map[string]*Item) bool {
	what, names := kinds(it.Class)
	if slices.Contains(names, it.Kind) || it.Class == Link && fromNote(it, byID) {
		return true
	}
	if it.Class == Link {
		if from := byID[it.From]; from != nil && len(starts(from.Kind)) > 0 {
			names = starts(from.Kind)
		}
	}
	errs.add(it.at(asField), "%s: %q is no %s%s; use one of: %s", it.label(), it.Kind, what, didYouMean(it.Kind, names), strings.Join(names, ", "))
	return false
}

// fromNote holds for a link whose word is the planner's own.
func fromNote(l *Item, byID map[string]*Item) bool {
	from := byID[l.From]
	return from != nil && from.Kind == note
}

// starts are the words of the links a box on a layer may start.
func starts(layer string) []string {
	var out []string
	for _, k := range links {
		if slices.ContainsFunc(k.Ends, func(e [2]string) bool { return e[0] == layer }) {
			out = append(out, k.Name)
		}
	}
	return out
}

// fieldsOf are the fields an item of a class and kind may have, besides those
// that make it that class.
func fieldsOf(c Class, kind string) []fieldDef {
	var own, shared []fieldDef
	switch c {
	case Box:
		shared = fileFields
		if l := layer(kind); l != nil {
			own = l.Fields
		}
	case Link:
		shared = linkFields
		if k := linkKind(kind); k != nil {
			own = k.Fields
		}
	case Pin:
		shared = fileFields
		if k := pinKind(kind); k != nil {
			own = k.Fields
		}
	}
	return slices.Concat(shared, own)
}

func checkFields(errs *Errors, it *Item, byID map[string]*Item) {
	if it.Class == Link && fromNote(it, byID) {
		return
	}
	defs := fieldsOf(it.Class, it.Kind)
	names := make([]string, len(defs))
	for i, d := range defs {
		names[i] = d.Name
	}
	for _, name := range sortedKeys(it.Fields) {
		i := slices.Index(names, name)
		if i < 0 {
			errs.add(it.at(name), "%s has an unknown key %q%s; %s may have: %s", it.label(), name,
				didYouMean(name, names), kindOf(it), strings.Join(names, ", "))
			continue
		}
		checkValue(errs, it, defs[i])
		if len(defs[i].Refs) > 0 {
			checkRefs(errs, it, defs[i], byID)
		}
	}
	for _, d := range defs {
		if _, has := it.Fields[d.Name]; d.Must && !has {
			errs.add(it.Place, "%s needs a key %q%s", it.label(), d.Name, choice(d))
		}
	}
	if it.is(fromElsewhere) && it.Text(whyField) == "" {
		errs.add(it.at(originField), "%s has its origin outside, so it needs a why", it.label())
	}
	if it.Class == Pin {
		checkPin(errs, it)
	}
	for _, u := range it.List(unitsField) {
		if b := byID[u]; b == nil || !isUnit(b) {
			all := unitNames(byID)
			errs.add(it.at(unitsField), "%s: units names %q, which is no Unit%s; Units: %s", it.label(), u, didYouMean(u, all), some(all))
		}
	}
}

func choice(d fieldDef) string {
	if len(d.OneOf) == 0 {
		return ""
	}
	return ": one of " + strings.Join(d.OneOf, ", ")
}

func checkPin(errs *Errors, it *Item) {
	if it.Text(textField) == "" {
		errs.add(it.Place, "%s says nothing: write it below the front matter", it.label())
	}
	any := pinKind(it.Kind).AnyOf
	if len(any) > 0 && !slices.ContainsFunc(any, func(f string) bool { return it.Text(f) != "" }) {
		errs.add(it.Place, "%s needs at least one of the keys %s", it.label(), strings.Join(any, ", "))
	}
}

func unitNames(byID map[string]*Item) []string {
	var out []string
	for _, id := range sortedKeys(byID) {
		if isUnit(byID[id]) {
			out = append(out, id)
		}
	}
	return out
}

func checkRefs(errs *Errors, it *Item, d fieldDef, byID map[string]*Item) {
	kinds := d.Refs
	if len(d.ChoiceRefs) > 0 && it.is(isChoice) {
		kinds = d.ChoiceRefs
	}
	var may []string
	for _, id := range sortedKeys(byID) {
		if p := byID[id]; p.Class != Link && slices.Contains(kinds, p.Kind) {
			may = append(may, id)
		}
	}
	for _, id := range it.List(d.Name) {
		// A fact whose file is wrong is told there, and not here too.
		if to := byID[id]; !slices.Contains(may, id) && (to == nil || !to.broken) {
			errs.add(it.at(d.Name), "%s: %s names %q, which is no %s%s; there are: %s", it.label(), d.Name, id, strings.Join(kinds, " or "), didYouMean(id, may), some(may))
		}
	}
}

func needsOf(it *Item) []needDef {
	if l := layer(it.Kind); it.Class == Box && l != nil {
		return l.Needs
	}
	if k := pinKind(it.Kind); it.Class == Pin && k != nil {
		return k.Needs
	}
	return nil
}

// checkNeeds finds what contradicts itself: a computed thing that says not how,
// or one that something changes.
func checkNeeds(errs *Errors, all []Item, bad map[int]bool) {
	for i := range all {
		it := &all[i]
		for _, n := range needsOf(it) {
			if !it.is(n.If) {
				continue
			}
			wrong := n.Field != "" && it.Text(n.Field) == "" || n.Link != "" && !slices.ContainsFunc(all, func(l Item) bool {
				return l.Class == Link && l.Kind == n.Link && l.From == it.ID
			})
			if wrong {
				errs.add(it.at(n.If.Field), "%s %s", it.label(), n.Say)
				bad[i] = true
			}
			for j, l := range all {
				if l.Class == Link && slices.Contains(n.Never, l.Kind) && (l.From == it.ID || l.To == it.ID) {
					errs.add(l.Place, "%s: %s %s", l.label(), it.label(), n.Say)
					bad[j] = true
				}
			}
		}
	}
}

// checkCircles finds a box that comes back to itself through others over links
// that can't go round. A box may feed itself: a recipe in a recipe.
func checkCircles(errs *Errors, all []Item, bad map[int]bool) {
	for _, k := range links {
		if !k.NoCircle {
			continue
		}
		next := map[string][]string{}
		for _, l := range all {
			if l.Class == Link && l.Kind == k.Name && l.From != l.To {
				next[l.From] = append(next[l.From], l.To)
			}
		}
		for i := range all {
			it := &all[i]
			if it.Class != Box || len(next[it.ID]) == 0 {
				continue
			}
			from := map[string]string{}
			for queue := []string{it.ID}; len(queue) > 0; queue = queue[1:] {
				for _, to := range next[queue[0]] {
					if _, been := from[to]; !been {
						from[to] = queue[0]
						queue = append(queue, to)
					}
				}
			}
			if _, round := from[it.ID]; round {
				way := []string{it.ID}
				for at := from[it.ID]; at != it.ID; at = from[at] {
					way = append(way, at)
				}
				way = append(way, it.ID)
				slices.Reverse(way)
				errs.add(it.Place, "%s is %s itself through others: %s", it.label(), k.Name, strings.Join(way, " > "))
				bad[i] = true
			}
		}
	}
}

func kindOf(it *Item) string {
	if it.Class == Link {
		return fmt.Sprintf("a link %q", it.Kind)
	}
	return "a file with core " + it.Kind
}

func checkValue(errs *Errors, it *Item, d fieldDef) {
	v := it.Fields[d.Name]
	switch d.Type {
	case flagType:
		if _, ok := v.(bool); !ok {
			errs.add(it.at(d.Name), "%s: %s must be true or false", it.label(), d.Name)
		}
	case listType:
		l, ok := v.([]string)
		if !ok || len(l) == 0 || slices.ContainsFunc(l, blank) {
			errs.add(it.at(d.Name), "%s: %s must be a list of texts, none of them empty", it.label(), d.Name)
		}
	default:
		s, ok := v.(string)
		switch {
		case !ok || blank(s):
			errs.add(it.at(d.Name), "%s: %s must be a text, and not an empty one", it.label(), d.Name)
		case len(d.OneOf) > 0 && !slices.Contains(d.OneOf, s):
			errs.add(it.at(d.Name), "%s: %s is %q%s; use one of: %s", it.label(), d.Name, s, didYouMean(s, d.OneOf), strings.Join(d.OneOf, ", "))
		}
	}
}

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func checkEnds(errs *Errors, it *Item, all []Item, byID map[string]*Item) {
	if it.Class != Link {
		return
	}
	if fromNote(it, byID) {
		if to := byID[it.To]; to == nil || to.Class == Link {
			ids := itemIDs(all, func(i *Item) bool { return i.Class != Link })
			errs.add(it.Place, "%s goes to %q, which is no file and no Unit%s", it.label(), it.To, didYouMean(it.To, ids))
		}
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
		slices.Sort(on)
		on = slices.Compact(on)
		may = itemIDs(all, func(b *Item) bool { return b.Class == Box && slices.Contains(on, b.Kind) })
		is := "which doesn't exist"
		if b := byID[end.id]; b != nil {
			is = "a " + b.nameKind()
		}
		errs.add(it.Place, "%s goes %s %q, %s%s; %q goes %s: %s", it.label(), end.word, end.id, is,
			didYouMean(end.id, may), it.Kind, end.word+" "+strings.Join(on, " or "), some(may))
	}
	if !good {
		return
	}
	from, to := byID[it.From], byID[it.To]
	// To a note any word its own layer may start is fine.
	fits := slices.Contains(k.Ends, [2]string{from.Kind, to.Kind}) || to.Kind == note && slices.Contains(starts(from.Kind), it.Kind)
	if !fits {
		var may []string
		for _, e := range k.Ends {
			may = append(may, fmt.Sprintf("from %s to %s", e[0], e[1]))
		}
		errs.add(it.Place, "%s: %q goes %s, but %q is a %s and %q a %s; a %s may start: %s", it.label(), it.Kind,
			strings.Join(may, " or "), from.ID, from.Kind, to.ID, to.Kind, from.Kind, orNone(starts(from.Kind)))
	} else if k.From.Field != "" && !from.is(k.From) {
		errs.add(it.Place, "%s: only what has %s: %s may start %q, and %q doesn't", it.label(), k.From.Field, k.From.Value, it.Kind, from.ID)
	}
}

func itemIDs(all []Item, want func(*Item) bool) []string {
	var out []string
	for i := range all {
		if want(&all[i]) {
			out = append(out, all[i].ID)
		}
	}
	return out
}

func checkAbout(errs *Errors, it *Item, byID map[string]*Item, o Ontology) {
	if it.Class != Pin {
		return
	}
	k := pinKind(it.Kind)
	if len(it.About) == 0 && !k.Loose && !it.is(isChoice) {
		errs.add(it.Place, "%s needs an about: the files or links it is about", it.label())
	}
	may := "files on a layer, Units and links"
	if len(k.OnPins) > 0 {
		may += " and a " + strings.Join(k.OnPins, " or ")
	}
	var closable []string
	ids, unsure := sortedKeys(byID), false
	for _, id := range it.About {
		on := byID[id]
		switch {
		case on == nil:
			unsure = true
			errs.add(it.at(aboutField), "%s is about %q, which doesn't exist%s; it may be about %s", it.label(), id, didYouMean(id, ids), may)
		case on.Class == Pin && !slices.Contains(k.OnPins, on.Kind):
			errs.add(it.at(aboutField), "%s is about %q, a %s; it may be about %s", it.label(), id, on.Kind, may)
		default:
			_, names := kinds(on.Class)
			unsure = unsure || on.broken || !slices.Contains(names, on.Kind)
			for _, key := range gapKeys(on, byID, o.Seen) {
				if check, _, _ := strings.Cut(key, " "); k.Only == "" || check == k.Only {
					closable = append(closable, key)
				}
			}
		}
	}
	for _, key := range it.List(closesField) {
		if check, id, _ := strings.Cut(key, " "); o.Unlooked && check == unplanned && id != "" {
			// Whether it was seen is for the caller to say, with Unplanned.
			continue
		}
		// Until what it is about is right, nobody knows which gaps that has.
		if !unsure && !slices.Contains(closable, key) {
			errs.add(it.at(closesField), "%s closes %q, which is no gap it can close in what it is about%s; use one of: %s", it.label(), key,
				didYouMean(key, closable), orNone(closable))
		}
	}
}

// checkSeen checks the form of what was seen. What it is about may be gone since.
func checkSeen(errs *Errors, all []Sighting) {
	words := make([]string, 0, len(sightings))
	for _, s := range sightings {
		words = append(words, s.Seen)
	}
	var first *moment
	ids := map[string]bool{}
	for _, s := range all {
		of := fmt.Sprintf("what was seen of %q", s.About)
		if s.Seen == unplanned {
			of = fmt.Sprintf("the unplanned %q", s.ID)
			if blank(s.Say) || len(s.Near) == 0 || !goodID.MatchString(s.ID) || ids[s.ID] {
				errs.add(s.Place, "%s needs an id of its own, a say (what was seen) and a near (the files or links it is about)", of)
			}
			ids[s.ID] = true
		} else if blank(s.About) {
			errs.add(s.Place, "%s needs an about: a file, a Unit or a link", of)
		}
		if blank(s.Where) {
			errs.add(s.Place, "%s needs a where: the place it was seen in, such as test or live", of)
		}
		if !slices.Contains(words, s.Seen) {
			errs.add(s.Place, "%s: seen is %q%s; use one of: %s", of, s.Seen, didYouMean(s.Seen, words), strings.Join(words, ", "))
		}
		m, err := parseMoment(s.At)
		if err != nil {
			errs.add(s.Place, "%s: at: %v", of, err)
			continue
		}
		if first == nil {
			first = &m
		}
		if first.dated != m.dated {
			errs.add(s.Place, "%s is at %q, but the first is at %q; use steps or dates, not both", of, s.At, all[0].At)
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
