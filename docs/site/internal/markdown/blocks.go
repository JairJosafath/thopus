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
	"regexp"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// Kind is what a Block is to a reader.
type Kind int

// The kinds of block. The last three are something to look at.
const (
	TextBlock      Kind = iota // a heading, an item of a list, or a badge
	ParagraphBlock             // one of the page's own, or of a note
	PictureBlock
	CodeBlock
	TableBlock
)

// Block is a piece of a page, as a reader comes across it.
type Block struct {
	Kind     Kind
	Line     int
	Words    int    // that it has to read: a picture's caption, and none in code
	Dest     string // a picture's file
	Language string // of code
}

// Blocks lists the pieces of a text in their order, those within lists and
// notes too.
func Blocks(src []byte) []Block {
	var found []Block
	add := func(kind Kind, n ast.Node, words int) *Block {
		b := Block{Kind: kind, Words: words}
		if n.Lines().Len() > 0 {
			b.Line = lineOf(src, n.Lines().At(0).Start)
		}
		found = append(found, b)
		return &found[len(found)-1]
	}
	var read func(ast.Node)
	read = func(n ast.Node) {
		switch n := n.(type) {
		case *ast.FencedCodeBlock:
			add(CodeBlock, n, 0).Language = string(n.Language(src))
		case *ast.CodeBlock:
			add(CodeBlock, n, 0)
		case *ast.HTMLBlock: // a comment, or an error of its own
		case *east.Table:
			words, line := 0, 0
			walk(n, func(n ast.Node) {
				if cell, ok := n.(*east.TableCell); ok {
					words += countWords(plain(cell, src))
					if line == 0 && cell.Lines().Len() > 0 { // the table itself has none
						line = lineOf(src, cell.Lines().At(0).Start)
					}
				}
			})
			add(TableBlock, n, words).Line = line
		case *ast.Paragraph, *ast.TextBlock, *ast.Heading:
			if image := picture(n, src); image != nil {
				add(PictureBlock, n, countWords(string(image.Title))).Dest = string(image.Destination)
				return
			}
			kind := TextBlock
			_, item := n.Parent().(*ast.ListItem)
			if _, ok := n.(*ast.Paragraph); ok && !item && badge(n) == nil {
				kind = ParagraphBlock
			}
			add(kind, n, countWords(alert.ReplaceAllString(plain(n, src), "")))
		default:
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				read(c)
			}
		}
	}
	read(parser.Parse(text.NewReader(src)))
	return found
}

// alert is the mark of a note, which the site shows as its name.
var alert = regexp.MustCompile(`^\[!\w+\]`)

// picture is the first image of a paragraph that has nothing else, or nil.
func picture(n ast.Node, src []byte) *ast.Image {
	if plain(n, src) != "" {
		return nil
	}
	var image *ast.Image
	walk(n, func(n ast.Node) {
		if i, ok := n.(*ast.Image); ok && image == nil {
			image = i
		}
	})
	return image
}

// badge is the link of a paragraph that is a link in code and nothing else, or
// nil: it says how far a feature is tested, and is no sentence.
func badge(n ast.Node) *ast.Link {
	link, ok := n.FirstChild().(*ast.Link)
	if !ok || n.ChildCount() != 1 || link.ChildCount() != 1 {
		return nil
	}
	if _, code := link.FirstChild().(*ast.CodeSpan); !code {
		return nil
	}
	return link
}

// countWords leaves out what is a mark alone, such as a dash.
func countWords(s string) int {
	count := 0
	for word := range strings.FieldsSeq(s) {
		if strings.ContainsFunc(word, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			count++
		}
	}
	return count
}
