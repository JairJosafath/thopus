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

// Package content turns one version's navigation, guides and generated pages
// into the pages of its site: what each is called, where it lives and what is
// wrong with it.
package content

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	neturl "net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/markdown"
	"github.com/JairJosafath/thopus/docs/site/internal/nav"
)

// Input is one version.
type Input struct {
	generate.Version
	Sections   []nav.Section
	Generators []generate.Generator
	Checks     []generate.Check
	// Complete asks for everything: a guide that the navigation lists must
	// exist, one that exists must be listed unless MayBeUnlisted says
	// otherwise, and the pages must pass the Checks. A tag misses what came later, so only next is complete.
	Complete      bool
	MayBeUnlisted func(guide string) bool
}

// Page is one page of the site.
type Page struct {
	File        string // where Hugo reads it: get-started/_index.md
	URL         string // its address in the version: get-started/
	Source      string // the file it is made from, "" for a list of pages
	Where       string // what a message calls it: a guide by its path
	Title       string
	Menu        string // its title in the menu
	Description string
	Type        string // one of nav.Types, or ""
	Body        string // Markdown; its first line is the title's, and empty, so that lines count as in the guide
	Listed      string // the line of the navigation that has it
	Described   bool   // that line has a description
	Section     string // the slug of its section
	Tab         string // the tab of the bar that has its section
	Weight      int    // its place among its siblings
	Children    []*Page
	Guide       bool     // of a file that somebody writes, and no generated page or list
	Search      []string // what finds it, besides its title
	Folded      []string // see generate.Page
	Hidden      bool     // it has no place in the menu
	Limit       int      // the most words it may have, 0 for those of its type
	Named       string   // a guide's path in the navigation, which a release from before it moved has elsewhere: in Source
}

// Moved is a guide that is a pointer: its old address leads to another page.
type Moved struct {
	URL    string // the old address in the version: guides/crew/
	Source string // the pointer
	Title  string
	To     *Page  // nil is the first page of the version
	Anchor string // the heading of To, or ""
}

// Target is what a link to the pointer should name.
func (m Moved) Target() string {
	if m.Anchor != "" {
		return m.To.Source + "#" + m.Anchor
	}
	return m.To.Source
}

// Key is what a link to the page is made of, for a page that has no file of
// the repository to name it by.
func (p *Page) Key() string { return "@" + strings.TrimSuffix(p.URL, "/") }

// Problem is something a reader would trip over.
type Problem struct {
	Where, What string
	// Warning is one that the check prints and lets pass, unless site.yaml is
	// strict: a page that is long, or has little to look at.
	Warning bool
}

func (p Problem) String() string { return p.Where + ": " + p.What }

// Set is the pages of one version.
type Set struct {
	Sections []*Page
	All      []*Page                    // the same, flat
	Links    map[string]*Page           // the page that a link to a file of the repository leads to
	Images   map[string]bool            // the images the pages show
	Anchors  map[string]map[string]bool // the headings of files that pages link to on GitHub
	Problems []Problem
	Moved    []Moved // the old addresses, each with the page it leads to

	in    Input
	byURL map[string]*Page
	files map[string]*Page

	pointers []pointer
	was      []was
}

// pointer is a Moved whose page isn't looked up yet.
type pointer struct {
	Moved
	where, to string
	was       []string // the addresses of its entry
	rest      []byte   // the guide below the marker
	above     int      // the lines above that
}

// was is an address that a page had before.
type was struct {
	where, url, title string
	page              *Page
	section           string // where it leads without a page: this address, or the first page when nothing is there
}

