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

package ontology

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Files are the files of an ontology as they are written, by path.
type Files = map[string]string

// An Ask is what somebody wants changed: proposals, and files that are new or
// written anew. The proposals come first, so a rewrite may follow a rename.
type Ask struct {
	Proposals []Proposal
	Files     Files
}

// An Outcome is what an Ask would do, worked out and not done.
type Outcome struct {
	// Files are the files that would change, by path.
	Files []FileChange
	// Changes say the same in meaning. They, the gaps and what is affected are
	// worked out only when nothing is broken: a file with a mistake has none.
	Changes []Change
	// Broken are the rules the Ask breaks; with one it can't be applied. What
	// was wrong before is in Already, and stops nothing, but a file written
	// whole answers for all that is wrong in it.
	Broken, Already Errors
	// NewGaps are open gaps that weren't there or were closed, ClosedGaps
	// those no longer open.
	NewGaps, ClosedGaps []Gap
	// Affected are the boxes the changes reach that they don't change.
	Affected []Step
	// Stated is what somebody said themselves and the Ask changes: files and
	// links. Who may do that is for the caller to decide.
	Stated []string

	before, after *Graph
	moves         [][2]string
}

// A FileChange is one file before and after. Before is "" for a new file, and
// After for one that goes.
type FileChange struct{ Path, Before, After string }

// fileName is the form of a file's name, without its .md: never a path.
var fileName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

// Rewrite is the files as an Ask leaves them, and what is wrong with the Ask
// itself: a file that isn't there, a loss it doesn't say. Plan also judges
// what comes out.
func Rewrite(now Files, ask Ask) (Files, Errors) {
	d := drafted(now, ask)
	return d.files(), d.errs
}

func drafted(now Files, ask Ask) *draft {
	d := newDraft(now)
	for _, p := range ask.Proposals {
		d.propose(p)
	}
	d.write(ask.Files)
	d.dangling()
	return d
}

// Plan works out what an Ask does to an ontology, and writes nothing.
func Plan(now Files, units []Unit, ask Ask) Outcome {
	d := drafted(now, ask)
	var out Outcome
	after := d.files()
	for _, p := range slices.Sorted(maps.Keys(union(now, after))) {
		if now[p] != after[p] {
			out.Files = append(out.Files, FileChange{p, now[p], after[p]})
		}
	}
	var was, is Errors
	out.before, was = load(now, units)
	out.after, is = load(after, units)
	known := map[string]bool{}
	for _, e := range was {
		known[e.Same()] = true
	}
	out.Broken, out.moves = d.errs, d.moves
	for _, e := range is {
		_, whole := ask.Files[e.Place.File]
		switch {
		case known[e.Same()] && !whole:
			out.Already = append(out.Already, e)
		case !d.said(e):
			out.Broken = append(out.Broken, e)
		}
	}
	slices.Sort(d.stated)
	out.Stated = slices.Compact(d.stated)
	if len(out.Broken) > 0 {
		return out
	}
	out.Changes = out.after.Compare(out.before)
	out.gaps()
	out.affected()
	return out
}

func union(a, b Files) Files {
	all := maps.Clone(a)
	if all == nil {
		all = Files{}
	}
	maps.Copy(all, b)
	return all
}

// Apply plans the Ask once more on the newest files. The outcome is what to
// write, unless a rule is broken or it isn't the outcome that was planned.
func Apply(newest Files, units []Unit, ask Ask, planned Outcome) (Outcome, error) {
	out := Plan(newest, units, ask)
	if len(out.Broken) > 0 {
		return out, out.Broken
	}
	if diff := planned.Differs(out); diff != "" {
		return out, fmt.Errorf("this was planned on an older version, and would now do something else; "+
			"look again and send it anew:\n%s", diff)
	}
	return out, nil
}

