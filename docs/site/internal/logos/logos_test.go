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

package logos

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const module = "../.." // docs/site

var folder = filepath.Join(module, "static", "logos")

// Each logo says where it is from and what its licence is, and each file is
// one of the list.
func TestLogos(t *testing.T) {
	t.Parallel()
	s, err := Read(folder)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{"logos.yaml": true, "README.md": true}
	for _, l := range s.Logos {
		if l.Without != "" && l.ID != "" && len(l.Names) > 0 && l.File == "" {
			continue
		}
		if l.ID == "" || len(l.Names) == 0 || l.From == "" || l.License == "" || l.Owner == "" {
			t.Errorf("%s: id, names, from, license and owner are all needed: %+v", l.ID, l)
		}
		listed[l.File] = true
		if l.Dark != "" {
			listed[l.Dark] = true
		}
	}
	files, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !listed[f.Name()] {
			t.Errorf("%s is not in logos.yaml", f.Name())
		}
	}
	for file := range listed {
		if _, err := os.Stat(filepath.Join(folder, file)); err != nil {
			t.Error(err)
		}
	}
}

// A card's guide exists, so that one that moves takes its logo along.
func TestCards(t *testing.T) {
	t.Parallel()
	s, err := Read(folder)
	if err != nil {
		t.Fatal(err)
	}
	cards := map[string]string{}
	for _, l := range s.Logos {
		if l.Card == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(module, "..", "..", l.Card)); err != nil || l.File == "" || cards[l.Card] != "" {
			t.Errorf("%s: its card needs a guide of its own, and a logo: %v", l.ID, err)
		}
		cards[l.Card] = l.ID
	}
	for source, want := range cards {
		if got, ok := s.Card(source); !ok || got.ID != want {
			t.Errorf("the card of %s has %q, want %q", source, got.ID, want)
		}
	}
	if len(cards) == 0 {
		t.Error("no card has a logo")
	}
	if l, ok := s.Card(""); ok {
		t.Errorf("a list of pages has the logo %s", l.ID)
	}
}

func TestMisspelt(t *testing.T) {
	t.Parallel()
	s, err := Read(folder)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for file, page := range map[string]string{
		"a.html": "<head><title>GitLab</title></head><p>Github and GitHub on Kind, with github, GITLAB and <code>Gitlab</code>. Github",
		"b.html": "<p>Github\nactions, GitlabX, my-Gitlab, https://x/Gitlab/y <pre><b>Gitlab</b></pre> Github.",
		"c.html": `<nav class="x hextra-toc"><nav>Gitlab</nav>Gitlab</nav><a href="/Gitlab">GitLab</a>`,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(page), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Misspelt(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []Wrong{
		{Name: "Github", Right: "GitHub", Pages: []string{"a.html", "b.html"}},
		{Name: "Github actions", Right: "GitHub Actions", Pages: []string{"b.html"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}
