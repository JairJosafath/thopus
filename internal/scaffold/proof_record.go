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
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
)

// The files of a draft's proof/, beside a log per command.
const (
	ProofRecordFile = "proof.json"
	ProofReadmeFile = "README.md"
)

// Where a layer of a proof comes from.
const (
	ProofFromDraft   = "draft"
	ProofFromCatalog = "catalog"
)

// Where the commands of a proof ran.
const (
	ProofInContainer = "container"
	ProofOnHost      = "host"
)

// The steps of a proof, besides one per mistake.
const (
	ProofStepRender  = "render"
	ProofStepPrepare = "prepare"
	ProofStepCheck   = "check"
	ProofStepBuild   = "build"
	ProofStepShared  = "check in a folder of a shared repository"
)

// ProofStepMistake is the step that plants m.
func ProofStepMistake(m Mistake) string { return "mistake: " + m.Name }

// ProofSteps are the steps a proof of spec takes, in order.
func ProofSteps(spec ProofSpec) []string {
	out := []string{ProofStepRender}
	if spec.Prepare != "" {
		out = append(out, ProofStepPrepare)
	}
	out = append(out, ProofStepCheck, ProofStepBuild, ProofStepShared)
	for _, m := range spec.Mistakes {
		out = append(out, ProofStepMistake(m))
	}
	return out
}

// ProofRecord is proof.json: what was proven, of what, and what is left to a
// person.
type ProofRecord struct {
	Proven bool   `json:"proven"`
	Date   string `json:"date"`
	// Release is the thopus release whose toolchain images it ran with.
	Release string             `json:"thopusRelease"`
	Unit    ProofUnit          `json:"unit"`
	Layers  []ProofLayerRecord `json:"layers"`
	// SpecDigest is of proof.yaml and its prepare script (ProofSpecDigest).
	SpecDigest string `json:"specDigest"`
	// RanIn is ProofInContainer or ProofOnHost.
	RanIn     string            `json:"ranIn"`
	Image     string            `json:"image,omitempty"`
	PassedEnv []string          `json:"passedEnv,omitempty"`
	Steps     []ProofStepRecord `json:"steps"`
	// AgentGuides are the draft's files that other agents would follow.
	AgentGuides []string      `json:"agentGuides"`
	ForAPerson  []PersonCheck `json:"forAPerson"`
}

// ProofLayerRecord is a template a proof rendered.
type ProofLayerRecord struct {
	Side     string `json:"side"`
	Template string `json:"template"`
	// From is ProofFromDraft, or ProofFromCatalog for a template of thopus.
	From   string `json:"from"`
	Digest string `json:"digest"`
}

// ProofStepRecord is how a step ended.
type ProofStepRecord struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Why     string `json:"why,omitempty"`
	Seconds int    `json:"seconds"`
	Log     string `json:"log,omitempty"`
}

func (s ProofStepRecord) String() string {
	if s.OK {
		return fmt.Sprintf("ok    %s (%ds)", s.Name, s.Seconds)
	}
	return fmt.Sprintf("FAIL  %s (%ds): %s", s.Name, s.Seconds, s.Why)
}

// ProofSpecDigest names the content of a proof.yaml and its prepare script.
func ProofSpecDigest(spec, prepare []byte) string {
	return TreeDigest(Tree{ProofFile: {Data: spec}, "prepare": {Data: prepare}})
}

// CatalogFile is the file of a shared or drafted template that says which
// catalog entries it brings.
const CatalogFile = "catalog.yaml"

// Draft is a template an agent drafted for a part no installed one fits: a
// Framework and its Standard, both in the draft.
type Draft struct {
	Spec      ProofSpec
	Framework Layer
	Standard  Layer
	tree      Tree
}

// MaxDraftBytes and MaxDraftFiles bound a draft: a person reads it, and the
// operator holds it in memory.
const (
	MaxDraftBytes = 1 << 20
	MaxDraftFiles = 300
)

// ReadDraft reads the files of a draft, without its proof/, and refuses one
// that holds what no proof looks at.
func ReadDraft(tree Tree) (Draft, error) {
	size := 0
	for _, f := range tree {
		size += len(f.Data)
	}
	if len(tree) > MaxDraftFiles || size > MaxDraftBytes {
		return Draft{}, fmt.Errorf("the draft has %d files of %d bytes in all; at most %d of %d fit", len(tree), size,
			MaxDraftFiles, MaxDraftBytes)
	}
	file, ok := tree[ProofFile]
	if !ok {
		return Draft{}, fmt.Errorf("the draft has no %s", ProofFile)
	}
	spec, err := ParseProofSpec(file.Data)
	if err != nil {
		return Draft{}, err
	}
	d := Draft{Spec: spec, tree: tree}
	known := []string{ProofFile, CatalogFile, ProofReadmeFile}
	if spec.Prepare != "" {
		if _, ok := tree[spec.Prepare]; !ok {
			return Draft{}, fmt.Errorf("%s: prepare names %s, which the draft doesn't have", ProofFile, spec.Prepare)
		}
		known = append(known, spec.Prepare)
	}
	var problems []string
	for _, l := range spec.Layers {
		files, ok := tree.Sub(l.Template)
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: %s %s is no folder of the draft", ProofFile, l.Side, l.Template))
			continue
		}
		layer := Layer{Side: l.Side, Name: l.Template, Ref: ProofFromDraft, Files: files}
		switch l.Side {
		case model.SideFramework:
			d.Framework = layer
		case model.SideStandard:
			d.Standard = layer
		default:
			problems = append(problems, fmt.Sprintf("%s: a draft is a Framework and its Standard, and %s is a %s",
				ProofFile, l.Template, l.Side))
		}
	}
	if d.Framework.Name == d.Standard.Name {
		problems = append(problems, ProofFile+": the Framework and the Standard need a folder each")
	}
	for _, p := range tree.Paths() {
		top, _, nested := strings.Cut(p, "/")
		if slices.Contains(known, p) || nested && (top == d.Framework.Name || top == d.Standard.Name) {
			continue
		}
		problems = append(problems, fmt.Sprintf("%s is in no template and is no file a draft has", p))
	}
	if len(problems) > 0 {
		return Draft{}, errors.New(strings.Join(problems, "; "))
	}
	return d, nil
}

