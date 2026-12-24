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
	"regexp"
	"strings"
	"testing"
)

const module = "../.." // docs/site

var folder = filepath.Join(module, "static", "logos")

func TestPage(t *testing.T) {
	t.Parallel()
	s, err := Read(folder)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ in, out string }{
		"a name in a text":        {`<p>On Gitea it runs.`, `<p>On [gitea]Gitea it runs.`},
		"a name beside another":   {`<p>Slack, Teams</p><p>*Teams*</p>`, `<p>[slack]Slack, [teams]Teams</p><p>*Teams*</p>`},
		"every mention":           {`<p>Gitea, <em>Gitea</em> Gitea</p>`, `<p>[gitea]Gitea, <em>[gitea]Gitea</em> [gitea]Gitea</p>`},
		"the longest name":        {`<li>GitHub Actions, GitHub`, `<li>[github-actions]GitHub Actions, [github][github-dark]GitHub`},
		"over a line's end":       {"<td>GitHub\nActions", "<td>[github-actions]GitHub\nActions"},
		"next to each other":      {`<p>GitHub/GitLab GitLab Gitea`, `<p>GitHub/GitLab [gitlab]GitLab [gitea]Gitea`},
		"at a sentence's end":     {`<p>On GitLab.</p><p>GitLab. Then</p>`, `<p>On [gitlab]GitLab.</p><p>[gitlab]GitLab. Then</p>`},
		"before a possessive":     {`<p>Gitea&rsquo;s`, `<p>[gitea]Gitea&rsquo;s`},
		"a part of a word":        {`<p>GiteaConnection my-Gitea Gitea-like gitea`, `<p>GiteaConnection my-Gitea Gitea-like gitea`},
		"an address":              {`<p>https://x/Gitea/y Gitea.com @Gitea`, `<p>https://x/Gitea/y Gitea.com @Gitea`},
		"code":                    {`<p><code>Gitea</code> <kbd>Gitea</kbd></p><pre><b>Gitea</b></pre>Gitea`, `<p><code>Gitea</code> <kbd>Gitea</kbd></p><pre><b>Gitea</b></pre>[gitea]Gitea`},
		"an attribute":            {`<a href="/Gitea" title="on Gitea">Gitea</a>`, `<a href="/Gitea" title="on Gitea">[gitea]Gitea</a>`},
		"the head and scripts":    {`<head><title>Gitea</title></head><script>"Gitea"</script>`, `<head><title>Gitea</title></head><script>"Gitea"</script>`},
		"the page's own contents": {`<nav class="x hextra-toc"><nav>Gitea</nav>Gitea</nav><h2>Gitea</h2>`, `<nav class="x hextra-toc"><nav>Gitea</nav>Gitea</nav><h2>[gitea]Gitea</h2>`},
		"a common word":           {`<p>Go to a pod, or use Git`, `<p>Go to a pod, or use Git`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := string(s.Page([]byte(c.in), "/next/", nil))
			got = regexp.MustCompile(`<span(?: class="logo-name"(?: style="--logo:[\d.]+em")?)?>`).ReplaceAllString(got, "")
			got = regexp.MustCompile(`<img class="[^"]*" src="/next/logos/([\w-]+)\.svg" alt="">`).ReplaceAllString(got, "[$1]")
			if plain := strings.ReplaceAll(got, "</span>", ""); plain != strings.ReplaceAll(c.out, "</span>", "") {
				t.Errorf("got  %s\nwant %s", plain, c.out)
			}
		})
	}
}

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

func TestNotes(t *testing.T) {
	t.Parallel()
	s, err := Read(folder)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	page := "<p>Github and GitHub on Kind, with github, <code>Gitlab</code> and GITLAB. Github"
	if err := os.WriteFile(filepath.Join(dir, "a.html"), []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	notes, err := s.Site(dir, "/next/")
	if err != nil {
		t.Fatal(err)
	}
	if len(notes.Wrong) != 1 || len(notes.Wrong["Github"]) != 1 || notes.Right["Github"] != "GitHub" {
		t.Errorf("wrong names: %v, right: %v", notes.Wrong, notes.Right)
	}
	if len(notes.Without) != 1 || notes.Without["Kind"] != 1 {
		t.Errorf("names without a logo: %v", notes.Without)
	}
}

// A logo keeps its own form: AWS is wider than high.
func TestWidth(t *testing.T) {
	t.Parallel()
	for file, want := range map[string]string{"github.svg": "", "aws.svg": "1.67em", "sqlite.svg": "1.80em"} {
		if got, err := width(filepath.Join(folder, file)); err != nil || got != want {
			t.Errorf("%s is %q wide, want %q (%v)", file, got, want, err)
		}
	}
}