// Collect reads the version. What is wrong with the documents is in the
// set's problems; an error is a failure to read them.
func Collect(in Input) (*Set, error) {
	s := &Set{
		Links: map[string]*Page{}, Images: map[string]bool{}, Anchors: map[string]map[string]bool{},
		in: in, byURL: map[string]*Page{}, files: map[string]*Page{},
	}
	for _, sec := range in.Sections {
		s.in.Guides = append(s.in.Guides, s.guides(sec.Slug, sec.Pages)...)
	}
	generated := map[string]bool{}
	for _, sec := range in.Sections {
		first := len(s.All)
		children, err := s.collect(sec, sec.Slug, sec.Pages, generated)
		if err != nil {
			return nil, err
		}
		if p := s.list(sec.File, sec.Slug, sec.Slug, sec.Title, sec.Description, children); p != nil {
			s.before(sec.File, p, sec.Was)
			// The tab leads to its first section, which leads on to the others.
			if i := slices.IndexFunc(s.Sections, func(o *Page) bool { return o.Tab == sec.Tab }); i >= 0 {
				var b strings.Builder
				fmt.Fprintf(&b, "\n## %s\n", Escape(sec.Title))
				s.about(&b, sec.Description)
				writeList(&b, "###", children)
				s.Sections[i].Body += b.String()
			}
			p.Weight = len(s.Sections) + 1
			s.Sections = append(s.Sections, p)
		} else if len(children) == 0 {
			s.empty(sec.File, sec.Title, "", sec.Slug, sec.Was)
		}
		for _, p := range s.All[first:] {
			p.Section, p.Tab = sec.Slug, sec.Tab
		}
	}
	s.redirect()
	if in.Complete {
		for _, g := range in.Generators {
			if !generated[g.Name()] {
				s.problem(nav.Dir, "no file lists the generated pages %q", g.Name())
			}
		}
		if err := s.findUnlisted(); err != nil {
			return nil, err
		}
		if err := s.check(); err != nil {
			return nil, err
		}
	}
	s.readAnchors()
	return s, nil
}

func (s *Set) guides(section string, entries []nav.Entry) []generate.Guide {
	var all []generate.Guide
	for _, e := range entries {
		if e.Source.Value != "" {
			all = append(all, generate.Guide{File: s.source(e), Section: section})
		}
		all = append(all, s.guides(section, e.Pages)...)
	}
	return all
}

// source is the file of a guide in this version. A release from before the guide
// moved, with main's navigation, has it where it was.
func (s *Set) source(e nav.Entry) string {
	if e.Before == "" || s.in.Complete || s.exists(e.Source.Value) || !s.exists(e.Before) {
		return e.Source.Value
	}
	return e.Before
}

func (s *Set) exists(file string) bool {
	_, err := fs.Stat(s.in.Files, file)
	return err == nil
}

// leftBehind reads what stands where a guide was: a pointer, for who comes from
// a release or a link on GitHub. It has no address on the site, since the guide
// kept its own.
func (s *Set) leftBehind(where string, e nav.Entry) error {
	b, err := fs.ReadFile(s.in.Files, e.Before)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !s.point(where, e.Before, "", nil, b) {
		s.problem(e.Before+":1", "%s has moved to %s: make this a pointer to it, or delete it", e.Before, e.Source.Value)
	}
	return nil
}

// point notes the guide b as a pointer, and reports whether it is one.
func (s *Set) point(where, source, url string, was []string, b []byte) bool {
	to, rest, ok := markdown.Moved(b)
	if ok {
		doc, _ := markdown.Parse(rest) // wrong reports one without a title
		s.pointers = append(s.pointers, pointer{
			Moved: Moved{URL: url, Source: source, Title: doc.Title}, where: where, to: to, was: was,
			rest: rest, above: bytes.Count(b, []byte("\n")) - bytes.Count(rest, []byte("\n")),
		})
	}
	return ok
}

func (s *Set) problem(where, format string, args ...any) {
	s.Problems = append(s.Problems, Problem{Where: where, What: fmt.Sprintf(format, args...)})
}

// before notes the addresses that a page had.
func (s *Set) before(where string, p *Page, addresses []string) {
	for _, a := range addresses {
		s.was = append(s.was, was{where: where, url: strings.Trim(a, "/") + "/", title: p.Title, page: p})
	}
}

