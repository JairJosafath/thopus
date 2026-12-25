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
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const examplesDir = "testdata/examples"

func example(t *testing.T, name string) *Graph {
	t.Helper()
	g, err := OpenFiles(os.DirFS(examplesDir), name+".json")
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func exampleNames(t *testing.T) []string {
	t.Helper()
	files, err := fs.Glob(os.DirFS(examplesDir), "*.json")
	if err != nil || len(files) != 10 {
		t.Fatalf("want the six examples and four versions of the deposit example, got %v, %v", files, err)
	}
	for i := range files {
		files[i] = strings.TrimSuffix(files[i], ".json")
	}
	return files
}

// parse opens an ontology written in a test.
func parse(t *testing.T, text string) *Graph {
	t.Helper()
	g, err := Open(fstest.MapFS{"it.yaml": {Data: []byte(text)}})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// shop is a whole little ontology: no gap in it is open.
const shop = `
title: Shop
scopes: [{id: s, name: Selling}]
nodes:
  - {id: sold, plane: why, name: Sell bread, measure: loaves a day}
  - {id: baker, plane: who, name: Baker}
  - {id: sell, plane: happens, name: Sell a loaf, trigger: someone pays, scope: s}
  - {id: loaf, plane: exists, name: Loaf, states: [baked, paid], scope: s}
  - {id: till, plane: build, name: Till}
links:
  - {id: l1, kind: wants, from: baker, to: sold}
  - {id: l2, kind: performs, from: till, to: sell}
  - {id: l3, kind: serves, from: sell, to: sold}
  - {id: l4, kind: changes, from: sell, to: loaf, effect: baked > paid}
  - {id: l5, kind: owns, from: till, to: loaf}
pins:
  - {id: r, kind: rule, about: [sell], text: No bread on credit, ok: paid in cash, no: pays tomorrow}
`

func keys(gaps []Gap) []string {
	out := make([]string, 0, len(gaps))
	for _, g := range gaps {
		out = append(out, g.About+": "+g.Key)
	}
	return out
}

func same(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

// TestGapsAreThePrototypes holds the examples to the gaps the prototype found
// in them, in its order (testdata/README.md).
func TestGapsAreThePrototypes(t *testing.T) {
	t.Parallel()
	for _, name := range exampleNames(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := example(t, name)
			raw, err := os.ReadFile(filepath.Join("testdata/gaps", name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var gold []struct{ Sort, About, Text string }
			if err := json.Unmarshal(raw, &gold); err != nil {
				t.Fatal(err)
			}
			want, got := make([]string, 0, len(gold)), []string{}
			for _, one := range gold {
				want = append(want, one.Sort+" "+one.About+" "+one.Text)
			}
			var v View
			if len(g.Ontology().Facts) > 0 {
				if v, err = g.View("live", "4"); err != nil {
					t.Fatal(err)
				}
			}
			for _, one := range g.OpenGaps(v) {
				got = append(got, string(one.Sort)+" "+one.About+" "+one.Text)
			}
			same(t, "gaps", got, want)
		})
	}
}

func TestSchemaHoldsTogether(t *testing.T) {
	t.Parallel()
	kind := func(name string) {
		if name != "" && linkKind(name) == nil {
			t.Errorf("a check names the link kind %q, which doesn't exist", name)
		}
	}
	for _, k := range links {
		for _, e := range k.Ends {
			if layer(e[0]) == nil || layer(e[1]) == nil {
				t.Errorf("%q joins %v, which are not both layers", k.Name, e)
			}
		}
	}
	checked := func(c checkDef, fields []fieldDef) {
		for _, p := range c.Any {
			kind(p.In)
			kind(p.Out)
			kind(p.Through)
			for _, f := range p.Fields {
				if !slices.ContainsFunc(fields, func(d fieldDef) bool { return d.Name == f }) {
					t.Errorf("check %q reads the field %q, which its items don't have", c.Key, f)
				}
			}
		}
		kind(c.One)
		if c.Reach != nil {
			kind(c.Reach.By)
		}
		if c.Cross != nil {
			for _, name := range []string{c.Cross.Does, c.Cross.Writes, c.Cross.Keeps, c.Cross.Knows} {
				kind(name)
			}
		}
	}
	for _, l := range layers {
		for _, c := range l.Checks {
			checked(c, fieldsOf(Box, l.ID))
		}
	}
	for _, p := range pins {
		for _, c := range p.Checks {
			checked(c, fieldsOf(Pin, p.Name))
		}
	}
}

func TestWrongFiles(t *testing.T) {
	t.Parallel()
	swap := func(old, new string) string {
		if !strings.Contains(shop, old) {
			t.Fatalf("the shop doesn't say %q", old)
		}
		return strings.Replace(shop, old, new, 1)
	}
	for name, c := range map[string]struct {
		text string
		want []string // each in one line of the error
	}{
		"unknown field": {
			swap("effect: baked", "efect: baked"),
			[]string{`shop.yaml:14: link "l4" has an unknown field "efect" (did you mean "effect"?); a link of kind "changes" may have: when, breaks, standing, effect`},
		},
		"field of another kind": {
			swap("from: till, to: sell}", "from: till, to: sell, effect: x}"),
			[]string{`shop.yaml:12: link "l2" has an unknown field "effect"; a link of kind "performs" may have: when, breaks, standing`},
		},
		"unknown list": {swap("pins:", "pinz:"), []string{`shop.yaml:16: the file has an unknown field "pinz" (did you mean "pins"?); it may have: facts, idea, links, nodes, pins, scopes, title`}},
		"unknown link kind": {
			swap("kind: serves", "kind: servs"),
			[]string{`shop.yaml:13: link "l3": "servs" is no kind of link (did you mean "serves"?); use one of: wants, does, performs, serves,`},
		},
		"unknown plane": {swap("plane: why", "plane: goal"), []string{`shop.yaml:5: box "sold": "goal" is no plane; use one of: why, who, happens, exists, build`}},
		"no plane":      {swap("plane: why, ", ""), []string{`box "sold" doesn't say its plane; use one of: why,`}},
		"about a box without a plane": {
			swap("plane: happens, ", ""),
			[]string{`box "sell" doesn't say its plane`},
		},
		"unknown pin kind": {swap("kind: rule", "kind: law"), []string{`shop.yaml:17: pin "r": "law" is no kind of pin; use one of: rule, question, outside`}},
		"unknown end":      {swap("to: loaf, effect", "to: loav, effect"), []string{`shop.yaml:14: link "l4" goes to "loav", which is no box (did you mean "loaf"?); "changes" goes to a box on exists: loaf`}},
		"wrong layers":     {swap("from: sell, to: sold", "from: till, to: sold"), []string{`link "l3": "serves" goes from happens to why, but "till" is on build and "sold" on why`}},
		"unknown about":    {swap("about: [sell]", "about: [sel]"), []string{`shop.yaml:17: pin "r" is about "sel", which doesn't exist (did you mean "sell"?); it may be about boxes and links`}},
		"about nothing":    {swap("about: [sell], ", ""), []string{`pin "r" needs an about`}},
		"unknown scope":    {swap("scope: s}", "scope: q}"), []string{`box "sell" is in scope "q", which doesn't exist (did you mean "s"?); scopes: s`}},
		"unknown value":    {swap("name: Loaf,", "name: Loaf, origin: bought,"), []string{`box "loaf": origin is "bought"; use one of: made, given, outside`}},
		"not a flag":       {swap("name: Baker", "name: Baker, outside: maybe"), []string{`box "baker": outside must be true or false`}},
		"no name":          {swap("name: Baker", "outside: true"), []string{`box "baker" needs a name`}},
		"empty":            {swap("trigger: someone pays", "trigger: "), []string{`"trigger" is empty; fill it in or leave it out`}},
		"blank":            {swap("trigger: someone pays", "trigger: ' '"), []string{`trigger must be a text, and not an empty one`}},
		"text for list":    {swap("measure: loaves a day", "measure: [a, b]"), []string{`measure must be a text`}},
		"id twice":         {swap("id: l5", "id: l4"), []string{`shop.yaml:15: the id "l4" is taken by a link at shop.yaml:14; every box, link and pin needs its own`}},
		"pin takes a box's id": {
			swap("id: r,", "id: sell,"), []string{`the id "sell" is taken by a box`},
		},
		"bad id":         {swap("id: l5", "id: 'l 5'"), []string{`a link has the id "l 5"; it needs one of letters`}},
		"field twice":    {swap("name: Baker", "name: Baker, name: Cook"), []string{`shop.yaml:6: a box says "name" twice`}},
		"alias":          {swap("name: Baker}", "name: &n Baker}\n  - {id: b2, plane: who, name: *n}"), []string{`"name" points at another place in the file; write it out`}},
		"two documents":  {shop + "---\ntitle: More\n", []string{`shop.yaml: holds more than one document`}},
		"no yaml":        {"nodes: [", []string{`shop.yaml: yaml:`}},
		"nothing in it":  {"", []string{`shop.yaml: the file is empty`}},
		"not a mapping":  {"- a\n", []string{`shop.yaml:1: the file must be a set of fields`}},
		"unknown closes": {shop + "  - {id: q, kind: question, about: [sold], text: 'How much?', closes: [mesure]}\n", []string{`pin "q" closes "mesure", which is no gap of what it is about (did you mean "measure"?); use one of: served, measure, wanted`}},
		"closes a state without its name": {
			shop + "  - {id: q, kind: question, about: [loaf], text: 'How?', closes: [state]}\n",
			[]string{`pin "q" closes "state", which is no gap`, "state paid"},
		},
		"fact about nothing": {shop + "facts: [{about: l9, where: live, at: 1, seen: confirmed}]\n", []string{`a fact is about "l9", which is no box or link`}},
		"unknown sighting":   {shop + "facts: [{about: l2, where: live, at: 1, seen: gone}]\n", []string{`seen is "gone"; use one of: confirmed, missing, unexpected`}},
		"no moment":          {shop + "facts: [{about: l2, where: live, at: soon, seen: missing}]\n", []string{`"soon" is no moment; use a step (3) or a date`}},
		"steps and dates":    {shop + "facts: [{about: l2, where: live, at: 1, seen: missing}, {about: l2, where: live, at: 2026-12-25, seen: missing}]\n", []string{`use steps or dates, not both`}},
		"all at once": {
			strings.NewReplacer("kind: serves", "kind: servs", "to: loaf, effect", "to: loav, effect").Replace(shop),
			[]string{`"servs" is no kind of link`, `goes to "loav"`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := Open(fstest.MapFS{"shop.yaml": {Data: []byte(c.text)}})
			if errs := (Errors{}); !errors.As(err, &errs) {
				t.Fatalf("got %v, want Errors", err)
			}
			for _, want := range c.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("got:\n%v\nwant in it:\n%s", err, want)
				}
			}
		})
	}
}

func TestFilesMakeNoDifference(t *testing.T) {
	t.Parallel()
	whole := parse(t, shop)
	head, rest, _ := strings.Cut(shop, "links:\n")
	ls, ps, _ := strings.Cut(rest, "pins:\n")
	split, err := Open(fstest.MapFS{
		"b.yaml":         {Data: []byte(head)},
		"a/links.yml":    {Data: []byte("links:\n" + ls)},
		"a/rules.json":   {Data: []byte(`{"pins": [{"no": "pays tomorrow", "ok": "paid in cash", "text": "No bread on credit", "about": ["sell"], "kind": "rule", "id": "r"}]}`)},
		"a/README.md":    {Data: []byte("not ours")},
		"notes/idea.txt": {Data: []byte("nor this")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if ps == "" || whole.Version() != split.Version() {
		t.Errorf("the same content has versions %s and %s", whole.Version(), split.Version())
	}
	if c := split.Compare(whole); len(c) != 0 {
		t.Errorf("the same content differs: %v", c)
	}
	if parse(t, strings.Replace(shop, "a day", "an hour", 1)).Version() == whole.Version() {
		t.Error("other content has the same version")
	}
	if _, err := Open(fstest.MapFS{"README.md": {Data: []byte("x")}}); err == nil {
		t.Error("a folder without an ontology opened")
	}
}

func TestTextStaysAsWritten(t *testing.T) {
	t.Parallel()
	g := parse(t, "nodes: [{id: a, plane: exists, name: 007, states: [on, off, 1.10], keep: 2026-12-25}]")
	a, _ := g.Get("a")
	same(t, "texts", append([]string{a.Name(), a.Text("keep")}, a.List("states")...), []string{"007", "2026-12-25", "on", "off", "1.10"})
}

func TestGetAndResolve(t *testing.T) {
	t.Parallel()
	g := example(t, "blood-bank")
	for name, want := range map[string]string{"h6": "h6", "Issue units": "h6", "issue UNITS": "h6", "compatibility": "t7", "Match": "t6"} {
		if id, err := g.Resolve(name); err != nil || id != want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", name, id, err, want)
		}
	}
	for name, want := range map[string]string{
		"units":        `"units" can be more than one: Match units to request (h5), Issue units (h6); use the id`,
		"Issue unitts": `nothing is called "Issue unitts" (did you mean "Issue units"?)`,
		"":             `nothing is called ""`,
	} {
		if id, err := g.Resolve(name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Resolve(%q) = %q, %v; want %q", name, id, err, want)
		}
	}
	if _, ok := g.Get("h66"); ok {
		t.Error("got something that isn't there")
	}
	if n := len(g.Links("h6")); n != 6 {
		t.Errorf("Issue units has %d links, want 6", n)
	}
	if p := g.Pins("h6"); len(p) != 1 || p[0].ID != "q2" {
		t.Errorf("pins of Issue units: %v", p)
	}
}

func TestFind(t *testing.T) {
	t.Parallel()
	g := example(t, "blood-bank")
	for name, c := range map[string]struct {
		q    Query
		want []string
	}{
		"by words in any case":  {Query{Class: Box, Words: "EXPIRY passes"}, []string{"h7"}},
		"by plane and scope":    {Query{Kind: "exists", Scope: "s1"}, []string{"t1", "t2", "t4"}},
		"by standing":           {Query{Class: Box, Standing: "checked", Scope: "s2"}, []string{"h8"}},
		"links by kind and end": {Query{Kind: "owns", Words: "t6"}, []string{"l61"}},
		"rules":                 {Query{Kind: "rule", Words: "closest to expiry"}, []string{"r3"}},
		"nothing":               {Query{Words: "zeppelin"}, []string{}},
	} {
		found, err := g.Find(c.q)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		got := []string{}
		for _, it := range found {
			got = append(got, it.ID)
		}
		same(t, name, got, c.want)
	}
	for want, q := range map[string]Query{
		`"exist" is no kind (did you mean "exists"?); use one of: why`: {Kind: "exist"},
		`"serves" is no kind; use one of: why, who`:                    {Class: Box, Kind: "serves"},
		`"s9" is no scope (did you mean`:                               {Scope: "s9"},
		`"node" is no class; use one of: box, link, pin`:               {Class: "node"},
		`"sure" is no standing; use one of: assumed`:                   {Standing: "sure"},
	} {
		if _, err := g.Find(q); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Find(%v) = %v, want %q", q, err, want)
		}
	}
}

func TestLook(t *testing.T) {
	t.Parallel()
	g := parse(t, shop+`facts:
  - {about: l2, where: live, at: 2026-12-02, seen: missing}
  - {about: l2, where: live, at: 2026-12-01, seen: confirmed}
  - {about: l2, where: test, at: 2026-12-01T10:00:00Z, seen: unexpected, value: 3 of 4}
`)
	seen := func(id, where, until string) string {
		v, err := g.View(where, until)
		if err != nil {
			t.Fatal(err)
		}
		return g.Look(id, v).Seen
	}
	same(t, "seen", []string{seen("l2", "live", ""), seen("l2", "live", "2026-12-01"), seen("l2", "live", "2026-11-01"), seen("l2", "test", ""), seen("l3", "live", "")},
		[]string{"missing", "confirmed", Planned, "unexpected", Planned})
	for _, bad := range [][2]string{{"lve", ""}, {"live", "soon"}, {"live", "4"}} {
		if _, err := g.View(bad[0], bad[1]); err == nil {
			t.Errorf("View(%q, %q) is fine", bad[0], bad[1])
		}
	}
	v, _ := g.View("test", "")
	same(t, "gaps", keys(g.OpenGaps(v)), []string{"l2: unexpected"})
}

// TestImports keeps the engine a library that knows nothing about its host,
// through whatever it imports; depguard guards what it names itself.
func TestImports(t *testing.T) {
	t.Parallel()
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	const module = "github.com/JairJosafath/thopus/"
	for dep := range strings.FieldsSeq(string(out)) {
		first, _, _ := strings.Cut(dep, "/")
		if dep == module+"internal/ontology" || dep == "go.yaml.in/yaml/v3" {
			continue
		}
		if strings.Contains(first, ".") || dep == "net" || dep == "net/http" || dep == "os/exec" {
			t.Errorf("the engine links %s; it may use the standard library without the network, and go.yaml.in/yaml/v3", dep)
		}
	}
}
