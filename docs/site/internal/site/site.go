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

// Package site builds the site: one run of Hugo per version, each from its own
// guides and with this checkout's theme, joined in one folder.
package site

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
	"github.com/JairJosafath/thopus/docs/site/internal/crawl"
	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/logos"
	"github.com/JairJosafath/thopus/docs/site/internal/nav"
	"github.com/JairJosafath/thopus/docs/site/internal/repo"
	"github.com/JairJosafath/thopus/docs/site/internal/settings"
	"github.com/JairJosafath/thopus/docs/site/internal/versions"
)

// Options is what to build, and where.
type Options struct {
	Repo       string   // the repository's root
	Dir        string   // this module's folder: theme, settings, landing page
	Out        string   // the folder to write; an earlier build in it is replaced
	BaseURL    string   // the address of the site's root, such as https://host/thopus/
	Releases   []string // the published releases' tags
	Only       []string // folders to build, such as next; none means every version
	Generators []generate.Generator
	Checks     []generate.Check
	Shape      func([]*content.Page) []content.Problem // looks at the pages of next; nil for none
	Warnings   bool                                    // print each warning, and not only how many there are
	Log        io.Writer
}

// ErrProblems is a build whose next has something to fix. What is wrong in a
// tag can't be fixed any more, so it is only printed.
var ErrProblems = errors.New("the docs have problems, listed above")

const versionsFile = "versions.json"

// version is one build under way.
type version struct {
	versions.Version
	ref   string // the tag, or next's branch
	tree  *repo.Tree
	kinds map[string]string // of tree
	pages *content.Set
}

// link is an entry of the version menu, and of versions.json.
type link struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Current bool   `json:"current,omitempty"`
	Tag     string `json:"tag,omitempty"`
	Latest  bool   `json:"latest,omitempty"`
}

type builder struct {
	Options
	set      settings.Settings
	landing  landing
	checkout *repo.Tree // next's files, which the landing page's picture is one of
	hugo     string
	logos    *logos.Set
	origin   string // https://host
	base     string // /thopus/
	versions []*version
	menu     []*version // without the newest release's second folder
	older    []link
}

// Build builds the site.
func Build(o Options) error {
	var err error
	if o.Out, err = filepath.Abs(o.Out); err != nil { // Hugo runs in another folder
		return err
	}
	b := &builder{Options: o}
	if err := b.prepare(); err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "docs-site-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()

	failed := false
	report := func(folder, what string, found []content.Problem) {
		var problems, warnings []content.Problem
		for _, p := range found {
			if p.Warning && !b.set.Strict {
				warnings = append(warnings, p)
			} else {
				problems = append(problems, p)
			}
		}
		_, _ = fmt.Fprintf(b.Log, "%s: %s, %d problems", folder, what, len(problems))
		if len(warnings) > 0 {
			_, _ = fmt.Fprintf(b.Log, ", %d warnings", len(warnings))
		}
		_, _ = fmt.Fprintln(b.Log)
		if b.Warnings {
			for _, p := range warnings {
				_, _ = fmt.Fprintf(b.Log, "  warning: %s\n", p)
			}
		}
		for _, p := range problems {
			_, _ = fmt.Fprintf(b.Log, "  %s\n", p)
		}
		failed = failed || len(problems) > 0 && folder == versions.Next
	}
	for _, v := range b.versions {
		problems, err := b.build(v, filepath.Join(work, v.Folder))
		if err != nil {
			return fmt.Errorf("%s: %w", v.Folder, err)
		}
		report(v.Folder, fmt.Sprintf("%d pages of %s", len(v.pages.All)+1, v.source()), problems)
	}
	if err := b.writeRoot(); err != nil {
		return err
	}
	dead, err := crawl.Check(b.Out, b.base)
	if err != nil {
		return err
	}
	// The guides' own links are checked above; what is left is the theme's,
	// the menu's and the landing page's.
	for _, v := range b.versions {
		var problems []content.Problem
		for _, p := range dead {
			if strings.HasPrefix(p.Where, v.Folder+"/") {
				problems = append(problems, p)
			}
		}
		if len(problems) > 0 {
			report(v.Folder, "links of the built pages", problems)
		}
	}
	if failed {
		return ErrProblems
	}
	return nil
}

func (v *version) source() string {
	if v.Tag == "" {
		return "the working tree"
	}
	return v.Tag
}

