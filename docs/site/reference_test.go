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

package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/docs/site/internal/commands"
	"github.com/JairJosafath/thopus/docs/site/internal/crds"
	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/index"
	"github.com/JairJosafath/thopus/docs/site/internal/nav"
	"github.com/JairJosafath/thopus/docs/site/internal/prose"
	"github.com/JairJosafath/thopus/docs/site/internal/repo"
	"github.com/JairJosafath/thopus/docs/site/internal/templates"
	"github.com/JairJosafath/thopus/docs/site/internal/values"
)

// The tests here hold the reference against the repository's own files, which
// they read without the packages that write the pages.

// versionsOf are the working tree and the tags that have the CRDs, whose
// pages the site has too.
func versionsOf(t *testing.T) []generate.Version {
	t.Helper()
	root := filepath.Join("..", "..")
	tree, err := repo.Working(root)
	if err != nil {
		t.Fatal(err)
	}
	all := []generate.Version{{Name: "next", Ref: "main", Files: tree}}
	tags, err := repo.Tags(root)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tags, firstTag) {
		tree, err := repo.AtTag(root, firstTag)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, generate.Version{Name: "v0.33", Ref: firstTag, Files: tree})
	} else {
		t.Logf("the clone lacks %s: only the working tree is tested", firstTag)
	}
	return all
}

const firstTag = "v0.33.2"

func pagesOf(t *testing.T, g generate.Generator, v generate.Version) []generate.Page {
	t.Helper()
	pages, err := g.Pages(v)
	if err != nil {
		t.Fatal(err)
	}
	return pages
}

var headingID = regexp.MustCompile(`^#+ .* \{#([a-z0-9-]+)\}$`)

// sections splits a page at its headings, by their ids. What is above the
// first is under "". Two headings of one id fail the test.
func sections(t *testing.T, page generate.Page) map[string]string {
	t.Helper()
	found, id := map[string]string{}, ""
	for line := range strings.Lines(page.Body) {
		if m := headingID.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			id = m[1]
			if _, twice := found[id]; twice {
				t.Errorf("%s has two headings #%s", page.Title, id)
			}
		}
		found[id] += line
	}
	return found
}

// shown are the keywords of a schema that a page shows, or that say nothing
// to a reader. A keyword that isn't here fails the test: the page would keep
// it a secret.
var shown = []string{
	"additionalProperties", "default", "description", "enum", "format", "items", "maxItems", "maxLength",
	"maxProperties", "maximum", "minItems", "minLength", "minProperties", "minimum", "pattern", "properties",
	"required", "type", "x-kubernetes-int-or-string", "x-kubernetes-list-map-keys", "x-kubernetes-list-type",
	"x-kubernetes-map-type", "x-kubernetes-validations",
}

var ruleItem = regexp.MustCompile(`(?m)^ +- (?:message|messageExpression|rule): `)

// Every kind has a page, and every field, limit, rule and message is on it,
// under the field's own heading (#679).
func TestResources(t *testing.T) {
	t.Parallel()
	for _, v := range versionsOf(t) {
		bySource := map[string]generate.Page{}
		for _, p := range pagesOf(t, crds.Generator{}, v) {
			bySource[p.Source] = p
		}
		files, err := fs.Glob(v.Files, crds.Dir+"/*.yaml")
		if err != nil || len(files) < 15 {
			t.Fatalf("%s has the CRDs %q, %v", v.Name, files, err)
		}
		rules := 0
		for _, file := range files {
			page, ok := bySource[file]
			if !ok || !slices.Contains(page.StandsFor, file) {
				t.Errorf("%s: no page stands for %s", v.Name, file)
				continue
			}
			b, err := fs.ReadFile(v.Files, file)
			if err != nil {
				t.Fatal(err)
			}
			var crd map[string]any
			if err := yaml.Unmarshal(b, &crd); err != nil {
				t.Fatal(err)
			}
			spec := crd["spec"].(map[string]any)
			names := spec["names"].(map[string]any)
			if page.Title != names["kind"] || page.Description == "" {
				t.Errorf("%s: %s is called %q: %q", v.Name, file, page.Title, page.Description)
			}
			h := &held{t: t, page: v.Name + " " + page.Title, sections: sections(t, page)}
			served := spec["versions"].([]any)
			newest := served[len(served)-1].(map[string]any)
			root := newest["schema"].(map[string]any)["openAPIV3Schema"].(map[string]any)
			// What the kind is, in the first sentence, the glossary says instead.
			if text, ok := root["description"].(string); ok {
				if !strings.HasPrefix(page.Body, prose.Sentence(text)) {
					root["description"] = crds.Details(text)
				} else if v.Name == "next" {
					t.Errorf("%s starts with the comment of its Go type: internal/crds finds no entry \"### %s\" "+
						"among the kinds of docs/concepts/glossary.md", h.page, page.Title)
				}
			}
			h.schema("", "", root)
			rules += h.rules
			// Every rule starts an item of the file, with whichever key comes first.
			if written := len(ruleItem.FindAll(b, -1)); h.rules != written {
				t.Errorf("%s: %d rules were looked for, and the file has %d", h.page, h.rules, written)
			}
		}
		if rules < 100 {
			t.Errorf("%s: only %d rules were found in the CRDs", v.Name, rules)
		}
	}
}

