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
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// shop is a whole little ontology: no gap in it is open.
const shop = `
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
			if p.Pin != "" && pinKind(p.Pin) == nil || p.With != "" && pinKind(p.With) == nil {
				t.Errorf("check %q reads a pin that doesn't exist", c.Key)
			}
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
			if c.Leak != nil {
				for _, name := range []string{c.Leak.Hides, c.Leak.Reads, c.Leak.Does, c.Leak.Tells} {
					kind(name)
				}
			}
		}
		for _, n := range l.Needs {
			kind(n.Link)
			for _, name := range n.Never {
				kind(name)
			}
		}
	}
	for _, p := range pins {
		for _, c := range p.Checks {
			checked(c, fieldsOf(Pin, p.Name))
		}
	}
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
		"by layer and scope":    {Query{Kind: thing, Scope: "s1"}, []string{"t1", "t2", "t4"}},
		"by standing":           {Query{Class: Box, Standing: "checked", Scope: "s2"}, []string{"h8"}},
		"links by kind and end": {Query{Kind: keptBy, Words: "t6"}, []string{"l61"}},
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
		`"think" is no kind (did you mean "thing"?); use one of: goal`: {Kind: "think"},
		`"serves" is no kind; use one of: goal, actor`:                 {Class: Box, Kind: "serves"},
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
