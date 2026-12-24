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

// Package logos knows the products that the docs name: the logo of the one a
// card is about, and how each name is written. The text of a page has no logos;
// docs/dev/drawings.md says why.
package logos

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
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
	ID      string            `yaml:"id"`
	Names   []string          `yaml:"names"`
	Text    *bool             `yaml:"text"`
	File    string            `yaml:"file"`
	Dark    string            `yaml:"dark"`
	Tile    bool              `yaml:"tile"`
	From    string            `yaml:"from"`
	License string            `yaml:"license"`
	Owner   string            `yaml:"owner"`
	Beside  map[string]string `yaml:"beside"`
	Card    Guides            `yaml:"card"`
	Also    []string          `yaml:"also"`    // guides whose cards have it besides
	Without string            `yaml:"without"` // why there is no logo; then only names is set
}

// Set finds the names of the logos in a text.
type Set struct {
	Logos  []Logo
	byName map[string]Logo
	names  *regexp.Regexp // the names, in any capitals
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
	// Whole words, and no part of an address, a path or a package, as in the
	// drawing kit (browser/draw/art.js). The longest first: GitHub Actions is
	// not GitHub.
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	for i, name := range names {
		names[i] = strings.ReplaceAll(regexp.QuoteMeta(name), " ", `\s+`)
	}
	s.names, err = regexp.Compile(`(?i)(?:^|[^\w./@-])(` + strings.Join(names, "|") + `)(?:$|\.$|\.\W|[^\w./@-])`)
	return s, err
}

// Guides are the guides that are about one product, the preferred one first:
// logos.yaml writes one, or a list.
type Guides []string

// UnmarshalYAML reads a guide or a list of them.
func (g *Guides) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*g = Guides{n.Value}
		return nil
	}
	return n.Decode((*[]string)(g))
}

// Cards are the logos for the card of the guide source, in the order of
// logos.yaml. A logo stands on one card of a list of pages: that of the first of
// its guides that listed says is there. So a guide that two products share has
// both logos, and a version with a guide for each has one on each.
func (s *Set) Cards(source string, listed func(string) bool) []Logo {
	var found []Logo
	for _, l := range s.Logos {
		i := slices.IndexFunc(l.Card, listed)
		if i >= 0 && l.Card[i] == source || listed(source) && slices.Contains(l.Also, source) {
			found = append(found, l)
		}
	}
	return found
}

// Wrong is a name that is not written as its owner writes it, such as Github.
type Wrong struct {
	Name, Right string
	Pages       []string // the files of the pages that have it
}

// Misspelt reads the pages under dir, and sorts what it finds by name.
func (s *Set) Misspelt(dir string) ([]Wrong, error) {
	found := map[string]*Wrong{}
	files := os.DirFS(dir)
	err := fs.WalkDir(files, ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(file) != ".html" {
			return err
		}
		page, err := fs.ReadFile(files, file)
		if err != nil {
			return err
		}
		for name, right := range s.wrong(page) {
			if found[name] == nil {
				found[name] = &Wrong{Name: name, Right: right}
			}
			found[name].Pages = append(found[name].Pages, file)
		}
		return nil
	})
	all := make([]Wrong, 0, len(found))
	for _, name := range slices.Sorted(maps.Keys(found)) {
		all = append(all, *found[name])
	}
	return all, err
}

var (
	// A name in these is code, an address, or what a control is called.
	skipped = []atom.Atom{atom.Head, atom.Script, atom.Style, atom.Template, atom.Pre, atom.Code, atom.Kbd, atom.Samp,
		atom.Svg, atom.Button, atom.Select, atom.Textarea, atom.Footer}
	// And these are the bar at the top, and lists of the page's own headings.
	skippedClasses = []string{"hextra-nav-container", "hextra-toc", "hextra-page-context-menu", "hextra-search",
		"page-contents", "crumbs", "mermaid"}
)

// wrong is each misspelt name in the text of a page, and how it is written.
func (s *Set) wrong(page []byte) map[string]string {
	wrong := map[string]string{}
	z := html.NewTokenizer(bytes.NewReader(page))
	var skip string // the element that is left out
	depth := 0      // how many of its name are open
	for {
		switch kind := z.Next(); kind {
		case html.ErrorToken:
			return wrong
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
			}
		case html.TextToken:
			if skip == "" {
				s.read(z.Raw(), wrong)
			}
		}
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

func (s *Set) read(text []byte, wrong map[string]string) {
	for from := 0; ; {
		m := s.names.FindSubmatchIndex(text[from:])
		if m == nil {
			return
		}
		name := strings.Join(strings.Fields(string(text[from+m[2]:from+m[3]])), " ")
		from += m[3] - 1 // what follows a name may stand before the next one
		// Github is a mistake; github and GITHUB are a label's or a setting's.
		if _, right := s.byName[name]; right || name[:1] == strings.ToLower(name[:1]) || name == strings.ToUpper(name) {
			continue
		}
		for right, l := range s.byName {
			if strings.EqualFold(right, name) && l.Without == "" {
				wrong[name] = right
			}
		}
	}
}
