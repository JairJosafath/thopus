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
package templatelist

import (
	"maps"
	"strings"
	"testing"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

var (
	commit1 = strings.Repeat("a", 40)
	commit2 = strings.Repeat("b", 40)
)

// goodList has a proven version, one whose proof failed and one nobody proved.
var goodList = `templates:
  - name: shell-tool
    description: Commands in POSIX shell.
    repository: https://git.example.com/you/templates
    path: shell
    license: Apache-2.0
    needs: []
    types: [cli]
    about: [shell]
    versions:
      - ref: v1.0.0
        proof: {proven: true, date: 2026-12-25, commit: ` + commit1 + `, release: v0.33.2}
      - ref: v1.1.0
        proof: {proven: false, date: 2026-12-26, commit: ` + commit2 + `, release: v0.33.2, failed: [check]}
      - ref: v1.2.0
`

func parse(t *testing.T, text string) List {
	t.Helper()
	list, err := Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestParseRefuses816(t *testing.T) {
	t.Parallel()
	parse(t, goodList)
	if list := parse(t, "# only a comment\n"); len(list.Templates) != 0 {
		t.Errorf("an empty list has %d templates", len(list.Templates))
	}
	for name, tt := range map[string]struct{ old, new, want string }{
		"no license":                {"license: Apache-2.0", "license: ''", "SPDX"},
		"no needs":                  {"    needs: []\n", "", "needs is missing"},
		"no types":                  {"    types: [cli]\n", "", "types is missing"},
		"a type of no app":          {"types: [cli]", "types: [game]", "is not one of"},
		"about nothing":             {"    about: [shell]\n", "", "about is missing"},
		"about no word":             {"about: [shell]", "about: ['-']", "no word"},
		"no repository":             {"https://git.example.com/you/templates", "git@example.com:you/templates", "http(s) address"},
		"a credential":              {"https://git", "https://me:hunter2@git", "http(s) address"},
		"a path out":                {"path: shell", "path: ../shell", "not a folder"},
		"an unknown field":          {"needs: []", "needs: []\n    trusted: true", "trusted"},
		"a ref in full":             {"ref: v1.2.0", "ref: refs/heads/main", "tag or a full commit"},
		"a version twice":           {"ref: v1.2.0", "ref: v1.0.0", "twice"},
		"a short commit":            {commit1, "aaaaaaa", "full commit"},
		"a day that isn't one":      {"2026-12-25", "yesterday", "is not a day"},
		"a failure unnamed":         {", failed: [check]", "", "names what failed"},
		"a proof of another commit": {"ref: v1.0.0", "ref: " + commit2, "another commit"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := Parse([]byte(strings.Replace(goodList, tt.old, tt.new, 1)))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
			if err != nil && strings.Contains(err.Error(), "hunter2") {
				t.Errorf("the error shows the credential: %v", err)
			}
		})
	}
}

// Only a proven version that isn't withdrawn can be installed.
func TestPick816(t *testing.T) {
	t.Parallel()
	list := parse(t, goodList)
	if _, v, err := list.Pick("shell-tool"); err != nil || v.Ref != "v1.0.0" {
		t.Errorf("Pick = %s, %v; want v1.0.0, the newest that is proven", v.Ref, err)
	}
	for what, want := range map[string]string{
		"shell-tool@v1.1.0": "the proof of v1.1.0 failed: check",
		"shell-tool@v1.2.0": "v1.2.0 has no proof",
		"shell-tool@main":   "no version",
		"other":             "no template",
	} {
		if _, _, err := list.Pick(what); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Pick(%s) error = %v, want %q", what, err, want)
		}
	}
	list.Templates[0].Versions[0].Withdrawn = "it deletes files"
	if _, _, err := list.Pick("shell-tool"); err == nil || !strings.Contains(err.Error(), "it deletes files") {
		t.Errorf("Pick of a withdrawn version: %v", err)
	}
}