// empty notes the addresses of what has no page in this version. A release
// without a navigation of its own has main's, and lacks the newer guides; the
// addresses that a reader of it knows lead to the section, or to the first page.
// own is the address of a section or a group, which such a release may have had.
func (s *Set) empty(where, title, section, own string, addresses []string) {
	if own != "" && !s.in.Complete {
		addresses = append([]string{own}, addresses...)
	}
	for _, a := range addresses {
		s.was = append(s.was, was{where: where, url: strings.Trim(a, "/") + "/", title: title, section: section + "/"})
	}
}

// redirect leads every old address to its page, once all pages are known. A
// link to a pointer leads to the page too, and is a problem.
func (s *Set) redirect() {
	taken := map[string]string{}
	add := func(where string, m Moved) {
		// Hugo makes no page of it, so nothing else says that it is wrong.
		if a := strings.TrimSuffix(m.URL, "/"); a == "." || !fs.ValidPath(a) || strings.ContainsAny(a, `\?#%`) {
			s.problem(where, "%q is no old address: write it as guides/connect", a)
			return
		}
		if p := s.byURL[m.URL]; p != nil {
			s.problem(where, "/%s is the address of %s, so nothing can lead on from it", m.URL, p.Where)
			return
		}
		if other := taken[m.URL]; other != "" {
			s.problem(where, "%s has the old address /%s too", other, m.URL)
			return
		}
		taken[m.URL] = where
		s.Moved = append(s.Moved, m)
	}
	moved := map[string]Moved{} // in Links at the end: no pointer leads to another
	for _, p := range s.pointers {
		file, anchor, _ := strings.Cut(p.to, "#")
		p.To, p.Anchor = s.Links[file], anchor
		if what := s.wrong(p, file); what != "" {
			s.problem(p.Source+":1", "%s", what)
			continue
		}
		moved[p.Source] = p.Moved
		if p.URL != "" { // see leftBehind
			add(p.where, p.Moved)
		}
		for _, a := range p.was {
			add(p.where, Moved{URL: strings.Trim(a, "/") + "/", Title: p.Title, To: p.To, Anchor: p.Anchor})
		}
	}
	for file, m := range moved {
		s.Links[file] = m.To
	}
	for _, w := range s.was {
		if w.page == nil {
			w.page = s.byURL[w.section]
		}
		add(w.where, Moved{URL: w.url, Title: w.title, To: w.page})
	}
	old := func(source, where, body string, above int) {
		for _, link := range markdown.Links([]byte(body)) {
			file, _, _ := strings.Cut(link.Dest, "#")
			if m, ok := moved[Resolve(source, file)]; ok && file != "" {
				s.problem(fmt.Sprintf("%s:%d", where, link.Line+above), "%s has moved: link to %s", m.Source, m.Target())
			}
		}
	}
	for _, p := range s.All {
		// A generated page's text is its program's, as the comments of the
		// chart's values are: nobody can change its link here, and the site
		// leads it on (layouts/_partials/resolve.html).
		if p.Guide {
			old(p.Source, p.Where, p.Body, 0)
		}
	}
	for _, p := range s.pointers {
		if _, ok := moved[p.Source]; ok {
			old(p.Source, p.Source, string(p.rest), p.above)
			s.checkPointer(p, moved)
		}
	}
}

