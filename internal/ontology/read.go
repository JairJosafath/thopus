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
	"bytes"
	"cmp"
	"errors"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// A Unit is what we build. It has no file: the custom resources say which
// Units there are, so the caller gives them.
type Unit struct {
	Name string
	Uses []string
}

// asField, linksField and aboutField are the keys of a file, and of a link in
// it, that aren't fields of an item.
const (
	asField    = "as"
	toField    = "to"
	coreField  = "core"
	linksField = "links"
	aboutField = "about"
)

// nullTag is the tag of a value that isn't there, such as of "scope:" alone.
const nullTag = "!!null"

// Open reads a Problem's context, the .md files directly in a folder, with the
// Units they may link to, and opens it. A file that says core is typed, and
// every key in it is checked; any other is a note, of which only the links and
// units are read. The error is Errors when anything is wrong.
func Open(fsys fs.FS, units ...Unit) (*Graph, error) {
	g, wrong, err := OpenPartly(fsys, units...)
	if err != nil {
		return nil, err
	}
	if len(wrong) > 0 {
		return nil, wrong
	}
	return g, nil
}

// OpenPartly is Open for a context that may already be wrong: it says what is,
// and opens the rest. A wrong link is left out, and a wrong file counts as a
// note, so that what links to it still finds it. The Errors are what the files
// say wrong, not what follows from leaving that out; the error is a folder that
// can't be read.
func OpenPartly(fsys fs.FS, units ...Unit) (*Graph, Errors, error) {
	r, err := read(fsys)
	if err != nil {
		return nil, nil, err
	}
	g, wrong := r.open(units)
	return g, wrong, nil
}

func (r *reader) open(units []Unit) (*Graph, Errors) {
	// The Units go first, so that a file with the name of one is the wrong one.
	o := Ontology{Unlooked: true}
	for _, u := range units {
		o.Items = append(o.Items, Item{Class: Box, ID: u.Name, Kind: unit, Fields: map[string]any{}})
	}
	for _, u := range units {
		for _, to := range u.Uses {
			o.Items = append(o.Items, Item{Class: Link, ID: LinkID(u.Name, uses, to), Kind: uses, From: u.Name, To: to, Fields: map[string]any{}})
		}
	}
	o.Items = append(o.Items, r.o.Items...)
	found, bad := check(o)
	wrong := slices.Concat(r.errs, found)
	slices.SortStableFunc(wrong, func(a, b Error) int {
		return cmp.Or(strings.Compare(a.Place.File, b.Place.File), a.Place.Line-b.Place.Line)
	})
	// Leaving one thing out may make another wrong, so this goes on until nothing is.
	for len(found) > 0 {
		var left []Item
		for i, it := range o.Items {
			if bad[i] {
				var stays bool
				if it, stays = lessOf(it); !stays {
					continue
				}
			}
			left = append(left, it)
		}
		o.Items = left
		found, bad = check(o)
	}
	return build(o), wrong
}

// lessOf is what is left of a wrong item: of a typed file a note, of a note one
// that names no Units, and of anything else nothing.
func lessOf(it Item) (Item, bool) {
	units := len(it.List(unitsField)) > 0
	if it.Class == Link || isUnit(&it) || it.Kind == note && !units {
		return Item{}, false
	}
	fields := map[string]any{}
	keep := []string{textField}
	if it.Kind != note {
		keep = append(keep, unitsField)
	}
	if goodWord.MatchString(it.Text(kindField)) {
		keep = append(keep, kindField)
	}
	for _, f := range keep {
		if v, ok := it.Fields[f]; ok {
			fields[f] = v
		}
	}
	return Item{Class: Box, ID: it.ID, Kind: note, Fields: fields, Place: it.Place, lines: it.lines, broken: true}, true
}

// UnitsNamed are the Units a context names, for a caller who can't ask which
// there are: whatever is in units, or at the end of a link that only goes to a
// Unit, and is no file. A mistyped Unit is then a Unit too.
func UnitsNamed(fsys fs.FS) ([]Unit, error) {
	r, err := read(fsys)
	if err != nil {
		return nil, err
	}
	return r.unitsNamed(), nil
}

