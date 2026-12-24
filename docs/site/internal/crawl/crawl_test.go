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

package crawl

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheck(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"index.html": "<a href=latest/>docs</a>",
		"latest/index.html": `<h1 id=top>A</h1>
			<a href="b/">ok</a><a href="b/#there">ok</a><a href="/thopus/latest/a.svg">ok</a><a href="#top">ok</a>
			<a href="https://example.com/gone">not ours</a><a href="mailto:a@example.com">nor this</a>`,
		"latest/a.svg":        "<svg/>",
		"latest/b/index.html": `<h1>B</h1><h1>C</h1><p id=there><a href="../c/">x</a><a href="/thopus/latest/#no">x</a><a href="#top">ok</a><img src="/a.svg"><a href>x</a>`,
	} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	problems, err := Check(dir, "/thopus/")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"latest/b/index.html: 2 h1 headings",
		"latest/b/index.html: bad anchor: /thopus/latest/#no",
		"latest/b/index.html: dead link: ../c/",
		"latest/b/index.html: empty link",
		"latest/b/index.html: link out of the site: /a.svg",
	}
	if len(problems) != len(want) {
		t.Fatalf("problems = %v", problems)
	}
	for i, p := range problems {
		if p.String() != want[i] {
			t.Errorf("problem %d = %s, want %s", i, p, want[i])
		}
	}
}
