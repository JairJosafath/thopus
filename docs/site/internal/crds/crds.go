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
// Package crds makes the reference of the custom resources: a page per kind,
// with every field, limit and rule of its schema.
package crds

import (
	"bytes"
	"cmp"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/prose"
)

// Dir is where a version keeps its CustomResourceDefinitions.
const Dir = "config/crd/bases"

const samples = "config/samples"

// CRD is a CustomResourceDefinition, as far as the page needs it.
type CRD struct {
	Spec struct {
		Group string `yaml:"group"`
		Scope string `yaml:"scope"`
		Names struct {
			Kind       string   `yaml:"kind"`
			Plural     string   `yaml:"plural"`
			ShortNames []string `yaml:"shortNames"`
		} `yaml:"names"`
		Versions []Version `yaml:"versions"`
	} `yaml:"spec"`
}

// Version is a version the kind is served at.
type Version struct {
	Name               string `yaml:"name"`
	Served             bool   `yaml:"served"`
	Deprecated         bool   `yaml:"deprecated"`
	DeprecationWarning string `yaml:"deprecationWarning"`
	Columns            []struct {
		Name string `yaml:"name"`
	} `yaml:"additionalPrinterColumns"`
	Schema struct {
		Root Schema `yaml:"openAPIV3Schema"`
	} `yaml:"schema"`
}

// Schema is a field's part of the schema.
type Schema struct {
	Type          string             `yaml:"type"`
	Format        string             `yaml:"format"`
	Description   string             `yaml:"description"`
	Properties    map[string]*Schema `yaml:"properties"`
	Items         *Schema            `yaml:"items"`
	Values        *Schema            `yaml:"additionalProperties"`
	Required      []string           `yaml:"required"`
	Default       yaml.Node          `yaml:"default"`
	Enum          []yaml.Node        `yaml:"enum"`
	Pattern       string             `yaml:"pattern"`
	MinLength     *int64             `yaml:"minLength"`
	MaxLength     *int64             `yaml:"maxLength"`
	MinItems      *int64             `yaml:"minItems"`
	MaxItems      *int64             `yaml:"maxItems"`
	MinProperties *int64             `yaml:"minProperties"`
	MaxProperties *int64             `yaml:"maxProperties"`
	Minimum       yaml.Node          `yaml:"minimum"`
	Maximum       yaml.Node          `yaml:"maximum"`
	IntOrString   bool               `yaml:"x-kubernetes-int-or-string"`
	ListType      string             `yaml:"x-kubernetes-list-type"`
	ListKeys      []string           `yaml:"x-kubernetes-list-map-keys"`
	Rules         []Rule             `yaml:"x-kubernetes-validations"`
}

// Rule is a CEL rule, and what the API server answers when it fails.
type Rule struct {
	Rule              string `yaml:"rule"`
	Message           string `yaml:"message"`
	MessageExpression string `yaml:"messageExpression"`
}

// Read reads the version's definitions, in the order of their kinds.
func Read(files fs.FS) (map[string]*CRD, []string, error) {
	names, err := fs.Glob(files, Dir+"/*.yaml")
	if err != nil {
		return nil, nil, err
	}
	found := map[string]*CRD{}
	for _, name := range names {
		b, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, nil, err
		}
		crd := &CRD{}
		if err := yaml.Unmarshal(b, crd); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		if crd.Spec.Names.Kind == "" || len(crd.Spec.Versions) == 0 {
			return nil, nil, fmt.Errorf("%s is no CustomResourceDefinition", name)
		}
		found[name] = crd
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Compare(found[a].Spec.Names.Kind, found[b].Spec.Names.Kind)
	})
	return found, names, nil
}

// status is the field of an object that thopus writes.
const status = "status"

// Generator is the pages of the custom resources.
type Generator struct{}

// Name implements generate.Generator.
func (Generator) Name() string { return "resources" }