// held compares a schema with the sections of its page.
type held struct {
	t        *testing.T
	page     string
	sections map[string]string
	rules    int
}

func (h *held) want(id, what, text string) {
	h.t.Helper()
	if !strings.Contains(h.sections[id], text) {
		h.t.Errorf("%s: #%s lacks the %s %s", h.page, id, what, text)
	}
}

// schema checks what the schema at a path says against the section id.
func (h *held) schema(name, id string, s map[string]any) {
	for key := range s {
		if key == "anyOf" && s["x-kubernetes-int-or-string"] == true {
			continue // the same said twice
		}
		if !slices.Contains(shown, key) {
			h.t.Errorf("%s: %s has %s, which no page shows", h.page, name, key)
		}
	}
	h.limits(id, s)
	if text, ok := s["description"].(string); ok {
		for word := range strings.FieldsSeq(plain(prose.ForReaders(text))) {
			if !strings.Contains(plain(h.sections[id]), word) {
				h.t.Errorf("%s: #%s lacks %q of its description", h.page, id, word)
			}
		}
	}
	rules, _ := s["x-kubernetes-validations"].([]any)
	for _, r := range rules {
		h.rules++
		rule := r.(map[string]any)
		h.want(id, "rule", prose.Code(oneLine(rule["rule"])))
		if message, ok := rule["message"]; ok {
			h.want(id, "message", prose.Escape(oneLine(message)))
		} else if message, ok := rule["messageExpression"]; ok {
			h.want(id, "message", prose.Code(oneLine(message)))
		}
	}
	for _, key := range []string{"items", "additionalProperties"} {
		if child, ok := s[key].(map[string]any); ok {
			if strings.Contains(h.sections[id], "Its fields are those of Kubernetes'") {
				child = maps.Clone(child)
				delete(child, "description")
			}
			h.schema(name, id, child)
		}
	}
	required, _ := s["required"].([]any)
	properties, _ := s["properties"].(map[string]any)
	for field, child := range properties {
		if name == "" && slices.Contains([]string{"apiVersion", "kind", "metadata"}, field) {
			continue
		}
		full := strings.TrimPrefix(name+"."+field, ".")
		id := prose.ID(full)
		if h.sections[id] == "" {
			if !strings.Contains(h.sections[prose.ID(name)], "Its fields are those of Kubernetes'") {
				h.t.Errorf("%s has no heading for %s", h.page, full)
			}
			continue
		}
		if name != "" && slices.Contains(required, any(field)) {
			h.want(id, "word", "**required**")
		}
		h.schema(full, id, child.(map[string]any))
	}
}