// UnitsNamedIn does the same for files in memory: those of several folders
// that make one context.
func UnitsNamedIn(all ...Files) []Unit {
	r := &reader{}
	for _, files := range all {
		for _, at := range sortedKeys(files) {
			r.file(path.Base(at), files[at])
		}
	}
	return r.unitsNamed()
}

func (r *reader) unitsNamed() []Unit {
	files, named := map[string]bool{}, map[string]bool{}
	for _, it := range r.o.Items {
		files[it.ID] = it.Class != Link
	}
	for _, it := range r.o.Items {
		for _, u := range it.List(unitsField) {
			named[u] = true
		}
		k := linkKind(it.Kind)
		if it.Class == Link && k != nil && !slices.ContainsFunc(k.Ends, func(e [2]string) bool { return !layer(e[1]).Given }) {
			named[it.To] = true
		}
	}
	var out []Unit
	for _, name := range sortedKeys(named) {
		if !files[name] {
			out = append(out, Unit{Name: name})
		}
	}
	return out
}

// LinkID is how a link is known: where it starts, its word and where it ends,
// as in reserve-stock/changes/stock. So a rewired link is a new one. When a
// file has two such links that differ in effect or verb, each is known by that
// too, as in reserve-stock/changes/stock: free > reserved.
func LinkID(from, word, to string) string { return from + "/" + oneLine(word) + "/" + to }

// read turns a folder into items. It knows the shape of a file; which words may
// stand in it is for check to say.
func read(fsys fs.FS) (*reader, error) {
	files, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	r := &reader{}
	for _, f := range files {
		if f.IsDir() || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		raw, err := fs.ReadFile(fsys, f.Name())
		if err != nil {
			return nil, err
		}
		r.file(f.Name(), string(raw))
	}
	return r, nil
}

type reader struct {
	o    Ontology
	errs Errors
	name string
}

func (r *reader) place(n *yaml.Node) Place { return Place{r.name, n.Line} }

func (r *reader) fail(n *yaml.Node, format string, args ...any) {
	r.errs.add(r.place(n), format, args...)
}

func (r *reader) file(name, text string) {
	r.name = name
	first := Place{name, 1}
	id, ok := strings.CutSuffix(name, ".md")
	if !ok {
		r.errs.add(first, "a context file is named <name>.md, such as cart.md")
		return
	}
	it := Item{Class: Box, ID: id, Kind: note, Fields: map[string]any{}, Place: first, lines: map[string]int{}}
	root, body, err := frontMatter(text)
	if err != nil {
		r.errs.add(first, "%v", err)
		it.broken = true
		if text = strings.TrimSpace(text); text != "" {
			it.Fields[textField] = text
		}
		r.o.Items = append(r.o.Items, it)
		return
	}
	if text := strings.TrimSpace(body); text != "" {
		it.Fields[textField] = text
	}
	typed := false
	for i := 0; i < len(root.Content); i += 2 {
		typed = typed || root.Content[i].Value == coreField
	}
	if !typed {
		r.note(root, it)
		return
	}
	items, wrong := len(r.o.Items), len(r.errs)
	asTyped := it
	asTyped.Fields = maps.Clone(it.Fields)
	r.typed(root, asTyped)
	if len(r.errs) > wrong {
		// What can't be read as typed is read as a note, whose own errors add nothing.
		errs := r.errs
		r.o.Items = r.o.Items[:items]
		it.broken = true
		r.note(root, it)
		r.errs = errs
	}
}