// Pages implements generate.Generator.
func (Generator) Pages(v generate.Version) ([]generate.Page, error) {
	found, names, err := Read(v.Files)
	if err != nil {
		return nil, err
	}
	examples, err := readExamples(v.Files)
	if err != nil {
		return nil, err
	}
	kubernetes, err := kubernetesVersion(v.Files)
	if err != nil {
		return nil, err
	}
	guides, err := readGuides(v, found)
	if err != nil {
		return nil, err
	}
	defined, err := definitions(v.Files)
	if err != nil {
		return nil, err
	}
	w := &writer{text: &prose.Writer{Files: v.Files, Dir: Dir}, kubernetes: kubernetes}
	var pages []generate.Page
	for _, name := range names {
		crd := found[name]
		kind := crd.Spec.Names.Kind
		w.b.Reset()
		w.kind(crd, defined[kind], examples[kind], guides[kind])
		pages = append(pages, generate.Page{
			Slug: "resources/" + strings.ToLower(kind), Title: kind,
			Description: cmp.Or(defined[kind].plain, prose.Sentence(crd.newest().Schema.Root.Description)),
			Body:        w.b.String(), Source: name, StandsFor: []string{name}, Folded: []string{status},
		})
	}
	return pages, nil
}

// newest is the last served version, the one users write.
func (c *CRD) newest() *Version {
	newest := &c.Spec.Versions[0]
	for i := range c.Spec.Versions {
		if v := &c.Spec.Versions[i]; v.Served {
			newest = v
		}
	}
	return newest
}

type writer struct {
	b          strings.Builder
	text       *prose.Writer
	kubernetes string // the version of its modules, v0.37.0
}

func (w *writer) f(format string, args ...any) { fmt.Fprintf(&w.b, format, args...) }

func (w *writer) kind(crd *CRD, defined definition, example *example, guides []string) {
	names, newest := crd.Spec.Names, crd.newest()
	about := newest.Schema.Root.Description
	if defined.markdown != "" {
		w.f("%s\n\n", defined.markdown)
		about = Details(about)
	}
	if about != "" {
		w.f("%s\n\n", w.text.Markdown(about))
	}
	w.f("| Property | Value |\n| --- | --- |\n")
	w.f("| apiVersion | `%s/%s` |\n| kind | `%s` |\n", crd.Spec.Group, newest.Name, names.Kind)
	w.f("| Scope | %s |\n", crd.Spec.Scope)
	w.f("| For kubectl | `%s`", names.Plural)
	for _, short := range names.ShortNames {
		w.f(", `%s`", short)
	}
	w.f(" |\n")
	if len(newest.Columns) > 0 {
		columns := make([]string, len(newest.Columns))
		for i, c := range newest.Columns {
			columns[i] = c.Name
		}
		w.f("| Columns of `kubectl get` | %s |\n", prose.Escape(strings.Join(columns, ", ")))
	}
	for i := range crd.Spec.Versions {
		if v := &crd.Spec.Versions[i]; v != newest && v.Served {
			state := "served too"
			if v.Deprecated {
				state = "deprecated: " + cmp.Or(v.DeprecationWarning, "use "+newest.Name)
			}
			w.f("| `%s` | %s |\n", v.Name, prose.Escape(state))
		}
	}
	root := newest.Schema.Root
	w.rules("Rules", root.Rules)
	if example != nil {
		w.f("\n## Example {#example}\n\n```yaml\n%s\n```\n\nFrom [%s](/%[2]s).\n", example.text, example.file)
	}
	if len(guides) > 0 {
		w.f("\n## Guides that use it {#guides}\n\n")
		for _, guide := range guides {
			// The site puts the page's title in the place of a file's name.
			w.f("- [%s](/%s)\n", path.Base(guide), guide)
		}
	}
	w.required(names.Kind, root.Properties["spec"])
	for _, name := range slices.Sorted(maps.Keys(root.Properties)) {
		if name == "apiVersion" || name == "kind" || name == "metadata" {
			continue // every object's own
		}
		part := root.Properties[name]
		w.f("\n## %s {#%s}\n", name, prose.ID(name))
		if part.Description != "" {
			w.f("\n%s\n", w.text.Markdown(part.Description))
		}
		w.limits(part)
		if len(part.Properties) > 1 {
			w.index(name, part)
		}
		w.fields(name, part, 3)
	}
}

