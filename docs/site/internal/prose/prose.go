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
// Package prose turns the comments of an API type, of a values file or of a
// script into the Markdown of a page. They are plain text with a few habits:
// a blank line ends a paragraph, "- " starts an item, an indented run is code
// or a list of names and what each is.
package prose

import (
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/markdown"
)

// Writer writes the Markdown of one file's comments.
type Writer struct {
	// Files is the repository, in which a path that a comment names is looked
	// up. One that exists becomes a link, which the build leads to the page or
	// to GitHub.
	Files fs.FS
	// Dir is the folder of the comments' file: a README.md without a folder is
	// the one beside it.
	Dir string
	// Names are the names that have a heading on the page, and its id.
	Names map[string]string
	// Breaks keeps the line ends that look deliberate, for a file whose
	// comments use them.
	Breaks bool

	exists  map[string]bool
	anchors map[string]map[string]bool
}

// Markdown is the text of a comment, without its comment marks, as Markdown.
func (w *Writer) Markdown(text string) string {
	var out []string
	lines := strings.Split(strings.TrimRight(ForReaders(text), " \n"), "\n")
	for i := 0; i < len(lines); {
		switch {
		case strings.TrimSpace(lines[i]) == "":
			i++
		case strings.HasPrefix(lines[i], "- "):
			var items []string
			for i < len(lines) && strings.HasPrefix(lines[i], "- ") {
				item := []string{lines[i][2:]}
				for i++; i < len(lines) && indent(lines[i]) >= 2; i++ {
					item = append(item, lines[i])
				}
				items = append(items, "- "+w.inline(item))
			}
			out = append(out, strings.Join(items, "\n"))
		case indent(lines[i]) >= 2:
			start := i
			for i < len(lines) && indent(lines[i]) >= 2 {
				i++
			}
			out = append(out, w.indented(lines[start:i]))
		default:
			start := i
			for i < len(lines) && strings.TrimSpace(lines[i]) != "" && indent(lines[i]) < 2 && !strings.HasPrefix(lines[i], "- ") {
				i++
			}
			out = append(out, startOfLine.ReplaceAllString(w.inline(lines[start:i]), `$1\$2`))
		}
	}
	return strings.Join(out, "\n\n")
}

// origin is where a comment came from, for who works on the code: a plan, with
// the step or the decision, or an issue.
const origin = `(?:docs/plans/[\w./-]+(?:,\s+(?:decisions?|steps?|"[^"]*"|T\d+)[^();]*)?|#\d+)`

var (
	onlyOrigin  = regexp.MustCompile(`(\s*)\(` + origin + `(?:[,;]\s+` + origin + `)*\)([.,:;]*)( ?)`)
	firstOrigin = regexp.MustCompile(`\((?:` + origin + `[,;]\s+)+`)
	lastOrigin  = regexp.MustCompile(`(?:[,;]\s+` + origin + `)+\)`)
)

// ForReaders is a comment without the plans and issues that it names between
// brackets: "(docs/plans/x.md, step 2)", "(#12)". Who uses thopus has no use
// for them.
func ForReaders(text string) string {
	text = onlyOrigin.ReplaceAllStringFunc(text, func(s string) string {
		m := onlyOrigin.FindStringSubmatch(s)
		if strings.Contains(m[1], "\n") {
			return m[2] + m[1] // the line's end stays, so that no line grows by the next
		}
		return m[2] + m[3]
	})
	return lastOrigin.ReplaceAllString(firstOrigin.ReplaceAllString(text, "("), ")")
}

// startOfLine is what would make a list or a heading of a paragraph.
var startOfLine = regexp.MustCompile(`^(\d*)([.)+#-] )`)

func indent(line string) int {
	text := strings.TrimLeft(line, " ")
	if text == "" {
		return 0
	}
	return len(line) - len(text)
}

// definition is a line such as "  clientID   the client at the issuer".
var definition = regexp.MustCompile(`^( {2,})([\w/$-]\S*(?: \S+)*) {2,}(\S.*)$`)

