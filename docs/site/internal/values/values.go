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
// Package values makes the reference of the chart's values from values.yaml
// and its comments, which stay as they are.
package values

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/prose"
)

// File is the chart's values.
const File = "dist/chart/values.yaml"

// Value is one of them.
type Value struct {
	Name    string // from the root, with dots
	Comment string // without its marks
	Default string // its lines in the file; "" when it has none, or parts of its own
	Line    int    // where the key is
	Example string // what a comment under an empty value shows
	Unset   bool   // the file has it in a comment: the chart has no default
	Parts   []*Value
	shown   []string // the names of what Default holds
}

// Generator is the page of the values.
type Generator struct{}

// Name implements generate.Generator.
func (Generator) Name() string { return "values" }

// Pages implements generate.Generator.
func (Generator) Pages(v generate.Version) ([]generate.Page, error) {
	src, err := fs.ReadFile(v.Files, File)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	all, err := Read(src)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", File, err)
	}
	var folded []string
	for _, v := range all {
		if len(v.Parts) > 1 {
			folded = append(folded, prose.ID(v.Name))
		}
	}
	return []generate.Page{{
		Slug: "values", Title: "Helm chart values", Source: File, StandsFor: []string{File},
		Description: "Every value of the Helm chart, with its default and what it does.",
		Body:        write(all, &prose.Writer{Files: v.Files, Dir: path.Dir(File), Names: names(all), Breaks: true}),
		Folded:      folded,
	}}, nil
}

var (
	// optional is a key in a comment, with one #, that stands where the key
	// would: "# nameOverride: """. Prose starts with a capital.
	optional = regexp.MustCompile(`^( *)# ([a-z]\w*:(?: .*)?)$`)
	// more is the rest of it, indented below the key.
	more = regexp.MustCompile(`^( *)#( {2,}\S.*)$`)
	// empty is a value that a comment below it may show an example of.
	empty = regexp.MustCompile(`(?:\{\}|\[\])\s*$`)
)

// Read reads the values in the order of the file.
func Read(src []byte) ([]*Value, error) {
	lines := strings.Split(strings.TrimRight(string(src), "\n"), "\n")
	unset, examples := map[int]bool{}, map[int]string{}
	// Bring the keys that are in comments to life, so that the YAML parser
	// finds each in its place.
	for i := 0; i < len(lines); i++ {
		if m := more.FindStringSubmatch(lines[i]); m != nil && i > 0 && empty.MatchString(lines[i-1]) {
			key := i // the line of the key, counted from 1
			var shown []string
			for ; i < len(lines); i++ {
				m = more.FindStringSubmatch(lines[i])
				if m == nil {
					break
				}
				shown = append(shown, m[2])
				lines[i] = ""
			}
			examples[key] = dedent(shown)
			i--
			continue
		}
		m := optional.FindStringSubmatch(lines[i])
		if m == nil || i > 0 && prosaic(lines[i-1]) {
			continue
		}
		unset[i+1] = true
		lines[i] = m[1] + m[2]
		for i+1 < len(lines) {
			rest := more.FindStringSubmatch(lines[i+1])
			if rest == nil || len(rest[1]) != len(m[1]) {
				break
			}
			i++
			lines[i] = rest[1] + strings.TrimPrefix(rest[2], " ")
		}
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(strings.Join(lines, "\n")), &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("no map of values")
	}
	r := reader{lines: lines, unset: unset, examples: examples}
	all := r.read("", doc.Content[0], len(lines)+1)
	giveBack(all)
	return all, nil
}

// giveBack gives goCache the first paragraph above agentSandboxes, which the
// file had in one comment up to v0.33.2 and which speaks of goCache alone.
func giveBack(all []*Value) {
	for _, sandboxes := range all {
		first, rest, more := strings.Cut(sandboxes.Comment, "\n\n")
		if sandboxes.Name != "agentSandboxes" || !more || !strings.HasPrefix(first, "The Go build caches") {
			continue
		}
		for _, v := range all {
			if v.Name == "goCache" && v.Comment == "" {
				v.Comment, sandboxes.Comment = first, rest
			}
		}
	}
}