// required is a table of what every object of the kind must set. A field that
// is required only once its parent is set says so under its own heading.
func (w *writer) required(kind string, spec *Schema) {
	if spec == nil {
		return
	}
	var rows strings.Builder
	var add func(name string, parent *Schema)
	add = func(name string, parent *Schema) {
		for _, field := range slices.Sorted(slices.Values(parent.Required)) {
			s, full, items := parent.Properties[field], name+"."+field, ""
			if s == nil {
				continue
			}
			child := s
			for ; child.Items != nil; child = child.Items {
				items += "[]"
			}
			if len(child.Required) > 0 {
				add(full+items, child)
				continue
			}
			about := s
			if len(parent.Properties) == 1 {
				about = parent // of spec.unitRef.name, what the unitRef is
			}
			fmt.Fprintf(&rows, "| [`%s`](#%s) | %s | %s |\n", full, prose.ID(full), s.typeName(), w.sentence(about))
		}
	}
	add("spec", spec)
	w.f("\n## Required fields {#required}\n\n")
	if rows.Len() == 0 {
		w.f("None: every field of the spec can be left out, as long as its rules hold.\n")
		return
	}
	w.f("Every %s sets these. The others can be left out, as long as the rules hold.\n\n", kind)
	w.f("| Field | Type | What it is |\n| --- | --- | --- |\n%s", rows.String())
}

// source is where a comment points who works on the code: "(docs/design.md, "Schedules")".
var source = regexp.MustCompile(` \(docs/[^()]*\)`)

// sentence is the first one of a field's description, for a cell of a table.
func (w *writer) sentence(s *Schema) string {
	return w.text.Markdown(source.ReplaceAllString(prose.Sentence(s.Description), ""))
}

// index is the fields of a part, to go to one from.
func (w *writer) index(name string, part *Schema) {
	presets := map[string]string{}
	for field, s := range part.Properties {
		switch {
		case slices.Contains(part.Required, field):
			presets[field] = "**required**"
		case !s.Default.IsZero():
			presets[field] = strings.ReplaceAll(value(&s.Default), "|", `\|`)
		}
	}
	// A status has none, and needs no column for them.
	column, line := " Default |", " --- |"
	if len(presets) == 0 {
		column, line = "", ""
	}
	w.f("\n| Field | Type |%s What it is |\n| --- | --- |%s --- |\n", column, line)
	for _, field := range slices.Sorted(maps.Keys(part.Properties)) {
		s, preset := part.Properties[field], ""
		if len(presets) > 0 {
			preset = " " + presets[field] + " |"
		}
		w.f("| [`%s`](#%s) | %s |%s %s |\n", field, prose.ID(name+"."+field), s.typeName(), preset, w.sentence(s))
	}
}

func (w *writer) fields(name string, parent *Schema, level int) {
	for _, field := range slices.Sorted(maps.Keys(parent.Properties)) {
		s, full := parent.Properties[field], name+"."+field
		w.f("\n%s `%s` {#%s}\n\n%s", strings.Repeat("#", level), full, prose.ID(full), s.typeName())
		if slices.Contains(parent.Required, field) {
			w.f(", **required**")
		}
		if !s.Default.IsZero() {
			w.f(", default %s", value(&s.Default))
		}
		w.f("\n")
		if s.Description != "" {
			w.f("\n%s\n", w.text.Markdown(s.Description))
		}
		w.limits(s)
		if t := s.kubernetesType(field); t != nil {
			w.f("\nIts fields are those of Kubernetes' [%s](https://pkg.go.dev/%s@%s/%s#%s).\n",
				t.name, t.module, w.kubernetes, t.pkg, t.name)
			continue
		}
		for {
			var child *Schema
			switch {
			case s.Items != nil:
				child, full = s.Items, full+"[]"
			case s.Values != nil:
				child, full = s.Values, full+".<name>"
			}
			if child == nil {
				break
			}
			if child.Description != "" {
				w.f("\nEach %s: %s\n", s.each(), w.text.Markdown(child.Description))
			}
			if limits := child.limitList(); len(limits) > 0 {
				w.f("\nEach %s: %s.\n", s.each(), strings.Join(limits, "; "))
			}
			w.rules("Rules for each "+s.each(), child.Rules)
			s = child
		}
		w.fields(full, s, min(level+1, 4))
	}
}