func (w *Writer) indented(lines []string) string {
	base := indent(lines[0])
	var names []string
	var texts [][]string
	for _, line := range lines {
		m := definition.FindStringSubmatch(line)
		switch {
		case indent(line) == base && m != nil:
			names, texts = append(names, m[2]), append(texts, []string{m[3]})
		case indent(line) > base+2 && len(texts) > 0:
			texts[len(texts)-1] = append(texts[len(texts)-1], line)
		default:
			return code(lines, base)
		}
	}
	items := make([]string, len(names))
	for i, name := range names {
		items[i] = "- `" + name + "`: " + w.inline(texts[i])
	}
	return strings.Join(items, "\n")
}

func code(lines []string, base int) string {
	language := "text"
	switch first := strings.TrimSpace(lines[0]); {
	case strings.HasPrefix(first, "kubectl "), strings.HasPrefix(first, "helm "):
		language = "sh"
	case strings.HasPrefix(first, "- "), yamlKey.MatchString(first):
		language = "yaml"
	}
	var b strings.Builder
	b.WriteString("```" + language + "\n")
	for _, line := range lines {
		b.WriteString(line[min(base, indent(line)):] + "\n")
	}
	return b.String() + "```"
}

var yamlKey = regexp.MustCompile(`^[\w-]+:( |$)`)

// Folders are those of this repository that comments name files of. A comment
// also names files of a Unit's repository, such as AGENTS.md.
const folders = `api|cmd|config|deploy|dist|docs|hack|internal|templates|test|ui`

var token = regexp.MustCompile(strings.Join([]string{
	"`[^`]+`",                                                       // code already
	`https?://(?:<[^<>]*>|[^\s"<])+`,                                // an address
	`--?[a-z][a-z0-9]*(?:-[a-z0-9]+)+\b`,                            // a flag of two words or more
	`--[a-z][a-z0-9]*\b`,                                            // or of one
	`[^\s("<]*<[^<>\s][^<>]*>(?:<[^<>]*>|[^\s"<])*`,                 // with a placeholder, <release>-ui
	`\b(?:` + folders + `)/[\w./-]*[\w/](?:, "[^"]+")?`,             // a file, and maybe its heading
	`\bREADME\.md(?:, "[^"]+")?`,                                    //
	`\b[A-Za-z][\w-]*(?:\[\d*\])?(?:\.[A-Za-z][\w-]*(?:\[\d*\])?)+`, // a.b.c
	`\b[A-Za-z0-9]+(?:_+[A-Za-z0-9]+)+\b`,                           // SNAKE_CASE
}, "|"))

// narrow is what a line of a comment holds at least before it is wrapped.
const narrow = 70

// inline joins the lines of a paragraph. A line that ends without a full stop
// before a new sentence, though the next word had room on it, was ended on
// purpose.
func (w *Writer) inline(lines []string) string {
	var parts []string
	start := 0
	for i := 1; i < len(lines); i++ {
		before, after := strings.TrimSpace(lines[i-1]), strings.TrimSpace(lines[i])
		first, _, _ := strings.Cut(after, " ")
		if w.Breaks && capital.MatchString(after) && !strings.ContainsAny(before[max(len(before)-1, 0):], ".,:;") && len(lines[i-1])+1+len(first) < narrow {
			parts, start = append(parts, w.words(lines[start:i])), i
		}
	}
	return strings.Join(append(parts, w.words(lines[start:])), "\\\n")
}

var capital = regexp.MustCompile(`^[A-Z][a-z]`)

func (w *Writer) words(lines []string) string {
	words := strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
	var b strings.Builder
	done := 0
	for _, m := range token.FindAllStringIndex(words, -1) {
		if m[0] > 0 && words[m[0]] == '-' && !strings.ContainsRune(" (", rune(words[m[0]-1])) {
			continue // a dash inside a word
		}
		text := words[m[0]:m[1]]
		if text[0] != '`' {
			text = trimEnd(text)
		}
		b.WriteString(Escape(words[done:m[0]]) + w.token(text))
		done = m[0] + len(text)
	}
	return b.String() + Escape(words[done:])
}

