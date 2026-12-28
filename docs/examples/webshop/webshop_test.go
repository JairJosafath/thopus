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

package webshop

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/JairJosafath/thopus/internal/drawing"
	"github.com/JairJosafath/thopus/internal/drawing/view"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ontology"
)

// The test lies beside what it reads, so a change to a file here selects it.
// After one: go test ./docs/examples/webshop -update
// Then take the pictures of the UI again (ui/scripts/docs-shots.mjs).
var update = flag.Bool("update", false, "write what the docs show of the example again")

const (
	example  = "."
	pictures = "pictures"
)

// units are the webshop's Units, as config/samples/webshop/story.yaml has them,
// with the one use that the payments need.
func units() []ontology.Unit {
	return []ontology.Unit{
		{Name: "catalog-api"},
		{Name: "orders-api", Uses: []string{"catalog-api"}},
		{Name: "payments-worker", Uses: []string{"orders-api"}},
		{Name: "storefront", Uses: []string{"catalog-api", "orders-api"}},
	}
}

func read(t *testing.T, folder, ext string) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(example, folder, "*"+ext))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no files in %s: %v", folder, err)
	}
	files := map[string]string{}
	for _, p := range paths {
		text, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		files[folder+"/"+filepath.Base(p)] = string(text)
	}
	return files
}

func golden(t *testing.T, path string, got []byte) {
	t.Helper()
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
		t.Errorf("%s isn't what thopus makes of the example; look at the new one, then run the test with -update", path)
	}
}

// The example is right, and lacks only what the pages say it lacks. What the UI
// draws of it is status.json.
func TestWebshopIsWhatThePagesSay(t *testing.T) {
	t.Parallel()
	files, err := model.ParseContextDir(read(t, "context", ".md"), "context")
	if err != nil {
		t.Fatal(err)
	}
	seen, wrong := ontology.ReadSeen(read(t, "seen", ".yaml"))
	if len(wrong) > 0 {
		t.Fatal(wrong)
	}
	reading := model.ReadContext(files, units())
	status := reading.Status()
	if status.Wrong > 0 {
		t.Errorf("%d files have a mistake:\n%s", status.Wrong, reading.GapsFile("webshop"))
	}
	if status.Gaps != 3 {
		t.Errorf("the pages say that one thing is missing and two questions are open:\n%s", reading.GapsFile("webshop"))
	}
	questions := reading.Questions()
	asked := make([]map[string]string, 0, len(questions))
	for _, q := range questions {
		asked = append(asked, map[string]string{
			"kind": q.Kind, "name": q.Name, "question": q.Question, "recommend": q.Recommend, "why": q.Why,
		})
	}
	out, err := json.MarshalIndent(map[string]any{
		"units": unitsOf(units()), "context": status.Items, "contextSeen": seenStatus(seen), "needsYou": asked,
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	golden(t, example+"/status.json", append(out, '\n'))
}

// unitsOf are the Units and what each uses, for the UI.
func unitsOf(units []ontology.Unit) []map[string]any {
	out := make([]map[string]any, 0, len(units))
	for _, u := range units {
		out = append(out, map[string]any{"name": u.Name, "uses": append([]string{}, u.Uses...)})
	}
	return out
}

// seenStatus is what was seen under the names status.contextSeen has.
func seenStatus(seen []ontology.Sighting) []map[string]string {
	out := make([]map[string]string, 0, len(seen))
	for _, s := range seen {
		out = append(out, map[string]string{
			"about": s.About, "seen": s.Seen, "where": s.Where, "at": s.At, "commit": s.Commit, "run": s.Run,
		})
	}
	return out
}

// The diagrams on the pages are drawn from the example, light and dark.
func TestWebshopDiagrams(t *testing.T) {
	t.Parallel()
	folder := ontology.Files{}
	for p, text := range read(t, "context", ".md") {
		folder[filepath.Base(p)] = text
	}
	g, errs := ontology.OpenTexts(folder, units()...)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	all := view.All(g, nil)
	names := map[string]string{
		"containers": "software", "data": "data", "states/order": "states", "kubernetes": "cluster",
	}
	for id, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			i := slices.IndexFunc(all, func(v view.View) bool { return v.ID == id })
			if i < 0 {
				t.Fatal("no such diagram")
			}
			for suffix, theme := range map[string]drawing.Theme{"": drawing.Light, "-dark": drawing.Dark} {
				file, err := all[i].Draw(theme)
				if err != nil {
					t.Fatal(err)
				}
				golden(t, filepath.Join(pictures, name+suffix+".svg"), file.SVG)
			}
		})
	}
}
