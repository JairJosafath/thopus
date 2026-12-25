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
package templatelist

import (
	"strings"
	"testing"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// chooseList is a list to choose from; NAME: what is special about it.
func chooseList(t *testing.T) List {
	t.Helper()
	proven := Version{Ref: "v1.0.0", Proof: &Proof{Proven: true, Date: "2026-12-25", Commit: commit1, Release: "0.33.2"}}
	failed := Version{Ref: "v1.0.0", Proof: &Proof{Date: "2026-12-25", Commit: commit1, Release: "0.33.2",
		Failed: []string{"check"}}}
	site, cli := []string{model.TypeStaticSite}, []string{model.TypeCLI}
	return List{Templates: []Template{
		{Name: "slides", Types: site, About: []string{"slide deck", "presentation"}, Versions: []Version{proven}},
		{Name: "paid-game", Types: site, About: []string{"game"}, Needs: []string{"an account"}, Versions: []Version{proven}},
		{Name: "game", Types: site, About: []string{"game"}, Versions: []Version{proven, {Ref: "v2.0.0"}}},
		{Name: "browser-game", Types: site, About: []string{"game", "godot"}, Needs: []string{"a gamepad"},
			Versions: []Version{proven}},
		{Name: "text-game", Types: cli, About: []string{"game"}, Versions: []Version{proven}},
		{Name: "bad-game", Types: site, About: []string{"game"}, Withdrawn: "it mines coins", Versions: []Version{proven}},
		{Name: "failed-game", Types: site, About: []string{"game"}, Versions: []Version{failed}},
		{Name: "new-game", Types: site, About: []string{"game"}, Versions: []Version{{Ref: "v0.1.0"}}},
		{Name: "rules", Types: []string{}, Versions: []Version{proven}},
	}}
}

// Which template of the list is for a part, the best first, and why the
// others are not.
func TestFor816(t *testing.T) {
	t.Parallel()
	list := chooseList(t)
	for name, tt := range map[string]struct {
		unitType, words string
		fit             string
	}{
		"the fewest needs first": {model.TypeStaticSite, "A game about a fox.", "game paid-game browser-game"},
		"the most words first":   {model.TypeStaticSite, "Two Godot games", "browser-game game paid-game"},
		"another type":           {model.TypeCLI, "a game", "text-game"},
		"two words in a row":     {model.TypeStaticSite, "It makes slide decks from notes", "slides"},
		"the words apart":        {model.TypeStaticSite, "a deck of cards that slide", ""},
		"part of another word":   {model.TypeStaticSite, "gameboard and endgame", ""},
		"about something else":   {model.TypeStaticSite, "a page with opening hours", ""},
		"no words":               {model.TypeStaticSite, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var fit []string
			looks := list.For(tt.unitType, tt.words)
			for i, l := range looks {
				if !l.Fits() {
					continue
				}
				if i != len(fit) {
					t.Errorf("%s fits and comes after one that doesn't", l.Template.Name)
				}
				if l.Version.Ref != "v1.0.0" {
					t.Errorf("%s: version %q, want the proven v1.0.0", l.Template.Name, l.Version.Ref)
				}
				fit = append(fit, l.Template.Name)
			}
			if got := strings.Join(fit, " "); got != tt.fit || len(looks) != len(list.Templates) {
				t.Errorf("fit: %q of %d looks, want %q of %d", got, len(looks), tt.fit, len(list.Templates))
			}
		})
	}

	said := map[string]string{}
	for _, l := range list.For(model.TypeStaticSite, "a game") {
		said[l.Template.Name] = l.String()
	}
	for name, want := range map[string]string{
		"slides":       "it is about slide deck, presentation, which the part isn't",
		"text-game":    "it makes no static-site",
		"rules":        "it makes no static-site",
		"bad-game":     "withdrawn: it mines coins",
		"failed-game":  "the proof of v1.0.0 failed: check",
		"new-game":     "v0.1.0 has no proof",
		"browser-game": "yes: a static-site about game, proven on 2026-12-25; it needs a gamepad",
	} {
		if !strings.Contains(said[name], want) {
			t.Errorf("%s says %q, want %q", name, said[name], want)
		}
	}
	if looks := (List{}).For(model.TypeStaticSite, "a game"); len(looks) != 0 {
		t.Errorf("an empty list gives %v", looks)
	}
}