// Differs says how another outcome isn't this one, or "". They are the same
// when they turn the same files into the same files, and open and close the
// same gaps. What is affected isn't compared: it is a forecast, and would
// refuse a change because somebody linked something elsewhere.
func (o Outcome) Differs(newer Outcome) string {
	var b strings.Builder
	old := map[string]FileChange{}
	for _, f := range o.Files {
		old[f.Path] = f
	}
	for _, f := range newer.Files {
		was, planned := old[f.Path]
		delete(old, f.Path)
		switch {
		case !planned:
			fmt.Fprintf(&b, "%s would change now, and didn't then\n", f.Path)
		case was.Before != f.Before:
			fmt.Fprintf(&b, "%s has changed since it was read:\n%s", f.Path, lineDiff(was.Before, f.Before))
		case was.After != f.After:
			fmt.Fprintf(&b, "%s would become something else:\n%s", f.Path, lineDiff(was.After, f.After))
		}
	}
	for _, p := range slices.Sorted(maps.Keys(old)) {
		fmt.Fprintf(&b, "%s wouldn't change any more\n", p)
	}
	for _, g := range []struct {
		what     string
		was, now []string
	}{
		{"opens", o.gapKeys(o.NewGaps), newer.gapKeys(newer.NewGaps)},
		{"closes", o.gapKeys(o.ClosedGaps), newer.gapKeys(newer.ClosedGaps)},
	} {
		if !slices.Equal(g.was, g.now) {
			fmt.Fprintf(&b, "it %s other gaps: %s; it was %s\n", g.what, orNone(g.now), orNone(g.was))
		}
	}
	return b.String()
}

// Carry is what was seen before, as it stands after the changes. It follows a
// rename. What was seen of a file or a link that is gone goes with it, so
// that a rewired link starts as one nobody has seen, and so does one that now
// says something else, such as another condition; something unplanned stays
// until somebody plans it.
func (o Outcome) Carry(seen []Sighting) []Sighting {
	var out []Sighting
	for _, s := range seen {
		if s.About != "" {
			was, had := o.before.byID[s.About]
			s.About = o.follow(s.About)
			is, ok := o.after.byID[s.About]
			if !ok || had && is.Class == Link && saysElse(was, is) {
				continue
			}
		}
		s.Near = slices.Clone(s.Near)
		for i, ref := range s.Near {
			s.Near[i] = o.follow(ref)
		}
		out = append(out, s)
	}
	return out
}

// saysElse reports whether a link says something else than it did, its ends and
// how sure we are aside.
func saysElse(was, is *Item) bool {
	return slices.ContainsFunc(edits(was, is), func(e Edit) bool {
		return e.Field != "from" && e.Field != "to" && !slices.Contains(cutting.Untold, e.Field)
	})
}

func (o Outcome) gapKeys(gaps []Gap) []string {
	out := make([]string, len(gaps))
	for i, g := range gaps {
		out[i] = g.About + " " + g.Key
	}
	slices.Sort(out)
	return out
}

func (o *Outcome) gaps() {
	open := func(g *Graph) map[string]bool {
		keys := map[string]bool{}
		for _, one := range g.OpenGaps(View{}) {
			keys[one.About+"\n"+one.Key] = true
		}
		return keys
	}
	was, is := open(o.before), open(o.after)
	for _, one := range o.after.OpenGaps(View{}) {
		if !was[one.About+"\n"+one.Key] {
			o.NewGaps = append(o.NewGaps, one)
		}
	}
	for _, one := range o.before.OpenGaps(View{}) {
		if !is[one.About+"\n"+one.Key] {
			o.ClosedGaps = append(o.ClosedGaps, one)
		}
	}
}

// affected follows each change as far as a trace goes by itself: what is gone
// in the ontology as it was, the rest in the new one.
func (o *Outcome) affected() {
	seen := map[string]bool{}
	for _, c := range o.Changes {
		seen[c.ID] = true
	}
	for _, c := range o.Changes {
		g := o.after
		if c.How == Removed {
			g = o.before
		}
		for _, s := range g.Trace(c.ID, Breaks, traceDepth) {
			if !seen[s.ID] {
				seen[s.ID] = true
				o.Affected = append(o.Affected, s)
			}
		}
	}
}

// traceDepth is how far a change is followed.
const traceDepth = 3

// A draft is the files as the Ask changes them.
type draft struct {
	pages map[string]page // by path
	raw   Files           // those that can't be read as a page
	errs  Errors
	// gone are the names and links the Ask takes away, with the proposal
	// that did.
	gone map[string]Proposal
	// stated is what main has as stated and the Ask changes.
	stated []string
	// moves are the renames, from and to, in order.
	moves [][2]string
}

