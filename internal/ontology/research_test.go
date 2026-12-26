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
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The research wrote its ideas as one file each, with planes, ids for links
// and a part as a box (testdata/README.md). This reads such a file into the
// model, in the engine's words, so that the engine answers for real ideas and
// not only for those made up in a test.

const (
	examplesDir = "testdata/examples"
	domainsDir  = "../../docs/plans/done/ontology/domains"
)

type researchFile struct {
	Nodes, Links, Pins, Facts []map[string]yaml.Node
}

var researchPlanes = map[string]string{"why": goal, "who": actor, "happens": action, "exists": thing, "build": unit}

// research is the ontology a research file holds. Links to and from the parts
// are turned round, as a Unit has no file to write them in. What the engine
// has no word for goes in a box's text, and is dropped from a link or a pin.
func research(t testing.TB, text string) Ontology {
	t.Helper()
	var in researchFile
	if err := yaml.Unmarshal([]byte(text), &in); err != nil {
		t.Fatal(err)
	}
	var o Ontology
	take := func(m map[string]yaml.Node, key string) string {
		n := m[key]
		delete(m, key)
		return n.Value
	}
	list := func(m map[string]yaml.Node, key string) []string {
		n := m[key]
		delete(m, key)
		out := make([]string, 0, len(n.Content))
		for _, one := range n.Content {
			out = append(out, one.Value)
		}
		return out
	}
	fill := func(it *Item, m map[string]yaml.Node) {
		it.Fields = map[string]any{}
		types := map[string]fieldType{}
		for _, d := range fieldsOf(it.Class, it.Kind) {
			types[d.Name] = d.Type + 1
		}
		var more []string
		for _, key := range sortedKeys(m) {
			n := m[key]
			switch {
			case types[key] == 0 && n.Value != "false" && key != textField:
				more = append(more, key+": "+n.Value+strings.Join(list(m, key), ", "))
			case types[key] == flagType+1:
				it.Fields[key] = n.Value == "true"
			case types[key] == listType+1:
				it.Fields[key] = list(m, key)
			case types[key] != 0:
				it.Fields[key] = n.Value
			}
		}
		if it.Class == Box && len(more) > 0 {
			it.Fields[textField] = strings.TrimSpace(it.Text(textField) + " " + strings.Join(more, "; "))
		}
		if it.is(fromElsewhere) && it.Text(whyField) == "" {
			it.Fields[whyField] = "the research doesn't say"
		}
	}
	for _, m := range in.Nodes {
		it := Item{Class: Box, ID: take(m, "id"), Kind: researchPlanes[take(m, "plane")]}
		fill(&it, m)
		o.Items = append(o.Items, it)
	}
	for _, m := range in.Links {
		it := Item{Class: Link, ID: take(m, "id"), Kind: take(m, "kind"), From: take(m, "from"), To: take(m, "to")}
		if turned := map[string]string{"performs": performedBy, "owns": keptBy}[it.Kind]; turned != "" {
			it.Kind, it.From, it.To = turned, it.To, it.From
		}
		fill(&it, m)
		if it.Kind == relates {
			for field, unsaid := range map[string]string{verbField: relates, affectsField: hitsFrom} {
				if it.Text(field) == "" {
					it.Fields[field] = unsaid
				}
			}
		}
		o.Items = append(o.Items, it)
	}
	for _, m := range in.Pins {
		it := Item{Class: Pin, ID: take(m, "id"), Kind: take(m, "kind"), About: list(m, "about")}
		fill(&it, m)
		o.Items = append(o.Items, it)
	}
	for i, m := range in.Facts {
		s := Sighting{About: take(m, "about"), Where: take(m, "where"), At: take(m, "at"), Seen: take(m, "seen"),
			Value: take(m, "value"), Because: take(m, "because"), Say: take(m, "say"), Near: list(m, "near")}
		if s.Seen == unplanned {
			s.ID = "u" + string(rune('1'+i))
		}
		o.Seen = append(o.Seen, s)
	}
	return o
}

// parse opens an ontology written in a test, in the research's form.
func parse(t testing.TB, text string) *Graph {
	t.Helper()
	g, err := New(research(t, text))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func openResearch(t testing.TB, dir, name string) *Graph {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return parse(t, string(raw))
}

func example(t testing.TB, name string) *Graph {
	t.Helper()
	return openResearch(t, examplesDir, name)
}

func researchNames(t testing.TB, dir string, want int) []string {
	t.Helper()
	files, err := fs.Glob(os.DirFS(dir), "*.json")
	if err != nil || len(files) != want {
		t.Fatalf("want %d files in %s, got %v, %v", want, dir, files, err)
	}
	for i := range files {
		files[i] = strings.TrimSuffix(files[i], ".json")
	}
	return files
}

// exampleNames are the six examples and four versions of the deposit example.
func exampleNames(t testing.TB) []string {
	t.Helper()
	return researchNames(t, examplesDir, 10)
}

// asThePrototype leaves out the one check the prototype didn't have, what two
// parts send each other (#812), after holding it to the links of the graph:
// each use without a rule about it is one gap.
func asThePrototype(t *testing.T, g *Graph, gaps []Gap) []Gap {
	t.Helper()
	var want, got []string
	for _, it := range g.o.Items {
		if it.Class == Link && it.Kind == uses && !slices.ContainsFunc(g.Pins(it.ID), func(p Item) bool { return p.Kind == rule }) {
			want = append(want, it.ID)
		}
	}
	left := slices.DeleteFunc(slices.Clone(gaps), func(one Gap) bool {
		if one.Key == "messages" {
			got = append(got, one.About)
		}
		return one.Key == "messages"
	})
	slices.Sort(want)
	slices.Sort(got)
	same(t, "uses nothing is said about", got, want)
	return left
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
			if len(g.Ontology().Seen) > 0 {
				if v, err = g.View("live", "4"); err != nil {
					t.Fatal(err)
				}
			}
			for _, one := range asThePrototype(t, g, g.OpenGaps(v)) {
				got = append(got, string(one.Sort)+" "+one.About+" "+one.Text)
			}
			same(t, "gaps", got, want)
		})
	}
}

// TestFiveDomains holds the five unlike domains of #802 to what their own
// check.js says of them: nothing refused, and these gaps, questions and things
// seen but never planned (docs/plans/done/ontology/five-domains.md).
func TestFiveDomains(t *testing.T) {
	t.Parallel()
	want := map[string][]string{
		"bridge-evening":   {"question Q1", "question Q2", "reality unplanned u1"},
		"custody-calendar": {"question Q1", "question Q2", "reality unplanned u1"},
		"dutch-objection":  {"question Q1", "question Q2", "question Q3", "reality unplanned u1"},
		"food-label": {
			"gap print: Serves no goal, and leads to nothing that does",
			"gap sell: Serves no goal, and leads to nothing that does",
			"question Q1", "question Q2", "reality unplanned u1",
		},
		"shared-kiln": {"question Q1", "question Q2", "reality unplanned u1", "reality unplanned u2"},
	}
	for _, name := range researchNames(t, domainsDir, len(want)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := openResearch(t, domainsDir, name)
			v, err := g.View("live", "")
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, one := range asThePrototype(t, g, g.OpenGaps(v)) {
				switch one.Sort {
				case SortQuestion:
					got = append(got, "question "+one.About)
				case SortReality:
					got = append(got, "reality "+one.Key)
				default:
					got = append(got, "gap "+one.About+": "+one.Text)
				}
			}
			slices.Sort(got)
			same(t, "gaps", got, want[name])
		})
	}
}
