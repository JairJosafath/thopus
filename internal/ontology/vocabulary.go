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

import "slices"

// The vocabulary for a program that shows an ontology (#818): what schema.go
// says, without a second list of it elsewhere.

// A Layer is one of the questions an ontology answers.
type Layer struct {
	// ID is what a file on it says in core.
	ID, Name string
}

// Layers are the layers from why to what we build.
func Layers() []Layer {
	out := make([]Layer, len(layers))
	for i, l := range layers {
		out[i] = Layer{l.ID, l.Name}
	}
	return out
}

// A Word is a link that may join two layers.
type Word struct {
	From, To, As string
	// Needs are the fields it can't do without.
	Needs []Need
}

// A Need is a field, and the only values it may have, nil for any text.
type Need struct {
	Key   string
	OneOf []string
}

// LinkWords are the links a file may start, for each pair of layers.
func LinkWords() []Word {
	var out []Word
	for _, l := range links {
		var needs []Need
		for _, f := range l.Fields {
			if f.Must {
				needs = append(needs, Need{f.Name, slices.Clone(f.OneOf)})
			}
		}
		for _, end := range l.Ends {
			if !layer(end[0]).Given {
				out = append(out, Word{end[0], end[1], l.Name, needs})
			}
		}
	}
	return out
}

// Fills is the key of a file that closes a gap when it is filled in, or ""
// when no one key does.
func Fills(kind, gap string) string {
	var checks []checkDef
	if l := layer(kind); l != nil {
		checks = l.Checks
	} else if p := pinKind(kind); p != nil {
		checks = p.Checks
	}
	for _, c := range checks {
		if c.Key != gap {
			continue
		}
		for _, p := range c.Any {
			if len(p.Fields) == 1 && p.With == "" {
				return p.Fields[0]
			}
		}
	}
	return ""
}