func (s *Schema) each() string {
	if s.Items != nil {
		return "item"
	}
	return "entry"
}

// limits is what the schema holds a value to, and its rules.
func (w *writer) limits(s *Schema) {
	if limits := s.limitList(); len(limits) > 0 {
		limits[0] = strings.ToUpper(limits[0][:1]) + limits[0][1:]
		w.f("\n%s.\n", strings.Join(limits, "; "))
	}
	w.rules("Rules", s.Rules)
}

func (s *Schema) limitList() []string {
	var all []string
	add := func(text string) {
		if text != "" {
			all = append(all, text)
		}
	}
	if len(s.Enum) > 0 {
		values := make([]string, len(s.Enum))
		for i := range s.Enum {
			values[i] = value(&s.Enum[i])
		}
		add("one of " + strings.Join(values, ", "))
	}
	add(between(s.MinLength, s.MaxLength, "character"))
	add(between(s.MinItems, s.MaxItems, "item"))
	add(between(s.MinProperties, s.MaxProperties, "entry"))
	add(s.span())
	if s.Pattern != "" {
		add("matches " + prose.Code(s.Pattern))
	}
	switch s.ListType {
	case "set":
		add("no item twice")
	case "map":
		add("one item for each `" + strings.Join(s.ListKeys, "`, `") + "`")
	}
	return all
}

// span is what a number may be, "" when the schema doesn't say.
func (s *Schema) span() string {
	switch {
	case !s.Minimum.IsZero() && !s.Maximum.IsZero():
		return fmt.Sprintf("from %s to %s", s.Minimum.Value, s.Maximum.Value)
	case !s.Minimum.IsZero():
		return "at least " + s.Minimum.Value
	case !s.Maximum.IsZero():
		return "at most " + s.Maximum.Value
	}
	return ""
}

func between(low, high *int64, what string) string {
	many := func(n int64) string {
		if n == 1 {
			return "1 " + what
		}
		return fmt.Sprintf("%d %s", n, strings.TrimSuffix(what, "y")+map[bool]string{true: "ies", false: "s"}[strings.HasSuffix(what, "y")])
	}
	switch {
	case low != nil && high != nil && *low == *high:
		return "exactly " + many(*low)
	case low != nil && high != nil:
		return fmt.Sprintf("%d to %s", *low, many(*high))
	case low != nil:
		return "at least " + many(*low)
	case high != nil:
		return "at most " + many(*high)
	}
	return ""
}