// prosaic is a line of a comment with one # that isn't a key: what follows it
// in the same comment is its text, even "note: ...".
func prosaic(line string) bool {
	text := strings.TrimLeft(line, " ")
	return strings.HasPrefix(text, "# ") && !optional.MatchString(line)
}

type reader struct {
	lines    []string
	unset    map[int]bool
	examples map[int]string
}

// read reads a map whose last line is before end.
func (r *reader) read(parent string, m *yaml.Node, end int) []*Value {
	var all []*Value
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, node := m.Content[i], m.Content[i+1]
		v := &Value{
			Name: strings.TrimPrefix(parent+"."+key.Value, "."), Line: key.Line,
			Unset: r.unset[key.Line], Example: r.examples[key.Line],
		}
		if m.Style != yaml.FlowStyle {
			v.Comment = r.comment(key.Line)
		}
		stop := end
		if i+2 < len(m.Content) {
			stop = m.Content[i+2].Line
		}
		if node.Kind == yaml.MappingNode && len(node.Content) > 0 && !v.Unset && (parent == "" || r.explained(node, key.Line, stop)) {
			v.Parts = r.read(v.Name, node, stop)
		} else {
			v.Default, v.shown = r.source(node, stop), within(v.Name, node)
		}
		all = append(all, v)
	}
	return all
}

// explained reports whether a comment says something of the map's parts. A map
// without one, such as the resources of a pod, reads best as it is written.
func (r *reader) explained(m *yaml.Node, key, stop int) bool {
	if m.Style&yaml.FlowStyle != 0 {
		return false
	}
	for i, l := range r.lines[key : stop-1] { // from the line below the key
		text := strings.TrimLeft(l, " ")
		if strings.HasPrefix(text, "#") && len(l)-len(text) >= m.Column-1 || r.unset[key+1+i] {
			return true
		}
	}
	return false
}

// comment is the comment right above a line.
func (r *reader) comment(line int) string {
	start := line - 1
	for start > 0 && strings.HasPrefix(strings.TrimSpace(r.lines[start-1]), "#") {
		start--
	}
	text := make([]string, 0, line-1-start)
	for _, l := range r.lines[start : line-1] {
		l = strings.TrimPrefix(strings.TrimSpace(l), "#")
		text = append(text, strings.TrimPrefix(strings.TrimPrefix(l, "#"), " "))
	}
	return strings.Trim(strings.Join(text, "\n"), "\n")
}

// source is a value as the file has it, up to the line before stop.
func (r *reader) source(n *yaml.Node, stop int) string {
	first := r.lines[n.Line-1]
	if n.Kind == yaml.ScalarNode || n.Style&yaml.FlowStyle != 0 || short(n) {
		one := *n
		one.HeadComment, one.LineComment, one.FootComment = "", "", ""
		if n.Kind != yaml.ScalarNode {
			one.Style = yaml.FlowStyle
		}
		b, err := yaml.Marshal(&one)
		if err != nil {
			return strings.TrimSpace(first)
		}
		return strings.TrimSpace(string(b))
	}
	var lines []string
	base := len(first) - len(strings.TrimLeft(first, " "))
	for _, l := range r.lines[n.Line-1 : stop-1] {
		if text := strings.TrimLeft(l, " "); text != "" && len(l)-len(text) < base {
			break
		}
		lines = append(lines, l)
	}
	// A comment at its end is the next key's.
	for len(lines) > 0 {
		last := strings.TrimSpace(lines[len(lines)-1])
		if last != "" && last[0] != '#' {
			break
		}
		lines = lines[:len(lines)-1]
	}
	return dedent(lines)
}

// within is the names of a map's parts and of theirs.
func within(parent string, n *yaml.Node) []string {
	var all []string
	for i := 0; n.Kind == yaml.MappingNode && i+1 < len(n.Content); i += 2 {
		name := parent + "." + n.Content[i].Value
		all = append(append(all, name), within(name, n.Content[i+1])...)
	}
	return all
}

// short is a list of a word or two.
func short(n *yaml.Node) bool {
	return n.Kind == yaml.SequenceNode && len(n.Content) < 4 &&
		!slices.ContainsFunc(n.Content, func(item *yaml.Node) bool { return item.Kind != yaml.ScalarNode })
}

