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

// Package logos puts a product's logo before its name in the pages of the site.
//
// It works on the HTML that Hugo made, so the guides, their Markdown twins and
// the search index stay as they are written. docs/dev/drawings.md says where a
// name gets its logo and where not.
package logos

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Logo is one of static/logos/logos.yaml, which says what each field is.
type Logo struct {
	ID      string   `yaml:"id"`
	Names   []string `yaml:"names"`
	Text    *bool    `yaml:"text"`
	File    string   `yaml:"file"`
	Dark    string   `yaml:"dark"`
	Tile    bool     `yaml:"tile"`
	From    string   `yaml:"from"`
	License string   `yaml:"license"`
	Owner   string   `yaml:"owner"`
}

// Set finds the names of the logos in a text.
type Set struct {
	Logos  []Logo
	byName map[string]Logo
	names  *regexp.Regexp
}

// Read reads the logos of the folder dir.
func Read(dir string) (*Set, error) {
	data, err := os.ReadFile(filepath.Join(dir, "logos.yaml")) //nolint:gosec // this module's own file
	if err != nil {
		return nil, err
	}
	s := &Set{byName: map[string]Logo{}}
	if err := yaml.Unmarshal(data, &s.Logos); err != nil {
		return nil, fmt.Errorf("logos.yaml: %w", err)
	}
	var names []string
	for _, l := range s.Logos {
		if l.Text != nil && !*l.Text {
			continue
		}
		for _, name := range l.Names {
			if _, twice := s.byName[name]; twice {
				return nil, fmt.Errorf("logos.yaml: two logos have the name %q", name)
			}
			s.byName[name] = l
			names = append(names, name)
		}
	}
	// The longest first: GitHub Actions is not GitHub.
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	for i, name := range names {
		names[i] = strings.ReplaceAll(regexp.QuoteMeta(name), " ", `\s+`)
	}
	// Whole words, and no part of an address, a path or a package. The drawing
	// kit has the same rule, in browser/draw/art.js.
	s.names, err = regexp.Compile(`(?:^|[^\w./@-])(` + strings.Join(names, "|") + `)(?:$|\.$|\.\W|[^\w./@-])`)
	return s, err
}

// Site marks every page under dir, whose address is base.
func (s *Set) Site(dir, base string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return fs.WalkDir(root.FS(), ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(file) != ".html" {
			return err
		}
		page, err := root.ReadFile(file)
		if err != nil {
			return err
		}
		return root.WriteFile(file, s.Page(page, base), 0o600)
	})
}

var (
	// A name in these is code, an address, or what a control is called.
	skipped = []atom.Atom{atom.Head, atom.Script, atom.Style, atom.Template, atom.Pre, atom.Code, atom.Kbd, atom.Samp,
		atom.Svg, atom.Button, atom.Select, atom.Textarea, atom.Footer}
	// And these are the bar at the top, and lists of the page's own headings.
	skippedClasses = []string{"hextra-nav-container", "hextra-toc", "hextra-page-context-menu", "hextra-search",
		"page-contents", "crumbs", "mermaid"}
	// Within one of these a name has its logo once.
	blocks = []atom.Atom{atom.P, atom.Li, atom.Td, atom.Th, atom.Dt, atom.Dd, atom.Div, atom.Summary, atom.Figcaption,
		atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Section, atom.Blockquote}
)

// Page marks the names of a page whose site has the address base. Every other
// byte stays as it is.
func (s *Set) Page(page []byte, base string) []byte {
	var out bytes.Buffer
	z := html.NewTokenizer(bytes.NewReader(page))
	var skip string // the element that is left out
	depth := 0      // how many of its name are open
	seen := map[string]bool{}
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return out.Bytes()
		}
		raw := bytes.Clone(z.Raw())
		switch kind {
		case html.StartTagToken, html.EndTagToken:
			t := z.Token()
			switch {
			case skip != "" && t.Data == skip && kind == html.StartTagToken:
				depth++
			case skip != "" && t.Data == skip:
				if depth--; depth == 0 {
					skip = ""
				}
			case skip == "" && kind == html.StartTagToken && leaveOut(t):
				skip, depth = t.Data, 1
			case slices.Contains(blocks, t.DataAtom):
				clear(seen)
			}
		case html.TextToken:
			if skip == "" {
				raw = s.text(raw, base, seen)
			}
		}
		out.Write(raw)
	}
}

func leaveOut(t html.Token) bool {
	if slices.Contains(skipped, t.DataAtom) {
		return true
	}
	for _, a := range t.Attr {
		if a.Key == "class" {
			return slices.ContainsFunc(strings.Fields(a.Val), func(class string) bool { return slices.Contains(skippedClasses, class) })
		}
	}
	return false
}

func (s *Set) text(raw []byte, base string, seen map[string]bool) []byte {
	var out bytes.Buffer
	done, from := 0, 0
	for {
		m := s.names.FindSubmatchIndex(raw[from:])
		if m == nil {
			break
		}
		start, end := from+m[2], from+m[3]
		from = end - 1 // what follows a name may stand before the next one
		logo := s.byName[strings.Join(strings.Fields(string(raw[start:end])), " ")]
		if seen[logo.ID] {
			continue
		}
		seen[logo.ID] = true
		// The logo stays on the line of the name's first word.
		first := end
		if i := bytes.IndexAny(raw[start:end], " \t\r\n"); i >= 0 {
			first = start + i
		}
		out.Write(raw[done:start])
		out.WriteString(`<span class="logo-name">` + image(logo, base))
		out.Write(raw[start:first])
		out.WriteString(`</span>`)
		done = first
	}
	if done == 0 {
		return raw
	}
	out.Write(raw[done:])
	// One element, as it was one text: a menu's entry lays out each of its parts.
	return slices.Concat([]byte("<span>"), out.Bytes(), []byte("</span>"))
}

// image is the logo without an alt text, because its name follows.
func image(l Logo, base string) string {
	one := func(file, class string) string {
		return `<img class="` + strings.TrimSpace("logo "+class) + `" src="` + html.EscapeString(base+"logos/"+file) + `" alt="" width="16" height="16">`
	}
	switch {
	case l.Dark != "":
		return one(l.File, "only-light") + one(l.Dark, "only-dark")
	case l.Tile:
		return one(l.File, "logo-tile")
	}
	return one(l.File, "")
}