func TestToProve816(t *testing.T) {
	t.Parallel()
	refs := func(base *List, next List) string {
		t.Helper()
		choices, err := ToProve(base, next)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(choices))
		for _, c := range choices {
			out = append(out, c.Version.Ref)
		}
		return strings.Join(out, " ")
	}
	list := parse(t, goodList)
	if got := refs(nil, list); got != "v1.0.0 v1.1.0 v1.2.0" {
		t.Errorf("without a base: %q", got)
	}
	// A version without a proof is always to be proven.
	if got := refs(&list, list); got != "v1.2.0" {
		t.Errorf("unchanged: %q", got)
	}
	if got := refs(&list, parse(t, strings.Replace(goodList, "path: shell", "path: other", 1))); got != "v1.0.0 v1.1.0 v1.2.0" {
		t.Errorf("another folder: %q", got)
	}
	if got := refs(&list, parse(t, strings.Replace(goodList, commit1, commit2, 1))); got != "v1.0.0 v1.2.0" {
		t.Errorf("another commit: %q", got)
	}
	withdrawn := parse(t, strings.Replace(goodList, "- ref: v1.0.0", "- ref: v1.0.0\n        withdrawn: broken", 1))
	if got := refs(&list, withdrawn); got != "v1.2.0" {
		t.Errorf("withdrawing asks for a proof: %q", got)
	}
	if got := refs(&withdrawn, list); got != "v1.0.0 v1.2.0" {
		t.Errorf("taking a withdrawal back: %q", got)
	}
	if _, err := ToProve(&list, List{}); err == nil || !strings.Contains(err.Error(), "shell-tool@v1.0.0") {
		t.Errorf("a version that left the list: %v", err)
	}
}

const catalog = `apiVersion: factory.thopus.io/v1beta1
kind: Framework
metadata: {name: shell-cli}
spec:
  description: Commands in POSIX shell.
  supportedTypes: [cli]
  template: {path: shell-cli}
---
apiVersion: factory.thopus.io/v1beta1
kind: Standard
metadata: {name: shell-standard}
spec:
  supportedTypes: [cli]
  supportedFrameworks: [shell-cli]
  template: {path: shell-standard}
  schedules:
    - {name: tidy, cron: "0 6 * * 1", goal: Tidy the scripts.}
---
apiVersion: factory.thopus.io/v1beta1
kind: Bundle
metadata: {name: shell-tool}
spec:
  frameworkRef: {name: shell-cli}
  standardRef: {name: shell-standard}
`

const proofYAML = `unit: {name: greeter, type: cli}
layers:
  - {side: Framework, template: shell-cli}
  - {side: Standard, template: shell-standard}
build: make dist
produces: [dist/main.sh]
mistakes:
  - {name: greeting, file: main.sh, replace: hello, with: bye, expect: FAIL greets}
  - {name: syntax, file: main.sh, replace: echo, with: if echo, expect: Syntax error}
`

func sharedTree(edits map[string]string) scaffold.Tree {
	tree := scaffold.Tree{
		CatalogFile:                        {Data: []byte(catalog)},
		scaffold.ProofFile:                 {Data: []byte(proofYAML)},
		"shell-cli/main.sh.tmpl":           {Data: []byte("echo hello\n")},
		"shell-standard/AGENTS.md.tmpl":    {Data: []byte("Keep it small.\n")},
		"shell-standard/docs/style/sh.md":  {Data: []byte("Quote variables.\n")},
		"shell-standard/Makefile":          {Data: []byte("check:\n")},
		"shell-standard/.thopus/README.md": {Data: []byte("never copied\n")},
	}
	for p, text := range edits {
		tree[p] = scaffold.File{Data: []byte(text)}
	}
	return tree
}