func newDraft(now Files) *draft {
	d := &draft{pages: map[string]page{}, raw: Files{}, gone: map[string]Proposal{}}
	for p, text := range now {
		if pg, err := readPage(text); err == nil {
			d.pages[p] = pg
		} else {
			d.raw[p] = text
		}
	}
	return d
}

func (d *draft) files() Files {
	out := maps.Clone(d.raw)
	for p, pg := range d.pages {
		out[p] = pg.String()
	}
	return out
}

func nameOf(p string) string { return strings.TrimSuffix(path.Base(p), ".md") }

// find is the path of the file with a name.
func (d *draft) find(name string) (string, bool) {
	for p := range d.pages {
		if nameOf(p) == name {
			return p, true
		}
	}
	return "", false
}

func (d *draft) names() []string {
	out := make([]string, 0, len(d.pages))
	for p := range d.pages {
		out = append(out, nameOf(p))
	}
	slices.Sort(out)
	return out
}

func (d *draft) propose(p Proposal) {
	fail := func(format string, args ...any) { d.errs.add(p.Place, "%s: %s", p, fmt.Sprintf(format, args...)) }
	name := p.On
	from, _, _, isLink := splitLink(p.On)
	if isLink {
		name = from
	}
	at, ok := d.find(name)
	if !ok {
		if by, gone := d.gone[name]; gone {
			fail("an earlier change already says %s", by)
			return
		}
		fail("there is no file %q%s", name, didYouMean(name, d.names()))
		return
	}
	if isLink && p.Verb != Set {
		fail("name the file the link starts from, and the link's to and as")
		return
	}
	pg := d.pages[at]
	if pg.stated() {
		d.stated = append(d.stated, name)
	}
	var err error
	switch p.Verb {
	case Set:
		if isLink {
			pg, err = d.setLink(pg, p)
		} else {
			pg, err = setKey(pg, p)
		}
	case AddLink:
		pg, err = addLink(pg, p)
	case Unlink:
		pg, err = d.unlink(pg, p)
	case Remove:
		delete(d.pages, at)
		d.gone[name] = p
		return
	case Rename:
		err = d.rename(at, name, p)
		if err == nil {
			return
		}
	}
	if err != nil {
		fail("%v", err)
		return
	}
	d.pages[at] = pg
}

// splitLink reads a link's id. Its to is without what tells two links between
// the same files apart, such as ": free > reserved".
func splitLink(id string) (from, as, to string, ok bool) {
	from, rest, a := strings.Cut(id, "/")
	as, to, b := strings.Cut(rest, "/")
	to, _, _ = strings.Cut(to, ": ")
	return from, as, to, a && b
}

// setKey sets a key of the file itself. The keys that say what the file is
// linked to or called have proposals of their own.
func setKey(pg page, p Proposal) (page, error) {
	switch p.Key {
	case nameKey:
		return pg, fmt.Errorf("a file gets another name with {rename: %s, to: <new name>, why: ...}", p.On)
	case linksKey:
		return pg, fmt.Errorf("links change one at a time, with link and unlink")
	case textKey:
		if p.Value != nil && p.Value.Kind != yaml.ScalarNode {
			return pg, fmt.Errorf("the text must be a text")
		}
		pg.body, pg.was = "", ""
		if p.Value != nil {
			pg.body = strings.TrimRight(p.Value.Value, "\n") + "\n"
		}
		return pg, nil
	}
	if p.Value == nil && pg.get(p.Key) == nil {
		return pg, fmt.Errorf("it has no %s", p.Key)
	}
	return pg.with(p.Key, p.Value)
}

func linkIs(l *yaml.Node, as, to string) bool {
	return oneLine(textOf(valueOf(l, asKey))) == oneLine(as) && textOf(valueOf(l, toKey)) == to
}

// between are the places of the links to a file with a word: more than one
// when they differ in what tells them apart.
func (p page) between(as, to string) []int {
	var out []int
	for i, l := range p.links() {
		if linkIs(l, as, to) {
			out = append(out, i)
		}
	}
	return out
}

