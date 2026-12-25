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
	"path"
	"slices"
	"strings"
)

// OpenFiles is OpenPartly for files in memory, by path.
func OpenFiles(files Files, units []Unit) (*Graph, Errors) { return load(files, units) }

// load is OpenPartly for files in memory, whose errors name them by their
// whole path.
func load(files Files, units []Unit) (*Graph, Errors) {
	r := &reader{}
	at := map[string]string{}
	named := make(Errors, 0, len(units))
	for _, p := range sortedKeys(files) {
		if slices.ContainsFunc(units, func(u Unit) bool { return u.Name == nameOf(p) }) {
			named.add(Place{File: p}, "is named like Unit %s; give the file another name", nameOf(p))
			continue
		}
		at[path.Base(p)] = p
		r.file(path.Base(p), files[p])
	}
	g, errs := r.open(units)
	for i, e := range errs {
		errs[i].Place.File = at[e.Place.File]
	}
	return g, append(named, errs...)
}

// gist is what an error says without its line and its advice, which change
// with what else there is.
func (e Error) gist() string {
	text, _, _ := strings.Cut(e.Text, " (did you mean ")
	text, _, _ = strings.Cut(text, "; ")
	return e.Place.File + "\n" + text
}

// Key is the text of a key in a file's front matter, "" when it has none.
func Key(text, key string) string {
	pg, err := readPage(text)
	if err != nil || pg.get(key) == nil {
		return ""
	}
	return textOf(pg.get(key))
}

// Keys is the value of a key in a file's front matter as a list; one text is a
// list of one.
func Keys(text, key string) []string {
	pg, err := readPage(text)
	if err != nil {
		return nil
	}
	return pg.list(key)
}

// Body is a file's text without its front matter.
func Body(text string) string {
	pg, err := readPage(text)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(pg.body)
}

// Professions are the fields of a fact that need somebody of the profession
// to look at it, and NobodyYet is what it says until one has.
func Professions() []string { return slices.Clone(professions) }

// NobodyYet is what professional says of a fact no professional has looked at.
const NobodyYet = nobodyYet

// TypedNames are the names of the files that say what they are with a core.
func TypedNames(files Files) []string {
	var out []string
	for _, p := range sortedKeys(files) {
		if pg, err := readPage(files[p]); err == nil && pg.typed() {
			out = append(out, nameOf(p))
		}
	}
	return out
}
