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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// noteContexts are contexts of free notes only, by name. The slices main gave
// for them before the budget are in testdata/slices/<name>/<unit>.md.
func noteContexts() map[string]map[string]string {
	note := func(kind, name, front, text string) string {
		return fmt.Sprintf("---\nkind: %s\nname: %s\n%s---\n%s", kind, name, front, text)
	}
	large := map[string]string{}
	for i, size := range []int{9000, 300, 5000, 2500, 700, 4200} {
		name := fmt.Sprintf("n%d", i)
		front := "units: [shop]\n"
		if i == 0 {
			front = "links: [{to: far, as: needs}]\n" + front
		}
		large["context/"+name+".md"] = note("Concept", name, front, strings.Repeat("A line of "+name+".\n", size/14))
	}
	large["context/far.md"] = note("Place", "far", "", "One step away.\n")
	return map[string]map[string]string{
		"small": {
			"context/cart.md":  cartContext,
			"context/stock.md": note("Flibbertigibbet", "stock", "links: [{to: warehouse, as: kept-in}]\n", "Stock is counted nightly.\n\n\n"),
			"context/warehouse.md": note("Place", "warehouse", "mood: \"a key: of its own\"\n",
				"Two steps away.\n"),
			"context/pricing.md": note("Decision", "pricing", "units: [orders-api]\n", "Prices are in cents.\r\nAlways."),
			"context/empty.md":   note("Actor", "empty", "units: [storefront]\nlinks: [{to: storefront}, {to: cart, as: a  few words}]\n", ""),
		},
		"large": large,
	}
}

// goldenSlices are the slices of testdata/slices/<name>, by Unit.
func goldenSlices(t *testing.T, name string) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "slices", name, "*.md"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no golden slices for %s: %v", name, err)
	}
	out := map[string]string{}
	for _, p := range paths {
		text, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[strings.TrimSuffix(filepath.Base(p), ".md")] = string(text)
	}
	return out
}

