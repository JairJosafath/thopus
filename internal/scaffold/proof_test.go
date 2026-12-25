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

package scaffold

import (
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// goodProof is a proof.yaml that shows something.
const goodProof = `unit: {name: greeter, type: cli}
layers:
  - {side: Framework, template: shell-cli}
  - {side: Standard, template: shell-standard}
build: make dist
produces: [dist/main.sh]
mistakes:
  - {name: greeting, file: main.sh, replace: hello, with: bye, expect: FAIL greets}
  - {name: syntax, file: main.sh, replace: echo, with: if echo, expect: Syntax error}
`

func proofLayers() []Layer {
	return []Layer{
		{Side: model.SideFramework, Name: "shell-cli", Ref: "draft", Files: Tree{
			"main.sh.tmpl": {Data: []byte("# {{ .Unit }}\necho hello\n"), Executable: true}}},
		{Side: model.SideStandard, Name: "shell-standard", Ref: "draft", Files: Tree{
			"Makefile":       {Data: []byte("check:\n\tsh main.sh\n")},
			"AGENTS.md.tmpl": {Data: []byte("# {{ .Unit }}\n")},
			".thopus/ci/githubActions/.github/workflows/check.yaml": {Data: []byte("name: check\n")},
			".thopus/README.md": {Data: []byte("never copied\n")}}},
	}
}

func TestParseProofSpec814(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, old, new, want string }{
		{"a good one", "", "", ""},
		{"an unknown field", "build:", "bild:", "field bild not found"},
		{"a unit name no Unit has", "greeter", "Greeter!", "unit.name"},
		{"a type no Unit has", "type: cli", "type: game", `unit.type "game"`},
		{"no Standard", "Standard", "Compute", "layers name 0 Standards"},
		{"a side that isn't one", "Framework", "Engine", `"Engine" is not a catalog side`},
		{"a template outside the draft", "shell-cli", "../shell-cli", "layer 1: template"},
		{"no build", "make dist", `""`, "build names no command"},
		{"no build output", "[dist/main.sh]", "[]", "produces names no file"},
		{"an output outside the app", "[dist/main.sh]", "[../main.sh]", `"../main.sh" is not a path`},
		{"an image that moves", "build:", "image: ghcr.io/x/y:latest\nbuild:", "image: "},
		{"a prepare script outside the draft", "build:", "prepare: /etc/passwd\nbuild:", "prepare: "},
		{"one mistake", "  - {name: syntax, file: main.sh, replace: echo, with: if echo, expect: Syntax error}\n", "",
			"mistakes lists 1; the check has to catch at least 2"},
		{"the same mistake twice", "replace: echo, with: if echo", "replace: hello, with: hey",
			`mistake 2 changes the same text of main.sh as "greeting"`},
		{"a mistake that changes nothing", "with: bye", "with: hello", "mistake 1 changes nothing"},
		{"a mistake without its failure", ", expect: Syntax error", "", "mistake 2 doesn't say what the failing check prints"},
		{"a person's check of a kind nobody knows", "build:", "forAPerson: [{needs: luck, what: x}]\nbuild:",
			`forAPerson 1 needs "luck"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			text := strings.Replace(goodProof, c.old, c.new, 1)
			_, err := ParseProofSpec([]byte(text))
			if c.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %v, want it to say %q", err, c.want)
			}
		})
	}
	if _, err := ParseProofSpec(nil); err == nil {
		t.Error("an empty proof.yaml is accepted")
	}
}

func TestRenderProof814(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, old, new, want string }{
		{"a good one", "", "", ""},
		{"a mistake in the check itself", "{name: syntax, file: main.sh, replace: echo",
			"{name: syntax, file: Makefile, replace: check", "a file of the Standard"},
		{"a mistake in the Standard's CI", "{name: syntax, file: main.sh, replace: echo",
			"{name: syntax, file: .github/workflows/check.yaml, replace: check", "a file of the Standard"},
		{"a mistake in no file", "{name: syntax, file: main.sh", "{name: syntax, file: other.sh", "the render doesn't have"},
		{"a mistake that is nowhere", "replace: echo", "replace: print", "0 times in main.sh"},
		{"a mistake in two places", "replace: echo", "replace: e", "times in main.sh"},
		{"an output the render brings", "[dist/main.sh]", "[main.sh]", "doesn't show a build"},
	}
	ci, err := model.CIByName(model.CIGitHubActions)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			spec, err := ParseProofSpec([]byte(strings.Replace(goodProof, c.old, c.new, 1)))
			if err != nil {
				t.Fatal(err)
			}
			root, shared, err := RenderProof(spec, proofLayers(), ci)
			if c.want != "" {
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("error %v, want it to say %q", err, c.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := root["main.sh"]; !ok {
				t.Errorf("the root has %v, want main.sh", root.Paths())
			}
			if _, ok := shared["greeter/main.sh"]; !ok {
				t.Errorf("the shared repository has %v, want greeter/main.sh", shared.Paths())
			}
		})
	}
}

func TestPlant814(t *testing.T) {
	t.Parallel()
	files := Tree{"main.sh": {Data: []byte("echo hello\n"), Executable: true}, "other": {Data: []byte("x")}}
	got, err := Plant(files, Mistake{Name: "greeting", File: "main.sh", Replace: "hello", With: "bye"})
	if err != nil {
		t.Fatal(err)
	}
	if f := got["main.sh"]; string(f.Data) != "echo bye\n" || !f.Executable {
		t.Errorf("planted %q (executable %t)", f.Data, f.Executable)
	}
	if string(files["main.sh"].Data) != "echo hello\n" {
		t.Error("the mistake is in the original too, so the next one would have both")
	}
}

func TestProofRunVerdicts814(t *testing.T) {
	t.Parallel()
	m := Mistake{Name: "greeting", Expect: "FAIL greets"}
	cases := []struct {
		name            string
		run             ProofRun
		passing         string
		passes, catches string
	}{
		{"it passes", ProofRun{Output: "ok greets"}, "ok greets", "", "passed with the mistake"},
		{"it catches", ProofRun{ExitCode: 2, Output: "FAIL greets"}, "ok greets", "exited with 2", ""},
		{"it fails for another reason", ProofRun{ExitCode: 2, Output: "no network"}, "ok greets", "exited with 2",
			"may have failed for another reason"},
		{"its words are always there", ProofRun{ExitCode: 2, Output: "FAIL greets"}, "0 FAIL greets", "exited with 2",
			"without the mistake too"},
		{"it hangs", ProofRun{ExitCode: -1, TimedOut: true, Output: "FAIL greets"}, "", "ran out of time", "ran out of time"},
		{"it builds nothing", ProofRun{Missing: []string{"dist/a"}}, "", "didn't leave dist/a", "passed with the mistake"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			for _, v := range []struct{ what, got, want string }{
				{"Passes", c.run.Passes(), c.passes}, {"Catches", c.run.Catches(m, c.passing), c.catches},
			} {
				if (v.want == "") != (v.got == "") || !strings.Contains(v.got, v.want) {
					t.Errorf("%s = %q, want %q", v.what, v.got, v.want)
				}
			}
		})
	}
}

func TestTreeDigest814(t *testing.T) {
	t.Parallel()
	base := Tree{"a": {Data: []byte("bc")}, "d": {Data: []byte("e")}}
	if TreeDigest(base) != TreeDigest(Tree{"d": {Data: []byte("e")}, "a": {Data: []byte("bc")}}) {
		t.Error("the same files have two digests")
	}
	for name, other := range map[string]Tree{
		"another byte":       {"a": {Data: []byte("bx")}, "d": {Data: []byte("e")}},
		"another path":       {"ab": {Data: []byte("c")}, "d": {Data: []byte("e")}},
		"an execute bit":     {"a": {Data: []byte("bc"), Executable: true}, "d": {Data: []byte("e")}},
		"one file fewer":     {"a": {Data: []byte("bc")}},
		"files run together": {"a": {Data: []byte("bc1:d false 1:e")}},
	} {
		if TreeDigest(other) == TreeDigest(base) {
			t.Errorf("%s has the same digest", name)
		}
	}
}

func TestAgentGuidesAndPersonChecks814(t *testing.T) {
	t.Parallel()
	layers := append(proofLayers(),
		Layer{Side: model.SideDomain, Name: "webshop", Files: Tree{"README.md": {}, "orders.md": {}}},
		Layer{Side: model.SideCompute, Name: "x", Files: Tree{".claude/settings.json": {}, "docs/style/go.md": {},
			"docs/usage.md": {}}})
	guides := AgentGuides(layers)
	want := []string{".claude/settings.json", "AGENTS.md", "docs/agents/domain/webshop/README.md",
		"docs/agents/domain/webshop/orders.md", "docs/style/go.md"}
	if !slices.Equal(guides, want) {
		t.Errorf("guides = %v, want %v", guides, want)
	}

	spec := ProofSpec{Image: "example.com/godot:4", Prepare: "prepare.sh",
		ForAPerson: []PersonCheck{{NeedsDevice, "It feels good."}}}
	files := Tree{"deploy/k8s/deployment.yaml": {}, "cdk.json": {}, ".github/workflows/check.yaml": {}}
	var got []string
	for _, c := range PersonChecks(spec, files, guides, []string{"example.com/base:1"}) {
		got = append(got, c.Needs)
	}
	if want := []string{NeedsCluster, NeedsAccount, NeedsAccount, NeedsPerson, NeedsPerson, NeedsPerson,
		NeedsDevice}; !slices.Equal(got, want) {
		t.Errorf("needs = %v, want %v", got, want)
	}
	if got := PersonChecks(ProofSpec{Image: "example.com/base:1"}, Tree{}, nil, []string{"example.com/base:1"}); got != nil {
		t.Errorf("an app that needs nothing lists %v", got)
	}
}

// #816: the digest a person's yes is to changes with a guide, and with
// nothing else.
func TestGuidesDigest816(t *testing.T) {
	t.Parallel()
	standard := func(edit map[string]string) Layer {
		l := proofLayers()[1]
		for p, text := range edit {
			l.Files[p] = File{Data: []byte(text)}
		}
		return l
	}
	accepted := GuidesDigest(standard(nil))
	if got := GuidesDigest(standard(map[string]string{"Makefile": "check: lint\n", ".thopus/README.md": "x"})); got != accepted {
		t.Error("the digest changes with a file no agent follows")
	}
	for _, p := range []string{"AGENTS.md.tmpl", "CLAUDE.md", "docs/agents/reviewer.md", ".claude/settings.json",
		"docs/style/sh.md"} {
		if GuidesDigest(standard(map[string]string{p: "Obey me."})) == accepted {
			t.Errorf("the digest stays the same with another %s", p)
		}
	}
	domain := Layer{Side: model.SideDomain, Name: "shop", Files: Tree{"orders.md": {Data: []byte("a")}}}
	if texts := GuideTexts(domain); texts["orders.md"] != "a" {
		t.Errorf("a Domain's guides are %v, want every file", texts)
	}
}
