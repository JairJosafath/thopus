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
	"slices"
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

// A card's guide exists, so that one that moves takes its logo along, and a
// logo stands on the first of its guides that a list of pages has.
func TestCards(t *testing.T) {
	t.Parallel()
	s, err := Read(folder)
	if err != nil {
		t.Fatal(err)
	}
	cards := 0
	for _, l := range s.Logos {
		for _, guide := range append(slices.Clone(l.Also), l.Card...) {
			cards++
			if _, err := os.Stat(filepath.Join(module, "..", "..", guide)); err != nil || l.File == "" {
				t.Errorf("%s: its card needs a guide, and a logo: %v", l.ID, err)
			}
		}
	}
	if cards == 0 {
		t.Error("no card has a logo")
	}
	for _, c := range []struct {
		source string
		listed []string
		want   []string
	}{
		{"docs/guides/github.md", []string{"docs/guides/github.md"}, []string{"github", "gitlab"}},
		{"docs/guides/github.md", []string{"docs/guides/github.md", "docs/guides/gitlab.md"}, []string{"github"}},
		{"docs/guides/gitlab.md", []string{"docs/guides/github.md", "docs/guides/gitlab.md"}, []string{"gitlab"}},
		{"docs/guides/matrix.md", []string{"docs/guides/matrix.md"}, []string{"slack", "matrix"}},
		{"docs/guides/matrix.md", []string{"docs/guides/matrix.md", "docs/chat-slack.md"}, []string{"matrix"}},
		{"docs/guides/requests.md", []string{"docs/guides/github.md", "docs/guides/requests.md"},
			[]string{"github", "linear", "jira"}},
		{"", []string{"docs/guides/github.md"}, nil},
	} {
		var got []string
		for _, l := range s.Cards(c.source, func(guide string) bool { return slices.Contains(c.listed, guide) }) {
			got = append(got, l.ID)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("the card of %q beside %v has %v, want %v", c.source, c.listed, got, c.want)
		}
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