// checkPointer looks at what a reader on GitHub sees of a pointer. Of any other
// guide Hugo does it (layouts/_partials/resolve.html), and that has no page of
// this one.
func (s *Set) checkPointer(p pointer, moved map[string]Moved) {
	doc, _ := markdown.Parse(p.rest) // wrong has read it
	for i := range doc.RawHTML {
		doc.RawHTML[i].Line += p.above
	}
	s.rawHTML(p.Source, doc.RawHTML)
	for _, link := range markdown.Links(p.rest) {
		where := fmt.Sprintf("%s:%d", p.Source, link.Line+p.above)
		u, err := neturl.Parse(link.Dest)
		if err != nil {
			s.problem(where, "bad link: %s is no address", link.Dest)
			continue
		}
		if u.Scheme != "" || u.Host != "" {
			continue
		}
		if u.Path == "" {
			if !markdown.Anchors(p.rest)[u.Fragment] {
				s.problem(where, "bad anchor: this page has no heading #%s", u.Fragment)
			}
			continue
		}
		file := Resolve(p.Source, u.Path)
		page := s.Links[file]
		if _, err := fs.Stat(s.in.Files, file); err != nil && page == nil {
			s.problem(where, "dead link: %s is not in the repository", file)
			continue
		}
		if _, ok := moved[file]; ok || u.Fragment == "" || u.RawQuery != "" || (page == nil && path.Ext(file) != ".md") {
			continue
		}
		switch b, err := fs.ReadFile(s.in.Files, file); {
		case page != nil && !page.Guide: // its headings have ids of their own
			if !strings.Contains(page.Body, "{#"+u.Fragment+"}") && !markdown.Anchors([]byte(page.Body))[u.Fragment] {
				s.problem(where, "bad anchor: %s has no heading #%s", file, u.Fragment)
			}
		case err != nil || markdown.Anchors(b)[u.Fragment]:
		case page != nil:
			s.problem(where, "gone heading: %s has no #%s any more: link to the one that has its text", file, u.Fragment)
		default:
			s.problem(where, "bad anchor: %s has no heading #%s", file, u.Fragment)
		}
	}
}

// wrong says why a pointer leads nowhere, for a reader of the site or of
// GitHub.
func (s *Set) wrong(p pointer, file string) string {
	if p.To == nil {
		if slices.ContainsFunc(s.pointers, func(o pointer) bool { return o.Source == file }) {
			return fmt.Sprintf("moved to %s, which has moved itself: name the page that has the text now", file)
		}
		return fmt.Sprintf("moved to %s, which is no page of the site; name it from the repository's root", file)
	}
	// Those of a generated page are its program's. The built page shows them.
	if p.Anchor != "" && p.To.Guide {
		if b, err := fs.ReadFile(s.in.Files, file); err != nil || !markdown.Anchors(b)[p.Anchor] {
			return fmt.Sprintf("moved to %s, which has no heading #%s", file, p.Anchor)
		}
	}
	doc, err := markdown.Parse(p.rest)
	if err != nil {
		return "a pointer has its title (# ...) below the marker, for a reader on GitHub"
	}
	if !slices.ContainsFunc(doc.Links, func(link string) bool {
		to, _, _ := strings.Cut(link, "#")
		return Resolve(p.Source, to) == file
	}) {
		return fmt.Sprintf("a pointer has a link to %s, for a reader on GitHub", file)
	}
	return ""
}

// Has reports whether the address is that of a page, or leads on to one.
func (s *Set) Has(url string) bool {
	return s.byURL[url] != nil || slices.ContainsFunc(s.Moved, func(m Moved) bool { return m.URL == url })
}

// To is where a link to the file leads when that is a pointer.
func (s *Set) To(file string) (Moved, bool) {
	i := slices.IndexFunc(s.Moved, func(m Moved) bool { return m.Source == file && file != "" })
	if i < 0 {
		return Moved{}, false
	}
	return s.Moved[i], true
}

func (s *Set) check() error {
	for _, prepare := range s.in.Checks {
		check, err := prepare(s.in.Version)
		if err != nil {
			return err
		}
		for _, p := range s.All {
			for _, f := range check(p.Body) {
				s.problem(fmt.Sprintf("%s:%d", p.Where, f.Line), "%s", f.What)
			}
		}
	}
	return nil
}

func (s *Set) collect(sec nav.Section, dir string, entries []nav.Entry, generated map[string]bool) ([]*Page, error) {
	var pages []*Page
	add := func(p *Page) {
		if p != nil {
			p.Weight = len(pages) + 1
			pages = append(pages, p)
		}
	}
	for _, e := range entries {
		switch {
		case e.Group.Value != "":
			children, err := s.collect(sec, dir+"/"+e.Slug, e.Pages, generated)
			if err != nil {
				return nil, err
			}
			where := fmt.Sprintf("%s:%d", sec.File, e.Group.Line)
			p := s.list(where, dir+"/"+e.Slug, address(sec, e, e.Slug), e.Group.Value, e.Description, children)
			if p != nil {
				s.before(where, p, e.Was)
			} else if len(children) == 0 {
				s.empty(where, e.Group.Value, sec.Slug, address(sec, e, e.Slug), e.Was)
			}
			add(p)
		case e.Generated.Value != "":
			generated[e.Generated.Value] = true
			more, err := s.generate(sec, dir, e)
			if err != nil {
				return nil, err
			}
			for _, p := range more {
				add(p)
			}
		default:
			p, err := s.readGuide(sec, dir, e)
			if err != nil {
				return nil, err
			}
			if p == nil || !p.Hidden {
				add(p)
			}
		}
	}
	return pages, nil
}

