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
// of any kind, in the Problem's repository. The operator checks its form
// only, and gives each Unit's agents the slice that names their Unit. No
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
	}
	if err := yaml.NewDecoder(strings.NewReader(front)).Decode(&meta); err != nil && !errors.Is(err, io.EOF) {
		return ContextFile{}, fmt.Errorf("front matter: %w", err)
	}
	file := ContextFile{Path: p, Kind: strings.TrimSpace(meta.Kind), Name: strings.TrimSpace(meta.Name),
		Links: meta.Links, Units: meta.Units, Text: text}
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
// naming the file.
func ParseContextDir(files map[string]string, dir string) ([]ContextFile, error) {
	var paths []string
	for p := range files {
		if path.Dir(p) == dir && !strings.HasPrefix(path.Base(p), ".") {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	out := make([]ContextFile, 0, len(paths))
	for _, p := range paths {
		file, err := ParseContextFile(p, files[p])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		out = append(out, file)
	}
	return out, nil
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

// checkPlanContext checks the context a plan leaves: the round's files
// over main's, against the plan's Units.
func checkPlanContext(plan Plan, current CurrentModel, refuse func(string, string, ...any)) {
	if n := len(plan.Context); n > MaxPlanContextFiles {
		refuse(PlanContextDir+"/", "has %d files; a round writes at most %d, so keep the rest for a later round",
			n, MaxPlanContextFiles)
	}
	var units []string
	for _, o := range plan.Objects {
		if o.Kind == KindUnit {
			units = append(units, o.Name)
		}
	}
	// A merged Unit's code lives on in the one it went into: the context
	// may still name it.
	for _, name := range append(mergingAway(plan, current), formerUnits(current)...) {
		if !slices.Contains(units, name) {
			units = append(units, name)
		}
	}
	for _, r := range CheckContext(MergeContext(current.Context, plan.Context), units) {
		refuse(r.Subject, "%s", r.Reason)
	}
}

// UnitSlices are the slices of a Problem's context, by Unit: for each Unit
// some file names, those files, then the files they link to one step away,
// each verbatim and once. A Unit no file names has none.
func UnitSlices(problem string, context []ContextFile) map[string]string {
	byName := map[string]ContextFile{}
	named := map[string][]string{}
	for _, f := range context {
		byName[f.Name] = f
		for _, u := range f.Units {
			if !slices.Contains(named[u], f.Name) {
				named[u] = append(named[u], f.Name)
			}
		}
	}
	out := map[string]string{}
	for unit, own := range named {
		slices.Sort(own)
		var linked []string
		for _, name := range own {
			for _, l := range byName[name].Links {
				if _, ok := byName[l.To]; ok && !slices.Contains(own, l.To) && !slices.Contains(linked, l.To) {
					linked = append(linked, l.To)
				}
			}
		}
		slices.Sort(linked)
		var b strings.Builder
		fmt.Fprintf(&b, "# The context of Unit %s\n\n", unit)
		fmt.Fprintf(&b, "Problem %s's context files that name this Unit, then what they link to one step away. "+
			"The operator writes this file from the Problem's %s/ each round; don't edit it.\n", problem, ContextDir)
		for _, name := range own {
			writeSliceFile(&b, byName[name])
		}
		if len(linked) > 0 {
			b.WriteString("\n# Linked one step away\n")
		}
		for _, name := range linked {
			writeSliceFile(&b, byName[name])
		}
		out[unit] = b.String()
	}
	return out
}

func writeSliceFile(b *strings.Builder, f ContextFile) {
	fmt.Fprintf(b, "\n## %s\n\n%s\n", ContextFilePath(f.Name), strings.TrimRight(f.Text, "\n"))
}

// Limits on the context a Problem's status shows.
const (
	// MaxStatusContextFiles is how many context files the status lists.
	MaxStatusContextFiles = 100
	// MaxStatusContextRefs is how many links, and how many Units, the status
	// keeps of one file.
	MaxStatusContextRefs = 20
	// maxStatusContextWord is the longest kind, link or Unit name it keeps.
	maxStatusContextWord = 63
)

// ContextGraph is the context as a Problem's status shows it, for the UI to
// draw: the first MaxStatusContextFiles files by name, each with its kind,
// name, first links and first Units, and no text; and how many files there
// are in all. A link or a Unit named twice is kept once.
func ContextGraph(context []ContextFile) ([]ContextFile, int) {
	sorted := slices.Clone(context)
	slices.SortFunc(sorted, func(a, b ContextFile) int { return strings.Compare(a.Name, b.Name) })
	out := make([]ContextFile, 0, min(len(sorted), MaxStatusContextFiles))
	for _, f := range sorted[:min(len(sorted), MaxStatusContextFiles)] {
		item := ContextFile{Kind: clip(f.Kind, maxStatusContextWord), Name: f.Name}
		for _, l := range f.Links {
			l = ContextLink{To: clip(l.To, maxStatusContextWord), As: clip(l.As, maxStatusContextWord)}
			if len(item.Links) < MaxStatusContextRefs && !slices.Contains(item.Links, l) {
				item.Links = append(item.Links, l)
			}
		}
		for _, u := range f.Units {
			u = clip(u, maxStatusContextWord)
			if u != "" && len(item.Units) < MaxStatusContextRefs && !slices.Contains(item.Units, u) {
				item.Units = append(item.Units, u)
			}
		}
		out = append(out, item)
	}
	return out, len(context)
}
