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
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	t.Parallel()
	doc, err := Parse([]byte(strings.ReplaceAll(`# Use 'thopus' on [GitHub](x.md)
[![badge](badge.svg)](https://example.com)

It starts *here*, on
two lines, with <https://example.com>.

A <release> placeholder, and '<code>' that is fine.

<!-- a comment is no HTML to a reader -->

<details>
hidden
</details>

| a | b |
| - | - |
| x<br>y | ![d](images/d.svg) |

[up](../README.md#top) [root](/api/x.go) [here](#here) [mail](mailto:a@example.com)

'''html
<b>an example</b>
[not](a/link.md)
'''
`, "'", "`")))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "Use thopus on GitHub" {
		t.Errorf("Title = %q", doc.Title)
	}
	if doc.Description != "It starts here, on two lines, with https://example.com." {
		t.Errorf("Description = %q", doc.Description)
	}
	if !strings.HasPrefix(doc.Body, "[![badge]") {
		t.Errorf("Body = %q", doc.Body)
	}
	want := []HTML{{7, "<release>"}, {11, "<details>"}, {17, "<br>"}}
	if !slices.Equal(doc.RawHTML, want) {
		t.Errorf("RawHTML = %v, want %v", doc.RawHTML, want)
	}
	if want := []string{"badge.svg", "images/d.svg"}; !slices.Equal(doc.Images, want) {
		t.Errorf("Images = %v, want %v", doc.Images, want)
	}
	if want := []string{"../README.md#top", "/api/x.go"}; !slices.Equal(doc.Links, want) {
		t.Errorf("Links = %v, want %v", doc.Links, want)
	}
}

func TestParseHTMLWithComments(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		body string
		want []HTML
	}{
		{"<!-- one -->\n", nil},
		{"<!-- over\ntwo lines -->\n", nil},
		{"> <!-- in a\n> quote -->\n", nil},
		{"<!-- one --> <!-- two -->\n", nil},
		{"a <!-- inline --> b\n", nil},
		{"<!-- x --><details>gone</details>\n", []HTML{{2, "<details>gone</details>"}}},
		{"<!-- x\n--> gone\n", []HTML{{3, "gone"}}},
		{"text\n\n<!-- no end\n\nall gone\n", []HTML{{4, "<!-- no end"}}},
	} {
		doc, err := Parse([]byte("# T\n" + tc.body))
		if err != nil || !slices.Equal(doc.RawHTML, tc.want) {
			t.Errorf("RawHTML of %q = %v, %v, want %v", tc.body, doc.RawHTML, err, tc.want)
		}
	}
}

func TestParseEntities(t *testing.T) {
	t.Parallel()
	doc, err := Parse([]byte("# A &amp; B \\<name\\> `&lt;`\n\nThe &lt;name&gt; is &#35;1 of snake\\_case.\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "A & B <name> &lt;"; doc.Title != want {
		t.Errorf("Title = %q, want %q", doc.Title, want)
	}
	if want := "The <name> is #1 of snake_case."; doc.Description != want {
		t.Errorf("Description = %q, want %q", doc.Description, want)
	}
}

func TestParseNoTitle(t *testing.T) {
	t.Parallel()
	for _, src := range []string{"", "\n# Late", "> quote\n", "## Second level"} {
		if _, err := Parse([]byte(src)); !errors.Is(err, ErrNoTitle) {
			t.Errorf("Parse(%q) = %v", src, err)
		}
	}
}

func TestAnchors(t *testing.T) {
	t.Parallel()
	got := Anchors([]byte("# A `code`: title\n## 1. Install, first\n## Twice\n## Twice\n## Under_score & more\n"))
	for _, id := range []string{"a-code-title", "1-install-first", "twice", "twice-1", "under_score--more"} {
		if !got[id] {
			t.Errorf("no #%s in %v", id, got)
		}
	}
}

func TestShorten(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ in, want string }{
		{"Short.", "Short."},
		{"One sentence. " + strings.Repeat("word ", 10), "One sentence."},
		{"See section 2. " + strings.Repeat("word ", 10), "See section 2. word word..."},
		{"No. " + strings.Repeat("word ", 10), "No. word word word word..."},
	} {
		if got := shorten(tc.in, 30); got != tc.want {
			t.Errorf("shorten(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHeadingsAndLinks(t *testing.T) {
	t.Parallel()
	src := []byte("\n## One `x`\n\nText [with\na link](a.md#b) and\n[another](https://example.com).\nSee <https://example.com/x>.\n\n### Two\n\n- [by reference][r]\n\n```md\n## none\n[none](c.md)\n```\n\n[r]: ../d.md\n")
	if want := []Heading{{2, 2, "One x"}, {9, 3, "Two"}}; !slices.Equal(Headings(src), want) {
		t.Errorf("Headings = %v, want %v", Headings(src), want)
	}
	if want := []Link{{4, "a.md#b", ""}, {6, "https://example.com", ""}, {7, "https://example.com/x", ""}, {11, "../d.md", ""}}; !slices.Equal(Links(src), want) {
		t.Errorf("Links = %v, want %v", Links(src), want)
	}
}

func TestBadge(t *testing.T) {
	t.Parallel()
	const badge = "[`experimental`](status.md)"
	doc, err := Parse([]byte("# A\n\n" + badge + "\n\nWhat it is.\n"))
	if err != nil || doc.Description != "What it is." {
		t.Errorf("Description = %q, %v", doc.Description, err)
	}
	src := []byte(badge + "\n[a `b`](c.md)\n[`b` a](c.md)\n")
	if want := []Link{{1, "status.md", "experimental"}, {2, "c.md", ""}, {3, "c.md", ""}}; !slices.Equal(Links(src), want) {
		t.Errorf("Links = %v, want %v", Links(src), want)
	}
}

func TestBlocks(t *testing.T) {
	t.Parallel()
	got := Blocks([]byte(strings.ReplaceAll(`
Two words - and
two more.

## A heading

['experimental'](status.md)

![Not counted at all](a.svg "A caption")

[![Linked](b.webp)](c.md)

A line with ![one](d.svg) in it.

- An item
- Another one

  with a paragraph

  '''yaml {hl_lines=[1]}
  not: counted
  '''

> [!NOTE]
> A note.

| a | b c |
| - | - |
| d | ![x](y.svg) |

<!-- not a word -->
`, "'", "`")))
	want := []Block{
		{Kind: ParagraphBlock, Line: 2, Words: 5},
		{Kind: TextBlock, Line: 5, Words: 2},
		{Kind: TextBlock, Line: 7, Words: 1},
		{Kind: PictureBlock, Line: 9, Words: 2, Dest: "a.svg"},
		{Kind: PictureBlock, Line: 11, Dest: "b.webp"},
		{Kind: ParagraphBlock, Line: 13, Words: 5},
		{Kind: TextBlock, Line: 15, Words: 2},
		{Kind: TextBlock, Line: 16, Words: 2},
		{Kind: TextBlock, Line: 18, Words: 3},
		{Kind: CodeBlock, Line: 21, Language: "yaml"},
		{Kind: ParagraphBlock, Line: 24, Words: 2},
		{Kind: TableBlock, Line: 27, Words: 4},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Blocks =\n%+v, want\n%+v", got, want)
	}
}