func contextDir(t *testing.T, files map[string]string) []ContextFile {
	t.Helper()
	out, err := ParseContextDir(files, ContextDir)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A Problem with free notes only gets the slices it got before there was a
// budget, byte for byte (#807).
func TestSlicesOfNotesAreWhatTheyWere(t *testing.T) {
	t.Parallel()
	want := goldenSlices(t, "small")
	got := UnitSlices("webshop", contextDir(t, noteContexts()["small"]))
	if !maps.Equal(got, want) {
		t.Errorf("UnitSlices() = %q\nwant %q", got, want)
	}
}

// Over the budget only the budget's own lines are new: each file that is there
// is there as it was, in the order it was, and the others are named first.
func TestSliceOverTheBudgetHoldsWholeFilesAndNamesTheRest(t *testing.T) {
	t.Parallel()
	was := goldenSlices(t, "large")["shop"]
	got := UnitSlices("webshop", contextDir(t, noteContexts()["large"]))["shop"]
	if len(was) <= MaxSliceBytes || len(got) > MaxSliceBytes {
		t.Fatalf("the slice was %d bytes and is %d, with a budget of %d", len(was), len(got), MaxSliceBytes)
	}
	const opening = "# The context of Unit shop\n\n"
	list, rest, ok := strings.Cut(strings.TrimPrefix(got, opening), "\n\n")
	if !strings.HasPrefix(got, opening+"Left out, ") || !ok {
		t.Fatalf("the slice doesn't open with what it leaves out:\n%.300s", got)
	}
	if !strings.HasSuffix(list, "\n- context/n0.md (9 KiB)") {
		t.Errorf("left out: %s", list)
	}
	section := was[strings.Index(was, "\n## context/n0.md\n"):strings.Index(was, "\n## context/n1.md\n")]
	if want := strings.Replace(was, section, "", 1); opening+rest != want {
		t.Errorf("without its list the slice is not what it was without n0.md:\n%s", got)
	}
}

func TestSliceBudget(t *testing.T) {
	t.Parallel()
	file := func(name, front string, size int) ContextFile {
		text := fmt.Sprintf("---\nkind: Concept\nname: %s\n%s---\n", name, front)
		return contextFile(t, ContextFilePath(name), text+strings.Repeat("One line.\n", max(0, size-len(text))/10))
	}
	own := "units: [shop]\n"
	many := make([]ContextFile, 0, 60)
	for i := range 60 {
		many = append(many, file(fmt.Sprintf("m%02d", i), own, 1000))
	}
	for _, tc := range []struct {
		name    string
		context []ContextFile
		want    []string // the files shown
		says    []string
		lacks   []string
	}{
		{"what names the Unit before what is linked, and small before large", []ContextFile{
			file("a", "links: [{to: tiny, as: x}]\n"+own, 9000), file("b", own, 6000), file("c", own, 5000), file("tiny", "", 100)},
			[]string{"b", "c", "tiny"}, []string{"- context/a.md (9 KiB)\n"}, []string{"only its start"}},
		{"a rule before other files", []ContextFile{
			file("a", own, 8000), file("b", own, 5000), file("z", "core: rule\nok: x\nno: y\n"+own, 9000)},
			[]string{"b", "z"}, []string{"- context/a.md (8 KiB)\n"}, nil},
		{"a file over the budget by itself is cut and says so", []ContextFile{
			file("a", own, 20000), file("b", own, 3000)},
			[]string{"a", "b"}, []string{"- context/a.md (20 KiB, only its start is below)\n"}, nil},
		{"only one such file is cut", []ContextFile{file("a", own, 40000), file("b", own, 20000)},
			[]string{"b"}, []string{"- context/b.md (20 KiB, only its start is below)\n- context/a.md (40 KiB)\n"}, nil},
		{"a long list is counted", many, nil, []string{"\n- and 25 more in context/\n"}, nil},
		{"a file that can't be read is there when a file links to it", append(ReadContextDir(map[string]string{
			"context/bad.md": "no front matter"}, ContextDir), file("a", "links: [{to: bad, as: x}]\n"+own, 100)),
			[]string{"a", "bad"}, []string{"no front matter"}, []string{"Left out"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := UnitSlices("webshop", tc.context)["shop"]
			if len(got) > MaxSliceBytes {
				t.Errorf("the slice has %d bytes", len(got))
			}
			if shown := slicesOf(got); tc.want != nil && !slices.Equal(shown, paths(tc.want)) {
				t.Errorf("the slice shows %v, want %v", shown, tc.want)
			}
			for _, s := range tc.says {
				if !strings.Contains(got, s) {
					t.Errorf("the slice lacks %q:\n%.2500s", s, got)
				}
			}
			for _, s := range tc.lacks {
				if strings.Contains(got, s) {
					t.Errorf("the slice says %q", s)
				}
			}
			// A prompt of 4 KiB has room for the whole list, and for files.
			if head, _, _ := strings.Cut(got, "\n## "); len(head) > LeanSliceLimit/2+300 {
				t.Errorf("the slice opens with %d bytes before its first file", len(head))
			}
		})
	}
}

func paths(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = ContextFilePath(n)
	}
	return out
}

func TestQuoteSlice(t *testing.T) {
	t.Parallel()
	section := func(name string, size int) string {
		return "\n## context/" + name + ".md\n\n" + strings.Repeat("x", size) + "\n"
	}
	const head = "# The context of Unit shop\n\nProblem webshop's files.\n"
	whole := head + section("a", 100) + section("b", 900) + section("c", 50) + sliceLinkedHeading + section("d", 60)
	for _, tc := range []struct {
		name   string
		slice  string
		limit  int
		want   string
		others []string
	}{
		{"one that fits", whole, len(whole), whole, nil},
		{"whole files, and what they leave out", whole, 600,
			strings.TrimRight(head+section("a", 100)+section("c", 50)+sliceLinkedHeading+section("d", 60), "\n"), []string{"context/b.md"}},
		{"no heading above nothing", head + section("a", 100) + sliceLinkedHeading + section("d", 600), 400,
			strings.TrimRight(head+section("a", 100), "\n"), []string{"context/d.md"}},
		{"not one file that fits", head + section("a", 900), 300, (head + section("a", 900))[:300], []string{"context/a.md"}},
		{"no files in it", strings.Repeat("q", 500), 300, strings.Repeat("q", 300), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, others := QuoteSlice(tc.slice, tc.limit)
			if got != tc.want || !slices.Equal(others, tc.others) || len(got) > tc.limit {
				t.Errorf("QuoteSlice() = %q, %v\nwant %q, %v", got, others, tc.want, tc.others)
			}
		})
	}
}
