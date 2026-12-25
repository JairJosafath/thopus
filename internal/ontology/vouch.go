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
	"maps"
	"slices"
	"strings"
)

// A Vouched is something in an Outcome that newly says somebody looked at it:
// that it is checked, or which professional saw it. The engine can't know
// whether that is so, and nobody can say it of their own work, so the caller
// decides who may.
type Vouched struct {
	// ID is the file or the link, and Key and Value what it says.
	ID, Key, Value string
}

func (v Vouched) String() string { return fmt.Sprintf("%s says %s: %s", v.ID, v.Key, v.Value) }

// aside are the fields that say where an item belongs, and not what it says:
// changing them leaves what was looked at as it was.
var aside = []string{unitsField, scopeField, closesField}

// Vouched lists what newly says that somebody looked at it, or says so still
// while its words changed. A rename changes no words. In an Outcome that is Broken it
// lists what could be read.
func (o Outcome) Vouched() []Vouched {
	files := o.edited()
	was := map[string]*Item{}
	for i := range o.before.o.Items {
		it := &o.before.o.Items[i]
		was[o.follow(it.ID)] = it
	}
	var out []Vouched
	for i := range o.after.o.Items {
		it := &o.after.o.Items[i]
		if it.Kind == note || it.Class == Link && o.after.byID[it.From].Kind == note {
			continue
		}
		for _, d := range fieldsOf(it.Class, it.Kind) {
			value := it.Text(d.Name)
			if !d.Vouches.holds(value) {
				continue
			}
			// A link takes its standing from its file, which is told already.
			if it.Class == Link && o.after.byID[it.From].Text(d.Name) == value {
				if now, before := o.after.byID[it.From], was[it.From]; before == nil || before.Text(d.Name) != now.Text(d.Name) {
					continue
				}
			}
			before := was[it.ID]
			if before != nil && before.Kind == note {
				before = nil
			}
			if before == nil && files[it.ID].same(d.Name) || before != nil && o.sameWords(before, it) {
				continue
			}
			out = append(out, Vouched{it.ID, d.Name, value})
		}
	}
	// A file that was wrong before stops nothing, and the graph has it as a
	// note, so what it says is read off its text.
	for _, id := range slices.Sorted(maps.Keys(files)) {
		if it := o.after.byID[id]; it != nil && it.Kind != note {
			continue
		}
		for _, d := range fieldsOf(Pin, fact) {
			if value := files[id].is.says(d.Name); d.Vouches.holds(value) && !files[id].same(d.Name) {
				out = append(out, Vouched{id, d.Name, value})
			}
		}
	}
	return out
}

// edited is a typed file that changes, as its text has it before and after.
type edited struct{ was, is page }

func (o Outcome) edited() map[string]edited {
	out := map[string]edited{}
	for _, f := range o.Files {
		is, err := readPage(f.After)
		if f.After == "" || err != nil || !is.typed() {
			continue
		}
		// One that can't be read said nothing.
		was, _ := readPage(f.Before)
		out[nameOf(f.Path)] = edited{was, is}
	}
	return out
}

// same says whether a file said the same in a key before, of the same words.
func (e edited) same(key string) bool {
	if e.was.keys == nil || e.is.keys == nil || e.was.says(key) != e.is.says(key) || strings.TrimSpace(e.was.body) != strings.TrimSpace(e.is.body) {
		return false
	}
	for _, d := range fieldsOf(Pin, fact) {
		if len(d.Refs) == 0 && !slices.Contains(aside, d.Name) && d.Name != nameField && e.was.says(d.Name) != e.is.says(d.Name) {
			return false
		}
	}
	return true
}

func (v *vouch) holds(value string) bool {
	return v != nil && value != "" && (v.Is != "" && value == v.Is || v.Is == "" && value != v.Not)
}

// follow is a file's name or a link's id after the renames.
func (o Outcome) follow(ref string) string {
	for _, m := range o.moves {
		ref = renamedRef(ref, m[0], m[1])
	}
	return ref
}

// sameWords says whether an item still says what it said.
func (o Outcome) sameWords(was, is *Item) bool {
	if was.Class != is.Class || was.Kind != is.Kind {
		return false
	}
	for _, d := range fieldsOf(is.Class, is.Kind) {
		if slices.Contains(aside, d.Name) || d.Name == nameField {
			continue
		}
		before := was.Text(d.Name)
		if len(d.Refs) > 0 {
			before = strings.Join(texts(was.List(d.Name), o.follow), ", ")
		}
		if before != is.Text(d.Name) {
			return false
		}
	}
	return true
}
