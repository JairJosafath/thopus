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
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

func draftTree() Tree {
	file := func(s string) File { return File{Data: []byte(s)} }
	return Tree{
		ProofFile: file(`unit: {name: greeter, displayName: Greeter, type: cli}
layers:
  - {side: Framework, template: app}
  - {side: Standard, template: rules}
build: make dist
produces: [dist/a]
mistakes:
  - {name: one, file: main.sh, replace: hello, with: bye, expect: no hello}
  - {name: two, file: main.sh, replace: echo, with: ecoh, expect: not found}
forAPerson:
  - {needs: device, what: Look at it.}
`),
		CatalogFile:       file("# entries"),
		"app/main.sh":     file("echo hello\n"),
		"rules/Makefile":  file("check:\n\tsh main.sh\n"),
		"rules/AGENTS.md": file("Run make check.\n"),
		"rules/.thopus/ci/githubActions/.github/workflows/check.yaml": file("name: check\n"),
	}
}

func proofOf(t *testing.T, d Draft, edit func(*ProofRecord)) Tree {
	t.Helper()
	r := ProofRecord{Proven: true, Unit: d.Spec.Unit, SpecDigest: ProofSpecDigest(d.tree[ProofFile].Data, nil)}
	for _, l := range d.Layers() {
		r.Layers = append(r.Layers, ProofLayerRecord{l.Side, l.Name, ProofFromDraft, TreeDigest(l.Files)})
	}
	for _, name := range ProofSteps(d.Spec) {
		r.Steps = append(r.Steps, ProofStepRecord{Name: name, OK: true})
	}
	if edit != nil {
		edit(&r)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return Tree{ProofRecordFile: {Data: data}}
}

func hostCI(t *testing.T) model.CI {
	t.Helper()
	ci, err := model.CIByName(model.CIGitHubActions)
	if err != nil {
		t.Fatal(err)
	}
	return ci
}

// TestCheckProof814: a record stands for exactly the files it was made of, and
// for every step a proof of them takes.
func TestCheckProof814(t *testing.T) {
	t.Parallel()
	d, err := ReadDraft(draftTree())
	if err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		edit func(*ProofRecord)
		want string
	}{
		"a proof":              {nil, ""},
		"it says no":           {func(r *ProofRecord) { r.Proven = false }, "says not proven"},
		"a step failed":        {func(r *ProofRecord) { r.Steps[1].OK, r.Steps[1].Why = false, "exit 1" }, "check: exit 1"},
		"a mistake left out":   {func(r *ProofRecord) { r.Steps = r.Steps[:len(r.Steps)-1] }, "the proof took the steps"},
		"another layer":        {func(r *ProofRecord) { r.Layers[0].Digest = "sha256:0" }, "of other files"},
		"a layer of the store": {func(r *ProofRecord) { r.Layers[1].From = ProofFromCatalog }, "of other files"},
		"another unit":         {func(r *ProofRecord) { r.Unit.Type = "service" }, "of other files"},
		"another proof.yaml":   {func(r *ProofRecord) { r.SpecDigest = "" }, "of another proof.yaml"},
	} {
		err := d.CheckProof(proofOf(t, d, tt.edit), hostCI(t))
		if (err == nil) != (tt.want == "") || err != nil && !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want %q", name, err, tt.want)
		}
	}
	proof := proofOf(t, d, nil)
	for _, p := range []string{"app/main.sh", "rules/AGENTS.md", ProofFile} {
		tree := draftTree()
		tree[p] = File{Data: append(tree[p].Data, '\n')}
		changed, err := ReadDraft(tree)
		if err != nil {
			t.Fatal(err)
		}
		if changed.CheckProof(proof, hostCI(t)) == nil || changed.Digest() == d.Digest() {
			t.Errorf("%s changed after the proof, and nobody noticed", p)
		}
	}
	if err := d.CheckProof(Tree{}, hostCI(t)); err == nil {
		t.Error("a draft without a proof is proven")
	}
	if err := d.CheckProof(Tree{ProofRecordFile: {Data: []byte("yes")}}, hostCI(t)); err == nil {
		t.Error("a record that is no JSON is a proof")
	}
}

func TestReadDraft814(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		edit func(Tree)
		want string
	}{
		"no proof.yaml":   {func(tr Tree) { delete(tr, ProofFile) }, "has no proof.yaml"},
		"a file outside":  {func(tr Tree) { tr["install.sh"] = File{} }, "install.sh is in no template"},
		"a proof by hand": {func(tr Tree) { tr["proof/proof.json"] = File{} }, "proof/proof.json is in no template"},
		"no such folder":  {func(tr Tree) { delete(tr, "app/main.sh") }, "app is no folder of the draft"},
		"too much":        {func(tr Tree) { tr["app/big"] = File{Data: make([]byte, MaxDraftBytes)} }, "at most 300"},
		"no Standard": {func(tr Tree) {
			tr[ProofFile] = File{Data: []byte(strings.Replace(string(tr[ProofFile].Data), "side: Standard", "side: Compute", 1))}
		}, "0 Standards"},
	} {
		tree := maps.Clone(draftTree())
		tt.edit(tree)
		if _, err := ReadDraft(tree); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want %q", name, err, tt.want)
		}
	}
	tree := draftTree()
	delete(tree, "rules/.thopus/ci/githubActions/.github/workflows/check.yaml")
	d, err := ReadDraft(tree)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.CheckRender(hostCI(t)); err == nil || !strings.Contains(err.Error(), "has no workflow in .github/workflows/") {
		t.Errorf("a draft no pull request of which is ever checked: %v", err)
	}
	tree = draftTree()
	tree["proof/proof.json"] = File{Data: []byte("{}")}
	files, proof := SplitProof(tree)
	if len(files) != len(draftTree()) || len(proof) != 1 || proof[ProofRecordFile].Data == nil {
		t.Errorf("SplitProof() = %v, %v", files.Paths(), proof.Paths())
	}
	d, err = ReadDraft(files)
	if err != nil {
		t.Fatal(err)
	}
	checks, err := d.PersonChecks(hostCI(t))
	if err != nil || len(checks) < 2 {
		t.Errorf("PersonChecks() = %v, %v: want the draft's own and the agent guides", checks, err)
	}
}