// limits checks the numbers, the pattern, the choices and the default.
func (h *held) limits(id string, s map[string]any) {
	for _, key := range []string{
		"minimum", "maximum", "minLength", "maxLength", "minItems", "maxItems", "minProperties", "maxProperties",
	} {
		if n, ok := s[key]; ok {
			text := fmt.Sprint(n)
			if n == 1 && s[strings.Replace(key, "min", "max", 1)] == 1 {
				text = "exactly 1"
			}
			if !regexp.MustCompile(`(^|\D)` + regexp.QuoteMeta(text) + `(\D|$)`).MatchString(h.sections[id]) {
				h.t.Errorf("%s: #%s lacks the %s %s", h.page, id, key, text)
			}
		}
	}
	if pattern, ok := s["pattern"].(string); ok {
		h.want(id, "pattern", prose.Code(pattern))
	}
	if enum, ok := s["enum"].([]any); ok {
		for _, choice := range enum {
			if choice == "" {
				choice = `""`
			}
			h.want(id, "choice", prose.Code(fmt.Sprint(choice)))
		}
	}
	switch preset := s["default"].(type) {
	case nil, map[string]any, []any:
	default:
		if preset == "" {
			preset = `""`
		}
		h.want(id, "default", "default "+prose.Code(fmt.Sprint(preset)))
	}
}

func oneLine(v any) string { return strings.Join(strings.Fields(fmt.Sprint(v)), " ") }

var (
	link = regexp.MustCompile(`\]\([^)\s]*\)`)
	mark = regexp.MustCompile("[`\\\\\\[\\]<>*]")
)

// plain is text without what Markdown adds to it.
func plain(s string) string { return mark.ReplaceAllString(link.ReplaceAllString(s, ""), "") }

// lengths are the keywords that a row of the page of limits has the numbers of.
var lengths = []string{"minimum", "maximum", "minItems", "maxItems", "minProperties", "maxProperties"}

// Every number, list and map that a spec limits has its row, with what the
// schema says. The rules, which may say less, are the generator's own test.
func TestLimits(t *testing.T) {
	t.Parallel()
	for _, v := range versionsOf(t) {
		pages := pagesOf(t, crds.Limits{}, v)
		if len(pages) != 1 {
			t.Fatalf("%s: %d pages of limits", v.Name, len(pages))
		}
		parts := sections(t, pages[0])
		rowOf := func(kind, name string) string {
			return regexp.MustCompile("(?m)^.*`" + regexp.QuoteMeta(name) + "`.*$").FindString(parts[strings.ToLower(kind)])
		}
		files, err := fs.Glob(v.Files, crds.Dir+"/*.yaml")
		if err != nil {
			t.Fatal(err)
		}
		rows := 0
		for _, file := range files {
			b, err := fs.ReadFile(v.Files, file)
			if err != nil {
				t.Fatal(err)
			}
			var crd map[string]any
			if err := yaml.Unmarshal(b, &crd); err != nil {
				t.Fatal(err)
			}
			spec := crd["spec"].(map[string]any)
			kind := fmt.Sprint(spec["names"].(map[string]any)["kind"])
			served := spec["versions"].([]any)
			root := served[len(served)-1].(map[string]any)["schema"].(map[string]any)["openAPIV3Schema"].(map[string]any)
			var walk func(name string, s map[string]any)
			walk = func(name string, s map[string]any) {
				cells := strings.Split(rowOf(kind, name)+"| | | ", " | ")
				limited := false
				for _, key := range lengths {
					n, ok := s[key]
					limited = limited || ok
					if ok && !strings.Contains(fmt.Sprint(s["x-kubernetes-validations"]), "size(self) <= ") &&
						!slices.Contains(strings.Fields(cells[2]), fmt.Sprint(n)) {
						t.Errorf("%s: the row of %s %s is %q, and lacks the %s %v", v.Name, kind, name, cells, key, n)
					}
				}
				if preset, ok := s["default"]; ok && slices.Contains([]any{"integer", "number"}, s["type"]) {
					limited = true
					if cells[1] != fmt.Sprint(preset) {
						t.Errorf("%s: the row of %s %s is %q, and lacks the default %v", v.Name, kind, name, cells, preset)
					}
				}
				if limited {
					rows++
				}
				if items, ok := s["items"].(map[string]any); ok {
					walk(name+"[]", items)
				}
				if values, ok := s["additionalProperties"].(map[string]any); ok {
					walk(name+".<name>", values)
				}
				properties, _ := s["properties"].(map[string]any)
				for field, child := range properties {
					if name != "" || field != "metadata" && field != "status" {
						walk(strings.TrimPrefix(name+"."+field, "."), child.(map[string]any))
					}
				}
			}
			walk("", root)
		}
		if made := strings.Count(pages[0].Body, "\n| [`"); made != rows || rows < 40 {
			t.Errorf("%s: the page has %d rows, and the CRDs %d fields with a limit", v.Name, made, rows)
		}
		if v.Ref != firstTag {
			continue // its numbers may change
		}
		for field, want := range map[string]string{
			"agent spec.timeoutMinutes": "| 45 | from 5 to 240 |",
			"crew spec.parallel":        "| 1 | from 1 to 5 |",
			"problem spec.prompts":      "|  | at most 50 items |",
			"unit spec.uses":            "|  | at most 20 items |",
		} {
			kind, name, _ := strings.Cut(field, " ")
			if row := rowOf(kind, name); !strings.Contains(row, want) {
				t.Errorf("%s: the row of %s is %q, want %s", v.Name, field, row, want)
			}
		}
	}
}

