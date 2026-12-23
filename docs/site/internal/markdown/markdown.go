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

// Package markdown reads from a guide what the build needs before Hugo sees
// it. Hugo parses with the same parser, so the two agree on what a page says.
package markdown

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// Doc is a guide, read.
type Doc struct {
	Title       string // of the first line, a # heading, without its marks
	Body        string // from the second line on
	Description string // the first paragraph, cut to a sentence or two
	RawHTML     []int  // the lines that hold HTML, comments aside
	Images      []string
	Links       []string // relative ones, and those that start with a slash
}

var parser = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()

// ErrNoTitle is a guide whose first line is not its title.
var ErrNoTitle = errors.New("line 1 is not a title (# ...)")

// Parse reads a guide.
func Parse(src []byte) (Doc, error) {
	first, body, _ := bytes.Cut(src, []byte("\n"))
	if !bytes.HasPrefix(first, []byte("# ")) {
		return Doc{}, ErrNoTitle
	}
	d := Doc{Title: plain(parser.Parse(text.NewReader(first)), first), Body: string(body)}
	line := func(offset int) int { return 2 + bytes.Count(body[:offset], []byte("\n")) }
	html := func(s *text.Segments) {
		if s.Len() == 0 {
			return
		}
		if first := s.At(0); !bytes.HasPrefix(bytes.TrimSpace(first.Value(body)), []byte("<!--")) {
			d.RawHTML = append(d.RawHTML, line(first.Start))
		}
	}
	walk(parser.Parse(text.NewReader(body)), func(n ast.Node) {
		switch n := n.(type) {
		case *ast.HTMLBlock:
			html(n.Lines())
		case *ast.RawHTML:
			html(n.Segments)
		case *ast.Image:
			if dest, ok := local(n.Destination); ok {
				d.Images = append(d.Images, dest)
			}
		case *ast.Link:
			if dest, ok := local(n.Destination); ok {
				d.Links = append(d.Links, dest)
			}
		case *ast.Paragraph:
			if _, top := n.Parent().(*ast.Document); top && d.Description == "" {
				d.Description = shorten(plain(n, body), 160)
			}
		}
	})
	return d, nil
}

// Anchors lists the ids that GitHub gives the headings of a Markdown file.
func Anchors(src []byte) map[string]bool {
	ids, seen := map[string]bool{}, map[string]int{}
	walk(parser.Parse(text.NewReader(src)), func(n ast.Node) {
		if h, ok := n.(*ast.Heading); ok {
			id := anchor(plain(h, src))
			count := seen[id]
			seen[id]++
			if count > 0 {
				id = fmt.Sprintf("%s-%d", id, count)
			}
			ids[id] = true
		}
	})
	return ids
}

func anchor(heading string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r):
			return unicode.ToLower(r)
		}
		return -1
	}, heading)
}

// local is a destination inside the repository, decoded.
func local(dest []byte) (string, bool) {
	u, err := url.Parse(string(dest))
	if err != nil || u.Scheme != "" || u.Host != "" || u.Path == "" {
		return "", false
	}
	if u.Fragment != "" {
		return u.Path + "#" + u.Fragment, true
	}
	return u.Path, true
}

func walk(root ast.Node, visit func(ast.Node)) {
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			visit(n)
		}
		return ast.WalkContinue, nil
	})
}

// plain is the text of a node, images left out: a badge says nothing in a
// title or a description.
func plain(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Image:
			return ast.WalkSkipChildren, nil
		case *ast.AutoLink:
			b.Write(n.Label(src))
		case *ast.String:
			b.Write(n.Value)
		case *ast.Text:
			b.Write(n.Value(src))
			if n.SoftLineBreak() || n.HardLineBreak() {
				b.WriteByte(' ')
			}
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(b.String()), " ")
}

var sentenceEnd = regexp.MustCompile(`[^\d]\. `)

// shorten cuts s after its last whole sentence within limit bytes, or else
// after its last whole word.
func shorten(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	head := s[:limit+1]
	// Not after the number of a heading: "section 2. The token".
	if ends := sentenceEnd.FindAllStringIndex(head, -1); len(ends) > 0 && ends[len(ends)-1][0] > limit/3 {
		return head[:ends[len(ends)-1][0]+2]
	}
	if i := strings.LastIndex(head[:limit-2], " "); i > 0 {
		return strings.TrimRight(head[:i], ",;:") + "..."
	}
	return s
}
