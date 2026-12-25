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

func TestOpenTextsReadsWhatOpenPartlyReads(t *testing.T) {
	t.Parallel()
	texts := map[string]string{
		"stock.md":   "---\nkind: Thing\ncore: thing\nname: stock\nlinks: [{to: api, as: kept by}]\n---\n",
		"reserve.md": "---\nkind: Step\ncore: action\nname: reserve\nlinks: [{to: stok, as: changes}]\n---\n",
		"loose.md":   "no front matter",
	}
	fsys := fstest.MapFS{}
	for name, text := range texts {
		fsys[name] = &fstest.MapFile{Data: []byte(text)}
	}
	want, wantWrong, err := OpenPartly(fsys, Unit{Name: "api"})
	if err != nil {
		t.Fatal(err)
	}
	got, wrong := OpenTexts(texts, Unit{Name: "api"})
	if got.Version() != want.Version() || wrong.Error() != wantWrong.Error() || len(wrong) != 2 {
		t.Errorf("OpenTexts() says %q, OpenPartly %q", wrong, wantWrong)
	}
}

// What is wrong stays the same mistake when the names it could have been
// change, and another one when it is about something else.
func TestSameErrorWhateverElseThereIs(t *testing.T) {
	t.Parallel()
	open := func(link string, more ...string) Error {
		texts := map[string]string{"a.md": "---\n" + link + "\n---\n"}
		for _, name := range more {
			texts[name+".md"] = "---\nkind: Thing\ncore: thing\nname: " + name + "\n---\n"
		}
		_, wrong := OpenTexts(texts)
		if len(wrong) != 1 {
			t.Fatalf("%q: %v", link, wrong)
		}
		return wrong[0]
	}
	const link = "kind: Step\ncore: action\nname: a\nlinks: [{to: stok, as: changes}]"
	alone, near := open(link), open(link, "stock", "stack")
	if alone.Text == near.Text || alone.Same() != near.Same() {
		t.Errorf("not the same mistake:\n%s\n%s", alone, near)
	}
	if other := open("kind: Step\ncore: action\nname: a\nlinks: [{to: shelf, as: changes}]"); other.Same() == alone.Same() {
		t.Errorf("the same mistake: %s and %s", other, alone)
	}
}