// Kubernetes' own types are linked, not written out. The list is here so that
// a type of ours that looks like one is noticed.
func TestKubernetesTypes(t *testing.T) {
	t.Parallel()
	types := regexp.MustCompile(`Kubernetes' \[(\w+)\]\(https://pkg\.go\.dev/k8s\.io/\w+@v0\.\d+\.\d+/`)
	found := map[string]bool{}
	for _, p := range pagesOf(t, crds.Generator{}, versionsOf(t)[0]) {
		for _, m := range types.FindAllStringSubmatch(p.Body, -1) {
			found[m[1]] = true
		}
	}
	want := []string{"Affinity", "Condition", "EnvVar", "ResourceRequirements", "Toleration"}
	if got := slices.Sorted(maps.Keys(found)); !slices.Equal(got, want) {
		t.Errorf("the pages link the types %q, want %q", got, want)
	}
}

// Every value and every word about one is on the page (#679).
func TestValues(t *testing.T) {
	t.Parallel()
	for _, v := range versionsOf(t) {
		pages := pagesOf(t, values.Generator{}, v)
		if len(pages) != 1 || !slices.Contains(pages[0].StandsFor, values.File) {
			t.Fatalf("%s: no page stands for the values", v.Name)
		}
		src, err := fs.ReadFile(v.Files, values.File)
		if err != nil {
			t.Fatal(err)
		}
		parts := sections(t, pages[0])
		page := words(pages[0].Body)

		var file yaml.Node
		if err := yaml.Unmarshal(src, &file); err != nil {
			t.Fatal(err)
		}
		inFile := map[int]bool{} // the lines of the keys whose default is only linked
		var walk func(name, under string, n *yaml.Node)
		walk = func(name, under string, n *yaml.Node) {
			for i := 0; i+1 < len(n.Content) && n.Kind == yaml.MappingNode; i += 2 {
				key, value := n.Content[i], n.Content[i+1]
				full := strings.TrimPrefix(name+"."+key.Value, ".")
				at := under
				if parts[prose.ID(full)] != "" {
					at = prose.ID(full)
				}
				text := parts[at]
				if strings.Contains(text, "[in the file]") {
					inFile[key.Line] = true
					continue
				}
				if at != prose.ID(full) && !strings.Contains(text, key.Value+":") {
					t.Errorf("%s: %s is not on the page", v.Name, full)
				}
				if value.Kind == yaml.ScalarNode && value.Value != "" &&
					!strings.Contains(value.Value, "\n") && !strings.Contains(text, value.Value) {
					t.Errorf("%s: %s lacks its default %q", v.Name, full, value.Value)
				}
				walk(full, at, value)
			}
		}
		walk("", "", file.Content[0])
		if len(inFile) > 3 {
			t.Errorf("%s: the defaults of %d values are only linked", v.Name, len(inFile))
		}

		inside := -1 // the indent of such a key, while its lines last
		for i, line := range strings.Split(forReaders(string(src)), "\n") {
			text := strings.TrimSpace(line)
			if text == "" {
				continue
			}
			indent := strings.Index(line, text)
			if indent <= inside {
				inside = -1
			}
			if inFile[i+1] {
				inside = indent
			}
			said := []string{text}
			if key := inComment.FindStringSubmatch(text); key != nil {
				said = key[1:]
			}
			for _, part := range said {
				if inside < 0 && strings.HasPrefix(text, "#") && !strings.Contains(page, words(part)) {
					t.Errorf("%s: line %d is not on the page: %s", v.Name, i+1, text)
				}
			}
		}
	}
}

