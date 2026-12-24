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
	"slices"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Doc is a guide, read.
type Doc struct {
	Title       string // of the first line, a # heading, without its marks
	Body        string // from the second line on
	Description string // the first paragraph, cut to a sentence or two
	RawHTML     []HTML // comments aside
	Images      []string
	Links       []string // relative ones, and those that start with a slash
}

// HTML is a piece of raw HTML: its line, and its start for a message.
type HTML struct {
	Line int
	Text string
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
	html := func(s []text.Segment) {
		if start, shown := withoutComments(s, body); shown != "" {
			d.RawHTML = append(d.RawHTML, HTML{1 + lineOf(body, start), shown})
		}
	}
	walk(parser.Parse(text.NewReader(body)), func(n ast.Node) {
		switch n := n.(type) {
		case *ast.HTMLBlock:
			lines := slices.Clone(n.Lines().Sliced(0, n.Lines().Len()))
			if n.HasClosure() {
				lines = append(lines, n.ClosureLine)
			}
			html(lines)
		case *ast.RawHTML:
			html(n.Segments.Sliced(0, n.Segments.Len()))
		case *ast.Image:
			if dest, ok := local(n.Destination); ok {
				d.Images = append(d.Images, dest)
			}
		case *ast.Link:
			if dest, ok := local(n.Destination); ok {
				d.Links = append(d.Links, dest)
			}
		case *ast.Paragraph:
			if _, top := n.Parent().(*ast.Document); top && d.Description == "" && badge(n) == nil {
				d.Description = shorten(plain(n, body), 160)
			}
		}
	})
	return d, nil
}

var moved = regexp.MustCompile(`^<!--\s*moved:\s*(\S+?)\s*-->\s*$`)

// Moved reads the first line of a pointer, a guide whose text is in another
// one now: <!-- moved: docs/x.md#anchor -->. The rest is what GitHub shows. It
// is false for any other guide.
func Moved(src []byte) (to string, rest []byte, ok bool) {
	first, rest, _ := bytes.Cut(src, []byte("\n"))
	m := moved.FindSubmatch(first)
	if m == nil {
		return "", nil, false
	}
	return string(m[1]), bytes.TrimLeft(rest, "\r\n"), true
}

var comment = regexp.MustCompile(`(?s)<!--.*?-->`)

// withoutComments is the first line of the segments that holds more than a
// comment, and where it starts. It is empty when they hold nothing else. A
// comment without an end hides the rest of the page, so it counts as HTML.
func withoutComments(segments []text.Segment, src []byte) (start int, shown string) {
	var all []byte
	for _, s := range segments {
		all = append(all, src[s.Start:s.Stop]...)
	}
	all = comment.ReplaceAllFunc(all, func(c []byte) []byte { return bytes.Repeat([]byte(" "), len(c)) })
	for _, s := range segments {
		n := s.Stop - s.Start
		if shown := bytes.TrimSpace(all[:n]); len(shown) > 0 {
			return s.Start, shorten(string(shown), 40)
		}
		all = all[n:]
	}
	return 0, ""
}

// Code is a fenced block: its language, what is in it and the line that
// starts on.
type Code struct {
	Line     int
	Language string
	Text     string
}

// CodeBlocks lists the fenced blocks of a text, those in a list too.
func CodeBlocks(src []byte) []Code {
	var blocks []Code
	walk(parser.Parse(text.NewReader(src)), func(n ast.Node) {
		block, ok := n.(*ast.FencedCodeBlock)
		if !ok || block.Lines().Len() == 0 {
			return
		}
		blocks = append(blocks, Code{
			Line:     lineOf(src, block.Lines().At(0).Start),
			Language: string(block.Language(src)), Text: string(block.Lines().Value(src)),
		})
	})
	return blocks
}

// Heading is a heading, and its line.
type Heading struct {
	Line, Level int
	Text        string
}

// Headings lists the headings of a text.
func Headings(src []byte) []Heading {
	var found []Heading
	walk(parser.Parse(text.NewReader(src)), func(n ast.Node) {
		if h, ok := n.(*ast.Heading); ok && h.Lines().Len() > 0 {
			found = append(found, Heading{lineOf(src, h.Lines().At(0).Start), h.Level, plain(h, src)})
		}
	})
	return found
}

// Link is a link as it is written, and its line.
type Link struct {
	Line int
	Dest string
	Code string // its text, when that is code and nothing else, or ""
}

// Links lists the links of a text. One to a file of the repository is decoded.
func Links(src []byte) []Link {
	var found []Link
	walk(parser.Parse(text.NewReader(src)), func(n ast.Node) {
		switch link := n.(type) {
		case *ast.Link:
			dest, ok := local(link.Destination)
			if !ok {
				dest = string(link.Destination)
			}
			code := ""
			if span, ok := link.FirstChild().(*ast.CodeSpan); ok && link.ChildCount() == 1 {
				code = plain(span, src)
			}
			found = append(found, Link{lineOf(src, link.Pos()), dest, code})
		case *ast.AutoLink:
			found = append(found, Link{Line: lineOf(src, link.Pos()), Dest: string(link.URL(src))})
		}
	})
	return found
}

// Picture is an image as it is written, and its line.
type Picture struct {
	Line      int
	Dest, Alt string
}

// Pictures lists the images of a text.
func Pictures(src []byte) []Picture {
	var found []Picture
	walk(parser.Parse(text.NewReader(src)), func(n ast.Node) {
		if image, ok := n.(*ast.Image); ok {
			dest, ok := local(image.Destination)
			if !ok {
				dest = string(image.Destination)
			}
			var alt strings.Builder
			for c := image.FirstChild(); c != nil; c = c.NextSibling() {
				alt.WriteString(plain(c, src) + " ")
			}
			found = append(found, Picture{lineOf(src, image.Pos()), dest, strings.TrimSpace(alt.String())})
		}
	})
	return found
}

func lineOf(src []byte, offset int) int { return 1 + bytes.Count(src[:offset], []byte("\n")) }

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

// Plain is the text of a piece of Markdown, without its marks and its links.
func Plain(src string) string { return plain(parser.Parse(text.NewReader([]byte(src))), []byte(src)) }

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
			value := n.Value(src)
			if _, code := n.Parent().(*ast.CodeSpan); !code {
				value = util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(value)))
			}
			b.Write(value)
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