// prepare reads everything the versions need of each other.
func (b *builder) prepare() error {
	u, err := url.Parse(b.BaseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("the base URL is %q, and must be a whole one such as https://host/thopus/", b.BaseURL)
	}
	b.origin, b.base = u.Scheme+"://"+u.Host, strings.TrimSuffix(u.Path, "/")+"/"
	if b.set, err = settings.Read(filepath.Join(b.Dir, "site.yaml")); err != nil {
		return err
	}
	if b.landing, err = readLanding(b.Dir); err != nil {
		return err
	}
	if n := b.landing.numbers; n != nil {
		// At the branch: a version from before the report doesn't have it.
		n.URL = b.set.GitHub + "/blob/" + b.set.Branch + "/" + n.Source
	}
	if b.logos, err = logos.Read(filepath.Join(b.Dir, "static", "logos")); err != nil {
		return err
	}
	if b.hugo, err = findHugo(b.Dir); err != nil {
		return err
	}
	if err := emptyOut(b.Out); err != nil {
		return err
	}

	next, err := repo.Working(b.Repo)
	if err != nil {
		return err
	}
	b.checkout = next
	mainNav, err := nav.Read(next, true)
	if err != nil {
		return err
	}
	oldest, _ := versions.ParseMinor(b.set.Oldest) // settings checked it
	built, older := versions.Pick(b.Releases, b.set.Minors, oldest)
	for _, tag := range older {
		b.older = append(b.older, link{Name: tag, Tag: tag, URL: b.set.GitHub + "/tree/" + tag + "/docs"})
	}
	for _, only := range b.Only {
		if !slices.ContainsFunc(built, func(v versions.Version) bool { return v.Folder == only }) {
			return fmt.Errorf("there is no version %q to build", only)
		}
	}
	for _, picked := range built {
		if len(b.Only) > 0 && !slices.Contains(b.Only, picked.Folder) {
			continue
		}
		v := &version{Version: picked, ref: picked.Tag, tree: next}
		sections := mainNav
		if v.Tag == "" {
			v.ref = b.set.Branch
		} else {
			if v.tree, err = repo.AtTag(b.Repo, v.Tag); err != nil {
				return err
			}
			own, err := nav.Read(v.tree, false)
			if err != nil {
				_, _ = fmt.Fprintf(b.Log, "%s: its own navigation is broken, so it gets today's: %v\n", v.Folder, err)
			} else if own != nil {
				sections = own
			}
		}
		v.kinds = v.tree.Kinds()
		v.pages, err = content.Collect(content.Input{
			Version:    generate.Version{Name: v.Name, Ref: v.ref, Files: v.tree},
			Sections:   sections,
			Generators: b.Generators, Checks: b.Checks, Complete: v.Tag == "", MayBeUnlisted: b.set.MayBeUnlisted,
		})
		if err != nil {
			return err
		}
		if b.Shape != nil && v.Tag == "" {
			v.pages.Problems = append(v.pages.Problems, b.Shape(v.pages.All)...)
		}
		b.versions = append(b.versions, v)
	}
	b.keepAddresses()
	if err := b.keepPublished(); err != nil {
		return err
	}
	b.menu = slices.DeleteFunc(slices.Clone(b.versions), func(v *version) bool {
		return v.Newest && v.Folder != versions.Latest && b.latest() != nil
	})
	return nil
}

// keepAddresses reports the addresses of the latest release that lead nowhere in
// next: with the next release they would be dead. A generated page goes with
// what it is about, such as a kind or a command.
func (b *builder) keepAddresses() {
	latest := b.latest()
	if latest == nil || b.versions[0].Tag != "" {
		return
	}
	next := b.versions[0].pages
	for _, p := range latest.pages.All {
		if (p.Guide || p.Children != nil) && !next.Has(p.URL) {
			next.Problems = append(next.Problems, content.Problem{Where: nav.Dir, What: fmt.Sprintf(
				"/%s, an address of %s, leads nowhere: name it under was, at the page, group or section that has its text now", p.URL, latest.Tag)})
		}
	}
	for _, m := range latest.pages.Moved {
		if !next.Has(m.URL) {
			next.Problems = append(next.Problems, content.Problem{Where: nav.Dir, What: fmt.Sprintf(
				"/%s, an old address that %s leads on from, leads nowhere: keep its pointer or its was", m.URL, latest.Tag)})
		}
	}
}