// origin is a plan or an issue that a comment came from, and its place there.
// It may go on on the next line.
var origin = regexp.MustCompile(`docs/plans/[\w./-]+(?:,[\s#]+(?:decisions?|steps?|"[^"]*"|T\d+)[^();]*)?|#\d{2,}`)

var lineStart = regexp.MustCompile(`\n *#* *`)

// forReaders is the values file as the page has it: without the origins, and
// with every line in its place.
func forReaders(src string) string {
	return origin.ReplaceAllStringFunc(src, func(s string) string {
		return strings.Join(lineStart.FindAllString(s, -1), "")
	})
}

// A page of the reference is for who uses thopus, and the comments it is made
// from are not: no plan and no issue of the project is on one.
func TestNoOrigins(t *testing.T) {
	t.Parallel()
	inside := regexp.MustCompile(`docs/plans/|[( ]#\d{2,}\b`)
	for _, v := range versionsOf(t) {
		for _, g := range generators {
			for _, p := range pagesOf(t, g, v) {
				for line := range strings.Lines(p.Description + "\n" + p.Body) {
					if inside.MatchString(line) {
						t.Errorf("%s: %s has %s", v.Name, p.Title, line)
					}
				}
			}
		}
	}
	files := os.DirFS(filepath.Join("..", ".."))
	names, err := fs.Glob(files, commands.Dir+"/*.md")
	if err != nil || len(names) < 5 {
		t.Fatalf("the commands have the pages %q, %v", names, err)
	}
	for _, name := range names {
		if m := inside.FindString(text(t, files, name)); m != "" {
			t.Errorf("%s has %s", name, m)
		}
	}
}

// inComment is a key without a default, "# namespace: monitoring".
var inComment = regexp.MustCompile(`^# ([a-z]\w*):(?: (.*))?$`)

// words is what a text says, without its marks, lines and Markdown.
func words(s string) string {
	return strings.Join(regexp.MustCompile(`[\pL\pN]+`).FindAllString(plain(s), -1), " ")
}

// Each page of a command says what the command prints now (#679).
func TestCommands(t *testing.T) {
	t.Parallel()
	stale, err := commands.Stale(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) > 0 {
		t.Errorf("%s: %q are not what the commands print: run `go run . commands` in docs/site", commands.Dir, stale)
	}
}

// noCondition are the constants called Reason that no condition has, and why.
var noCondition = map[string]string{
	"ReasonTended": "how a round of a Problem ended, in its status.history",

	// The step that sets Connected takes these out and explains them on the page.
	"ReasonWaitingForCode": plannedConnected,
	"ReasonCodeExpired":    plannedConnected,
	"ReasonWaitingForSign": plannedConnected,
	"ReasonAccountRefused": plannedConnected,
	"ReasonAgentStopped":   plannedConnected,
}

const plannedConnected = "an Agent's Connected, which nothing sets yet (#962, step 7 of docs/plans/plan-with-your-own-ai.md)"