func address(sec nav.Section, e nav.Entry, slug string) string {
	return strings.Trim(cmp.Or(e.URL, sec.Slug+"/"+slug), "/")
}

func (s *Set) readGuide(sec nav.Section, dir string, e nav.Entry) (*Page, error) {
	source := s.source(e)
	where := fmt.Sprintf("%s:%d", sec.File, e.Source.Line)
	if e.Before != "" && e.Before != source {
		if err := s.leftBehind(where, e); err != nil {
			return nil, err
		}
	}
	b, err := fs.ReadFile(s.in.Files, source)
	if errors.Is(err, fs.ErrNotExist) {
		if s.in.Complete && !e.Planned {
			s.problem(where, "%s does not exist; planned: true leaves it out until it does", source)
		}
		s.empty(where, cmp.Or(e.Menu, source), sec.Slug, "", e.Was)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	url := address(sec, e, e.Slug) + "/"
	if s.point(where, source, url, e.Was, b) {
		return nil, nil
	}
	doc, err := markdown.Parse(b)
	if err != nil {
		s.problem(source+":1", "%v", err)
		return nil, nil
	}
	s.rawHTML(source, doc.RawHTML)
	in := file(dir, e.Slug)
	if e.Hidden { // in no section, so that no list of one has it
		in = file("", sec.Slug+"/"+e.Slug)
	}
	p := s.add(where, &Page{
		File: in, URL: url, Source: source, Where: source,
		Title: doc.Title, Menu: cmp.Or(e.Menu, doc.Title), Description: cmp.Or(Plain(e.Description), doc.Description), Type: e.Type,
		Described: e.Description != "", Body: "\n" + doc.Body, Guide: true, Search: e.Search,
		Hidden: e.Hidden, Limit: e.Limit, Named: e.Source.Value,
	}, doc, source)
	if p != nil {
		s.Links[p.Named] = p // the navigation's texts link to it by this name
		s.before(where, p, e.Was)
	}
	return p, nil
}

// file is where Hugo reads a page. The prefix keeps a guide called index.md
// from being the page of its whole folder, and the dots go because Hugo takes
// what follows one for a language.
func file(dir, slug string) string {
	return strings.TrimPrefix(dir+"/", "/") + "page-" + strings.NewReplacer("/", "-", ".", "-").Replace(slug) + ".md"
}

func (s *Set) rawHTML(where string, found []markdown.HTML) {
	for _, h := range found {
		s.problem(fmt.Sprintf("%s:%d", where, h.Line),
			"raw HTML, which the site leaves out: %s: write it in Markdown, or a placeholder in backticks", h.Text)
	}
}

func (s *Set) generate(sec nav.Section, dir string, e nav.Entry) ([]*Page, error) {
	where := fmt.Sprintf("%s:%d", sec.File, e.Generated.Line)
	var g generate.Generator
	for _, candidate := range s.in.Generators {
		if candidate.Name() == e.Generated.Value {
			g = candidate
		}
	}
	if g == nil {
		s.problem(where, "no generator is called %q", e.Generated.Value)
		return nil, nil
	}
	made, err := g.Pages(s.in.Version)
	if err != nil {
		s.problem(where, "generated pages %q: %v", g.Name(), err)
		return nil, nil
	}
	var pages []*Page
	for _, m := range made {
		name := fmt.Sprintf("generated %s/%s", g.Name(), m.Slug)
		doc, err := markdown.Parse([]byte("# \n" + m.Body))
		if err != nil {
			return nil, err
		}
		for i := range doc.RawHTML {
			doc.RawHTML[i].Line-- // the title's line is not the generator's
		}
		s.rawHTML(name, doc.RawHTML)
		p := s.add(where, &Page{
			File: file(dir, m.Slug), URL: address(sec, nav.Entry{}, m.Slug) + "/",
			Source: m.Source, Where: name, Title: m.Title, Menu: cmp.Or(m.Menu, m.Title),
			Description: cmp.Or(m.Description, doc.Description), Type: cmp.Or(e.Type, "reference"), Body: m.Body,
			Search: e.Search, Folded: m.Folded,
		}, doc, m.StandsFor...)
		if p != nil {
			pages = append(pages, p)
		}
	}
	return pages, nil
}

// list is the page of a section or a group: its pages, each with its
// description. It is nil without any, so no empty heading is published.
func (s *Set) list(where, dir, url, title, description string, children []*Page) *Page {
	if len(children) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("\n")
	s.about(&b, description)
	writeList(&b, "##", children)
	return s.add(where, &Page{
		File: dir + "/_index.md", URL: url + "/", Where: where, Title: title, Menu: title,
		Description: cmp.Or(Plain(description), titles(children)), Body: b.String(), Children: children,
	}, markdown.Doc{})
}

// about writes the description of a section or a group. A link to a guide that
// is planned, or that a tag lacks when the navigation is main's, is its name
// alone.
func (s *Set) about(b *strings.Builder, description string) {
	if description == "" {
		return
	}
	b.WriteString("\n" + Linked(description, func(dest string) string {
		file, _, _ := strings.Cut(dest, "#")
		if _, err := fs.Stat(s.in.Files, file); err != nil && (!s.in.Complete || nav.IsPlanned(s.in.Sections, file)) && !strings.Contains(dest, "://") {
			return ""
		}
		return dest
	}) + "\n")
}

func writeList(b *strings.Builder, heading string, pages []*Page) {
	inList := false
	for _, p := range pages {
		if p.Children != nil {
			fmt.Fprintf(b, "\n%s %s\n", heading, Escape(p.Menu))
			writeList(b, heading+"#", p.Children)
			inList = false
			continue
		}
		if !inList {
			b.WriteString("\n")
			inList = true
		}
		fmt.Fprintf(b, "- [%s](/%s)", Escape(p.Menu), p.Key())
		if p.Description != "" {
			b.WriteString("\n  " + Escape(p.Description)) // the site shows it below the link
		}
		b.WriteString("\n")
	}
}

// link is a link in a description of the navigation. Its path is a guide's
// from the repository's root, as that of a source.
var link = regexp.MustCompile(`\[([^\[\]]+)\]\(([^()\s]+)\)`)

// Plain is a description without its links: for a card, which is a link
// itself, for search engines and for llms.txt.
func Plain(description string) string { return link.ReplaceAllString(description, "$1") }

// Linked is a description as Markdown. A link leads to what to returns for it;
// for none, its text is left.
func Linked(description string, to func(dest string) string) string {
	var b strings.Builder
	done := 0
	for _, m := range link.FindAllStringSubmatchIndex(description, -1) {
		b.WriteString(Escape(description[done:m[0]]))
		text, dest := Escape(description[m[2]:m[3]]), to(description[m[4]:m[5]])
		if dest != "" {
			text = "[" + text + "](" + dest + ")"
		}
		b.WriteString(text)
		done = m[1]
	}
	return b.String() + Escape(description[done:])
}

// Escape makes Markdown of plain text, such as a title or a description.
func Escape(s string) string { return escape.Replace(s) }

var escape = strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "<", "\\<", "*", "\\*", "_", "\\_", "`", "\\`")

