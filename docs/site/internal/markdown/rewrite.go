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
	"bytes"
	"cmp"
	"regexp"
	"slices"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// edit puts text in the place of src[start:stop].
type edit struct {
	start, stop int
	text        string
}

func apply(src []byte, edits []edit) []byte {
	slices.SortFunc(edits, func(a, b edit) int { return cmp.Compare(a.start, b.start) })
	var out []byte
	done := 0
	for _, e := range edits {
		out = append(append(out, src[done:e.start]...), e.text...)
		done = e.stop
	}
	return append(out, src[done:]...)
}

// Retarget puts in the place of each link's destination, an image's too, what
// to returns for it. An example in code stays as it is.
func Retarget(src []byte, to func(dest string) string) []byte {
	var edits []edit
	add := func(dest []byte) {
		// The parser cuts a destination out of src, so the room behind it
		// says where it was.
		start := cap(src) - cap(dest)
		if start < 0 || start+len(dest) > len(src) || !bytes.HasPrefix(src[start:], dest) {
			return
		}
		if now := to(string(dest)); now != string(dest) {
			edits = append(edits, edit{start, start + len(dest), now})
		}
	}
	walk(parser.Parse(text.NewReader(src)), func(n ast.Node) {
		switch n := n.(type) {
		case *ast.LinkReferenceDefinition:
			add(n.Destination)
		case *ast.Image:
			if n.Reference == nil {
				add(n.Destination)
			}
		case *ast.Link:
			if n.Reference == nil {
				add(n.Destination)
			}
		}
	})
	return apply(src, edits)
}

var fileName = regexp.MustCompile(`^[\w./-]+\.md$`)

// NameLinks gives a link whose text is only a file's name, as in
// [github.md](github.md), the text that name returns for its destination. An
// empty one leaves it.
func NameLinks(src []byte, name func(dest string) string) []byte {
	var edits []edit
	walk(parser.Parse(text.NewReader(src)), func(n ast.Node) {
		link, ok := n.(*ast.Link)
		if !ok || link.Reference != nil || link.ChildCount() != 1 {
			return
		}
		label, ok := link.FirstChild().(*ast.Text)
		if !ok || !fileName.Match(label.Value(src)) {
			return
		}
		if now := name(string(link.Destination)); now != "" {
			edits = append(edits, edit{label.Segment.Start, label.Segment.Stop, now})
		}
	})
	return apply(src, edits)
}

var headingID = regexp.MustCompile(`[ \t]*\{#[\w-]+\}[ \t]*$`)

// WithoutIDs takes the {#id} off the headings: it is Hugo's, and GitHub's
// Markdown has none.
func WithoutIDs(src []byte) []byte {
	var edits []edit
	walk(parser.Parse(text.NewReader(src)), func(n ast.Node) {
		if h, ok := n.(*ast.Heading); ok && h.Lines().Len() > 0 {
			last := h.Lines().At(h.Lines().Len() - 1)
			if m := headingID.FindIndex(src[last.Start:last.Stop]); m != nil {
				edits = append(edits, edit{last.Start + m[0], last.Start + m[1], ""})
			}
		}
	})
	return apply(src, edits)
}