// A reader who sees a reason in a condition finds it on the page of conditions:
// one that is a constant called Reason, and one that is written as a text right
// after the condition's status.
func TestConditionsPageHasEveryReason(t *testing.T) {
	t.Parallel()
	files := os.DirFS(filepath.Join("..", ".."))
	const page = "docs/reference/conditions.md"
	onPage := text(t, files, page)
	var sources []string
	for _, dir := range []string{"api/v1beta1", "internal/model", "internal/controller", "internal/engine"} {
		found, err := fs.Glob(files, dir+"/*.go")
		if err != nil || len(found) == 0 {
			t.Fatalf("%s has the files %q, %v", dir, found, err)
		}
		sources = append(sources, found...)
	}
	reasons := map[string]string{} // where each is, by what a status says
	states := []string{"ConditionTrue", "ConditionFalse", "ConditionUnknown"}
	written := 0
	for _, source := range sources {
		if strings.HasSuffix(source, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), source, text(t, files, source), 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				for i := 1; i < len(call.Args); i++ {
					status, _ := call.Args[i-1].(*ast.SelectorExpr)
					reason, _ := call.Args[i].(*ast.BasicLit)
					if status == nil || reason == nil || !slices.Contains(states, status.Sel.Name) {
						continue
					}
					value, err := strconv.Unquote(reason.Value)
					if err != nil {
						t.Fatal(err)
					}
					reasons[value], written = source, written+1
				}
			}
			spec, ok := n.(*ast.ValueSpec)
			if !ok {
				return true
			}
			for i, name := range spec.Names {
				if !strings.HasPrefix(name.Name, "Reason") || noCondition[name.Name] != "" {
					continue
				}
				value := ""
				if i < len(spec.Values) {
					if literal, ok := spec.Values[i].(*ast.BasicLit); ok {
						value, _ = strconv.Unquote(literal.Value)
					}
				}
				if value == "" {
					t.Errorf("%s: %s is no text that this test can read", source, name.Name)
					continue
				}
				reasons[value] = source + ": " + name.Name
			}
			return true
		})
	}
	if len(reasons) < 80 || written < 10 {
		t.Errorf("only the reasons %v were found, %d of them written as a text", reasons, written)
	}
	for _, reason := range slices.Sorted(maps.Keys(reasons)) {
		if !strings.Contains(onPage, "`"+reason+"`") {
			t.Errorf("%s lacks `%s` (%s): say when it shows, and what to do, or name it in noCondition",
				page, reason, reasons[reason])
		}
	}
}

// The list of the guides on GitHub is that of the navigation.
func TestIndex(t *testing.T) {
	t.Parallel()
	files := os.DirFS(filepath.Join("..", ".."))
	list, err := index.List(files)
	if err != nil {
		t.Fatal(err)
	}
	if text(t, files, index.File) != list {
		t.Errorf("%s is not what %s says: run `go run . index` in docs/site", index.File, nav.Dir)
	}
}

// The page of the templates has every one, and the chart installs each at its
// version in templates/versions.txt (#693, #694).
func TestTemplateVersions(t *testing.T) {
	t.Parallel()
	files := os.DirFS(filepath.Join("..", ".."))
	pages, err := templates.Generator{}.Pages(generate.Version{Files: files})
	if err != nil || len(pages) != 1 {
		t.Fatalf("Pages = %v, %v", pages, err)
	}
	var chart struct {
		Catalog struct {
			Entries []struct{ Name, Template, Ref string }
		}
	}
	if err := yaml.Unmarshal([]byte(text(t, files, templates.Catalog)), &chart); err != nil {
		t.Fatal(err)
	}
	type entry struct{ name, ref string }
	catalog := map[string]entry{}
	for _, e := range chart.Catalog.Entries {
		catalog[cmp.Or(e.Template, e.Name)] = entry{e.Name, e.Ref}
	}
	for line := range strings.Lines(text(t, files, templates.Versions)) {
		f := strings.Fields(line)
		if len(f) != 2 || strings.HasPrefix(f[0], "#") {
			continue
		}
		e, installed := catalog[f[0]]
		want := fmt.Sprintf("| `%s` | %s |", e.name, f[1])
		if !installed {
			want = fmt.Sprintf("`%s` %s", f[0], f[1])
		}
		if !strings.Contains(pages[0].Body, want) {
			t.Errorf("the page lacks %s", want)
		}
		if installed && e.ref != f[1] {
			t.Errorf("%s installs %s at %s; %s has %s", templates.Catalog, f[0], e.ref, templates.Versions, f[1])
		}
	}
}