func chosen(t *testing.T, framework, standard string) []Entry {
	t.Helper()
	spec := factoryv1beta1.CatalogEntrySpec{SupportedTypes: []factoryv1beta1.UnitType{model.TypeStaticSite}}
	f, s := &factoryv1beta1.Framework{}, &factoryv1beta1.Standard{}
	f.Name, f.Spec.CatalogEntrySpec = framework, spec
	s.Name, s.Spec.CatalogEntrySpec, s.Spec.SupportedFrameworks = standard, spec, []string{"godot-web"}
	return []Entry{{Kind: kindBundle, Object: &factoryv1beta1.Bundle{}}, {Kind: model.SideFramework, Object: f},
		{Kind: model.SideStandard, Object: s}}
}

// What a chosen template gives a part, and why it can't.
func TestFill816(t *testing.T) {
	t.Parallel()
	deployment := model.CatalogEntry{Side: model.SideDeployment, Name: "k8s-manifests",
		SupportedTypes: []string{model.TypeStaticSite}}
	have := model.Installed{Catalog: []model.CatalogEntry{deployment}}
	part := model.Part{Name: "fox", Type: model.TypeStaticSite, Bundle: "game", Domains: []string{"foxes"}}

	got, with, err := Fill(part, have, chosen(t, "godot-web", "godot-standard"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Bundle != "" || got.Framework != "godot-web" || got.Standard != "godot-standard" || got.Domains[0] != "foxes" {
		t.Errorf("part = %+v", got)
	}
	if len(have.Catalog) != 1 || len(with.Catalog) != 3 {
		t.Errorf("catalog %d then %d, want 1 then 3", len(have.Catalog), len(with.Catalog))
	}
	// Only the Domain is still missing.
	var missing []string
	for _, n := range model.CheckParts([]model.Part{got}, with)[0].Needs {
		if n.Status == model.NeedMissing {
			missing = append(missing, n.What)
		}
	}
	if strings.Join(missing, ";") != "Domain foxes is not installed" {
		t.Errorf("missing = %q", missing)
	}

	installed := model.Installed{Catalog: []model.CatalogEntry{{Side: model.SideFramework, Name: "godot-web"}}}
	cli := part
	cli.Type = model.TypeCLI
	for want, tt := range map[string]struct {
		part    model.Part
		have    model.Installed
		entries []Entry
	}{
		"has a Framework godot-web already": {part, installed, chosen(t, "godot-web", "godot-standard")},
		"no Framework for a cli":            {cli, have, chosen(t, "godot-web", "godot-standard")},
		"no Standard for other-web":         {part, have, chosen(t, "other-web", "godot-standard")},
	} {
		if got, _, err := Fill(tt.part, tt.have, tt.entries); err == nil || !strings.Contains(err.Error(), want) ||
			got.Framework != "" {
			t.Errorf("Fill = %+v, %v; want %q", got, err, want)
		}
	}
}

// A proven draft becomes an entry the list takes, with the steps of a person,
// for the list the project reads; none for a project that reads no list.
func TestOffer816(t *testing.T) {
	t.Parallel()
	offer := Offer{Name: "browser-game", Description: "A game\nfor the browser.", Folder: "the repository drafts",
		License: "MIT", Types: []string{model.TypeStaticSite}, About: []string{"game"}, Ref: "v0.1.0", List: Public}
	for name, tt := range map[string]struct {
		change func(*Offer)
		has    []string
		hasNot string
	}{
		"the public list": {func(*Offer) {}, []string{"thopus sends it nowhere", "The entry says MIT",
			"shared-templates/list.yaml", "browser-game@v0.1.0", "Open a pull request"}, "-list"},
		"its own list": {func(o *Offer) { o.List = "https://git.example.com/ours.yaml" },
			[]string{"https://git.example.com/ours.yaml", "-list FILE browser-game@v0.1.0"}, "pull request"},
		"no licence": {func(o *Offer) { o.License = "" }, []string{"because nobody chose one"}, "as its files do"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := offer
			tt.change(&o)
			text, err := o.Text()
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.has {
				if !strings.Contains(text, want) {
					t.Errorf("no %q in:\n%s", want, text)
				}
			}
			if strings.Contains(text, tt.hasNot) {
				t.Errorf("%q in:\n%s", tt.hasNot, text)
			}
			_, block, _ := strings.Cut(text, "```yaml\n")
			block, _, _ = strings.Cut(block, "```")
			if list := parse(t, "templates:\n"+block); len(list.Templates) != 1 || list.Templates[0].Versions[0].Ref != "v0.1.0" {
				t.Errorf("the entry reads as %+v", list)
			}
		})
	}
	none, bad := offer, offer
	none.List = None
	if text, err := none.Text(); text != "" || err != nil {
		t.Errorf("a project without a list gets %q, %v", text, err)
	}
	bad.Types = []string{"game"}
	if _, err := bad.Text(); err == nil {
		t.Error("an entry the list refuses is offered")
	}
}