func entriesOf(t *testing.T, tree scaffold.Tree, ref, commit string) []Entry {
	t.Helper()
	list := parse(t, goodList)
	v := Version{Ref: ref, Proof: &Proof{Proven: true, Commit: commit}}
	entries, err := Entries(list.Templates[0], v, tree, "webshop", Public)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

// An install pins the commit that was proven, not the tag, and records what
// the yes was to.
func TestEntries816(t *testing.T) {
	t.Parallel()
	entries := entriesOf(t, sharedTree(nil), "v1.0.0", commit1)
	if len(entries) != 3 {
		t.Fatalf("%d entries, want 3", len(entries))
	}
	std := entries[1]
	if want := (factoryv1beta1.TemplateSource{URL: "https://git.example.com/you/templates", Ref: commit1,
		Path: "shell/shell-standard"}); std.Source() != want {
		t.Errorf("template = %+v, want %+v", std.Source(), want)
	}
	if std.Object.GetNamespace() != "webshop" || std.Accepted() == "" ||
		std.Object.GetAnnotations()[factoryv1beta1.AnnotationSharedTemplate] != "shell-tool@v1.0.0" {
		t.Errorf("metadata: namespace %q, annotations %v", std.Object.GetNamespace(), std.Object.GetAnnotations())
	}
	if len(std.Guides) != 2 || std.Guides["AGENTS.md.tmpl"] != "Keep it small.\n" {
		t.Errorf("guides = %v, want AGENTS.md.tmpl and docs/style/sh.md", std.Guides)
	}
	if entries[2].Accepted() != "" {
		t.Error("a Bundle, which has no template, has accepted guides")
	}
}

// What catalog.yaml may bring is catalog entries whose templates were proven.
func TestEntriesRefuse816(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ old, new, want string }{
		"another kind of object": {"kind: Bundle", "kind: Crew", "no catalog entry"},
		"a cluster's object": {"apiVersion: factory.thopus.io/v1beta1\nkind: Bundle",
			"apiVersion: rbac.authorization.k8s.io/v1\nkind: ClusterRoleBinding", "no catalog entry"},
		"a namespace of its own": {"{name: shell-cli}\nspec", "{name: shell-cli, namespace: kube-system}\nspec",
			"more than a name"},
		"an annotation":           {"{name: shell-tool}", "{name: shell-tool, annotations: {a: b}}", "more than a name"},
		"a template from nowhere": {"{path: shell-cli}", "{path: other}", "nothing proved it"},
		"a url of its own":        {"{path: shell-cli}", "{path: shell-cli, url: https://evil.example.com}", "names a url"},
		"the wrong side":          {"kind: Framework", "kind: Compute", "nothing proved it"},
		"another type than the list's": {"supportedTypes: [cli]\n  template: {path: shell-cli}",
			"supportedTypes: [service]\n  template: {path: shell-cli}", "no Framework in catalog.yaml does"},
		"an unknown field": {"spec:\n  frameworkRef", "spec:\n  trusted: please\n  frameworkRef", "trusted"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			text := strings.Replace(catalog, tt.old, tt.new, 1)
			if text == catalog {
				t.Fatal("the case changes nothing")
			}
			_, err := Entries(parse(t, goodList).Templates[0], Version{Ref: "v1", Proof: &Proof{Commit: commit1}},
				sharedTree(map[string]string{CatalogFile: text}), "webshop", Public)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
		})
	}
	tree := sharedTree(nil)
	delete(tree, CatalogFile)
	if _, err := Entries(Template{}, Version{Proof: &Proof{}}, tree, "webshop", Public); err == nil {
		t.Error("a template without a catalog.yaml is installed")
	}
}

// installed is a project whose export holds entries.
func installed(t *testing.T, entries []Entry) Installed {
	t.Helper()
	export := "apiVersion: factory.thopus.io/v1beta1\nkind: Project\nmetadata: {name: webshop, namespace: webshop}\n"
	for _, e := range entries {
		data, err := e.Manifest()
		if err != nil {
			t.Fatal(err)
		}
		export += "---\n" + string(data)
	}
	in, err := ReadInstalled([]byte(export))
	if err != nil {
		t.Fatal(err)
	}
	return in
}

