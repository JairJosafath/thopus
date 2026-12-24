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

// Package index writes docs/README.md, the list of the guides that GitHub
// shows for docs/, from the navigation. It is committed, and a test fails when
// the navigation has changed since.
package index

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
	"github.com/JairJosafath/thopus/docs/site/internal/markdown"
	"github.com/JairJosafath/thopus/docs/site/internal/nav"
)

// File is where the list is, from the repository's root.
const File = "docs/README.md"

const head = "# The docs of thopus\n\n" +
	"<!-- Made from docs/site/nav: change it there, then run `go run . index` in docs/site. -->\n\n" +
	"These are the guides of this branch. <https://jairjosafath.github.io/thopus/> has them for each\n" +
	"release, with search and with a page for every custom resource and chart value.\n"

// Write writes the list into the repository in dir.
func Write(dir string) error {
	list, err := List(os.DirFS(dir))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, File), []byte(list), 0o644) //nolint:gosec // a document
}

// List is the text of File for the navigation of files.
func List(files fs.FS) (string, error) {
	sections, err := nav.Read(files, true)
	if err != nil {
		return "", err
	}
	var tabs []string
	of := map[string][]nav.Section{}
	for _, s := range sections {
		if of[s.Tab] == nil {
			tabs = append(tabs, s.Tab)
		}
		of[s.Tab] = append(of[s.Tab], s)
	}
	w := &writer{files: files, sections: sections}
	w.b.WriteString(head)
	for _, tab := range tabs {
		shown := slices.DeleteFunc(of[tab], func(s nav.Section) bool { return !w.any(s.Pages, true) })
		if len(shown) == 0 {
			continue
		}
		name := tab
		if len(shown) == 1 {
			name = shown[0].Title
		}
		w.heading("##", name, "")
		for _, s := range shown {
			level := "###"
			if s.Title != name {
				w.heading(level, s.Title, "")
				level += "#"
			}
			w.about(s.Description)
			if err := w.entries(level, s.Pages); err != nil {
				return "", err
			}
		}
	}
	return w.b.String(), nil
}

type writer struct {
	b        strings.Builder
	files    fs.FS
	sections []nav.Section
}

func (w *writer) heading(level, title, description string) {
	fmt.Fprintf(&w.b, "\n%s %s\n", level, content.Escape(title))
	w.about(description)
}

// about writes the description of a section or a group. A guide that is planned
// has no link before it exists.
func (w *writer) about(description string) {
	if description == "" {
		return
	}
	w.b.WriteString("\n" + content.Linked(description, func(dest string) string {
		file, _, _ := strings.Cut(dest, "#")
		if _, err := fs.Stat(w.files, file); err != nil && nav.IsPlanned(w.sections, file) {
			return ""
		}
		return fromList(dest)
	}) + "\n")
}

// entries lists the guides. The pages that a program makes are on the site
// alone, so a group of those has no heading here.
func (w *writer) entries(level string, entries []nav.Entry) error {
	inList := false
	for _, e := range entries {
		switch {
		case e.Group.Value != "" && w.any(e.Pages, false):
			w.heading(level, e.Group.Value, e.Description)
			if err := w.entries(level+"#", e.Pages); err != nil {
				return err
			}
			inList = false
		case w.shows(e):
			if !inList {
				w.b.WriteString("\n")
				inList = true
			}
			if err := w.guide(e); err != nil {
				return err
			}
		}
	}
	return nil
}

// fromList is a file of the repository as a link in File has it.
func fromList(file string) string {
	link, err := filepath.Rel(filepath.Dir(File), file)
	if err != nil || strings.Contains(file, "://") {
		return file
	}
	return filepath.ToSlash(link)
}

// any reports whether the entries have a guide for the list, or with generated
// a page that a program makes.
func (w *writer) any(entries []nav.Entry, generated bool) bool {
	return slices.ContainsFunc(entries, func(e nav.Entry) bool {
		return w.shows(e) || generated && e.Generated.Value != "" || w.any(e.Pages, generated)
	})
}

// shows reports whether the list has the entry: a guide with a place in the
// menu, that exists if it is only planned, and whose text hasn't moved.
func (w *writer) shows(e nav.Entry) bool {
	if e.Source.Value == "" || e.Hidden {
		return false
	}
	b, err := fs.ReadFile(w.files, e.Source.Value)
	if err != nil {
		return !e.Planned // guide reports one that should be there
	}
	_, _, moved := markdown.Moved(b)
	return !moved
}

func (w *writer) guide(e nav.Entry) error {
	title, description := e.Menu, content.Plain(e.Description)
	if title == "" || description == "" {
		b, err := fs.ReadFile(w.files, e.Source.Value)
		if err != nil {
			return err
		}
		doc, err := markdown.Parse(b)
		if err != nil {
			return fmt.Errorf("%s: %w", e.Source.Value, err)
		}
		title, description = cmp.Or(title, doc.Title), cmp.Or(description, doc.Description)
	}
	fmt.Fprintf(&w.b, "- [%s](%s)", content.Escape(title), fromList(e.Source.Value))
	if description != "" {
		w.b.WriteString(": " + content.Escape(description))
	}
	w.b.WriteString("\n")
	return nil
}
