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

package crds

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/prose"
)

// Limits is the page of the numbers in the custom resources.
type Limits struct{}

// Name implements generate.Generator.
func (Limits) Name() string { return "limits" }

// Pages implements generate.Generator.
func (Limits) Pages(v generate.Version) ([]generate.Page, error) {
	found, names, err := Read(v.Files)
	if err != nil || len(names) == 0 {
		return nil, err
	}
	w := &writer{text: &prose.Writer{Files: v.Files, Dir: Dir}}
	w.f("The smallest and the largest a field may be, and its value when you leave it out. The API server refuses\n" +
		"an object with a value outside its range. A field's link leads to the rest about it: the lengths of texts,\n" +
		"the choices and the rules.\n")
	for _, name := range names {
		kind, rows := found[name].Spec.Names.Kind, w.numbers(name, "", &found[name].newest().Schema.Root)
		if len(rows) > 0 {
			w.f("\n## %s {#%s}\n\n| Field | Default | Range | What it is |\n| --- | --- | --- | --- |\n%s",
				kind, prose.ID(kind), strings.Join(rows, ""))
		}
	}
	return []generate.Page{{
		Slug: Limits{}.Name(), Title: "Limits and defaults", Source: Dir,
		Description: "The range and the default of every field that is a number or a list, by kind.",
		Body:        w.b.String(),
	}}, nil
}

// numbers are the rows of the fields of a schema at the path name.
func (w *writer) numbers(file, name string, parent *Schema) []string {
	var rows []string
	for _, field := range slices.Sorted(maps.Keys(parent.Properties)) {
		s, full := parent.Properties[field], strings.TrimPrefix(name+"."+field, ".")
		if full == "metadata" || full == "status" || s.kubernetesType(field) != nil {
			continue
		}
		link := "(/" + file + "#" + prose.ID(full) + ")"
		about := s
		for ; s != nil; full, s = s.child(full) {
			if preset, limit := s.number(), s.limit(); preset != "" || limit != "" {
				rows = append(rows, "| [`"+full+"`]"+link+" | "+preset+" | "+cmp.Or(limit, s.span())+" | "+w.sentence(about)+" |\n")
			}
			rows = append(rows, w.numbers(file, full, s)...)
		}
	}
	return rows
}

// child is the schema of a list's items or of a map's entries, and its path.
func (s *Schema) child(name string) (string, *Schema) {
	if s.Items != nil {
		return name + "[]", s.Items
	}
	return name + ".<name>", s.Values
}

// number is the default of a number.
func (s *Schema) number() string {
	if s.Default.Kind == yaml.ScalarNode && (s.Default.Tag == "!!int" || s.Default.Tag == "!!float") {
		return s.Default.Value
	}
	return ""
}

// limit is what a number, a list or a map is held to, "" when that says
// nothing to a user: a count can't be below zero, and a size starts at one.
func (s *Schema) limit() string {
	switch {
	case s.MaxItems != nil:
		return between(s.MinItems, s.most(), "item")
	case s.MaxProperties != nil:
		return between(s.MinProperties, s.MaxProperties, "entry")
	case s.Maximum.IsZero() && (s.Minimum.Value == "0" || s.Minimum.Value == "1"):
		return ""
	}
	return s.span()
}

var mostItems = regexp.MustCompile(`^size\(self\) <= (\d+)$`)

// most is how many items a list may have. A rule may hold it to less than
// maxItems: a Problem's prompts have room for one more, so that the rule and
// not the schema answers who appends to a full list.
func (s *Schema) most() *int64 {
	most := *s.MaxItems
	for _, r := range s.Rules {
		if m := mostItems.FindStringSubmatch(oneLine(r.Rule)); m != nil {
			if n, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				most = min(most, n)
			}
		}
	}
	return &most
}
