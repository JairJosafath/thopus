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

// Package nav reads the navigation: which guides are published, in what order
// and at what address. It is a file per section, so that two people adding
// pages to two sections never touch the same file.
package nav

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Dir is where a version keeps its navigation.
const Dir = "docs/site/nav"

// Types are the kinds of page there are (https://diataxis.fr).
var Types = []string{"tutorial", "how-to", "reference", "explanation"}

// Section is one file of Dir: a heading of the menu and what is under it.
type Section struct {
	File        string  `yaml:"-"`
	Title       string  `yaml:"title"`
	Tab         string  `yaml:"tab"`         // the tab of the bar it is under, with others of the same; its title when not set
	Slug        string  `yaml:"slug"`        // the first part of its pages' addresses; from the title when not set
	Description string  `yaml:"description"` // two or three sentences, on the section's own page; it may link to guides
	Pages       []Entry `yaml:"pages"`

	// Was lists the addresses that this had before, such as guides/connect. A
	// guide and a group have them too.
	Was []string `yaml:"was"`
}

// Entry is one line of a section. It is exactly one of a guide (Source), a
// generator's pages (Generated) or a group of entries (Group).
type Entry struct {
	Source    Name `yaml:"source"`    // a Markdown file, from the repository's root
	Generated Name `yaml:"generated"` // a generate.Generator's name
	Group     Name `yaml:"group"`     // a heading; it adds nothing to its pages' addresses

	Menu        string  `yaml:"menu"`        // a guide's title in the menu, when its own is too long
	Slug        string  `yaml:"slug"`        // the last part of the address; from the file's name or the group's when not set
	URL         string  `yaml:"url"`         // the whole address, when it is not section/slug
	Type        string  `yaml:"type"`        // one of Types
	Description string  `yaml:"description"` // one sentence; a guide's first paragraph when not set. A group's is as a section's
	Pages       []Entry `yaml:"pages"`       // a group's entries

	// Search is what a reader types who wants this page, when its title has
	// other words.
	Search []string `yaml:"search"`

	Was     []string `yaml:"was"`     // as a section's
	Before  string   `yaml:"before"`  // the file that a guide was: a release that has it there shows it, and a pointer may stand there
	Planned bool     `yaml:"planned"` // a guide that may not exist yet, and is left out until it does
	Hidden  bool     `yaml:"hidden"`  // a guide that has its address, and no place in the menu
	Limit   int      `yaml:"limit"`   // the most words of a guide; those of its type when not set
}

// IsPlanned reports whether the sections list the guide as a planned one.
func IsPlanned(sections []Section, guide string) bool {
	var in func([]Entry) bool
	in = func(entries []Entry) bool {
		return slices.ContainsFunc(entries, func(e Entry) bool {
			return e.Planned && e.Source.Value == guide || in(e.Pages)
		})
	}
	return slices.ContainsFunc(sections, func(s Section) bool { return in(s.Pages) })
}

// Name is a string that knows its line, for messages.
type Name struct {
	Value string
	Line  int
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (n *Name) UnmarshalYAML(node *yaml.Node) error {
	n.Line = node.Line
	return node.Decode(&n.Value)
}

// Read reads the sections of fsys in the order of their files' names. It
// returns none when there is no navigation. With strict an unknown field is
// an error; a tag's navigation may have fields that came or went since.
func Read(fsys fs.FS, strict bool) ([]Section, error) {
	files, err := fs.Glob(fsys, Dir+"/*.yaml")
	if err != nil {
		return nil, err
	}
	var sections []Section
	var errs []error
	for _, file := range files {
		b, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, err
		}
		s := Section{File: file}
		dec := yaml.NewDecoder(bytes.NewReader(b))
		dec.KnownFields(strict)
		if err := dec.Decode(&s); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", file, err))
			continue
		}
		errs = append(errs, s.complete())
		sections = append(sections, s)
	}
	return sections, errors.Join(errs...)
}

// complete fills in the slugs and checks the section.
func (s *Section) complete() error {
	if s.Title == "" {
		return fmt.Errorf("%s: no title", s.File)
	}
	s.Slug = cmp.Or(s.Slug, slug(s.Title))
	s.Tab = cmp.Or(s.Tab, s.Title)
	return s.completeAll(s.Pages)
}

func (s *Section) completeAll(entries []Entry) error {
	var errs []error
	group := "" // the last one so far
	for i := range entries {
		e := &entries[i]
		var set []Name
		for _, n := range []Name{e.Source, e.Generated, e.Group} {
			if n.Value != "" {
				set = append(set, n)
			}
		}
		if len(set) != 1 {
			errs = append(errs, fmt.Errorf("%s: entry %d of a list has %d of source, generated and group, and needs one", s.File, i+1, len(set)))
			continue
		}
		fail := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("%s:%d: "+format, append([]any{s.File, set[0].Line}, args...)...))
		}
		if e.Type != "" && !slices.Contains(Types, e.Type) {
			fail("type %q is none of %s", e.Type, strings.Join(Types, ", "))
		}
		// In a list with headings, such as docs/README.md, it would stand under
		// the heading of a group that it isn't in.
		if group != "" && e.Group.Value == "" {
			fail("%s comes after the group %q: put it before the first group, or into one", set[0].Value, group)
		}
		group = cmp.Or(e.Group.Value, group)
		switch {
		case e.Source.Value != "":
			if e.Source.Value != path.Clean(e.Source.Value) || !strings.HasSuffix(e.Source.Value, ".md") {
				fail("source %q is not the path of a Markdown file from the repository's root", e.Source.Value)
			}
			e.Slug = cmp.Or(e.Slug, slug(strings.TrimSuffix(path.Base(e.Source.Value), ".md")))
		case e.Group.Value != "":
			e.Slug = cmp.Or(e.Slug, slug(e.Group.Value))
			errs = append(errs, s.completeAll(e.Pages))
		}
		if len(e.Pages) > 0 && e.Group.Value == "" {
			fail("only a group has pages")
		}
		if (e.Planned || e.Hidden) && e.Source.Value == "" {
			fail("only a guide is planned or hidden")
		}
		if e.Limit != 0 && e.Source.Value == "" {
			fail("only a guide has a limit")
		}
		if e.Limit < 0 {
			fail("limit is %d, and must be a number of words", e.Limit)
		}
		if e.Before != "" && (e.Source.Value == "" || e.Before == e.Source.Value) {
			fail("before is the file that a guide was, and not the one that it is")
		}
		if len(e.Was) > 0 && e.Generated.Value != "" {
			fail("generated pages have no was: a section, a group or a guide has")
		}
		if len(e.Search) > 0 && e.Group.Value != "" {
			fail("a group has no search: name the page that the words should find")
		}
	}
	return errors.Join(errs...)
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(notSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
}