// tell is what a link says that tells it from another between the same two
// files, such as its effect; "" when its word knows no such thing.
func tell(l *yaml.Node) string {
	if k := linkKind(oneLine(textOf(valueOf(l, asKey)))); k != nil && k.Tell != "" {
		return oneLine(textOf(valueOf(l, k.Tell)))
	}
	return ""
}

// linkID is how the reader knows the link at a place in a page.
func (p page) linkID(from string, i int) string {
	l := p.links()[i]
	as, to := textOf(valueOf(l, asKey)), textOf(valueOf(l, toKey))
	id := LinkID(from, as, to)
	if t := tell(l); t != "" && p.typed() && len(p.between(as, to)) > 1 {
		id += ": " + t
	}
	return id
}

// linkAt is the place of the link with an id.
func (p page) linkAt(from, id string) (int, error) {
	for i := range p.links() {
		if p.linkID(from, i) == id {
			return i, nil
		}
	}
	_, as, to, _ := splitLink(id)
	if twins := p.between(as, to); len(twins) > 1 {
		return 0, fmt.Errorf("the file has %d such links; name one of: %s", len(twins), p.ids(from, twins))
	}
	return 0, fmt.Errorf("the file has no such link; it has: %s", p.linkList())
}

func (p page) ids(from string, at []int) string {
	out := make([]string, len(at))
	for i, one := range at {
		out[i] = p.linkID(from, one)
	}
	return strings.Join(out, ", ")
}

// linkList says which links a page has, for one that names another.
func (p page) linkList() string {
	out := make([]string, 0, len(p.links()))
	for _, l := range p.links() {
		out = append(out, fmt.Sprintf("{to: %s, as: %s}", textOf(valueOf(l, toKey)), textOf(valueOf(l, asKey))))
	}
	return orNone(out)
}

func (d *draft) setLink(pg page, p Proposal) (page, error) {
	from, _, _, _ := splitLink(p.On)
	i, err := pg.linkAt(from, p.On)
	if err != nil {
		return pg, err
	}
	if p.Key == toKey || p.Key == asKey {
		return pg, fmt.Errorf("a link to another end or with another word is another link: unlink this one and link the new one, " +
			"so that nothing seen of the old one is kept for the new")
	}
	links := slices.Clone(pg.links())
	d.touchLink(pg, p.On, links[i])
	l := *links[i]
	l.Content = slices.Clone(l.Content)
	switch k := keyAt(&l, p.Key); {
	case k < 0 && p.Value == nil:
		return pg, fmt.Errorf("the link has no %s", p.Key)
	case k < 0:
		l.Content = append(l.Content, scalar(p.Key), p.Value)
	case p.Value == nil:
		l.Content = slices.Delete(l.Content, k, k+2)
	default:
		l.Content[k+1] = p.Value
	}
	links[i] = &l
	return pg.withLinks(links)
}

// touchLink notes a link somebody stated in a file nobody did.
func (d *draft) touchLink(pg page, id string, l *yaml.Node) {
	if pg.typed() && !pg.stated() && textOf(valueOf(l, standing.Name)) == statedValue {
		d.stated = append(d.stated, id)
	}
}

func addLink(pg page, p Proposal) (page, error) {
	l := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: slices.Concat(
		[]*yaml.Node{scalar(toKey), scalar(p.To), scalar(asKey), scalar(p.As)}, p.More)}
	for _, i := range pg.between(p.As, p.To) {
		if pg.typed() && tell(l) != "" && tell(l) != tell(pg.links()[i]) {
			continue
		}
		return pg, fmt.Errorf("the link is there already; to change what it says, write {set: %q, key: ..., value: ..., why: ...}",
			pg.linkID(p.On, i))
	}
	return pg.withLinks(append(slices.Clone(pg.links()), l))
}

