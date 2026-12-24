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
	"strconv"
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
	Without string            `yaml:"without"` // why there is no logo; then only names is set

	width string // of the logo when it is 1em high, "" for 1em
}

// everyMention puts the logo at each mention of a product. False puts it once
// in a paragraph, a list item, a cell or a heading: this is the one switch.
const everyMention = true

// The widest a logo gets beside a name, in em. A wider one is less high.
const widest = 1.8

// Notes is what the texts of the pages have to do with names.
type Notes struct {
	Wrong   map[string][]string // the pages that write a name so, such as Github
	Right   map[string]string   // how those are written
	Without map[string]int      // how often a product without a logo is named
}

// Set finds the names of the logos in a text.
type Set struct {
	Logos  []Logo
	byName map[string]Logo
	names  *regexp.Regexp // the names as they are written
	loose  *regexp.Regexp // the names, and those without a logo, in any capitals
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
	for i := range s.Logos {
		l := &s.Logos[i]
		if l.Text != nil && !*l.Text {
			continue
		}
		if l.Without == "" {
			if l.width, err = width(filepath.Join(dir, l.File)); err != nil {
				return nil, err
			}
		}
		for _, name := range l.Names {
			if _, twice := s.byName[name]; twice {
				return nil, fmt.Errorf("logos.yaml: two logos have the name %q", name)
			}
			s.byName[name] = *l
			names = append(names, name)
		}
	}
	if s.names, err = find(slices.DeleteFunc(slices.Clone(names), func(n string) bool { return s.byName[n].Without != "" }), ""); err != nil {
		return nil, err
	}
	s.loose, err = find(names, "(?i)")
	return s, err
}

// find is a pattern for whole words, and no part of an address, a path or a
// package. The drawing kit has the same rule, in browser/draw/art.js.
func find(names []string, flags string) (*regexp.Regexp, error) {
	// The longest first: GitHub Actions is not GitHub.
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	for i, name := range names {
		names[i] = strings.ReplaceAll(regexp.QuoteMeta(name), " ", `\s+`)
	}
	return regexp.Compile(flags + `(?:^|[^\w./@-])(` + strings.Join(names, "|") + `)(?:$|\.$|\.\W|[^\w./@-])`)
}

var (
	viewBox = regexp.MustCompile(`<svg\b[^>]*\sviewBox="[-\d.]+[\s,]+[-\d.]+[\s,]+([\d.]+)[\s,]+([\d.]+)"`)
	sizes   = regexp.MustCompile(`<svg\b[^>]*\swidth="([\d.]+)[^>]*\sheight="([\d.]+)`)
)

// width is that of a logo that is 1em high, in em.
func width(file string) (string, error) {
	data, err := os.ReadFile(file) //nolint:gosec // a logo of the list
	if err != nil {
		return "", err
	}
	m := viewBox.FindSubmatch(data)
	if m == nil {
		m = sizes.FindSubmatch(data)
	}
	if m == nil {
		return "", nil
	}
	w, _ := strconv.ParseFloat(string(m[1]), 64)
	h, _ := strconv.ParseFloat(string(m[2]), 64)
	if h == 0 || w/h > 0.95 && w/h < 1.05 {
		return "", nil
	}
	return strconv.FormatFloat(min(w/h, widest), 'f', 2, 64) + "em", nil
}

// Site marks every page under dir, whose address is base.
func (s *Set) Site(dir, base string) (Notes, error) {
	notes := Notes{Wrong: map[string][]string{}, Right: map[string]string{}, Without: map[string]int{}}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return notes, err
	}
	defer func() { _ = root.Close() }()
	return notes, fs.WalkDir(root.FS(), ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(file) != ".html" {
			return err
		}
		page, err := root.ReadFile(file)
		if err != nil {
			return err
		}
		return root.WriteFile(file, s.Page(page, base, func(text []byte) { s.note(text, file, notes) }), 0o600)
	})
}

// note reads a text for names that are written wrongly, or have no logo.
func (s *Set) note(text []byte, file string, notes Notes) {
	for from := 0; ; {
		m := s.loose.FindSubmatchIndex(text[from:])
		if m == nil {
			return
		}
		start, end := from+m[2], from+m[3]
		from = end - 1
		name := strings.Join(strings.Fields(string(text[start:end])), " ")
		if l, ok := s.byName[name]; ok {
			if l.Without != "" {
				notes.Without[name]++
			}
			continue
		}
		// Github is a mistake; github and GITHUB are a label's or a setting's.
		if name[:1] == strings.ToLower(name[:1]) || name == strings.ToUpper(name) {
			continue
		}
		for right, l := range s.byName {
			if strings.EqualFold(right, name) && l.Without == "" {
				notes.Right[name] = right
				if !slices.Contains(notes.Wrong[name], file) {
					notes.Wrong[name] = append(notes.Wrong[name], file)
				}
			}
		}
	}
}

var (
	// A name in these is code, an address, or what a control is called.
	skipped = []atom.Atom{atom.Head, atom.Script, atom.Style, atom.Template, atom.Pre, atom.Code, atom.Kbd, atom.Samp,
		atom.Svg, atom.Button, atom.Select, atom.Textarea, atom.Footer}
	// And these are the bar at the top, and lists of the page's own headings.
	skippedClasses = []string{"hextra-nav-container", "hextra-toc", "hextra-page-context-menu", "hextra-search",
		"page-contents", "crumbs", "mermaid"}
	// Within one of these a name has its logo once, unless everyMention is set.
	blocks = []atom.Atom{atom.P, atom.Li, atom.Td, atom.Th, atom.Dt, atom.Dd, atom.Div, atom.Summary, atom.Figcaption,
		atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Section, atom.Blockquote}
)

// Page marks the names of a page whose site has the address base. Every other
// byte stays as it is. It gives each text to note, which may be nil.
func (s *Set) Page(page []byte, base string, note func([]byte)) []byte {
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
				if note != nil {
					note(raw)
				}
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
		if with := logo.Beside[string(raw[start:end])]; with != "" && !bytes.Contains(raw, []byte(with)) || !everyMention && seen[logo.ID] {
			continue
		}
		seen[logo.ID] = true
		// The logo stays on the line of the name's first word.
		first := end
		if i := bytes.IndexAny(raw[start:end], " \t\r\n"); i >= 0 {
			first = start + i
		}
		out.Write(raw[done:start])
		out.WriteString(open(logo) + image(logo, base))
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
		return `<img class="` + strings.TrimSpace("logo "+class) + `" src="` + html.EscapeString(base+"logos/"+file) + `" alt="">`
	}
	switch {
	case l.Dark != "":
		return one(l.File, "only-light") + one(l.Dark, "only-dark")
	case l.Tile:
		return one(l.File, "logo-tile")
	}
	return one(l.File, "")
}

// open is the start of the element that holds a logo and its name.
func open(l Logo) string {
	if l.width == "" {
		return `<span class="logo-name">`
	}
	return `<span class="logo-name" style="--logo:` + l.width + `">`
}