func titles(pages []*Page) string {
	names := make([]string, len(pages))
	for i, p := range pages {
		names[i] = p.Menu
	}
	return strings.Join(names, ", ") + "."
}

// add gives the page its address and its files, or reports who has them.
func (s *Set) add(where string, p *Page, doc markdown.Doc, standsFor ...string) *Page {
	if other := cmp.Or(s.byURL[p.URL], s.files[p.File]); other != nil {
		s.problem(where, "%s and %s have the same address, /%s; set another slug or url", p.Where, other.Where, p.URL)
		return nil
	}
	p.Listed = where
	s.byURL[p.URL], s.files[p.File] = p, p
	s.All = append(s.All, p)
	s.Links[p.Key()] = p
	for _, file := range standsFor {
		if other := s.Links[file]; other != nil {
			s.problem(where, "%s and %s both stand for %s", p.Where, other.Where, file)
			continue
		}
		s.Links[file] = p
	}
	for _, image := range doc.Images {
		s.AddImage(Resolve(p.Source, image))
	}
	for _, link := range doc.Links {
		if file := Resolve(p.Source, link); download.MatchString(file) {
			s.AddImage(file)
		}
		if file, fragment, ok := strings.Cut(link, "#"); ok && fragment != "" && strings.HasSuffix(file, ".md") {
			s.Anchors[Resolve(p.Source, file)] = nil // read once every page is known
		}
	}
	return p
}

