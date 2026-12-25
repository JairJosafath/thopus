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
	"testing"
	"testing/fstest"
)

// FuzzOpen feeds the reader files nobody would write: it refuses them, and
// whatever it opens can be asked everything.
func FuzzOpen(f *testing.F) {
	for _, file := range mdFiles(mdShop) {
		f.Add(string(file.Data))
	}
	for _, front := range []string{"", "# nothing", "null", "core: rule\nabout: {a: b}", "core: goal\nlinks: [a, null, [b], {? [c] : d}]", "links: {a: b}"} {
		f.Add("---\nkind: A\nname: a\n" + front + "\n---\ntext")
	}
	f.Fuzz(func(t *testing.T, text string) {
		files := fstest.MapFS{"a.md": {Data: []byte(text)}, "b.md": {Data: []byte("---\n{kind: B, name: b}\n---\n")}}
		units, err := UnitsNamed(files)
		if err != nil {
			t.Fatal(err)
		}
		g, errs, err := OpenPartly(files, units...)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Open(files, units...); (err == nil) != (len(errs) == 0) {
			t.Errorf("one says %v and the other %v", err, errs)
		}
		g.Gaps(View{})
		for _, it := range g.Ontology().Items {
			g.Line(it.ID)
			g.TraceText(g.Trace(it.ID, Breaks, 0))
			g.Trace(it.ID, Rests, 0)
			if s, err := g.Slice(it.ID, 500); err == nil && !s.Over && len(s.Text) > 500 {
				t.Errorf("a slice of %d bytes in a budget of 500", len(s.Text))
			}
		}
		if c := g.Compare(g); len(c) > 0 {
			t.Errorf("it differs from itself: %v", c)
		}
	})
}