// frontMatter splits a file into the keys above its text and the text.
func frontMatter(text string) (*yaml.Node, string, error) {
	rest, ok := strings.CutPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "---\n")
	if !ok {
		return nil, "", errors.New("a context file starts with front matter: a --- line, its keys, another --- line")
	}
	front, body, ok := strings.Cut("\n"+rest, "\n---\n")
	if !ok {
		if front, ok = strings.CutSuffix("\n"+rest, "\n---"); !ok {
			return nil, "", errors.New("the front matter has no closing --- line")
		}
	}
	// front starts with the line break of the --- above it, so its lines are the file's.
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader([]byte(front))).Decode(&doc); errors.Is(err, io.EOF) {
		return nil, "", errors.New("the front matter is empty")
	} else if err != nil {
		return nil, "", err
	}
	if doc.Content[0].Kind != yaml.MappingNode {
		return nil, "", errors.New("the front matter must be a set of keys")
	}
	return doc.Content[0], body, nil
}

// note reads what the operator reads of any context file, and leaves the rest
// to its writer.
func (r *reader) note(n *yaml.Node, it Item) {
	var meta struct {
		Kind, Name string
		Links      []struct {
			To string `yaml:"to"`
			As string `yaml:"as"`
		}
		Units []string
	}
	if err := n.Decode(&meta); err != nil {
		r.errs.add(it.Place, "%v", err)
		it.broken = true
		r.o.Items = append(r.o.Items, it)
		return
	}
	if kind := strings.TrimSpace(meta.Kind); kind != "" {
		it.Fields[kindField] = kind
	}
	if len(meta.Units) > 0 {
		it.Fields[unitsField] = meta.Units
	}
	r.form(it, strings.TrimSpace(meta.Name))
	r.o.Items = append(r.o.Items, it)
	been := map[string]bool{}
	for _, l := range meta.Links {
		link := Item{Class: Link, Kind: oneLine(l.As), From: it.ID, To: strings.TrimSpace(l.To), Fields: map[string]any{}, Place: it.Place}
		if link.Kind == "" {
			link.Kind = "links to"
		}
		link.ID = LinkID(link.From, link.Kind, link.To)
		if !been[link.ID] && (link.To != "" || !it.broken) {
			r.o.Items = append(r.o.Items, link)
		}
		been[link.ID] = true
	}
}

// form is what every context file needs, typed or not.
func (r *reader) form(it Item, name string) {
	if kind := it.Text(kindField); !goodWord.MatchString(kind) {
		r.errs.add(it.at(kindField), "the file needs a kind of one word, such as Concept, and says %q", kind)
	}
	if name != it.ID {
		r.errs.add(it.at(nameField), "the file needs its own name, %q, as its name, and says %q", it.ID, name)
	}
}

func (r *reader) typed(n *yaml.Node, it Item) {
	raw := r.keys(n, "the file", it.lines)
	name := r.word(raw, nameField)
	it.Kind = r.word(raw, coreField)
	linksNode, about := raw[linksField], raw[aboutField]
	delete(raw, linksField)
	delete(raw, aboutField)
	if text := raw[textField]; text != nil {
		r.fail(text, "the text goes below the front matter, not in a key")
		delete(raw, textField)
	}
	pin := pinKind(it.Kind)
	if pin != nil {
		it.Class = Pin
	} else if l := layer(it.Kind); l == nil || l.Given {
		var may []string
		for _, l := range layers {
			if !l.Given {
				may = append(may, l.ID)
			}
		}
		_, more := kinds(Pin)
		may = append(may, more...)
		r.errs.add(it.at(coreField), "%q is no core%s; use one of: %s, or leave core out for a free note", it.Kind,
			didYouMean(it.Kind, may), strings.Join(may, ", "))
		return
	}
	r.fields(&it, raw)
	r.form(it, name)
	if about != nil {
		if pin == nil {
			r.fail(about, "a file with core %s is about nothing else; it has links", it.Kind)
		} else {
			it.About = r.list(about, aboutField)
		}
	}
	r.o.Items = append(r.o.Items, it)
	switch {
	case linksNode == nil:
	case pin != nil:
		r.fail(linksNode, "a file with core %s starts no links; name what it is on in about", it.Kind)
	case linksNode.Kind != yaml.SequenceNode:
		r.fail(linksNode, "links must be a list, such as [{to: stock, as: changes}]")
	default:
		r.links(linksNode, it)
	}
}

