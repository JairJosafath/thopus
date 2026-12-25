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
