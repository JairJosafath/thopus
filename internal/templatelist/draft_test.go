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
	"os"
	"path/filepath"
	"strings"
	"testing"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

func TestDraftEntries814(t *testing.T) {
	t.Parallel()
	need := model.TemplateNeed{Template: model.TemplateWanted{Name: "shell-cli", For: "greeter"},
		Parts: []model.Part{{Name: "greeter", Type: model.TypeCLI, Framework: "shell-cli"}}}
	src := factoryv1beta1.TemplateSource{URL: "https://git.example/template-shell-cli", Ref: strings.Repeat("a", 40)}
	for name, tt := range map[string]struct{ old, new, want string }{
		"as it is":             {"", "", ""},
		"another name":         {"metadata: {name: shell-cli}", "metadata: {name: sh}", "the plan needs shell-cli"},
		"another type":         {"supportedTypes: [cli]", "supportedTypes: [service]", "doesn't support the type cli"},
		"a wider Standard":     {"[shell-cli]", "[shell-cli, go-cli]", "for the Framework shell-cli alone"},
		"its own ref":          {"{path: shell-cli}", "{path: shell-cli, ref: main}", "names a url or a ref"},
		"a kind of a cluster":  {"kind: Standard", "kind: Secret", "is no catalog entry"},
		"an annotation":        {"metadata: {name: shell-cli}", "metadata: {name: shell-cli, annotations: {a: b}}", "more than a name"},
		"a field nobody knows": {"displayName: Shell rules", "title: Shell rules", "unknown field"},
		"one alone":            {"---", "...\n#", "one Framework and one Standard"},
	} {
		tree, err := scaffold.ReadTree(os.DirFS(filepath.Join("..", "prover", "testdata", "shell")))
		if err != nil {
			t.Fatal(err)
		}
		text := string(tree[CatalogFile].Data)
		if name == "one alone" {
			text, _, _ = strings.Cut(text, "---")
		}
		tree[CatalogFile] = scaffold.File{Data: []byte(strings.Replace(text, tt.old, tt.new, 1))}
		d, err := scaffold.ReadDraft(tree)
		if err != nil {
			t.Fatal(err)
		}
		f, s, err := DraftEntries(d, need, src, "webshop")
		if tt.want != "" {
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("%s: %v, want %q", name, err, tt.want)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		framework := f.Object.(*factoryv1beta1.Framework)
		if framework.Spec.Template != (factoryv1beta1.TemplateSource{URL: src.URL, Ref: src.Ref, Path: "shell-cli"}) ||
			framework.Namespace != "webshop" || len(f.Guides) > 0 {
			t.Errorf("the Framework is %+v", framework)
		}
		if s.Accepted() == "" || s.Guides["AGENTS.md.tmpl"] == "" {
			t.Errorf("the Standard's guides are %v, accepted %q", s.Guides, s.Accepted())
		}
	}
}

// A listed template is read as a draft: its folder may hold others beside it
// (#816).
func TestListedDraft816(t *testing.T) {
	t.Parallel()
	shell := func() Tree {
		tree, err := scaffold.ReadTree(os.DirFS(filepath.Join("..", "prover", "testdata", "shell")))
		if err != nil {
			t.Fatal(err)
		}
		return tree
	}
	alone, err := scaffold.ReadDraft(shell())
	if err != nil {
		t.Fatal(err)
	}
	tree := shell()
	for _, p := range []string{"LICENSE", "go-kubebuilder/main.go", "proof/proof.json"} {
		tree[p] = scaffold.File{Data: []byte("not of it\n")}
	}
	d, framework, err := ListedDraft(tree)
	if err != nil || framework != "shell-cli" || d.Digest() != alone.Digest() {
		t.Fatalf("ListedDraft = %v, %q, %v", d.Files().Paths(), framework, err)
	}

	need := model.TemplateNeed{Template: model.TemplateWanted{Name: framework, For: "greeter"},
		Parts: []model.Part{{Name: "greeter", Type: model.TypeCLI, Framework: framework}}}
	commit := strings.Repeat("a", 40)
	f, s, err := DraftEntries(d, need, factoryv1beta1.TemplateSource{URL: "https://git.example/t", Ref: commit, Path: "templates"}, "webshop")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Source(); got.Path != "templates/shell-standard" || got.Ref != commit {
		t.Errorf("the Standard is from %+v", got)
	}

	review, err := DraftReview(d, []Entry{f, s}, nil, &Origin{Template: "shell@v1.0.0", List: "https://git.example/list.yaml",
		Repository: "https://git.example/t\x1b[2J", Path: "templates", Commit: commit})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"shell@v1.0.0", "https://git.example/list.yaml", commit, d.Digest(), "No agent of this project wrote it",
		"AGENTS.md"} {
		if !strings.Contains(review, want) {
			t.Errorf("the review lacks %q:\n%s", want, review)
		}
	}
	if strings.Contains(review, "\x1b") || strings.Contains(review, "an agent drafted") {
		t.Errorf("the review is\n%s", review)
	}

	for want, spoil := range map[string]func(Tree){
		"is missing or names no entry": func(tree Tree) { delete(tree, CatalogFile) },
		"is no folder of the draft": func(tree Tree) {
			for p := range tree {
				if strings.HasPrefix(p, "shell-cli/") {
					delete(tree, p)
				}
			}
		},
	} {
		tree := shell()
		spoil(tree)
		if _, _, err := ListedDraft(tree); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ListedDraft error = %v, want %q", err, want)
		}
	}
}

func TestDraftOffer816(t *testing.T) {
	t.Parallel()
	f := &factoryv1beta1.Framework{}
	f.Name, f.Spec.DisplayName = "shell-cli", "Shell command"
	f.Spec.SupportedTypes = []factoryv1beta1.UnitType{model.TypeCLI}
	for list, want := range map[string]string{Public: "shared-templates/list.yaml", "https://git.example/list.yaml": "https://git.example/list.yaml",
		None: ""} {
		offer, err := DraftOffer(Entry{Kind: model.SideFramework, Object: f}, "https://git.example/template-shell-cli", "v0.1.0", list)
		if err != nil {
			t.Fatal(err)
		}
		page, err := offer.Text()
		if err != nil || (page == "") != (want == "") || !strings.Contains(page, want) {
			t.Errorf("%s: %v\n%s", list, err, page)
		}
	}
}