func (r *reader) links(n *yaml.Node, from Item) {
	start := len(r.o.Items)
	for _, one := range n.Content {
		l := Item{Class: Link, From: from.ID, Fields: map[string]any{}, Place: r.place(one), lines: map[string]int{}}
		raw := r.keys(one, "a link", l.lines)
		if raw == nil {
			continue
		}
		l.To, l.Kind = r.word(raw, toField), r.word(raw, asField)
		if l.To == "" || l.Kind == "" {
			r.fail(one, "a link needs a to and an as, such as {to: stock, as: changes}")
			continue
		}
		r.fields(&l, raw)
		// A link is as sure as its file, unless it says otherwise.
		if s := from.Text(standing.Name); s != "" && l.Text(standing.Name) == "" {
			l.Fields[standing.Name] = s
		}
		l.ID = LinkID(l.From, l.Kind, l.To)
		r.o.Items = append(r.o.Items, l)
	}
	mine := r.o.Items[start:]
	count := map[string]int{}
	for _, l := range mine {
		count[l.ID]++
	}
	// All of them get the longer id, not all but the first, so that what was seen
	// of one never passes to another when their order changes.
	for i := range mine {
		l := &mine[i]
		if k := linkKind(l.Kind); count[l.ID] > 1 && k != nil && l.Text(k.Tell) != "" {
			l.ID += ": " + oneLine(l.Text(k.Tell))
		}
	}
}

// keys are the values of a mapping by key, and where each is; nil when it is
// none.
func (r *reader) keys(n *yaml.Node, what string, lines map[string]int) map[string]*yaml.Node {
	if n.Kind != yaml.MappingNode {
		r.fail(n, "%s must be a set of keys", what)
		return nil
	}
	out := map[string]*yaml.Node{}
	for i := 0; i < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		_, twice := lines[key.Value]
		switch {
		case key.Kind != yaml.ScalarNode:
			r.fail(key, "%s has a key that isn't a plain word", what)
			continue
		case twice:
			r.fail(key, "%s says %q twice", what, key.Value)
		case value.Kind == yaml.AliasNode:
			r.fail(value, "%s: %q points at another place in the file; write it out", what, key.Value)
		case value.Tag == nullTag:
			r.fail(value, "%s: %q is empty; fill it in or leave it out", what, key.Value)
		default:
			out[key.Value] = value
		}
		lines[key.Value] = key.Line
	}
	return out
}

// word takes the text of one key out of a mapping.
func (r *reader) word(raw map[string]*yaml.Node, key string) string {
	n := raw[key]
	delete(raw, key)
	if n == nil {
		return ""
	}
	if n.Kind != yaml.ScalarNode {
		r.fail(n, "%s must be a text", key)
		return ""
	}
	return strings.TrimSpace(n.Value)
}

func (r *reader) fields(it *Item, raw map[string]*yaml.Node) {
	types := map[string]fieldType{}
	for _, d := range fieldsOf(it.Class, it.Kind) {
		types[d.Name] = d.Type
	}
	for _, name := range sortedKeys(raw) {
		it.Fields[name] = r.value(raw[name], name, types[name])
	}
}

// value reads a text as it is written, so 007 and 1.10 stay that.
func (r *reader) value(n *yaml.Node, name string, t fieldType) any {
	switch {
	case n.Kind == yaml.SequenceNode || n.Kind == yaml.ScalarNode && t == listType:
		return r.list(n, name)
	case n.Kind != yaml.ScalarNode:
		r.fail(n, "%s must be a text or a list of texts", name)
		return ""
	case t == flagType && n.Tag == "!!bool":
		return strings.EqualFold(n.Value, "true")
	}
	return n.Value
}

func (r *reader) list(n *yaml.Node, name string) []string {
	if n.Kind == yaml.ScalarNode {
		return []string{n.Value}
	}
	var out []string
	for _, one := range n.Content {
		if n.Kind != yaml.SequenceNode || one.Kind != yaml.ScalarNode || one.Tag == nullTag {
			r.fail(one, "%s must be a list of texts", name)
			return out
		}
		out = append(out, one.Value)
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }
