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

// Package templates makes the page with every template of a version, what it
// goes with and its version, from templates/versions.txt and the chart's
// catalog.
package templates

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
)

const (
	// Versions has a template and its version a line.
	Versions = "templates/versions.txt"
	// Catalog is the chart's values, whose catalog.entries say what goes together.
	Catalog = "dist/chart/values.yaml"
)

// guides are where the guide to the templates is, and where v0.33.2 has it.
var guides = []string{"docs/reference/templates.md", "docs/templates.md"}

// The kinds that a table treats in a way of its own.
const (
	framework = "Framework"
	standard  = "Standard"
	domain    = "Domain"
)

// Generator is that page.
type Generator struct{}

// Name implements generate.Generator.
func (Generator) Name() string { return "templates" }

// entry is one of the catalog's.
type entry struct {
	Kind, Name, Template string
	Spec                 struct {
		Types         []string `yaml:"supportedTypes"`
		Frameworks    []string `yaml:"supportedFrameworks"`
		WiredBy       []string `yaml:"wiredBy"`
		DeploysItself bool     `yaml:"deploysItself"`
	}
}

// kinds are the tables, in the order in which a reader chooses. with is the
// heading of the last column and what an entry has there, "" for no column.
var kinds = []struct {
	kind, title, with string
	cell              func(e entry, all []entry) string
}{
	{framework, "Frameworks", standard, func(e entry, all []entry) string {
		var standards []string
		for _, s := range all {
			if s.Kind == standard && slices.Contains(s.Spec.Frameworks, e.Name) {
				standards = append(standards, s.Name)
			}
		}
		return code(standards)
	}},
	{standard, "Standards", framework, func(e entry, _ []entry) string { return code(e.Spec.Frameworks) }},
	{"Compute", "Computes", "", nil},
	{"Deployment", "Deployments", "", nil},
	{"Connector", "Connectors", framework, func(e entry, _ []entry) string {
		if len(e.Spec.WiredBy) == 0 {
			return "any of these types"
		}
		return code(e.Spec.WiredBy)
	}},
	{domain, "Domains", "", nil},
}

// Pages implements generate.Generator.
func (Generator) Pages(v generate.Version) ([]generate.Page, error) {
	list, err := fs.ReadFile(v.Files, Versions)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	src, err := fs.ReadFile(v.Files, Catalog)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var values struct{ Catalog struct{ Entries []entry } }
	if err := yaml.Unmarshal(src, &values); err != nil {
		return nil, fmt.Errorf("%s: %w", Catalog, err)
	}
	body, err := write(read(string(list)), values.Catalog.Entries)
	if err != nil {
		return nil, err
	}
	for _, guide := range guides {
		if _, err := fs.Stat(v.Files, guide); err == nil {
			body = fmt.Sprintf("To choose one by what you build, start with [Templates](/%s).\n\n", guide) + body
			break
		}
	}
	return []generate.Page{{
		Slug: "template-versions", Title: "Template versions", Source: Versions, StandsFor: []string{Versions},
		Description: "Every template that the chart installs, its version, and what it goes with.",
		Body:        body,
	}}, nil
}

// version is a line of versions.txt.
type version struct{ template, version string }

func read(list string) (all []version) {
	for line := range strings.Lines(list) {
		if f := strings.Fields(line); len(f) == 2 && !strings.HasPrefix(f[0], "#") {
			all = append(all, version{f[0], f[1]})
		}
	}
	return all
}

func write(versions []version, all []entry) (string, error) {
	left := map[string]string{}
	for _, v := range versions {
		left[v.template] = v.version
	}
	var b strings.Builder
	b.WriteString("A part's `type` decides which of these it may name.\n")
	tables := map[string]bool{}
	installed := map[string]bool{}
	for _, k := range kinds {
		tables[k.kind] = true
		var rows []string
		for _, e := range all {
			if e.Kind != k.kind {
				continue
			}
			template := e.Template
			if template == "" {
				template = e.Name
			}
			tag := left[template]
			if tag == "" {
				return "", fmt.Errorf("%s has no version of %s, which the catalog's %s %s is made from", Versions, template, e.Kind, e.Name)
			}
			installed[template] = true
			row := fmt.Sprintf("| `%s` | %s |", e.Name, tag)
			if k.kind != domain {
				row += " " + code(e.Spec.Types) + " |"
			}
			if k.with != "" {
				row += " " + k.cell(e, all) + " |"
			}
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			continue
		}
		head := []string{k.kind, "Version"}
		if k.kind != domain {
			head = append(head, "`type`")
		}
		if k.with != "" {
			head = append(head, k.with)
		}
		fmt.Fprintf(&b, "\n## %s\n\n| %s |\n|%s\n%s\n", k.title, strings.Join(head, " | "),
			strings.Repeat(" --- |", len(head)), strings.Join(rows, "\n"))
		if note := deploysItself(k.kind, all); note != "" {
			b.WriteString("\n" + note + "\n")
		}
	}
	for _, e := range all {
		if !tables[e.Kind] {
			return "", fmt.Errorf("%s has a %s in its catalog, for which internal/templates has no table", Catalog, e.Kind)
		}
	}
	var others []string
	for _, v := range versions {
		if !installed[v.template] {
			others = append(others, fmt.Sprintf("`%s` %s", v.template, v.version))
		}
	}
	if len(others) > 0 {
		fmt.Fprintf(&b, "\n## Not installed\n\nThese are there for thopus' own tests: %s.\n", strings.Join(others, ", "))
	}
	return b.String(), nil
}

// deploysItself is the line below the Frameworks on those without a Compute.
func deploysItself(kind string, all []entry) string {
	var names []string
	for _, e := range all {
		if kind == framework && e.Kind == kind && e.Spec.DeploysItself {
			names = append(names, e.Name)
		}
	}
	if names == nil {
		return ""
	}
	return "These deploy themselves and take no Compute: " + code(names) + "."
}

func code(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return "`" + strings.Join(names, "`, `") + "`"
}