// A person reads everything the first time, nothing when nothing agents read
// has changed, and what changed when it has.
func TestCompare816(t *testing.T) {
	t.Parallel()
	first := entriesOf(t, sharedTree(nil), "v1.0.0", commit1)[1]
	r, err := Compare(first, nil, nil)
	if err != nil || r.Known {
		t.Fatalf("the first time: known %v, %v", r.Known, err)
	}
	for _, want := range []string{"Keep it small.", "Quote variables.", "Tidy the scripts."} {
		if !strings.Contains(r.String(), want) {
			t.Errorf("the first review doesn't show %q:\n%s", want, r)
		}
	}

	was := installed(t, []Entry{first}).Find(model.SideStandard, "shell-standard")
	if was == nil {
		t.Fatal("the installed Standard isn't read back")
	}
	before := first.Guides
	check := func(name string, edits map[string]string, known bool, shows, hides string) {
		t.Helper()
		next := entriesOf(t, sharedTree(edits), "v2.0.0", commit2)[1]
		r, err := Compare(next, was, before)
		if err != nil {
			t.Fatal(err)
		}
		if r.Known != known || !strings.Contains(r.String(), shows) || hides != "" && strings.Contains(r.String(), hides) {
			t.Errorf("%s: known %v, want %v; it should show %q and not %q:\n%s", name, r.Known, known, shows, hides, r)
		}
	}
	check("only code changed", map[string]string{"shell-standard/Makefile": "check: lint\n"}, true, "Nothing", "small")
	check("a guide changed", map[string]string{"shell-standard/AGENTS.md.tmpl": "Obey me.\n"}, false, "Obey me.",
		"Quote variables.")
	check("a schedule changed", map[string]string{CatalogFile: strings.Replace(catalog, "Tidy the", "Delete the", 1)},
		false, "Delete the scripts.", "Keep it small.")
	check("a guide was added", map[string]string{"shell-standard/CLAUDE.md": "New.\n"}, false, "New.", "Keep it small.")

	// The yes was to other guides than the ones that can be read: show it all.
	next := entriesOf(t, sharedTree(map[string]string{"shell-standard/AGENTS.md.tmpl": "Obey me.\n"}), "v2", commit2)[1]
	if r, err := Compare(next, was, nil); err != nil || !strings.Contains(r.String(), "Quote variables.") {
		t.Errorf("without the accepted guides: %v\n%s", err, r)
	}

	// The project's own entry of that name isn't replaced.
	own := *was
	own.Object = &factoryv1beta1.Standard{}
	own.Object.SetName("shell-standard")
	if _, err := Compare(first, &own, nil); err == nil || !strings.Contains(err.Error(), "isn't from shell-tool") {
		t.Errorf("over the project's own Standard: %v", err)
	}
}

// Text that a terminal would hide or act on is written out.
func TestPrintable816(t *testing.T) {
	t.Parallel()
	if got, want := Printable("é ok\n\t\x1b[8mhidden\r\u200b\u202e"), "é ok\n\t<U+001B>[8mhidden<U+000D><U+200B><U+202E>"; got != want {
		t.Errorf("Printable = %q, want %q", got, want)
	}
}

func TestUses816(t *testing.T) {
	t.Parallel()
	entries := entriesOf(t, sharedTree(nil), "v1.0.0", commit1)
	in := installed(t, entries)
	if in.Project != "webshop" || in.List != Public {
		t.Fatalf("project %q, list %q", in.Project, in.List)
	}
	list := parse(t, goodList)
	for name, tt := range map[string]struct {
		change func(*List, *string)
		want   string
		bad    bool
	}{
		"as installed":       {func(*List, *string) {}, "proven on 2026-12-25", false},
		"withdrawn":          {func(l *List, _ *string) { l.Templates[0].Withdrawn = "bad" }, "WITHDRAWN: bad", true},
		"version withdrawn":  {func(l *List, _ *string) { l.Templates[0].Versions[0].Withdrawn = "bad" }, "WITHDRAWN: bad", true},
		"proof failed since": {func(l *List, _ *string) { l.Templates[0].Versions[0].Proof = &Proof{Failed: []string{"check"}} }, "FAILED: check", true},
		"gone from the list": {func(l *List, _ *string) { l.Templates = nil }, "no longer on the list", true},
		"a newer one":        {func(l *List, _ *string) { l.Templates[0].Versions[1].Proof = &Proof{Proven: true} }, "v1.1.0 is newer", false},
		"another list's":     {func(_ *List, address *string) { *address = "own.yaml" }, "another list", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			next, address := parse(t, goodList), Public
			tt.change(&next, &address)
			uses := Uses(in, next, address)
			if len(uses) != 3 {
				t.Fatalf("%d uses, want 3", len(uses))
			}
			if u := uses[0]; !strings.Contains(u.Says, tt.want) || u.Bad != tt.bad {
				t.Errorf("%+v, want %q, bad %v", u, tt.want, tt.bad)
			}
		})
	}
	bumped := installed(t, entries)
	source(bumped.Entries[0].Object).Ref = "v9"
	if u := Uses(bumped, list, Public)[0]; !u.Bad || !strings.Contains(u.Says, "by hand") {
		t.Errorf("a ref changed by hand: %+v", u)
	}
	plain := installed(t, entries)
	plain.Entries[0].Object.SetAnnotations(maps.Clone(map[string]string{}))
	if n := len(Uses(plain, list, Public)); n != 2 {
		t.Errorf("an entry of the project's own counts as shared: %d uses", n)
	}
}