func (d *draft) unlink(pg page, p Proposal) (page, error) {
	fits := slices.DeleteFunc(pg.between(p.As, p.To), func(i int) bool {
		for k := 0; k+1 < len(p.More); k += 2 {
			if v := valueOf(pg.links()[i], p.More[k].Value); v == nil || textOf(v) != textOf(p.More[k+1]) {
				return true
			}
		}
		return false
	})
	switch len(fits) {
	case 0:
		return pg, fmt.Errorf("the file has no such link; it has: %s", pg.linkList())
	case 1:
	default:
		return pg, fmt.Errorf("the file has %d such links: %s; add the key that tells them apart, such as effect", len(fits),
			pg.ids(p.On, fits))
	}
	i := fits[0]
	id := pg.linkID(p.On, i)
	d.touchLink(pg, id, pg.links()[i])
	d.gone[id] = p
	return pg.withLinks(slices.Delete(slices.Clone(pg.links()), i, i+1))
}

// rename moves a file, and writes its new name wherever a file says the old
// one, in a link or in a list.
func (d *draft) rename(at, name string, p Proposal) error {
	if !fileName.MatchString(p.To) {
		return fmt.Errorf("%q is no name for a file: use lowercase letters, digits and dashes, at most 63", p.To)
	}
	if _, taken := d.find(p.To); taken {
		return fmt.Errorf("there is a file %q already", p.To)
	}
	pg, err := d.pages[at].with(nameKey, scalar(p.To))
	if err != nil {
		return err
	}
	delete(d.pages, at)
	d.pages[path.Join(path.Dir(at), p.To+".md")] = pg
	d.gone[name] = p
	delete(d.gone, p.To)
	d.moves = append(d.moves, [2]string{name, p.To})
	for q, pg := range d.pages {
		if d.pages[q], err = pg.renamed(name, p.To); err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
	}
	return nil
}

// renamed is the page with a name written anew wherever it stands for a file.
func (p page) renamed(name, to string) (page, error) {
	fresh := func(ref string) string { return renamedRef(ref, name, to) }
	var err error
	for _, key := range refKeys {
		// Units have names of their own.
		if key == unitsKey || !slices.ContainsFunc(p.list(key), func(ref string) bool { return fresh(ref) != ref }) {
			continue
		}
		n := *p.get(key)
		if n.Kind == yaml.ScalarNode {
			n = *scalar(fresh(textOf(&n)))
		} else {
			n.Content = slices.Clone(n.Content)
			for i, one := range n.Content {
				if ref := textOf(one); fresh(ref) != ref {
					n.Content[i] = scalar(fresh(ref))
				}
			}
		}
		if p, err = p.with(key, &n); err != nil {
			return p, err
		}
	}
	links, changed := slices.Clone(p.links()), false
	for i, l := range links {
		if textOf(valueOf(l, toKey)) != name {
			continue
		}
		moved := *l
		moved.Content = slices.Clone(l.Content)
		moved.Content[keyAt(l, toKey)+1] = scalar(to)
		links[i], changed = &moved, true
	}
	if !changed {
		return p, nil
	}
	return p.withLinks(links)
}

// renamedRef is a file's name, or a link's id, once a file has another name.
func renamedRef(ref, name, to string) string {
	swap := func(one string) string {
		if one == name {
			return to
		}
		return one
	}
	from, as, end, ok := splitLink(ref)
	if !ok {
		return swap(ref)
	}
	told := ref[len(from)+len(as)+len(end)+2:]
	return LinkID(swap(from), as, swap(end)) + told
}

// write lays the new and rewritten files over the draft.
func (d *draft) write(files Files) {
	for _, at := range slices.Sorted(maps.Keys(files)) {
		text, name := files[at], nameOf(at)
		if by, gone := d.gone[name]; gone {
			d.errs.add(Place{File: at}, "is written here, but a change says %s; do one of the two", by)
			continue
		}
		now, err := readPage(text)
		if err != nil {
			d.errs.add(Place{File: at}, "%v", err)
			continue
		}
		was, ok := d.pages[at]
		if ok && was.typed() && was.String() != now.String() {
			d.rewrite(at, was, now)
		}
		delete(d.raw, at)
		d.pages[at] = now
	}
}

