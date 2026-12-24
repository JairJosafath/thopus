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
	w := &writer{files: files}
	w.b.WriteString(head)
	for _, tab := range tabs {
		w.heading("##", tab, "")
		for _, s := range of[tab] {
			level := "###"
			if s.Title != tab {
				w.heading(level, s.Title, "")
				level += "#"
			}
			if s.Description != "" {
				w.b.WriteString("\n" + content.Linked(s.Description, fromList) + "\n")
			}
			if err := w.entries(level, s.Pages); err != nil {
				return "", err
			}
		}
	}
	return w.b.String(), nil
}

type writer struct {
	b     strings.Builder
	files fs.FS
}

func (w *writer) heading(level, title, description string) {
	fmt.Fprintf(&w.b, "\n%s %s\n", level, content.Escape(title))
	if description != "" {
		w.b.WriteString("\n" + content.Linked(description, fromList) + "\n")
	}
}

// entries lists the guides. The pages that a program makes are on the site
// alone, so a group of those has no heading here.
func (w *writer) entries(level string, entries []nav.Entry) error {
	inList := false
	for _, e := range entries {
		switch {
		case e.Group.Value != "" && hasGuide(e.Pages):
			w.heading(level, e.Group.Value, e.Description)
			if err := w.entries(level+"#", e.Pages); err != nil {
				return err
			}
			inList = false
		case e.Source.Value != "":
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

func hasGuide(entries []nav.Entry) bool {
	for _, e := range entries {
		if e.Source.Value != "" || hasGuide(e.Pages) {
			return true
		}
	}
	return false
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
