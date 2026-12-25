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

package model

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

const cartContext = `---
kind: Concept
name: cart
links:
  - {to: stock, as: reserves}
  - {to: orders-api, as: built-by}
units: [orders-api, storefront]
---
A customer's cart holds items until checkout; it reserves stock.
`

func contextFile(t *testing.T, path, text string) ContextFile {
	t.Helper()
	f, err := ParseContextFile(path, text)
	if err != nil {
		t.Fatalf("ParseContextFile(%s) = %v", path, err)
	}
	return f
}

func TestParseContextFile(t *testing.T) {
	t.Parallel()
	f := contextFile(t, "plan/context/cart.md", cartContext)
	if f.Kind != "Concept" || f.Name != "cart" || f.Text != cartContext ||
		!slices.Equal(f.Units, []string{"orders-api", "storefront"}) ||
		!slices.Equal(f.Links, []ContextLink{{"stock", "reserves"}, {"orders-api", "built-by"}}) {
		t.Errorf("ParseContextFile() = %+v", f)
	}
	open := contextFile(t, "context/x.md", "---\nkind: Flibbertigibbet\nname: x\nmood: unknown to thopus\n---\n")
	if open.Kind != "Flibbertigibbet" {
		t.Errorf("an open kind and an open key: %+v", open)
	}

	for _, tc := range []struct{ name, path, text, want string }{
		{"no front matter", "context/cart.md", "A cart.\n", "starts with front matter"},
		{"unclosed", "context/cart.md", "---\nkind: Concept\nname: cart\n", "no closing ---"},
		{"no kind", "context/cart.md", "---\nname: cart\n---\n", "no kind"},
		{"a kind of two words", "context/cart.md", "---\nkind: Big Idea\nname: cart\n---\n", "not one word"},
		{"another name", "context/cart.md", "---\nkind: Concept\nname: basket\n---\n", `name "basket" is not`},
		{"no name", "context/cart.md", "---\nkind: Concept\n---\n", `name "" is not`},
		{"a bad file name", "context/Cart.md", "---\nkind: Concept\nname: Cart\n---\n", "the file's name"},
		{"not markdown", "context/cart.txt", "---\nkind: Concept\nname: cart\n---\n", "named <name>.md"},
		{"a link to nothing", "context/cart.md", "---\nkind: Concept\nname: cart\nlinks: [{as: x}]\n---\n", "no to:"},
		{"bad YAML", "context/cart.md", "---\nkind: [\nname: cart\n---\n", "front matter"},
		{"too long", "context/cart.md", "---\nkind: Concept\nname: cart\n---\n" + strings.Repeat("x", MaxContextFileBytes), "at most"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseContextFile(tc.path, tc.text); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("ParseContextFile() = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestParsePlanReadsItsContext(t *testing.T) {
	t.Parallel()
	plan, err := ParsePlan(map[string]string{PlanModelFile: "", "plan/context/cart.md": cartContext,
		"plan/context/.keep": "", "context/old.md": "not the plan's"})
	if err != nil || len(plan.Context) != 1 || plan.Context[0].Name != "cart" {
		t.Fatalf("ParsePlan() = %+v, %v", plan.Context, err)
	}
	_, err = ParsePlan(map[string]string{PlanModelFile: "", "plan/context/cart.md": "A cart.\n"})
	if err == nil || !strings.Contains(err.Error(), "plan/context/cart.md: ") {
		t.Errorf("ParsePlan() of a malformed file = %v, want it named", err)
	}
}

func TestCheckContext(t *testing.T) {
	t.Parallel()
	units := []string{"orders-api", "storefront"}
	stock := "---\nkind: Concept\nname: stock\n---\n"
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"a whole context", map[string]string{"context/cart.md": cartContext, "context/stock.md": stock}, nil},
		{"a link to nothing", map[string]string{"context/cart.md": cartContext},
			[]string{`context/cart.md: links to "stock", which is neither`}},
		{"a unit of another problem", map[string]string{"context/stock.md": "---\nkind: Concept\nname: stock\nunits: [billing]\n---\n"},
			[]string{`context/stock.md: units: names "billing"`}},
		{"a file named like a unit", map[string]string{"context/storefront.md": "---\nkind: Actor\nname: storefront\n---\n"},
			[]string{"context/storefront.md: is named like Unit storefront"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files, err := ParseContextDir(tc.files, ContextDir)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, r := range CheckContext(files, units) {
				got = append(got, r.String())
			}
			if len(got) != len(tc.want) {
				t.Fatalf("CheckContext() = %q, want %q", got, tc.want)
			}
			for i := range got {
				if !strings.HasPrefix(got[i], tc.want[i]) {
					t.Errorf("CheckContext()[%d] = %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestCheckPlanChecksTheContextOverMain(t *testing.T) {
	t.Parallel()
	plan := Plan{Objects: []PlanObject{{Kind: KindUnit, Name: "orders-api"}, {Kind: KindUnit, Name: "storefront"}},
		Context: []ContextFile{contextFile(t, "plan/context/cart.md", cartContext)}}
	var refusals []Refusal
	refuse := func(subject, format string, args ...any) { refusals = append(refusals, Refusal{subject, format}) }
	checkPlanContext(plan, CurrentModel{}, refuse)
	if len(refusals) != 1 || refusals[0].Subject != "plan/context/cart.md" {
		t.Errorf("without main's stock: %v", refusals)
	}
	refusals = nil
	main := []ContextFile{contextFile(t, "context/stock.md", "---\nkind: Concept\nname: stock\n---\n")}
	checkPlanContext(plan, CurrentModel{Context: main}, refuse)
	if len(refusals) != 0 {
		t.Errorf("with main's stock: %v", refusals)
	}
}

func TestContextAfterRewritesByName(t *testing.T) {
	t.Parallel()
	old := contextFile(t, "context/cart.md", "---\nkind: Concept\nname: cart\n---\nOld.\n")
	stock := contextFile(t, "context/stock.md", "---\nkind: Concept\nname: stock\n---\n")
	merged, refusals := ContextAfter([]ContextFile{stock, old}, []ContextFile{contextFile(t, "plan/context/cart.md", cartContext)}, nil)
	if len(refusals) > 0 || len(merged) != 2 || merged[0].Text != cartContext || merged[1].Name != "stock" {
		t.Errorf("ContextAfter() = %+v, %v", merged, refusals)
	}
}

// A kind thopus never saw goes into the slice as written (#501).
func TestUnitSlicesHoldWhatNamesTheUnitAndOneStepAway(t *testing.T) {
	t.Parallel()
	files, err := ParseContextDir(map[string]string{
		"context/cart.md":      cartContext,
		"context/stock.md":     "---\nkind: Flibbertigibbet\nname: stock\nlinks: [{to: warehouse, as: kept-in}]\n---\nStock is counted nightly.\n",
		"context/warehouse.md": "---\nkind: Place\nname: warehouse\n---\nTwo steps away from the storefront.\n",
		"context/pricing.md":   "---\nkind: Decision\nname: pricing\nunits: [orders-api]\n---\nPrices are in cents.\n",
	}, ContextDir)
	if err != nil {
		t.Fatal(err)
	}
	got := UnitSlices("webshop", files)
	if units := slices.Sorted(maps.Keys(got)); !slices.Equal(units, []string{"orders-api", "storefront"}) {
		t.Fatalf("UnitSlices() has %v", units)
	}
	front := slicesOf(got["storefront"])
	if !slices.Equal(front, []string{"context/cart.md", "context/stock.md"}) {
		t.Errorf("storefront's slice holds %v", front)
	}
	for _, want := range []string{"kind: Flibbertigibbet", "Stock is counted nightly.", "Problem webshop's", "# Linked one step away"} {
		if !strings.Contains(got["storefront"], want) {
			t.Errorf("storefront's slice lacks %q:\n%s", want, got["storefront"])
		}
	}
	if api := slicesOf(got["orders-api"]); !slices.Equal(api, []string{"context/cart.md", "context/pricing.md", "context/stock.md"}) {
		t.Errorf("orders-api's slice holds %v", api)
	}
}

// slicesOf lists the files a slice holds, in order.
func slicesOf(slice string) []string {
	var out []string
	for line := range strings.SplitSeq(slice, "\n") {
		if p, ok := strings.CutPrefix(line, "## "); ok {
			out = append(out, p)
		}
	}
	return out
}

// The Problem page draws the context from its status (#505): the form of
// each file, no text, within the status's limits.
func TestContextGraphKeepsTheFormWithinTheLimits(t *testing.T) {
	t.Parallel()
	cart := contextFile(t, "context/cart.md", cartContext)
	stock := contextFile(t, "context/stock.md", "---\nkind: Flibbertigibbet\nname: stock\n"+
		"links: [{to: cart, as: held-by}, {to: cart, as: held-by}]\nunits: [orders-api, orders-api]\n---\nCounted nightly.\n")
	tests := []struct {
		name      string
		context   []ContextFile
		wantNames []string
		wantTotal int
	}{
		{name: "empty", context: nil, wantNames: []string{}, wantTotal: 0},
		{name: "by name", context: []ContextFile{stock, cart}, wantNames: []string{"cart", "stock"}, wantTotal: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, total := ContextGraph(tt.context)
			names := []string{}
			for _, f := range got {
				names = append(names, f.Name)
				if f.Text != "" || f.Path != "" {
					t.Errorf("ContextGraph() kept %s's text or path", f.Name)
				}
			}
			if !slices.Equal(names, tt.wantNames) || total != tt.wantTotal {
				t.Errorf("ContextGraph() = %v, %d; want %v, %d", names, total, tt.wantNames, tt.wantTotal)
			}
		})
	}

	got, _ := ContextGraph([]ContextFile{cart, stock})
	if got[0].Kind != "Concept" || len(got[0].Links) != 2 || !slices.Equal(got[0].Units, []string{"orders-api", "storefront"}) {
		t.Errorf("cart = %+v", got[0])
	}
	if len(got[1].Links) != 1 || !slices.Equal(got[1].Units, []string{"orders-api"}) {
		t.Errorf("stock keeps a link or a Unit named twice once: %+v", got[1])
	}

	many := make([]ContextFile, 0, MaxStatusContextFiles+6)
	big := ContextFile{Kind: strings.Repeat("K", 80), Name: "big"}
	for i := range 30 {
		big.Links = append(big.Links, ContextLink{To: fmt.Sprintf("n%d", i)})
		big.Units = append(big.Units, fmt.Sprintf("u%d", i))
	}
	many = append(many, big)
	for i := range MaxStatusContextFiles + 5 {
		many = append(many, ContextFile{Kind: "Concept", Name: fmt.Sprintf("c%03d", i)})
	}
	got, total := ContextGraph(many)
	if len(got) != MaxStatusContextFiles || total != MaxStatusContextFiles+6 {
		t.Errorf("ContextGraph() kept %d of %d", len(got), total)
	}
	if got[0].Name != "big" || len(got[0].Kind) > 63 || len(got[0].Links) != MaxStatusContextRefs ||
		len(got[0].Units) != MaxStatusContextRefs {
		t.Errorf("big = kind %d bytes, %d links, %d units", len(got[0].Kind), len(got[0].Links), len(got[0].Units))
	}
}