// rewrite refuses a typed file written anew that lost something nobody said
// it would lose.
func (d *draft) rewrite(at string, was, now page) {
	name := nameOf(at)
	if was.stated() {
		d.stated = append(d.stated, name)
	}
	lost := func(what, say string) {
		d.errs.add(Place{File: at}, "is written without its %s; keep it, or say so with - %s", what, say)
	}
	for i := 0; i < len(was.keys.Content); i += 2 {
		key := was.keys.Content[i].Value
		if key == linksKey {
			continue
		}
		if now.get(key) == nil {
			lost(key, fmt.Sprintf("{set: %s, key: %s, value: null, why: ...}", name, key))
			continue
		}
		if !slices.Contains(refKeys, key) {
			continue
		}
		for _, ref := range was.list(key) {
			if !slices.Contains(now.list(key), ref) {
				lost(fmt.Sprintf("%s: %s", key, ref), fmt.Sprintf("{set: %s, key: %s, value: [%s], why: ...}", name, key,
					strings.Join(now.list(key), ", ")))
			}
		}
	}
	for n, l := range was.links() {
		as, to := textOf(valueOf(l, asKey)), textOf(valueOf(l, toKey))
		id := was.linkID(name, n)
		i := now.same(l)
		if i < 0 {
			lost(fmt.Sprintf("link {to: %s, as: %s}", to, as), fmt.Sprintf("{unlink: %s, to: %s, as: %s, why: ...}", name, to, as))
			continue
		}
		new, same := now.links()[i], true
		for k := 0; k+1 < len(l.Content); k += 2 {
			key := l.Content[k].Value
			value := valueOf(new, key)
			if value == nil {
				lost(fmt.Sprintf("link {to: %s, as: %s}'s %s", to, as, key),
					fmt.Sprintf("{set: %s, key: %s, value: null, why: ...}", id, key))
			}
			same = same && value != nil && value.Value == l.Content[k+1].Value
		}
		if !same || len(new.Content) != len(l.Content) {
			d.touchLink(was, id, l)
		}
	}
}

// same is the place of the link a page has for one of an older page: the only
// one between the two files, or the one that tells the same.
func (p page) same(was *yaml.Node) int {
	at := p.between(textOf(valueOf(was, asKey)), textOf(valueOf(was, toKey)))
	for _, i := range at {
		if tell(p.links()[i]) == tell(was) {
			return i
		}
	}
	if len(at) == 1 {
		return at[0]
	}
	return -1
}

// dangling refuses to take away what a file still names, and lists each use.
func (d *draft) dangling() {
	uses := map[string][]string{}
	for _, at := range slices.Sorted(maps.Keys(d.pages)) {
		for _, r := range d.pages[at].refs() {
			if _, gone := d.gone[r.to]; gone && !d.has(r.to) {
				uses[r.to] = append(uses[r.to], fmt.Sprintf("%s (%s)", nameOf(at), r.how))
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(uses)) {
		by := d.gone[name]
		d.errs.add(by.Place, "%s: %s is still named by %s; take that away in the same plan", by, name, strings.Join(uses[name], ", "))
	}
}

// A ref is a file or a link that a page names, and how it does.
type ref struct{ to, how string }

// refs are the files and links a page names, and how it does.
func (p page) refs() []ref {
	var out []ref
	for _, l := range p.links() {
		as, to := textOf(valueOf(l, asKey)), textOf(valueOf(l, toKey))
		out = append(out, ref{to, fmt.Sprintf("{to: %s, as: %s}", to, as)})
	}
	for _, key := range refKeys {
		if key == unitsKey {
			continue
		}
		for _, name := range p.list(key) {
			how := fmt.Sprintf("%s: %s", key, name)
			out = append(out, ref{name, how})
			if from, _, to, ok := splitLink(name); ok {
				out = append(out, ref{from, how}, ref{to, how})
			}
		}
	}
	return out
}

// has says whether something taken away came back: a link put back by a later
// change or by a file written anew.
func (d *draft) has(ref string) bool {
	from, _, _, isLink := splitLink(ref)
	at, ok := d.find(from)
	if !isLink || !ok {
		return ok
	}
	_, err := d.pages[at].linkAt(from, ref)
	return err == nil
}

// said tells whether an error the reader found is one a proposal already
// answers for, in better words.
func (d *draft) said(e Error) bool {
	for name := range d.gone {
		if strings.Contains(e.Text, fmt.Sprintf("%q", name)) && slices.ContainsFunc(d.errs, func(own Error) bool {
			return own.Place == d.gone[name].Place
		}) {
			return true
		}
	}
	return false
}
