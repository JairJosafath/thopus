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
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Verb is what a proposal does.
type Verb string

// The verbs. A new or rewritten file isn't one: it is proposed as a file.
const (
	// Set gives a file's or a link's key a value, or takes the key away.
	Set Verb = "set"
	// AddLink and Unlink are written link and unlink.
	AddLink Verb = "link"
	Unlink  Verb = "unlink"
	// Remove takes a file away, Rename gives it another name everywhere.
	Remove Verb = "remove"
	Rename Verb = "rename"
)

// valueKey holds what a set sets.
const valueKey = "value"

// verbs say how each proposal is written, besides its why.
var verbs = []struct {
	Verb Verb
	// Needs are its other keys, As an example, and Open says that any other
	// key belongs to the link.
	Needs []string
	As    string
	Open  bool
}{
	{Verb: Set, Needs: []string{"key", valueKey},
		As: "{set: <file or link>, key: trigger, value: the customer pays, why: ...}"},
	{Verb: AddLink, Needs: []string{toKey, asKey}, As: "{link: <file>, to: <file>, as: changes, why: ...}", Open: true},
	{Verb: Unlink, Needs: []string{toKey, asKey}, As: "{unlink: <file>, to: <file>, as: changes, why: ...}", Open: true},
	{Verb: Remove, As: "{remove: <file>, why: ...}"},
	{Verb: Rename, Needs: []string{toKey}, As: "{rename: <file>, to: <new name>, why: ...}"},
}

// A Proposal is one change somebody asks for, in the one form everybody uses.
type Proposal struct {
	Verb Verb
	// On is the file it changes, by name; of a Set also a link, as LinkID
	// writes it.
	On string
	// To is the other end of a link, or a file's new name, and As a link's
	// word.
	To, As string
	// Key and Value are what a Set sets; a nil Value takes the key away.
	Key   string
	Value *yaml.Node
	// More is what a new link says besides, its when or its effect, and what
	// tells the link to take away from another between the same two.
	More []*yaml.Node
	// Why is the reason, which the history keeps.
	Why   string
	Place Place
}

// String says it in words, without the why.
func (p Proposal) String() string {
	switch p.Verb {
	case Set:
		if p.Value == nil {
			return fmt.Sprintf("take %s from %s", p.Key, p.On)
		}
		return fmt.Sprintf("set %s of %s", p.Key, p.On)
	case AddLink, Unlink:
		return fmt.Sprintf("%s %s", p.Verb, LinkID(p.On, p.As, p.To))
	case Rename:
		return fmt.Sprintf("rename %s to %s", p.On, p.To)
	}
	return fmt.Sprintf("%s %s", p.Verb, p.On)
}

// ValueText is what it says beside the names: a Set's value, or what a link
// says besides, as YAML on one line.
func (p Proposal) ValueText() string {
	n := p.Value
	if p.Verb != Set {
		n = &yaml.Node{Kind: yaml.MappingNode, Content: p.More}
	}
	if n == nil {
		return ""
	}
	flat := *n
	flat.Style |= yaml.FlowStyle
	raw, err := encode(&flat)
	if err != nil {
		return ""
	}
	return oneLine(raw)
}

// WriteProposals is a list of proposals as ParseProposals reads it.
func WriteProposals(all []Proposal) (string, error) {
	list := &yaml.Node{Kind: yaml.SequenceNode}
	for _, p := range all {
		n := &yaml.Node{Kind: yaml.MappingNode}
		add := func(key string, value *yaml.Node) {
			n.Content = append(n.Content, scalar(key), value)
		}
		add(string(p.Verb), scalar(p.On))
		switch p.Verb {
		case Set:
			add("key", scalar(p.Key))
			value := p.Value
			if value == nil {
				value = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
			}
			add("value", value)
		case AddLink, Unlink:
			add(toKey, scalar(p.To))
			add(asKey, scalar(p.As))
			n.Content = append(n.Content, p.More...)
		case Rename:
			add(toKey, scalar(p.To))
		}
		add(whyField, scalar(p.Why))
		list.Content = append(list.Content, n)
	}
	if len(list.Content) == 0 {
		return "", nil
	}
	return encode(list)
}

// ParseProposals reads a list of proposals, such as plan/changes.yaml. It is
// strict, and says everything that is wrong at once. An empty text proposes
// nothing.
func ParseProposals(file, text string) ([]Proposal, error) {
	dec := yaml.NewDecoder(bytes.NewReader([]byte(text)))
	var doc, more yaml.Node
	if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
		return nil, nil
	} else if err != nil {
		return nil, Errors{{Place{File: file}, err.Error()}}
	}
	if err := dec.Decode(&more); !errors.Is(err, io.EOF) {
		return nil, Errors{{Place{File: file}, "holds more than one document; write one list"}}
	}
	list := doc.Content[0]
	if list.Kind != yaml.SequenceNode {
		return nil, Errors{{Place{file, list.Line}, "must be a list of changes, such as\n- " + verbs[3].As}}
	}
	var errs Errors
	var out []Proposal
	for _, n := range list.Content {
		out = append(out, readProposal(&errs, file, n))
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return out, nil
}

func readProposal(errs *Errors, file string, n *yaml.Node) Proposal {
	p := Proposal{Place: Place{file, n.Line}}
	fail := func(format string, args ...any) Proposal {
		errs.add(p.Place, format, args...)
		return p
	}
	names := make([]string, len(verbs))
	how := -1
	for i, v := range verbs {
		names[i] = string(v.Verb)
		if keyAt(n, names[i]) < 0 {
			continue
		}
		if how >= 0 {
			return fail("a change does one thing, and this one says %s and %s", names[how], names[i])
		}
		how = i
	}
	if how < 0 {
		return fail("a change says one of: %s", strings.Join(names, ", "))
	}
	v := verbs[how]
	p.Verb = v.Verb
	known := append([]string{names[how], "why"}, v.Needs...)
	seen := map[string]bool{}
	texts := map[string]string{}
	for i := 0; i < len(n.Content); i += 2 {
		key, value := n.Content[i].Value, n.Content[i+1]
		switch {
		case seen[key]:
			return fail("%s says %q twice", v.Verb, key)
		case value.Kind == yaml.AliasNode:
			return fail("%s: %q points at another place in the file; write it out", v.Verb, key)
		case key == valueKey:
			if value.Tag != nullTag {
				p.Value = value
			}
		case slices.Contains(known, key):
			if value.Kind != yaml.ScalarNode || value.Tag == nullTag || blank(value.Value) {
				return fail("%s: %s must be a text, and not an empty one", v.Verb, key)
			}
			texts[key] = strings.TrimSpace(value.Value)
		case v.Open:
			p.More = append(p.More, n.Content[i], value)
		default:
			return fail("%s has an unknown key %q%s; write %s", v.Verb, key, didYouMean(key, known), v.As)
		}
		seen[key] = true
	}
	for _, key := range known {
		if !seen[key] {
			hint := ""
			if key == valueKey {
				hint = "; value: null takes the key away"
			}
			return fail("%s needs a %s%s; write %s", v.Verb, key, hint, v.As)
		}
	}
	p.On, p.To, p.As, p.Key, p.Why = texts[names[how]], texts[toKey], texts[asKey], texts["key"], oneLine(texts["why"])
	return p
}