// published is where the addresses are that a release without a navigation of
// its own had on the site, a file per tag.
const published = "addresses"

// keepPublished reports the addresses in published that lead nowhere now. Such a
// release has main's navigation, so a change of that moves its pages as well,
// and keepAddresses sees the same in both. It fails the build of next, which is
// where the change is.
func (b *builder) keepPublished() error {
	checked := map[string]bool{}
	for _, v := range b.versions {
		if v.Tag == "" || checked[v.Tag] {
			continue
		}
		checked[v.Tag] = true
		name := published + "/" + v.Tag + ".txt"
		list, err := os.ReadFile(filepath.Join(b.Dir, name)) //nolint:gosec // a file of this module, by a tag of the clone
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for address := range strings.FieldsSeq(string(list)) {
			if !v.pages.Has(address) {
				in := b.versions[0].pages
				in.Problems = append(in.Problems, content.Problem{Where: "docs/site/" + name, What: fmt.Sprintf(
					"/%s leads nowhere in %s: name it under was, at the page, group or section that has its text now", address, v.Tag)})
			}
		}
	}
	return nil
}

// latest is the newest release's version, or nil without one.
func (b *builder) latest() *version {
	for _, v := range b.versions {
		if v.Folder == versions.Latest {
			return v
		}
	}
	return nil
}

func (b *builder) url(v *version, p *content.Page) string {
	if p == nil {
		return b.base + v.Folder + "/"
	}
	return b.base + v.Folder + "/" + p.URL
}

// links is the version menu of page p of version v, nil for its home: the
// same page in each version, or the version's home when it has none.
func (b *builder) links(v *version, p *content.Page) []link {
	links := make([]link, len(b.menu))
	for i, m := range b.menu {
		var twin *content.Page
		if p != nil {
			twin = m.pages.Twin(p)
		}
		links[i] = link{Name: m.Name, URL: b.url(m, twin), Current: m == v || m.Newest && v.Newest}
	}
	return links
}

// front is the front matter of page p of version v, nil for its home.
func (b *builder) front(v *version, p *content.Page) map[string]any {
	front := map[string]any{"versions": b.links(v, p)}
	if p != nil {
		front["prev"], front["next"] = v.beside(p)
		front["title"], front["linkTitle"], front["description"] = p.Title, p.Menu, p.Description
		front["url"], front["weight"], front["tab"] = "/"+p.URL, p.Weight, p.Tab
		front["source"], front["where"], front["diataxis"] = p.Source, p.Where, p.Type
		front["sourceURL"], front["edit"] = b.source(v, p)
		front["reportURL"] = b.report(v, p)
		front["search"], front["folded"], front["guide"] = p.Search, p.Folded, p.Guide
		front["cards"] = b.cards(v, p)
	}
	latest := b.latest()
	if latest == nil {
		front["noindex"] = true // a preview, or nothing is released yet
		return front
	}
	if v == latest {
		return front
	}
	// One page, one address for search engines: the latest version's.
	var twin *content.Page
	if p != nil {
		twin = latest.pages.Twin(p)
	}
	name := versionName(latest)
	if p != nil && twin == nil {
		front["noindex"] = true
		front["latest"] = link{URL: b.url(latest, nil), Name: "Go to the docs of " + name}
	} else {
		front["canonical"] = b.origin + b.url(latest, twin)
		front["latest"] = link{URL: b.url(latest, twin), Name: "Read this page for " + name}
	}
	return front
}

// logoCard is the logos on the card of a guide about a product or two, on the
// page of the guide's section or group.
type logoCard struct {
	Link  string     `json:"link"` // as the list of the page's body has it
	Logos []cardLogo `json:"logos"`
}

// cardLogo is one of them. dark is "" when the logo is the same there.
type cardLogo struct {
	Logo string `json:"logo"`
	Dark string `json:"dark"`
	Tile bool   `json:"tile"`
}

func (b *builder) cards(v *version, p *content.Page) (cards []logoCard) {
	listed := func(source string) bool {
		return slices.ContainsFunc(p.Children, func(child *content.Page) bool { return child.Named == source })
	}
	for _, child := range p.Children {
		c := logoCard{Link: "/" + child.Key()}
		for _, l := range b.logos.Cards(child.Named, listed) {
			logo := cardLogo{Logo: b.url(v, nil) + "logos/" + l.File, Tile: l.Tile}
			if l.Dark != "" {
				logo.Dark = b.url(v, nil) + "logos/" + l.Dark
			}
			c.Logos = append(c.Logos, logo)
		}
		if len(c.Logos) > 0 {
			cards = append(cards, c)
		}
	}
	return cards
}