// Layers are the draft's templates in the order its proof renders them.
func (d Draft) Layers() []Layer {
	out := make([]Layer, 0, 2)
	for _, l := range d.Spec.Layers {
		if l.Side == model.SideFramework {
			out = append(out, d.Framework)
		} else {
			out = append(out, d.Standard)
		}
	}
	return out
}

// Files are the draft's, without its proof/.
func (d Draft) Files() Tree { return d.tree }

// Digest names the whole draft: a person's yes is to this.
func (d Draft) Digest() string { return TreeDigest(d.tree) }

// CheckRender says why no Unit could start from the draft on a host with this
// CI system; nil when one can.
func (d Draft) CheckRender(ci model.CI) error {
	_, err := d.render(ci)
	return err
}

func (d Draft) render(ci model.CI) (Tree, error) {
	root, _, err := RenderProof(d.Spec, d.Layers(), ci)
	if err != nil {
		return nil, err
	}
	// No proof runs the workflow, and without one no pull request ever passes.
	dir := ci.Dir() + "workflows/"
	if !slices.ContainsFunc(root.Paths(), func(p string) bool { return strings.HasPrefix(p, dir) }) {
		return nil, fmt.Errorf("the Standard has no workflow in %s, so no pull request of its Units would be checked", dir)
	}
	return root, nil
}

// PersonChecks render the draft and list what its proof can't show.
func (d Draft) PersonChecks(ci model.CI) ([]PersonCheck, error) {
	root, err := d.render(ci)
	if err != nil {
		return nil, err
	}
	images := model.DefaultCIImages()
	return PersonChecks(d.Spec, root, AgentGuides(d.Layers()), []string{images.Base, images.Go}), nil
}

// CheckProof says why proof, a draft's proof/, doesn't prove exactly d; nil
// when it does. It takes nothing from the record that the files themselves say:
// the digests, the render and the steps a proof has are worked out again. What
// it does take is how the commands ended, so the record has to come from
// whoever ran them (docs/design.md, "A template that agents drafted").
func (d Draft) CheckProof(proof Tree, ci model.CI) error {
	file, ok := proof[ProofRecordFile]
	if !ok {
		return fmt.Errorf("there is no %s", path.Join(ProofDir, ProofRecordFile))
	}
	var r ProofRecord
	if err := json.Unmarshal(file.Data, &r); err != nil {
		return fmt.Errorf("%s: %w", path.Join(ProofDir, ProofRecordFile), err)
	}
	var prepare []byte
	if d.Spec.Prepare != "" {
		prepare = d.tree[d.Spec.Prepare].Data
	}
	if r.SpecDigest != ProofSpecDigest(d.tree[ProofFile].Data, prepare) {
		return fmt.Errorf("the proof is of another %s", ProofFile)
	}
	want := make([]ProofLayerRecord, 0, 2)
	for _, l := range d.Layers() {
		want = append(want, ProofLayerRecord{l.Side, l.Name, ProofFromDraft, TreeDigest(l.Files)})
	}
	if !slices.Equal(r.Layers, want) || r.Unit != d.Spec.Unit {
		return errors.New("the proof is of other files than the draft's")
	}
	if err := d.CheckRender(ci); err != nil {
		return err
	}
	var steps []string
	for _, s := range r.Steps {
		if !s.OK {
			return fmt.Errorf("%s: %s", s.Name, s.Why)
		}
		steps = append(steps, s.Name)
	}
	if !slices.Equal(steps, ProofSteps(d.Spec)) {
		return fmt.Errorf("the proof took the steps %q, not %q", steps, ProofSteps(d.Spec))
	}
	if !r.Proven {
		return errors.New("the proof says not proven")
	}
	return nil
}

// SplitProof parts the files of a draft from those of its proof/.
func SplitProof(tree Tree) (draft, proof Tree) {
	draft, proof = Tree{}, Tree{}
	for p, f := range tree {
		if name, ok := strings.CutPrefix(p, ProofDir+"/"); ok {
			proof[name] = f
		} else {
			draft[p] = f
		}
	}
	return draft, proof
}