func dedent(lines []string) string {
	base := -1
	for _, l := range lines {
		if text := strings.TrimLeft(l, " "); text != "" && (base < 0 || len(l)-len(text) < base) {
			base = len(l) - len(text)
		}
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l[min(max(base, 0), len(l)):]
	}
	return strings.Join(out, "\n")
}

// names maps each value, and those that a default shows, to its heading, for
// the comments that name it.
func names(all []*Value) map[string]string {
	ids := map[string]string{}
	var add func([]*Value)
	add = func(all []*Value) {
		for _, v := range all {
			ids[v.Name] = prose.ID(v.Name)
			for _, name := range v.shown {
				ids[name] = prose.ID(v.Name)
			}
			add(v.Parts)
		}
	}
	add(all)
	return ids
}

// long is the most lines a default takes on the page.
const long = 60

func write(all []*Value, text *prose.Writer) string {
	var b strings.Builder
	b.WriteString("Set these with `--set` or in a values file of your own, as [Helm](https://helm.sh/docs/chart_template_guide/values_files/) has it. " +
		"A value that says *not set* has no default: the chart leaves it out until you give one.\n" +
		"\n")
	index := func(all []*Value) {
		b.WriteString("| Value | What it is for |\n| --- | --- |\n")
		for _, v := range all {
			fmt.Fprintf(&b, "| [`%s`](#%s) | %s |\n", v.Name, prose.ID(v.Name), prose.Escape(brief(v.Comment)))
		}
	}
	index(all)
	var add func(v *Value, level int)
	add = func(v *Value, level int) {
		fmt.Fprintf(&b, "\n%s `%s` {#%s}\n", strings.Repeat("#", level), v.Name, prose.ID(v.Name))
		if v.Parts == nil || v.Unset {
			b.WriteString("\n" + v.preset() + "\n")
			if len(v.shown) > 0 && strings.Count(v.Default, "\n") < long {
				// By their whole names, so that a search finds them here.
				b.WriteString("\nHolds `" + strings.Join(v.shown, "`, `") + "`.\n")
			}
		}
		if v.Comment != "" {
			b.WriteString("\n" + text.Markdown(v.Comment) + "\n")
		}
		if v.Example != "" {
			fmt.Fprintf(&b, "\nFor example:\n\n```yaml\n%s\n```\n", prose.ForReaders(v.Example))
		}
		if level == 2 && len(v.Parts) > 1 {
			b.WriteString("\n")
			index(v.Parts) // to go to one from: the site folds what follows
		}
		for _, part := range v.Parts {
			add(part, min(level+1, 4))
		}
	}
	for _, v := range all {
		add(v, 2)
	}
	return b.String()
}

var aside = regexp.MustCompile(` \([^()]*\)`)

// brief is a line about a value: its first sentence without what is in
// brackets, and only as far as its colon when it is long.
func brief(comment string) string {
	s := strings.ReplaceAll(aside.ReplaceAllString(prose.Sentence(comment), ""), "`", "")
	if head, _, ok := strings.Cut(s, ": "); ok && len(s) > 120 {
		return head + "."
	}
	return s
}

func (v *Value) preset() string {
	lines := strings.Count(v.Default, "\n") + 1
	switch {
	case v.Unset && (v.Default == "" || v.Default == `""` || v.Default == "{}" || v.Default == "[]"):
		return "Default: *not set*"
	case v.Unset && lines == 1 && !strings.HasPrefix(v.Default, "- "):
		return "Default: *not set*. For example: " + prose.Code(v.Default)
	case v.Unset:
		return "Default: *not set*. For example:\n\n```yaml\n" + prose.ForReaders(v.Default) + "\n```"
	case lines > long:
		return fmt.Sprintf("Default: %d lines, [in the file](/%s?plain=1#L%d-L%d)", lines, File, v.Line, v.Line+lines)
	case lines > 1:
		return "Default:\n\n```yaml\n" + prose.ForReaders(v.Default) + "\n```"
	}
	return "Default: " + prose.Code(v.Default)
}