// source is the address of page p's file, or of the navigation for a list of
// pages; it is empty for a version without the file. A guide of next opens in
// GitHub's editor, and edit is true.
func (b *builder) source(v *version, p *content.Page) (address string, edit bool) {
	file := cmp.Or(p.Source, nav.Dir)
	kind := v.kinds[file]
	if kind == "" {
		return "", false
	}
	if edit = p.Guide && v.Tag == ""; edit {
		kind = "edit"
	}
	return b.set.GitHub + "/" + kind + "/" + v.ref + "/" + file, edit
}

// report is the address of the bug form with the page's title, and the version
// that its field asks for: that of the docs, which on next is no release.
func (b *builder) report(v *version, p *content.Page) string {
	return fmt.Sprintf("%s/issues/new?template=bug.yml&title=%s&version=%s", b.set.GitHub,
		url.QueryEscape("docs: "+p.Menu+": "), url.QueryEscape(cmp.Or(v.Tag, "main (docs of next)")))
}

// beside is the page before p and the one after it, in the order of the menu
// and within its tab: false when there is none.
func (v *version) beside(p *content.Page) (prev, next any) {
	prev, next = false, false
	found := false
	for _, other := range v.pages.All {
		switch {
		case other.Children != nil || other.Hidden || other.Tab != p.Tab: // a list of pages, or none of this menu
		case other == p:
			found = true
		case !found:
			prev = hugoPath(other)
		default:
			return prev, hugoPath(other)
		}
	}
	if !found {
		return false, false
	}
	return prev, next
}

func versionName(v *version) string {
	return strings.TrimSuffix(v.Name, " (latest)")
}

// notice is what a page of v says above itself, "" when there is nothing to
// say.
func (b *builder) notice(v *version) string {
	switch {
	case v.Tag == "":
		return "These are the docs of the main branch, with changes that no release has yet."
	case v.Newest:
		return ""
	}
	return "These are the docs of " + v.Name + ", which gets no more fixes: only the newest release does."
}

// build writes the version's workspace and runs Hugo on it.
func (b *builder) build(v *version, work string) ([]content.Problem, error) {
	home := b.home()
	release := b.set.GitHub + "/releases/latest/download"
	if v.Tag != "" && v.Folder != versions.Latest {
		release = b.set.GitHub + "/releases/download/" + v.Tag
	}
	drawn, err := b.landingPicture(v, work, b.landing.Drawing.Source)
	if err != nil {
		return nil, err
	}
	shown, err := b.landingPicture(v, work, b.landing.Picture.Source)
	if err != nil {
		return nil, err
	}
	landing, body := b.landing.forVersion(v.pages, release, drawn, shown)
	front := b.front(v, nil)
	front["title"], front["description"] = b.landing.Title, b.landing.Lead
	front["twin"] = b.twin(v, b.landing.Title, "", body)
	if err := writePage(work, "_index.md", front, body); err != nil {
		return nil, err
	}
	for _, p := range v.pages.All {
		body := nameLinks(v.pages, p.Source, p.Body)
		front := b.front(v, p)
		front["twin"] = b.twin(v, p.Title, p.Source, body)
		if err := writePage(work, p.File, front, noShortcodes(body)); err != nil {
			return nil, err
		}
	}
	pictures, err := b.pictures(v, work)
	if err != nil {
		return nil, err
	}
	links := map[string]string{}
	for name, p := range v.pages.Links {
		links[name] = hugoPath(p)
	}
	moved := map[string]string{}
	for _, m := range v.pages.Moved {
		if m.Source != "" {
			moved[m.Source] = m.Anchor
		}
	}
	anchors := map[string][]string{}
	for name, ids := range v.pages.Anchors {
		for id := range ids {
			anchors[name] = append(anchors[name], id)
		}
	}
	if err := writeJSON(filepath.Join(work, "data", "site.json"), map[string]any{
		"name": v.Name, "ref": v.ref, "branch": b.set.Branch, "github": b.set.GitHub, "notice": b.notice(v),
		"versions": b.links(v, nil), "older": b.older, "latest": b.url(home, nil),
		"links": links, "images": pictures, "files": v.kinds, "anchors": anchors, "moved": moved,
		"landing": landing,
	}); err != nil {
		return nil, err
	}

	unused := []string{"taxonomy", "term", "rss"}
	if v.Folder != versions.Latest {
		unused = append(unused, "sitemap")
	}
	config := filepath.Join(work, "hugo.json")
	if err := writeJSON(config, map[string]any{
		"title": siteTitle(v), "baseURL": b.origin + b.url(v, nil), "disableKinds": unused,
		"contentDir": filepath.Join(work, "content"), "dataDir": filepath.Join(work, "data"),
		"staticDir": []string{"static", filepath.Join(work, "static")},
		"cacheDir":  filepath.Join(work, "cache"), "resourceDir": filepath.Join(work, "resources"),
	}); err != nil {
		return nil, err
	}
	cmd := exec.Command(b.hugo, "--config", "hugo.yaml,"+config, //nolint:gosec // the Hugo of go.mod
		"--destination", filepath.Join(b.Out, v.Folder), "--noBuildLock", "--minify")
	cmd.Dir = b.Dir
	out, err := cmd.CombinedOutput() // the warnings go to stderr
	if err != nil {
		return nil, fmt.Errorf("hugo: %w\n%s", err, v.nameGuides(string(out), work))
	}
	if err := b.writeRedirects(v); err != nil {
		return nil, err
	}
	problems := slices.Concat(v.pages.Problems, warnings(string(out)), missing(filepath.Join(b.Out, v.Folder), v.pages.All))
	if v.Tag != "" {
		return problems, nil // the names in a release stay as they are
	}
	wrong, err := b.logos.Misspelt(filepath.Join(b.Out, v.Folder))
	return append(problems, v.misspelt(wrong)...), err
}

