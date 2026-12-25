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

package example

import (
	"bytes"
	"encoding/xml"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/c4"
	"github.com/JairJosafath/thopus/internal/drawing/easy"
	"github.com/JairJosafath/thopus/internal/drawing/view"
)

// The pictures in docs/notations are what the code draws, byte for byte. After
// a change that means to change them: go test ./internal/drawing/example -update
var update = flag.Bool("update", false, "write the pictures in docs/notations again")

const pictures = "../../../docs/notations/pictures"

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join(pictures, name)
	if *update {
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s isn't what the code draws; look at the new one, then run the test with -update", name)
	}
}

func wellFormed(t *testing.T, svg []byte) {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(svg))
	for {
		if _, err := d.Token(); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatalf("the file is no XML: %v", err)
		}
	}
}

func TestDepositExample(t *testing.T) {
	t.Parallel()
	for _, k := range Kinds(nil) {
		t.Run(k.Name, func(t *testing.T) {
			t.Parallel()
			file, broken, err := k.Draw(drawing.Auto)
			if err != nil || len(broken) > 0 {
				t.Fatalf("the deposit example is refused: %v %v", broken, err)
			}
			golden(t, k.Name+".svg", file.SVG)
			wellFormed(t, file.SVG)
			if err := drawing.Verify(file.SVG); err != nil {
				t.Error(err)
			}
			if !bytes.Contains(file.SVG, []byte(`data-version="`+Version+`"`)) || !bytes.Contains(file.SVG, []byte("Drawn from the ontology at "+Version+".")) {
				t.Error("the drawing doesn't say which version it is from")
			}
			if !strings.Contains(file.Text, "Drawn from the ontology at "+Version+".") {
				t.Error("the text doesn't say which version it is from")
			}
			golden(t, k.Name+".txt", []byte(file.Text))
		})
	}
}

// A part in a cluster calls a function on AWS: both diagrams show the caller,
// the call and the login (#817).
func TestClusterCallsAWS(t *testing.T) {
	t.Parallel()
	g := Prices()
	for id, want := range map[string][]string{
		"kubernetes": {
			"- Price function, on AWS",
			"- CronJob/price-watcher -> ServiceAccount/price-watcher: logs in to AWS as",
			"- CronJob/price-watcher -> Price function: signed HTTPS",
		},
		"aws": {
			"- Price watcher, in Kubernetes",
			"- Price watcher -> AWS Identity and Access Management: cluster token for a role",
			"- Price watcher -> Amazon API Gateway: signed HTTPS",
		},
	} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			all := view.All(g, nil)
			i := slices.IndexFunc(all, func(v view.View) bool { return v.ID == id })
			if i < 0 {
				t.Fatal("no such diagram")
			}
			file, err := all[i].Draw(drawing.Auto)
			if err != nil {
				t.Fatal(err)
			}
			easy, err := all[i].Easy(drawing.Auto)
			if err != nil {
				t.Fatal(err)
			}
			for name, svg := range map[string][]byte{id + "-across.svg": file.SVG, id + "-across-easy.svg": easy.SVG} {
				golden(t, name, svg)
				wellFormed(t, svg)
				if err := drawing.Verify(svg); err != nil {
					t.Errorf("%s: %v", name, err)
				}
			}
			golden(t, id+"-across.txt", []byte(file.Text))
			for _, line := range want {
				if !strings.Contains(file.Text, line+"\n") {
					t.Errorf("the text doesn't say %q:\n%s", line, file.Text)
				}
			}
		})
	}
}

func TestEasyView(t *testing.T) {
	t.Parallel()
	for _, k := range Kinds(nil) {
		t.Run(k.Name, func(t *testing.T) {
			t.Parallel()
			file, broken, err := easy.Draw(k.Easy(), Version, drawing.Auto)
			if err != nil || len(broken) > 0 {
				t.Fatalf("the easy view is refused: %v %v", broken, err)
			}
			golden(t, k.Name+"-easy.svg", file.SVG)
			wellFormed(t, file.SVG)
		})
	}
}

func TestWrongExampleIsRefused(t *testing.T) {
	t.Parallel()
	rules := map[string][]string{
		"c4":         {"technology", "description", "label"},
		"erd":        {"type", "primary-key", "many-to-many"},
		"bpmn":       {"end", "gateway", "message-flow", "connected"},
		"states":     {"trigger", "end", "reachable"},
		"decisions":  {"complete", "overlap"},
		"register":   {"30(1)(a)", "30(1)(d)", "30(1)(f)"},
		"kubernetes": {"name", "direction"},
		"aws":        {"groups", "name"},
	}
	for _, k := range Kinds(nil) {
		want, ok := rules[k.Name]
		if !ok {
			continue // the context diagram has the example of the containers
		}
		t.Run(k.Name, func(t *testing.T) {
			t.Parallel()
			page, broken, err := k.Wrong()
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range want {
				if !slices.ContainsFunc(broken, func(b drawing.Broken) bool { return b.Rule == w }) {
					t.Errorf("it breaks the rule %q, and the check doesn't say so: %v", w, broken)
				}
			}
			svg := drawing.Sample(page)
			golden(t, k.Name+"-wrong.svg", svg)
			if drawing.Verify(svg) == nil {
				t.Error("a wrong example passes as a drawing")
			}
		})
	}
}

// Whatever is changed in the looks of a drawing, the check sees it.
func TestStylingIsChecked(t *testing.T) {
	t.Parallel()
	for _, k := range Kinds(nil) {
		t.Run(k.Name, func(t *testing.T) {
			t.Parallel()
			page, err := k.Page()
			if err != nil {
				t.Fatal(err)
			}
			refused := func(what, rule string) {
				t.Helper()
				if !slices.ContainsFunc(drawing.Check(page, k.Sheet), func(b drawing.Broken) bool { return b.Rule == rule }) {
					t.Errorf("%s: the check doesn't say %q", what, rule)
				}
			}
			if broken := drawing.Check(page, k.Sheet); len(broken) > 0 {
				t.Fatal(broken)
			}
			for i := range page.Shapes {
				s := &page.Shapes[i]
				old := *s
				s.Look.Width += 10
				refused("a heavier "+s.Kind, "styling")
				*s = old
				s.Look.Stroke = drawing.Ink{Name: "other", Light: "#123456", Dark: "#abcdef"}
				refused("another colour for a "+s.Kind, "styling")
				*s = old
				s.Kind = "thing"
				refused("a symbol of no notation", "symbols")
				*s = old
			}
			for i := range page.Lines {
				l := &page.Lines[i]
				old := *l
				l.Look.End, l.Look.Start = drawing.Slash, drawing.Slash
				refused("other ends for a "+l.Kind, "styling")
				*l = old
				l.Look.Dash = "1 1"
				refused("another dash for a "+l.Kind, "styling")
				*l = old
				l.Points = l.Points[:1]
				refused("a line with no way to go", "loose-end")
				*l = old
			}
			if k.Sheet.Legend {
				old := page.Legend
				page.Legend = nil
				refused("no legend", "legend")
				page.Legend = old
			}
		})
	}
}

func TestCourtArrowPointsToTheCourt(t *testing.T) {
	t.Parallel()
	for _, r := range Software().Relations {
		if r.From == "county-court" {
			t.Errorf("the court does nothing with the app: %v", r)
		}
	}
	if !slices.ContainsFunc(Software().Relations, func(r c4.Relation) bool { return r.From == "case-app" && r.To == "county-court" }) {
		t.Error("the app makes the claim pack for the court, and no arrow says so")
	}
}
