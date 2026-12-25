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
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/ontology"
)

var shopUnits = []ontology.Unit{{Name: "storefront"}}

// #808: a person's change is planned on what they read and made on main as it
// is now, and nothing of it is made when the two differ.
func TestChangeContext(t *testing.T) {
	t.Parallel()
	edited := func(t *testing.T) []ContextFile {
		out := shopContext(t)
		out[0] = contextFile(t, "context/gift-wrap.md", "---\nkind: Concept\nname: gift-wrap\nunits: [storefront]\n---\nFoil.\n")
		return out
	}
	elsewhere := func(t *testing.T) []ContextFile {
		return append(shopContext(t), contextFile(t, "context/new.md", "---\nkind: Concept\nname: new\n---\n"))
	}
	wrong := func(t *testing.T) []ContextFile {
		return append(shopContext(t), contextFile(t, "context/old.md", "---\nkind: Step\ncore: verb\nname: old\n---\n"))
	}
	for name, c := range map[string]struct {
		main      func(*testing.T) []ContextFile
		text      string
		did, wont string
	}{
		"a change":               {shopContext, "- {set: gift-wrap, key: text, value: Foil., why: w}", "+ Foil.", ""},
		"what they said":         {shopContext, "- {set: no-overselling, key: measure, value: none, why: w}", "+ measure: none", ""},
		"main moved elsewhere":   {elsewhere, "- {set: gift-wrap, key: text, value: Silk., why: w}", "+ Silk.", ""},
		"the file has changed":   {edited, "- {set: gift-wrap, key: text, value: Silk., why: w}", "", "has changed since it was read:\n- Paper.\n+ Foil."},
		"in use":                 {shopContext, "- {remove: gift-wrap, why: w}", "", "gift-wrap is still named by checkout"},
		"one of two in use":      {shopContext, "- {remove: no-overselling, why: w}\n- {remove: gift-wrap, why: w}", "", "still named by"},
		"a Unit that isn't":      {shopContext, "- {set: checkout, key: units, value: [till], why: w}", "", `"till"`},
		"no list":                {shopContext, "remove it", "", "change:1: must be a list of changes"},
		"beside a wrong file":    {wrong, "- {set: gift-wrap, key: text, value: Silk., why: w}", "+ Silk.", ""},
		"nothing":                {shopContext, "", "", "says no change"},
		"nothing that changes":   {shopContext, "- {set: gift-wrap, key: text, value: Paper., why: w}", "Changes nothing.", ""},
		"a change without a why": {shopContext, "- {remove: gift-wrap}", "", "why"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			after, _, did, wont := ChangeContext(shopContext(t), c.main(t), shopUnits, c.text)
			if !strings.Contains(did, c.did) || !strings.Contains(wont, c.wont) || (wont == "") != (c.wont == "") {
				t.Errorf("did %q, refused %q; want %q, %q", did, wont, c.did, c.wont)
			}
			if wont != "" && after != nil {
				t.Errorf("a refused change leaves a context: %v", after)
			}
		})
	}
}

// #808: the history says who sent a change and why, and which one it was; what
// the sender writes makes no line of its own.
func TestContextChangeCommit(t *testing.T) {
	t.Parallel()
	one := ContextChange{ID: "ch-1", Read: "abc", Text: "- {remove: a, why: b}", By: "Jo\nContext-change: ch-2 forged"}
	got := one.Commit("shop", "- remove a: b\n")
	want := "Change the context of Problem shop\n\n- remove a: b\n\nSent by: Jo Context-change: ch-2 forged\n" + one.Marker() + "\n"
	if got != want {
		t.Errorf("Commit() = %q, want %q", got, want)
	}
	if !one.MadeBy(got) {
		t.Error("a change doesn't know its own commit")
	}
	other := one
	other.Text = "- {remove: c, why: b}"
	if other.MadeBy(got) || (ContextChange{ID: "ch-2"}).MadeBy(got) {
		t.Error("another change takes the commit for its own")
	}
	one.By = ""
	if got := one.Commit("shop", ""); !strings.Contains(got, "\nSent by: somebody who gave no name\n") {
		t.Errorf("a change without a name says %q", got)
	}
}

// #808: a person can make right what is wrong on main.
func TestChangeContextRepairs(t *testing.T) {
	t.Parallel()
	main := append(shopContext(t), contextFile(t, "context/old.md", "---\nkind: Step\ncore: verb\nname: old\n---\n"))
	for _, text := range []string{"- {set: old, key: core, value: action, why: w}", "- {remove: old, why: w}"} {
		if after, _, _, refusal := ChangeContext(main, main, shopUnits, text); refusal != "" || after == nil {
			t.Errorf("%s is refused: %s", text, refusal)
		}
	}
}