// misspelt reports the products whose name is not written as they write it.
func (v *version) misspelt(names []logos.Wrong) []content.Problem {
	problems := make([]content.Problem, len(names))
	for i, name := range names {
		where := name.Pages[0]
		for _, p := range v.pages.All {
			if path.Join(p.URL, "index.html") == where {
				where = p.Where
			}
		}
		what := fmt.Sprintf("write %s, not %s", name.Right, name.Name)
		if n := len(name.Pages); n > 1 {
			what += fmt.Sprintf(" (on %d pages)", n)
		}
		problems[i] = content.Problem{Where: where, What: what}
	}
	return problems
}

// missing reports the pages that Hugo left out without a word.
func missing(out string, pages []*content.Page) []content.Problem {
	var problems []content.Problem
	for _, p := range pages {
		if _, err := os.Stat(filepath.Join(out, p.URL, "index.html")); err != nil {
			problems = append(problems, content.Problem{Where: p.Where, What: "Hugo made no page of it at /" + p.URL})
		}
	}
	return problems
}

// nameGuides puts the guides' names in a message of Hugo, which knows only the
// files of the workspace.
func (v *version) nameGuides(message, work string) string {
	for _, p := range v.pages.All {
		message = strings.ReplaceAll(message, filepath.Join(work, "content", p.File), p.Where)
	}
	return message
}

func siteTitle(v *version) string {
	switch {
	case v.Folder == versions.Latest:
		return "thopus docs"
	case v.Newest:
		return "thopus docs " + versionName(v)
	}
	return "thopus docs " + v.Name
}

// hugoPath is what Hugo calls the page.
func hugoPath(p *content.Page) string {
	return "/" + strings.TrimSuffix(strings.TrimSuffix(p.File, ".md"), "/_index")
}

var warningRE = regexp.MustCompile(`(?m)^(?:WARN|ERROR)\s+(.*)$`)

// warnings reads Hugo's output. Most of it is the link hook's
// (layouts/_partials/resolve.html), which puts the guide and its line first.
func warnings(out string) []content.Problem {
	var problems []content.Problem
	for _, m := range warningRE.FindAllStringSubmatch(out, -1) {
		where, what, ok := strings.Cut(m[1], ": ")
		if !ok {
			where, what = "hugo", m[1]
		}
		if p := (content.Problem{Where: where, What: what}); !slices.Contains(problems, p) {
			problems = append(problems, p)
		}
	}
	return problems
}

func imageURL(file string) string { return "files/" + file }

// home is the version that the root leads to.
func (b *builder) home() *version {
	if latest := b.latest(); latest != nil {
		return latest
	}
	return b.versions[0]
}

