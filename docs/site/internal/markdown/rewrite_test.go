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

package markdown

import (
	"strings"
	"testing"
)

func TestRetarget(t *testing.T) {
	t.Parallel()
	in := strings.ReplaceAll(`## A [heading](h.md) {#id}

[a](x.md) and [a](x.md#y "title") [b](<my file.md>), [c](a%20b.txt) ![d](<i/my shot.svg>)
[by reference][r], [r] and '[code](x.md)'.

- item
  > [quoted](q.md)

  '''sh
  [fenced](x.md)
  '''

      [indented](x.md)

| [cell](t.md) |
| --- |
| [e](https://example.com/x.md) [f]() |

[r]: ref.md
`, "'", "`")
	want := in
	for _, dest := range []string{
		"](h.md)", "](x.md) and", `](x.md#y "`, "](<my file.md>)", "](a%20b.txt)", "](<i/my shot.svg>)",
		"](q.md)", "](t.md)", "](https://example.com/x.md)", "]: ref.md",
	} {
		if strings.Count(in, dest) != 1 {
			t.Fatalf("%s is there %d times", dest, strings.Count(in, dest))
		}
		i := strings.IndexAny(dest, "( ") + 1
		if strings.HasPrefix(dest[i:], "<") {
			i++
		}
		want = strings.Replace(want, dest, dest[:i]+"/"+dest[i:], 1)
	}
	if got := string(Retarget([]byte(in), func(dest string) string { return "/" + dest })); got != want {
		t.Errorf("Retarget:\n%s\nwant:\n%s", got, want)
	}
}

func TestNameLinks(t *testing.T) {
	t.Parallel()
	name := func(dest string) string {
		if dest == "docs/github.md#x" {
			return "GitHub"
		}
		return ""
	}
	in := "[github.md](docs/github.md#x), [docs/github.md](docs/github.md#x), [this](docs/github.md#x), [other.md](other.md)"
	want := "[GitHub](docs/github.md#x), [GitHub](docs/github.md#x), [this](docs/github.md#x), [other.md](other.md)"
	if got := string(NameLinks([]byte(in), name)); got != want {
		t.Errorf("NameLinks = %s", got)
	}
}

func TestWithoutIDs(t *testing.T) {
	t.Parallel()
	in := "## `spec` {#spec}\n\nText {#stays}\n\n```\n## An example {#stays}\n```\n\n### Plain\n"
	want := strings.Replace(in, " {#spec}", "", 1)
	if got := string(WithoutIDs([]byte(in))); got != want {
		t.Errorf("WithoutIDs = %q, want %q", got, want)
	}
}