// download matches the files of the logo. A link to one gets the file itself,
// where another picture is shown on GitHub.
var download = regexp.MustCompile(`^docs/images/logo/.*\.(svg|png)$`)

// AddImage publishes an image, and the one for the dark theme that stands
// beside it. It reports whether the version has the image.
func (s *Set) AddImage(name string) bool {
	info, err := fs.Stat(s.in.Files, name)
	if err != nil || info.IsDir() {
		return false
	}
	s.Images[name] = true
	if _, err := fs.Stat(s.in.Files, Dark(name)); err == nil {
		s.Images[Dark(name)] = true
	}
	return true
}

// Dark is the name of an image's twin for the dark theme: a-dark.png for a.png.
func Dark(image string) string {
	ext := path.Ext(image)
	return strings.TrimSuffix(image, ext) + "-dark" + ext
}

// Resolve is the path from the repository's root of a link in the file source.
func Resolve(source, link string) string {
	if strings.HasPrefix(link, "/") {
		return strings.TrimPrefix(path.Clean(link), "/")
	}
	return path.Join(path.Dir(source), link)
}

func (s *Set) readAnchors() {
	for file := range s.Anchors {
		b, err := fs.ReadFile(s.in.Files, file)
		if s.Links[file] != nil || err != nil {
			delete(s.Anchors, file) // the site has the page, or the link is dead
			continue
		}
		s.Anchors[file] = markdown.Anchors(b)
	}
}

func (s *Set) findUnlisted() error {
	return fs.WalkDir(s.in.Files, "docs", func(file string, d fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return err
		case d.IsDir() && s.in.MayBeUnlisted(file+"/"):
			return fs.SkipDir
		case !d.IsDir() && strings.HasSuffix(file, ".md") && s.Links[file] == nil && !s.in.MayBeUnlisted(file) && !s.listed(file):
			s.problem(file, "no file of %s lists this guide, so the site would leave it out; list it, or name it under unlisted in docs/site/site.yaml", nav.Dir)
		}
		return nil
	})
}

// listed reports whether the navigation names the guide. One that is listed
// and not published has its own problem already.
func (s *Set) listed(guide string) bool {
	var in func([]nav.Entry) bool
	in = func(entries []nav.Entry) bool {
		for _, e := range entries {
			if e.Source.Value == guide || in(e.Pages) {
				return true
			}
		}
		return false
	}
	for _, sec := range s.in.Sections {
		if in(sec.Pages) {
			return true
		}
	}
	return false
}

// Twin is the same page in this version: the one at the same address or, when
// the guide has moved, the one that its old address leads to or that is made from
// the same file. It is nil when the version has no such page.
func (s *Set) Twin(p *Page) *Page {
	if twin := s.byURL[p.URL]; twin != nil {
		return twin
	}
	if i := slices.IndexFunc(s.Moved, func(m Moved) bool { return m.URL == p.URL }); i >= 0 {
		return s.Moved[i].To
	}
	if twin := s.Links[p.Source]; p.Guide && twin != nil {
		return twin
	}
	return nil
}