// writeRoot writes what belongs to no version: GitHub Pages serves one 404
// page, and a crawler looks for llms.txt and the sitemap at the root.
func (b *builder) writeRoot() error {
	home := b.home()
	for _, name := range []string{"404.html", "llms.txt"} {
		data, err := os.ReadFile(filepath.Join(b.Out, home.Folder, name)) //nolint:gosec // just built
		if err != nil {
			return err
		}
		if err := write(filepath.Join(b.Out, name), data); err != nil {
			return err
		}
	}
	if home.Folder == versions.Latest {
		if err := os.Rename(filepath.Join(b.Out, home.Folder, "sitemap.xml"), filepath.Join(b.Out, "sitemap.xml")); err != nil {
			return err
		}
	}
	if err := write(filepath.Join(b.Out, "index.html"), b.redirect("thopus docs", b.url(home, nil))); err != nil {
		return err
	}
	list := []link{}
	for _, v := range b.menu {
		list = append(list, link{Name: v.Name, URL: b.origin + b.url(v, nil), Tag: v.Tag, Latest: v.Folder == versions.Latest})
	}
	return writeJSON(filepath.Join(b.Out, versionsFile), append(list, b.older...))
}

// writeRedirects puts a page at each old address of v that leads a reader on,
// and one for who reads the Markdown.
func (b *builder) writeRedirects(v *version) error {
	for _, m := range v.pages.Moved {
		anchor := ""
		if m.Anchor != "" {
			anchor = "#" + m.Anchor
		}
		dir, to, title := filepath.Join(b.Out, v.Folder, m.URL), b.url(v, m.To), b.landing.Title
		if m.To != nil {
			title = m.To.Title
		}
		text := fmt.Sprintf("# %s\n\nThis page has moved: [%s](%s%sindex.md%s)\n", m.Title, content.Escape(title), b.origin, to, anchor)
		if err := errors.Join(
			write(filepath.Join(dir, "index.html"), b.redirect(title, to+anchor)),
			write(filepath.Join(dir, "index.md"), []byte(text)),
		); err != nil {
			return err
		}
	}
	return nil
}

// redirect is a page that leads on at once. A reader's own #heading goes along,
// unless the page leads to a heading itself: a browser that finds none of that
// name starts at the top.
func (b *builder) redirect(title, to string) []byte {
	page, _, anchored := strings.Cut(to, "#")
	meta, script := fmt.Sprintf(`<meta http-equiv="refresh" content="0; url=%s">`, html.EscapeString(to)), ""
	if !anchored {
		// Not beside a refresh that runs too: which of them wins is a race.
		meta = "<noscript>" + meta + "</noscript>"
		script = "\n<script>location.replace(document.links[0].href + location.hash)</script>"
	}
	return fmt.Appendf(nil, `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>%[1]s</title>
%[5]s
<link rel="canonical" href="%[3]s%[4]s">
</head>
<body><h1><a href="%[2]s">%[1]s</a></h1>%[6]s</body>
</html>
`, html.EscapeString(title), html.EscapeString(to), html.EscapeString(b.origin), html.EscapeString(page), meta, script)
}

// findHugo builds the Hugo that go.mod pins, the first time, and returns its
// program: calling it directly saves asking Go again for each version.
func findHugo(dir string) (string, error) {
	cmd := exec.Command("go", "tool", "-n", "hugo")
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go tool -n hugo: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// emptyOut empties the folder of an earlier build, and no other one. It marks
// the folder as a build again at once, so that one that fails can be repeated.
func emptyOut(out string) error {
	entries, err := os.ReadDir(out)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(entries) > 0 && !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == versionsFile }) {
		return fmt.Errorf("%s holds files that are not a build of this site; name an empty folder", out)
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(out, e.Name())); err != nil {
			return err
		}
	}
	return write(filepath.Join(out, versionsFile), []byte("[]"))
}

// writePage puts the front matter on the first line, which a guide's title had,
// so that a line number in a message of Hugo is the guide's own.
func writePage(work, file string, front map[string]any, body string) error {
	head, err := json.Marshal(front)
	if err != nil {
		return err
	}
	return write(filepath.Join(work, "content", file), append(head, body...))
}

func writeJSON(file string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return write(file, data)
}

func write(file string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil { //nolint:gosec // a web server reads it
		return err
	}
	return os.WriteFile(file, data, 0o644) //nolint:gosec // a web server reads it
}
