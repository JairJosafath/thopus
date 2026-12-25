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
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The keys of a file's front matter that a change has to know by name.
const (
	coreKey  = "core"
	nameKey  = "name"
	linksKey = "links"
	toKey    = "to"
	asKey    = "as"
	// textKey is no key of a file: a change says it for the text below the
	// front matter.
	textKey = "text"
)

// refKeys are the lists in which a file names others besides its links. A name
// that goes from one is as much lost as a link.
var refKeys = []string{"about", "because", unitsKey}

// unitsKey lists the Units a file concerns.
const unitsKey = "units"

// statedValue is the standing of what somebody said themselves.
const statedValue = "stated"

// A page is one file as it is written: front matter and the text below. A
// change edits only the lines it is about, so that before and after show the
// change and nothing else.
type page struct {
	front string // without its --- lines, each line ended
	body  string
	keys  *yaml.Node // front, read
	// was is the whole text as it was read, until an edit changes it.
	was string
}

const fence = "---\n"

func readPage(text string) (page, error) {
	rest, ok := strings.CutPrefix(strings.ReplaceAll(text, "\r\n", "\n"), fence)
	if !ok {
		return page{}, errors.New("doesn't start with front matter")
	}
	var p page
	if body, none := strings.CutPrefix(rest, fence); none {
		p.body = body
	} else if front, body, ok := strings.Cut(rest, "\n"+fence); ok {
		p.front, p.body = front+"\n", body
	} else if front, ok := strings.CutSuffix(rest, "\n---"); ok {
		p.front = front + "\n"
	} else {
		return page{}, errors.New("the front matter has no closing --- line")
	}
	p, err := p.read()
	p.was = text
	return p, err
}

func (p page) read() (page, error) {
	p.was = ""
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(p.front), &doc); err != nil {
		return page{}, fmt.Errorf("front matter: %w", err)
	}
	p.keys = &yaml.Node{Kind: yaml.MappingNode}
	if len(doc.Content) > 0 {
		p.keys = doc.Content[0]
	}
	if p.keys.Kind != yaml.MappingNode {
		return page{}, errors.New("the front matter must be a set of keys")
	}
	return p, nil
}

func (p page) String() string {
	if p.was != "" {
		return p.was
	}
	return fence + p.front + fence + p.body
}

// get is a key's value, nil when the page doesn't have it.
func (p page) get(key string) *yaml.Node { return valueOf(p.keys, key) }

func valueOf(of *yaml.Node, key string) *yaml.Node {
	if i := keyAt(of, key); i >= 0 {
		return of.Content[i+1]
	}
	return nil
}

func keyAt(of *yaml.Node, key string) int {
	if of.Kind != yaml.MappingNode {
		return -1
	}
	for i := 0; i+1 < len(of.Content); i += 2 {
		if of.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func (p page) typed() bool { return p.get(coreKey) != nil }

// stated says whether somebody said this themselves.
func (p page) stated() bool { return p.typed() && p.says(standing.Name) == statedValue }

// says is a key's value when that is a plain text.
func (p page) says(key string) string { return textOf(p.get(key)) }

func textOf(n *yaml.Node) string {
	if n == nil || n.Kind != yaml.ScalarNode {
		return ""
	}
	return strings.TrimSpace(n.Value)
}

// list is a key's value as a list; one text is a list of one.
func (p page) list(key string) []string {
	n := p.get(key)
	if n == nil {
		return nil
	}
	if n.Kind == yaml.ScalarNode {
		return []string{textOf(n)}
	}
	var out []string
	for _, one := range n.Content {
		out = append(out, textOf(one))
	}
	return out
}

// links are the page's links as written.
func (p page) links() []*yaml.Node {
	n := p.get(linksKey)
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	return n.Content
}

// with is the page with a key set to a value, or without the key when the
// value is nil. Only the key's own lines change.
func (p page) with(key string, value *yaml.Node) (page, error) {
	i := keyAt(p.keys, key)
	if i < 0 && value == nil {
		return p, nil
	}
	lines := strings.SplitAfter(p.front, "\n")
	lines = lines[:len(lines)-1]
	from, to := len(lines), len(lines)
	if i >= 0 {
		from = p.keys.Content[i].Line - 1
		if i+2 < len(p.keys.Content) {
			to = p.keys.Content[i+2].Line - 1
		}
		// The comment above the next key is the next key's.
		for to > from+1 && (blank(lines[to-1]) || strings.HasPrefix(lines[to-1], "#")) {
			to--
		}
	}
	var written string
	if value != nil {
		var err error
		if written, err = write(key, value); err != nil {
			return page{}, err
		}
	}
	if p.keys.Style&yaml.FlowStyle != 0 {
		return p.whole(i, key, value)
	}
	p.front = strings.Join(slices.Concat(lines[:from], []string{written}, lines[to:]), "")
	return p.read()
}

// whole writes the front matter anew, for one that is a single { } of which
// no key has lines of its own.
func (p page) whole(i int, key string, value *yaml.Node) (page, error) {
	keys := &yaml.Node{Kind: yaml.MappingNode, Content: slices.Clone(p.keys.Content)}
	switch {
	case i < 0:
		keys.Content = append(keys.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, value)
	case value == nil:
		keys.Content = slices.Delete(keys.Content, i, i+2)
	default:
		keys.Content[i+1] = value
	}
	raw, err := encode(keys)
	if err != nil {
		return page{}, err
	}
	p.front = raw
	return p.read()
}

func write(key string, value *yaml.Node) (string, error) {
	return encode(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{{Kind: yaml.ScalarNode, Value: key}, value}})
}

func encode(n *yaml.Node) (string, error) {
	var b strings.Builder
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(n); err != nil {
		return "", err
	}
	return b.String(), enc.Close()
}

// withLinks is the page with these links.
func (p page) withLinks(links []*yaml.Node) (page, error) {
	if len(links) == 0 {
		return p.with(linksKey, nil)
	}
	return p.with(linksKey, &yaml.Node{Kind: yaml.SequenceNode, Content: links})
}

// scalar is a text as YAML writes it, quoted when it has to be.
func scalar(text string) *yaml.Node {
	n := &yaml.Node{}
	n.SetString(text)
	return n
}
