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

package drawings

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const root = "../../../.."

// repository is a copy of what the check reads, for a test to spoil.
func repository(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, part := range []string{Dir, statics + "/logos", statics + "/icons"} {
		if err := os.CopyFS(filepath.Join(dir, part), os.DirFS(filepath.Join(root, part))); err != nil {
			t.Fatal(err)
		}
	}
	scripts, err := filepath.Glob(filepath.Join(root, kit, "*.js"))
	if err != nil {
		t.Fatal(err)
	}
	for _, script := range scripts {
		data, err := os.ReadFile(script)
		if err != nil {
			t.Fatal(err)
		}
		write(t, dir, kit+"/"+filepath.Base(script), string(data))
	}
	return dir
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	file := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendTo(t *testing.T, dir, name, text string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, name, string(data)+text)
}

func TestCheck(t *testing.T) {
	t.Parallel()
	const layers = Dir + "/kit-layers"
	for name, c := range map[string]struct {
		spoil func(t *testing.T, dir string)
		want  string // "" for no problem
	}{
		"as committed":                  {func(*testing.T, string) {}, ""},
		"an edited source":              {func(t *testing.T, dir string) { appendTo(t, dir, layers+".yaml", "# x\n") }, "kit-layers.svg is older than its source"},
		"an edited source of another's": {func(t *testing.T, dir string) { appendTo(t, dir, Dir+"/kit-steps.yaml", "# x\n") }, "kit-lit.svg is older than its source, or than that of kit-steps"},
		"an edited picture":             {func(t *testing.T, dir string) { appendTo(t, dir, layers+"-dark.svg", "<!-- x -->") }, "kit-layers-dark.svg was changed by hand"},
		"an edited scene":               {func(t *testing.T, dir string) { appendTo(t, dir, layers+".excalidraw", " ") }, "kit-layers.excalidraw was changed by hand"},
		"a missing picture":             {func(t *testing.T, dir string) { _ = os.Remove(filepath.Join(dir, layers+"-phone.svg")) }, "kit-layers-phone.svg does not exist"},
		"another kit":                   {func(t *testing.T, dir string) { appendTo(t, dir, kit+"/theme.js", "\n") }, "kit-layers.svg was drawn by an older kit"},
		"another logo":                  {func(t *testing.T, dir string) { appendTo(t, dir, statics+"/logos/gitlab.svg", "\n") }, "kit-boxes.svg has an older version of one of its logos"},
		"a picture of another drawing": {func(t *testing.T, dir string) {
			data, _ := os.ReadFile(filepath.Join(dir, Dir, "kit-steps.svg"))
			write(t, dir, layers+".svg", string(data))
		}, "kit-layers.svg is the picture of kit-steps"},
		"a picture by hand":        {func(t *testing.T, dir string) { write(t, dir, layers+".svg", "<svg/>") }, "kit-layers.svg was not made by the kit"},
		"a file without a source":  {func(t *testing.T, dir string) { write(t, dir, Dir+"/old.svg", "<svg/>") }, "old.svg: no drawing has this file"},
		"a source without picture": {func(t *testing.T, dir string) { write(t, dir, Dir+"/new.yaml", "alt: x\n") }, "new.svg does not exist: run `go run . draw new`"},
		"a page with another alt": {func(t *testing.T, dir string) {
			write(t, dir, "docs/a.md", "# A\n\n![Layers](drawings/kit-layers.svg)\n")
		}, "docs/a.md:3: the alt text is not the drawing's own: make it ![Layers. The files"},
		"a picture without an alt": {func(t *testing.T, dir string) { write(t, dir, "docs/a.md", "# A\n\n![](images/x.png)\n") }, "docs/a.md:3: a picture without a text"},
		// #741: a box is a link to a heading of the page.
		"a box that leads to no heading": {func(t *testing.T, dir string) {
			write(t, dir, "docs/a.md", "# A\n\n![x](drawings/find-your-trouble.svg)\n\n## A Unit\n")
		}, `docs/a.md:3: the drawing's box "The install, upgrading and uninstalling" leads to #the-install-upgrading-and-uninstalling, and this page has no such heading`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := repository(t)
			c.spoil(t, dir)
			problems, err := Check(dir)
			if err != nil {
				t.Fatal(err)
			}
			var all strings.Builder
			for _, p := range problems {
				all.WriteString(p.String() + "\n")
			}
			if c.want == "" && len(problems) > 0 || !strings.Contains(all.String(), c.want) {
				t.Errorf("want %q, got:\n%s", c.want, all.String())
			}
		})
	}
}

// The authors' page shows each shape of the kit beside its source.
func TestGallery(t *testing.T) {
	t.Parallel()
	page, err := os.ReadFile(filepath.Join(root, "docs/dev/drawings.md"))
	if err != nil {
		t.Fatal(err)
	}
	sources, err := filepath.Glob(filepath.Join(root, Dir, "kit-*.yaml"))
	if err != nil || len(sources) == 0 {
		t.Fatal("no drawings of the kit", err)
	}
	for _, source := range sources {
		data, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(page), "```yaml\n"+string(data)+"```\n") {
			t.Errorf("docs/dev/drawings.md doesn't have all of %s", filepath.Base(source))
		}
	}
}

// A secret scanner reads a long hex string beside a word such as sentry as
// that service's token, so a file has none but the stamp's own four (#703).
func TestNoHashBesideAName(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join(root, Dir, "*"))
	if err != nil || len(files) == 0 {
		t.Fatal("no drawings", err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range hashes(string(data)) {
			if !slices.Contains([]string{"source", "kit", "look", "self"}, name) {
				t.Errorf("%s has a hash beside %q", filepath.Base(file), name)
			}
		}
	}
	if got := hashes(`"art":{"logos/sentry.svg":"` + strings.Repeat("0a", 32) + `"}`); !slices.Equal(got, []string{"logos/sentry.svg"}) {
		t.Errorf("the hash beside a logo is found as %q", got)
	}
}

var hashRE = regexp.MustCompile(`(?i)(?:([\w./@-]+)["']?\s*[:=,\[]?\s*["']?)?\b[0-9a-f]{32,}\b`)

// hashes are the names that a long hex string stands beside, "" for none.
func hashes(text string) []string {
	found := hashRE.FindAllStringSubmatch(text, -1)
	names := make([]string, 0, len(found))
	for _, m := range found {
		names = append(names, m[1])
	}
	return names
}