func (w *writer) rules(title string, rules []Rule) {
	if len(rules) == 0 {
		return
	}
	w.f("\n%s, in [CEL](https://kubernetes.io/docs/reference/using-api/cel/):\n\n", title)
	for _, r := range rules {
		rule := prose.Code(oneLine(r.Rule))
		switch {
		case r.Message != "":
			w.f("- %s\\\n  %s\n", prose.Escape(oneLine(r.Message)), rule)
		case r.MessageExpression != "":
			w.f("- %s, with the message %s\n", rule, prose.Code(oneLine(r.MessageExpression)))
		default:
			w.f("- %s\n", rule)
		}
	}
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// value is a default or a choice as it is written in YAML, on one line.
func value(n *yaml.Node) string {
	if n.Kind == yaml.ScalarNode {
		if n.Tag == "!!str" && n.Value == "" {
			return "`\"\"`"
		}
		return prose.Code(n.Value)
	}
	one := *n
	one.Style = yaml.FlowStyle
	b, err := yaml.Marshal(&one)
	if err != nil {
		return "`...`"
	}
	return prose.Code(oneLine(string(b)))
}

func (s *Schema) typeName() string {
	switch {
	case s.IntOrString:
		return "integer or string"
	case s.Items != nil:
		return "list of " + s.Items.plural()
	case s.Values != nil:
		return "map of " + s.Values.plural()
	case s.Format == "date-time":
		return "time (RFC 3339)"
	}
	return s.Type
}

func (s *Schema) plural() string {
	switch name := s.typeName(); {
	case s.IntOrString:
		return "integers or strings"
	case s.Items != nil, s.Values != nil:
		return strings.Replace(strings.Replace(name, "list", "lists", 1), "map", "maps", 1)
	case s.Format == "date-time":
		return "times (RFC 3339)"
	default:
		return name + "s"
	}
}

// kubernetesType is a type of Kubernetes' own. Its page has its fields, which
// are many, and the same for every operator.
type kubernetesType struct {
	name, module, pkg string
	field             string
	fields            []string
}

// The module and the package of a pod's types.
const (
	api  = "k8s.io/api"
	core = "core/v1"
)

var kubernetesTypes = []kubernetesType{
	{"Affinity", api, core, "affinity", []string{"nodeAffinity", "podAffinity", "podAntiAffinity"}},
	{"Condition", "k8s.io/apimachinery", "pkg/apis/meta/v1", "conditions", []string{"lastTransitionTime", "message", "observedGeneration", "reason", "status", "type"}},
	{"EnvVar", api, core, "env", []string{"name", "value", "valueFrom"}},
	{"ResourceRequirements", api, core, "resources", []string{"claims", "limits", "requests"}},
	{"Toleration", api, core, "tolerations", []string{"effect", "key", "operator", "tolerationSeconds", "value"}},
}

// kubernetesType recognizes one by the field's name and its fields together: a
// type of our own under such a name, or one that Kubernetes added a field to,
// is written out.
func (s *Schema) kubernetesType(field string) *kubernetesType {
	if s.Items != nil {
		s = s.Items
	}
	for i, t := range kubernetesTypes {
		if t.field == field && slices.Equal(slices.Sorted(maps.Keys(s.Properties)), t.fields) {
			return &kubernetesTypes[i]
		}
	}
	return nil
}

var apiVersion = regexp.MustCompile(`(?m)^\s*k8s\.io/api (v\S+)`)

// kubernetesVersion is the version of Kubernetes' types that the operator was
// built with.
func kubernetesVersion(files fs.FS) (string, error) {
	b, err := fs.ReadFile(files, "go.mod")
	if err != nil {
		return "", err
	}
	m := apiVersion.FindSubmatch(b)
	if m == nil {
		return "", fmt.Errorf("go.mod requires no k8s.io/api")
	}
	return string(m[1]), nil
}

type example struct {
	file, text string
	usual      bool
}

var separator = regexp.MustCompile(`(?m)^---.*\n?`)

// usual is what the example of a kind has, where the shortest sample shows a
// special case: a Problem without an idea, a repository that was adopted.
var usual = map[string]string{"Problem": "  idea:", "Unit": "  frameworkRef:", "Agent": "harness: claude-code"}

// readExamples finds the shortest sample of each kind, of those that are usual
// when there are.
func readExamples(files fs.FS) (map[string]*example, error) {
	found := map[string]*example{}
	err := fs.WalkDir(files, samples, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || path.Ext(name) != ".yaml" {
			return nil
		}
		b, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		for _, doc := range separator.Split(string(b), -1) {
			var object struct {
				APIVersion string `yaml:"apiVersion"`
				Kind       string `yaml:"kind"`
			}
			if yaml.NewDecoder(bytes.NewReader([]byte(doc))).Decode(&object) != nil || !strings.HasPrefix(object.APIVersion, "factory.thopus.io/") {
				continue
			}
			// What the file says before the object is about the file.
			start := strings.Index(doc, "apiVersion:")
			text := strings.TrimSpace(doc[max(start, 0):])
			lines, isUsual := strings.Count(text, "\n"), strings.Contains(text, usual[object.Kind])
			old := found[object.Kind]
			if old == nil || isUsual && !old.usual || isUsual == old.usual && lines < strings.Count(old.text, "\n") {
				found[object.Kind] = &example{name, text, isUsual}
			}
		}
		return nil
	})
	if _, missing := fs.Stat(files, samples); missing != nil {
		return found, nil
	}
	return found, err
}