// trimEnd leaves the punctuation of the sentence out of its last word.
func trimEnd(s string) string {
	for s != "" {
		last := s[len(s)-1]
		if !strings.ContainsRune(".,:;", rune(last)) && (last != ')' || strings.Contains(s, "(")) {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}

var (
	file   = regexp.MustCompile(`^(?:(?:` + folders + `)/|README\.md)`)
	public = regexp.MustCompile(`^https://(?:[a-z0-9-]+\.)+[a-z]{2,}(?:/[\w./#%~-]*)?$`)
)

func (w *Writer) token(s string) string {
	switch {
	case s[0] == '`':
		return s
	case public.MatchString(s) && !strings.Contains(s, "example.com"):
		return "<" + s + ">"
	case strings.Contains(s, "://"), strings.Contains(s, "<"), s[0] == '-':
		return Code(s)
	case file.MatchString(s):
		return w.file(s)
	}
	if id, ok := w.Names[s]; ok {
		return "[`" + s + "`](#" + id + ")"
	}
	if strings.Contains(s, "_") {
		return Code(s)
	}
	return Escape(s)
}

// file links a path of the repository, and the heading that follows it in
// quotes when the file has it.
func (w *Writer) file(s string) string {
	name, heading, _ := strings.Cut(s, ", ")
	full := strings.TrimSuffix(name, "/")
	if name == "README.md" {
		full = path.Join(w.Dir, name)
	}
	if !w.has(full) {
		if heading == "" {
			return Code(name)
		}
		return Code(name) + ", " + Escape(heading)
	}
	if heading == "" {
		return "[" + Escape(name) + "](/" + full + ")"
	}
	for id := range markdown.Anchors([]byte("# " + strings.Trim(heading, `"`))) {
		if w.headings(full)[id] {
			return "[" + Escape(s) + "](/" + full + "#" + id + ")"
		}
	}
	return "[" + Escape(name) + "](/" + full + "), " + Escape(heading)
}

func (w *Writer) has(name string) bool {
	known, ok := w.exists[name]
	if !ok {
		if w.exists == nil {
			w.exists = map[string]bool{}
		}
		_, err := fs.Stat(w.Files, name)
		known = err == nil
		w.exists[name] = known
	}
	return known
}

func (w *Writer) headings(name string) map[string]bool {
	ids, ok := w.anchors[name]
	if !ok {
		if w.anchors == nil {
			w.anchors = map[string]map[string]bool{}
		}
		if b, err := fs.ReadFile(w.Files, name); err == nil && strings.HasSuffix(name, ".md") {
			ids = markdown.Anchors(b)
		}
		w.anchors[name] = ids
	}
	return ids
}

var special = strings.NewReplacer(`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "<", `\<`, "~", `\~`, "|", `\|`)

// Escape makes Markdown of plain text.
func Escape(s string) string { return special.Replace(s) }

// Code is s as a code span, whatever it holds.
func Code(s string) string {
	marks := "`"
	for strings.Contains(s, marks) {
		marks += "`"
	}
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		s = " " + s + " "
	}
	return marks + s + marks
}

var end = regexp.MustCompile(`[^.]{2}\.(?: |$)`)

// Sentence is the first sentence of a comment, as plain text. One that starts
// with the name of the field keeps it.
func Sentence(text string) string {
	first, _, _ := strings.Cut(ForReaders(text), "\n\n")
	first = strings.Join(strings.Fields(first), " ")
	if m := end.FindStringIndex(first); m != nil {
		return strings.TrimSpace(first[:m[1]])
	}
	return first
}

var notID = regexp.MustCompile(`[^a-z0-9]+`)

// ID is the id of the heading of a dotted name: spec-approval-paths for
// spec.approval[].paths.
func ID(name string) string {
	return strings.Trim(notID.ReplaceAllString(strings.ToLower(name), "-"), "-")
}
