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
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Open reads the ontology in a folder and opens it: every .yaml, .yml and
// .json file in it, each holding any of the lists. How it is spread over files
// makes no difference.
func Open(fsys fs.FS) (*Graph, error) {
	var names []string
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && slices.Contains([]string{".yaml", ".yml", ".json"}, path.Ext(name)) {
			names = append(names, name)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, errors.New("no .yaml, .yml or .json file here")
	}
	return OpenFiles(fsys, names...)
}

// OpenFiles opens the ontology the named files hold together.
func OpenFiles(fsys fs.FS, names ...string) (*Graph, error) {
	r := reader{}
	for _, name := range names {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		r.file(name, raw)
	}
	// A list that couldn't be read would make sound links look broken.
	if len(r.errs) > 0 {
		return nil, r.errs
	}
	return New(r.o)
}

// reader fills an Ontology from the text of files. It knows the shape of a
// file; which names may stand in it is for check to say.
type reader struct {
	o    Ontology
	errs Errors
	name string
}

func (r *reader) place(n *yaml.Node) Place { return Place{r.name, n.Line} }

func (r *reader) fail(n *yaml.Node, format string, args ...any) {
	r.errs.add(r.place(n), format, args...)
}

func (r *reader) file(name string, raw []byte) {
	r.name = name
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	var doc, more yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			err = errors.New("the file is empty")
		}
		r.errs.add(Place{File: name}, "%v", err)
		return
	}
	if err := dec.Decode(&more); !errors.Is(err, io.EOF) {
		r.errs.add(Place{File: name}, "holds more than one document; use one file for each")
		return
	}
	r.object(doc.Content[0], "the file", map[string]func(*yaml.Node){
		"title":  func(n *yaml.Node) { r.once(n, "title", &r.o.Title) },
		"idea":   func(n *yaml.Node) { r.once(n, "idea", &r.o.Idea) },
		"scopes": r.each("scope", r.scope),
		"nodes":  r.each("node", func(n *yaml.Node) { r.item(n, Box) }),
		"links":  r.each("link", func(n *yaml.Node) { r.item(n, Link) }),
		"pins":   r.each("pin", func(n *yaml.Node) { r.item(n, Pin) }),
		"facts":  r.each("fact", r.fact),
	}, nil)
}

// object reads a mapping: each key by its own reader, any other by rest, or
// as an error when there is none.
func (r *reader) object(n *yaml.Node, what string, keys map[string]func(*yaml.Node), rest func(key, value *yaml.Node)) {
	if n.Kind != yaml.MappingNode {
		r.fail(n, "%s must be a set of fields", what)
		return
	}
	seen := map[string]bool{}
	for i := 0; i < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		read, known := keys[key.Value]
		switch {
		case key.Kind != yaml.ScalarNode:
			r.fail(key, "%s has a field without a plain name", what)
		case seen[key.Value]:
			r.fail(key, "%s says %q twice", what, key.Value)
		case value.Kind == yaml.AliasNode:
			r.fail(value, "%s: %q points at another place in the file; write it out", what, key.Value)
		case value.Tag == "!!null":
			r.fail(value, "%s: %q is empty; fill it in or leave it out", what, key.Value)
		case known:
			read(value)
		case rest != nil:
			rest(key, value)
		default:
			names := slices.Sorted(maps.Keys(keys))
			r.fail(key, "%s has an unknown field %q%s; it may have: %s", what, key.Value, didYouMean(key.Value, names), strings.Join(names, ", "))
		}
		seen[key.Value] = true
	}
}

func (r *reader) each(what string, read func(*yaml.Node)) func(*yaml.Node) {
	return func(n *yaml.Node) {
		if n.Kind != yaml.SequenceNode {
			r.fail(n, "%ss must be a list", what)
			return
		}
		for _, one := range n.Content {
			read(one)
		}
	}
}

func (r *reader) once(n *yaml.Node, what string, into *string) {
	if *into != "" {
		r.fail(n, "the %s is there twice", what)
	}
	r.text(what, into)(n)
}

// text reads a piece of text as it is written, so 007 and 1.10 stay that.
func (r *reader) text(what string, into *string) func(*yaml.Node) {
	return func(n *yaml.Node) {
		if n.Kind != yaml.ScalarNode {
			r.fail(n, "%s must be a text", what)
			return
		}
		*into = n.Value
	}
}

func (r *reader) scope(n *yaml.Node) {
	s := Scope{Place: r.place(n)}
	r.object(n, "a scope", map[string]func(*yaml.Node){"id": r.text("id", &s.ID), nameField: r.text(nameField, &s.Name)}, nil)
	r.o.Scopes = append(r.o.Scopes, s)
}

func (r *reader) fact(n *yaml.Node) {
	f := Fact{Place: r.place(n)}
	r.object(n, "a fact", map[string]func(*yaml.Node){
		"about": r.text("about", &f.About), "where": r.text("where", &f.Where), "at": r.text("at", &f.At),
		"seen": r.text("seen", &f.Seen), "value": r.text("value", &f.Value), "because": r.text("because", &f.Because),
	}, nil)
	r.o.Facts = append(r.o.Facts, f)
}

func (r *reader) item(n *yaml.Node, class Class) {
	it := Item{Class: class, Fields: map[string]any{}, Place: r.place(n)}
	keys := map[string]func(*yaml.Node){"id": r.text("id", &it.ID)}
	switch class {
	case Box:
		keys["plane"] = r.text("plane", &it.Kind)
	case Link:
		keys["kind"], keys["from"], keys["to"] = r.text("kind", &it.Kind), r.text("from", &it.From), r.text("to", &it.To)
	case Pin:
		keys["kind"] = r.text("kind", &it.Kind)
		keys["about"] = func(n *yaml.Node) { it.About = r.list(n, "about") }
	}
	// The kind may come after the fields whose types it decides.
	raw := map[string]*yaml.Node{}
	r.object(n, fmt.Sprintf("a %s", class), keys, func(key, value *yaml.Node) { raw[key.Value] = value })
	types := map[string]fieldType{}
	for _, d := range fieldsOf(class, it.Kind) {
		types[d.Name] = d.Type
	}
	for _, name := range sortedKeys(raw) {
		it.Fields[name] = r.value(raw[name], name, types[name])
	}
	r.o.Items = append(r.o.Items, it)
}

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
		if n.Kind != yaml.SequenceNode || one.Kind != yaml.ScalarNode || one.Tag == "!!null" {
			r.fail(one, "%s must be a list of texts", name)
			return out
		}
		out = append(out, one.Value)
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }
