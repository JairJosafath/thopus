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

package model

import (
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The open context (docs/plans/done/ontology.md, "The open context"): what a
// Problem knows that thopus doesn't act on, one Markdown file per thing,
// of any kind, in the Problem's repository. The operator checks its form,
// and the meaning of a file that says core (context_reading.go), and gives each Unit's agents the slice that names their Unit. No
// work kind reads any of this: the Problem controller writes the slices and
// a Unit's status names its own.

// The folders of a Problem repository the open context lives in.
const (
	// ContextDir holds the context on main, context/<name>.md.
	ContextDir = "context"
	// PlanContextDir holds what a round adds or rewrites of it.
	PlanContextDir = "plan/context"
	// SlicesDir holds each Unit's slice on main, slices/<unit>.md.
	SlicesDir = "slices"
)

// Limits on the context a round writes.
const (
	// MaxContextFileBytes is the most one context file holds.
	MaxContextFileBytes = 64 << 10
	// MaxPlanContextFiles is the most context files a round writes.
	MaxPlanContextFiles = 100
)

// ContextFile is one thing of a Problem's open context.
type ContextFile struct {
	// Path is where the file was read from.
	Path string
	// Kind is any word: thopus knows none of them.
	Kind string
	// Name is the file's name without .md, unique in the Problem.
	Name string
	// Links name other context files or Units of the Problem.
	Links []ContextLink
	// Units are the Units of the Problem the thing concerns: their agents
	// get it in their slice.
	Units []string
	// Text is the whole file as written, front matter included.
	Text string
	// Typed is set on a file with a core key, whose every key and link the
	// ontology engine checks; any other is a free note. Core is that key.
	Typed bool
	Core  string
	// Wrong says why a file main has can't be read (ReadContextDir). Such a
	// file has no kind, links or units.
	Wrong string
}

// ContextLink is one link of a context file.
type ContextLink struct {
	To string `yaml:"to"`
	As string `yaml:"as"`
}

// contextKind is the form of a context file's kind: one word.
var contextKind = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)

// ContextFilePath is where the context file called name lives on main.
func ContextFilePath(name string) string { return ContextDir + "/" + name + ".md" }

// SlicePath is where Unit unit's slice lives on main.
func SlicePath(unit string) string { return SlicesDir + "/" + unit + ".md" }

// ParseContextFile reads one context file. It checks the file's own form:
// front matter that parses, with a kind and a name matching the file's.
func ParseContextFile(p, text string) (ContextFile, error) {
	name, ok := strings.CutSuffix(path.Base(p), ".md")
	if !ok || path.Ext(name) != "" {
		return ContextFile{}, errors.New("a context file is named <name>.md, such as cart.md")
	}
	if reason := CheckDNSLabel(name); reason != "" {
		return ContextFile{}, fmt.Errorf("the file's name: %s", reason)
	}
	if len(text) > MaxContextFileBytes {
		return ContextFile{}, fmt.Errorf("has %d bytes; a context file holds at most %d, so split it",
			len(text), MaxContextFileBytes)
	}
	s := strings.ReplaceAll(text, "\r\n", "\n")
	rest, ok := strings.CutPrefix(s, "---\n")
	if !ok {
		return ContextFile{}, errors.New("a context file starts with front matter: a --- line, kind:, name:, " +
			"links: and units:, another --- line")
	}
	front, _, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		front, ok = strings.CutSuffix(rest, "\n---")
		if !ok {
			return ContextFile{}, errors.New("the front matter has no closing --- line")
		}
	}
	// The rest is open: a key thopus doesn't know is the planner's.
	var meta struct {
		Kind  string        `yaml:"kind"`
		Name  string        `yaml:"name"`
		Links []ContextLink `yaml:"links"`
		Units []string      `yaml:"units"`
		Core  yaml.Node     `yaml:"core"`
	}
	if err := yaml.NewDecoder(strings.NewReader(front)).Decode(&meta); err != nil && !errors.Is(err, io.EOF) {
		return ContextFile{}, fmt.Errorf("front matter: %w", err)
	}
	file := ContextFile{Path: p, Kind: strings.TrimSpace(meta.Kind), Name: strings.TrimSpace(meta.Name),
		Links: meta.Links, Units: meta.Units, Text: text,
		Typed: !meta.Core.IsZero(), Core: strings.TrimSpace(meta.Core.Value)}
	switch {
	case file.Kind == "":
		return ContextFile{}, errors.New("the front matter has no kind: write any one word, such as Concept")
	case !contextKind.MatchString(file.Kind):
		return ContextFile{}, fmt.Errorf("kind %q is not one word: write letters, digits and dashes, "+
			"starting with a letter", file.Kind)
	case file.Name != name:
		return ContextFile{}, fmt.Errorf("name %q is not the file's name %q: a context file is "+
			"named after what it holds", file.Name, name)
	}
	for i, l := range file.Links {
		if strings.TrimSpace(l.To) == "" {
			return ContextFile{}, fmt.Errorf("link %d has no to:; write {to: <name>, as: <word>}", i+1)
		}
		file.Links[i].To, file.Links[i].As = strings.TrimSpace(l.To), strings.TrimSpace(l.As)
	}
	for i, u := range file.Units {
		file.Units[i] = strings.TrimSpace(u)
	}
	return file, nil
}

// ParseContextDir reads the context files of files, by path, that lie
// directly in dir; others are ignored. Malformed input gives an error
// naming every malformed file, so that one round can put them all right.
func ParseContextDir(files map[string]string, dir string) ([]ContextFile, error) {
	paths := contextPaths(files, dir)
	out := make([]ContextFile, 0, len(paths))
	var wrong []error
	for _, p := range paths {
		file, err := ParseContextFile(p, files[p])
		if err != nil {
			wrong = append(wrong, fmt.Errorf("%s: %w", p, err))
			continue
		}
		out = append(out, file)
	}
	if len(wrong) > 0 {
		return nil, errors.Join(wrong...)
	}
	return out, nil
}

// ReadContextDir is ParseContextDir for what main has already: a malformed
// file is kept, with what is wrong with it, and stops nothing. A link to it
// still finds it.
func ReadContextDir(files map[string]string, dir string) []ContextFile {
	paths := contextPaths(files, dir)
	out := make([]ContextFile, 0, len(paths))
	for _, p := range paths {
		file, err := ParseContextFile(p, files[p])
		if err != nil {
			file = ContextFile{Path: p, Name: malformedName(path.Base(p)), Text: files[p], Wrong: oneLine(err.Error())}
		}
		out = append(out, file)
	}
	return out
}

// malformedName is what a malformed file is known by: the name links use, or
// for a file whose name is what is wrong one that no link can have.
func malformedName(base string) string {
	if name, ok := strings.CutSuffix(base, ".md"); ok && CheckDNSLabel(name) == "" {
		return name
	}
	if !strings.Contains(base, ".") {
		return base + " (no .md)"
	}
	return base
}

func contextPaths(files map[string]string, dir string) []string {
	var paths []string
	for p := range files {
		if path.Dir(p) == dir && !strings.HasPrefix(path.Base(p), ".") {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	return paths
}

// MergeContext is main's context with a round's files over it: a round
// adds a file or rewrites one of the same name. Sorted by name.
func MergeContext(main, round []ContextFile) []ContextFile {
	byName := map[string]ContextFile{}
	for _, f := range main {
		byName[f.Name] = f
	}
	for _, f := range round {
		byName[f.Name] = f
	}
	out := make([]ContextFile, 0, len(byName))
	for _, f := range byName {
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b ContextFile) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// CheckContext checks the form of a Problem's whole context, with units its
// Units: links name a context file or a Unit, units name Units, and no
// context file takes a Unit's name. It checks nothing about a kind.
func CheckContext(context []ContextFile, units []string) []Refusal {
	var out []Refusal
	names := map[string]bool{}
	for _, f := range context {
		names[f.Name] = true
	}
	for _, f := range context {
		refuse := func(format string, args ...any) {
			out = append(out, Refusal{f.Path, fmt.Sprintf(format, args...)})
		}
		if slices.Contains(units, f.Name) {
			refuse("is named like Unit %s: a link would name both, so give the context file another name", f.Name)
		}
		for _, l := range f.Links {
			if !names[l.To] && !slices.Contains(units, l.To) {
				refuse("links to %q, which is neither a context file nor a Unit of the Problem; write the file "+
					"%s, or link to what exists", l.To, ContextFilePath(l.To))
			}
		}
		for _, u := range f.Units {
			if !slices.Contains(units, u) {
				refuse("units: names %q, which is not a Unit of the Problem; name only its Units", u)
			}
		}
	}
	return out
}
