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
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

// The proof of a draft template (docs/plans/template-agent.md, #814): the
// draft renders, builds, passes its check, and fails its check for mistakes
// planted on purpose. The rules are here; hack/prove runs the commands.
const (
	// ProofFile is the file of a draft that says what its proof does.
	ProofFile = "proof.yaml"
	// ProofDir is the folder of a draft that holds what its last proof wrote.
	ProofDir = "proof"
	// ProofCheck is what a proof runs as a draft's check: what CI runs.
	ProofCheck = "make check"
	// MinMistakes is how many planted mistakes a check has to catch.
	MinMistakes = 2
)

// What a person needs to look at something a proof can't show.
const (
	NeedsCluster = "cluster"
	NeedsAccount = "account"
	NeedsDevice  = "device"
	NeedsPerson  = "person"
)

var personNeeds = []string{NeedsCluster, NeedsAccount, NeedsDevice, NeedsPerson}

// ProofSpec is a draft's proof.yaml.
type ProofSpec struct {
	// Unit is the app the draft is rendered as.
	Unit ProofUnit `yaml:"unit"`
	// Layers are the templates to render: folders of the draft, or of the
	// catalog's templates when the draft has none of that name.
	Layers []ProofLayer `yaml:"layers"`
	// Image is the pinned image the commands run in; empty is the base
	// toolchain image, which CI and the agents use.
	Image string `yaml:"image,omitempty"`
	// Prepare is a script of the draft that installs, under $HOME, what the
	// image lacks.
	Prepare string `yaml:"prepare,omitempty"`
	// Build is the command that builds the app, and Produces the files it
	// has to leave.
	Build    string   `yaml:"build"`
	Produces []string `yaml:"produces"`
	// Mistakes are what the check has to catch.
	Mistakes []Mistake `yaml:"mistakes"`
	// ForAPerson is what the draft's author knows the proof can't show.
	ForAPerson []PersonCheck `yaml:"forAPerson,omitempty"`
}

// ProofUnit is the Unit a proof renders.
type ProofUnit struct {
	Name        string `yaml:"name" json:"name"`
	DisplayName string `yaml:"displayName,omitempty" json:"displayName,omitempty"`
	Type        string `yaml:"type" json:"type"`
}

// ProofLayer is one template of a proof, on a catalog side such as Framework.
type ProofLayer struct {
	Side     string `yaml:"side"`
	Template string `yaml:"template"`
}

// Mistake is one change that has to make the check fail.
type Mistake struct {
	Name string `yaml:"name"`
	// File is a file of the rendered app; Replace is in it once, and With
	// takes its place.
	File    string `yaml:"file"`
	Replace string `yaml:"replace"`
	With    string `yaml:"with"`
	// Expect is what the failing check prints and the passing one doesn't, so
	// a check that fails for another reason isn't taken for a catch.
	Expect string `yaml:"expect"`
}

// PersonCheck is something only a person can check, and what they need for it.
type PersonCheck struct {
	Needs string `yaml:"needs" json:"needs"`
	What  string `yaml:"what" json:"what"`
}

// ParseProofSpec reads a proof.yaml and refuses one whose proof would show
// nothing, naming every problem.
func ParseProofSpec(data []byte) (ProofSpec, error) {
	var spec ProofSpec
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&spec); err != nil {
		if errors.Is(err, io.EOF) {
			err = errors.New("is empty")
		}
		return ProofSpec{}, fmt.Errorf("%s: %w", ProofFile, err)
	}
	if problems := spec.problems(); len(problems) > 0 {
		return ProofSpec{}, fmt.Errorf("%s: %s", ProofFile, strings.Join(problems, "; "))
	}
	return spec, nil
}

func (s ProofSpec) problems() []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if reason := model.CheckDNSLabel(s.Unit.Name); reason != "" {
		add("unit.name: %s", reason)
	}
	if !slices.Contains(model.UnitTypes(), s.Unit.Type) {
		add("unit.type %q is not one of %s", s.Unit.Type, strings.Join(model.UnitTypes(), ", "))
	}
	out = append(out, s.layerProblems()...)
	if s.Image != "" {
		if problem := model.PinnedImageProblem(s.Image); problem != "" {
			add("image: %s", problem)
		}
	}
	if s.Prepare != "" && !insidePath(s.Prepare) {
		add("prepare: %q is not a path in the draft", s.Prepare)
	}
	if strings.TrimSpace(s.Build) == "" {
		add("build names no command")
	}
	if len(s.Produces) == 0 {
		add("produces names no file the build leaves")
	}
	for _, p := range s.Produces {
		if !insidePath(p) {
			add("produces: %q is not a path in the app", p)
		}
	}
	out = append(out, s.mistakeProblems()...)
	for i, c := range s.ForAPerson {
		if !slices.Contains(personNeeds, c.Needs) {
			add("forAPerson %d needs %q, not one of %s", i+1, c.Needs, strings.Join(personNeeds, ", "))
		}
		if strings.TrimSpace(c.What) == "" {
			add("forAPerson %d says nothing under what", i+1)
		}
	}
	return out
}

func (s ProofSpec) layerProblems() []string {
	var out []string
	sides := map[string]int{}
	for i, l := range s.Layers {
		if _, ok := sideOrder[l.Side]; !ok {
			out = append(out, fmt.Sprintf("layer %d: %q is not a catalog side", i+1, l.Side))
		}
		if reason := model.CheckDNSLabel(l.Template); reason != "" {
			out = append(out, fmt.Sprintf("layer %d: template: %s", i+1, reason))
		}
		sides[l.Side]++
	}
	for _, side := range []string{model.SideFramework, model.SideStandard} {
		if sides[side] != 1 {
			out = append(out, fmt.Sprintf("layers name %d %ss; a proof renders one", sides[side], side))
		}
	}
	return out
}

func (s ProofSpec) mistakeProblems() []string {
	var out []string
	if len(s.Mistakes) < MinMistakes {
		out = append(out, fmt.Sprintf("mistakes lists %d; the check has to catch at least %d", len(s.Mistakes), MinMistakes))
	}
	type change struct{ file, replace string }
	seen, names := map[change]string{}, map[string]bool{}
	for i, m := range s.Mistakes {
		at := fmt.Sprintf("mistake %d", i+1)
		switch {
		case strings.TrimSpace(m.Name) == "":
			out = append(out, at+" has no name")
		case names[m.Name]:
			out = append(out, fmt.Sprintf("%s has the name of another, %q", at, m.Name))
		}
		names[m.Name] = true
		if !insidePath(m.File) {
			out = append(out, fmt.Sprintf("%s: file %q is not a path in the app", at, m.File))
		}
		if m.Replace == "" || m.Replace == m.With {
			out = append(out, at+" changes nothing: replace names a text, and with another")
		}
		if strings.TrimSpace(m.Expect) == "" {
			out = append(out, at+" doesn't say what the failing check prints, under expect")
		}
		c := change{m.File, m.Replace}
		if first, ok := seen[c]; ok {
			out = append(out, fmt.Sprintf("%s changes the same text of %s as %q", at, m.File, first))
		}
		seen[c] = m.Name
	}
	return out
}

// insidePath reports whether p names a file below a folder: relative, clean
// and without "..".
func insidePath(p string) bool { return fs.ValidPath(p) && p != "." && !strings.Contains(p, `\`) }

// ProofInput is what the layers of a proof render with, as the operator
// scaffolds a new Unit: folder is its folder of a shared repository, or "".
func ProofInput(spec ProofSpec, layers []Layer, ci model.CI, folder string) Input {
	in := Input{Project: "webshop", Problem: "shop", Unit: spec.Unit.Name, DisplayName: spec.Unit.DisplayName,
		Type: spec.Unit.Type, Path: folder, NpmScope: "@thopus", CI: ci, CIImages: model.DefaultCIImages(),
		Operations: model.ResolveOperations(model.OperationsChoices{})}
	for _, l := range layers {
		switch l.Side {
		case model.SideFramework:
			in.Framework = l.Name
		case model.SideStandard:
			in.Standard = l.Name
		case model.SideCompute:
			in.Compute = l.Name
		case model.SideDeployment:
			in.Deployment = l.Name
		case model.SideConnector:
			in.Connectors = append(in.Connectors, l.Name)
		case model.SideDomain:
			in.Domains = append(in.Domains, l.Name)
		}
	}
	return in
}

// RenderProof renders the app of a proof at a repository's root and, as a
// Problem's shared repository holds it, in a folder of one.
func RenderProof(spec ProofSpec, layers []Layer, ci model.CI) (root, shared Tree, err error) {
	alone, err := Build(ProofInput(spec, layers, ci, ""), layers, Options{})
	if err != nil {
		return nil, nil, err
	}
	if err := CheckProofFiles(spec, layers, alone.Files); err != nil {
		return nil, nil, err
	}
	name := spec.Unit.Name
	inFolder, err := BuildInFolder(ProofInput(spec, layers, ci, name), layers, Options{},
		[]RepositoryUnit{{Name: name, Path: name}}, true)
	if err != nil {
		return nil, nil, fmt.Errorf("in a folder of a shared repository: %w", err)
	}
	return alone.Files, inFolder.Files, nil
}

// CheckProofFiles refuses a proof whose render makes one of its answers
// empty: a mistake planted in the check itself or that doesn't fit, or a file
// "built" by the render. files is the app rendered at a repository's root.
func CheckProofFiles(spec ProofSpec, layers []Layer, files Tree) error {
	var out []string
	for _, p := range spec.Produces {
		if _, ok := files[p]; ok {
			out = append(out, fmt.Sprintf("produces: the render already has %s, so it doesn't show a build", p))
		}
	}
	for _, m := range spec.Mistakes {
		if side := layerOf(layers, m.File); side == model.SideStandard {
			out = append(out, fmt.Sprintf("mistake %q is in %s, a file of the Standard: a broken check fails for "+
				"anything, so plant it in the app", m.Name, m.File))
			continue
		}
		if _, err := Plant(files, m); err != nil {
			out = append(out, err.Error())
		}
	}
	if len(out) > 0 {
		return fmt.Errorf("%s: %s", ProofFile, strings.Join(out, "; "))
	}
	return nil
}

// layerOf is the side of the layer that brings p, or "" when none does.
func layerOf(layers []Layer, p string) string {
	for _, l := range layers {
		for name := range l.Files {
			if layerTarget(name) == p {
				return l.Side
			}
		}
	}
	return ""
}

// layerTarget is where a template's file lands in a repository, "" for a file
// that is never copied.
func layerTarget(name string) string {
	if rest, ok := strings.CutPrefix(name, ciDir); ok {
		_, name, _ = strings.Cut(rest, "/")
	} else if strings.HasPrefix(name, metaDir) {
		return ""
	}
	return strings.TrimSuffix(name, templateSuffix)
}

// Plant returns a copy of files with the mistake in it.
func Plant(files Tree, m Mistake) (Tree, error) {
	f, ok := files[m.File]
	if !ok {
		return nil, fmt.Errorf("mistake %q is in %s, which the render doesn't have", m.Name, m.File)
	}
	if n := strings.Count(string(f.Data), m.Replace); n != 1 {
		return nil, fmt.Errorf("mistake %q replaces a text that is %d times in %s; it has to be there once",
			m.Name, n, m.File)
	}
	out := maps.Clone(files)
	f.Data = []byte(strings.Replace(string(f.Data), m.Replace, m.With, 1))
	out[m.File] = f
	return out, nil
}

// TreeDigest names the content of a template: two trees have the same digest
// only when they have the same files, bytes and execute bits.
func TreeDigest(t Tree) string {
	h := sha256.New()
	for _, p := range t.Paths() {
		f := t[p]
		_, _ = fmt.Fprintf(h, "%d:%s %t %d:", len(p), p, f.Executable, len(f.Data))
		_, _ = h.Write(f.Data)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// AgentGuides are the files of layers that agents follow, by where they land
// in a repository: a draft's need a person's yes before any agent reads them.
func AgentGuides(layers []Layer) []string {
	var out []string
	for _, l := range layers {
		for name := range l.Files {
			if p := guidePath(l, name); p != "" {
				out = append(out, p)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// guidePath is where a template's file lands when agents follow it, else "".
func guidePath(l Layer, name string) string {
	p := layerTarget(name)
	if l.Side == model.SideDomain && p != "" {
		// A Domain is nothing but guides (domainTree).
		p = model.DomainDir + l.Name + "/" + p
	}
	if !model.IsAgentGuide(p) {
		return ""
	}
	return p
}

// guideFiles are the files of the layer that agents follow, by their names in
// the template: two of them, one per CI system, may land in one place.
func guideFiles(l Layer) Tree {
	out := Tree{}
	for name, f := range l.Files {
		if guidePath(l, name) != "" {
			out[name] = f
		}
	}
	return out
}

// GuideTexts are the layer's agent guides as the template holds them, by
// their names there.
func GuideTexts(l Layer) map[string]string {
	out := map[string]string{}
	for name, f := range guideFiles(l) {
		out[name] = string(f.Data)
	}
	return out
}

// GuidesDigest names what the layer tells agents: it is the same for two
// versions of a template only when no guide changed. A person's yes to a
// shared template is to this (#816).
func GuidesDigest(l Layer) string { return TreeDigest(guideFiles(l)) }

// PersonChecks is what the proof of spec can't show, for a person: what the
// rendered files say needs a cluster or an account, what the image lacks, the
// draft's guides, then what its author listed. shipped are the images CI and
// the agents have.
func PersonChecks(spec ProofSpec, files Tree, guides, shipped []string) []PersonCheck {
	var out []PersonCheck
	add := func(needs, format string, args ...any) {
		out = append(out, PersonCheck{Needs: needs, What: fmt.Sprintf(format, args...)})
	}
	has := func(prefix string) bool {
		return slices.ContainsFunc(files.Paths(), func(p string) bool { return strings.HasPrefix(p, prefix) })
	}
	if has("deploy/k8s/") {
		add(NeedsCluster, "The app starts from deploy/k8s and answers its probes.")
	}
	if has("cdk.json") {
		add(NeedsAccount, "The app deploys to AWS from its CDK stack.")
	}
	if has(".gitea/workflows/") || has(".github/workflows/") || has(".gitlab-ci.yml") {
		add(NeedsAccount, "The CI workflows run on a real Git host.")
	}
	if spec.Image != "" && !slices.Contains(shipped, spec.Image) {
		add(NeedsPerson, "CI and the agents need the tools of %s: the images thopus ships are %s.",
			spec.Image, strings.Join(shipped, " and "))
	}
	if spec.Prepare != "" {
		add(NeedsPerson, "CI and the agents need what %s installs: their images don't have it.", spec.Prepare)
	}
	if len(guides) > 0 {
		add(NeedsPerson, "Read the agent guides and say yes to them, since other agents follow them: %s.",
			strings.Join(guides, ", "))
	}
	return append(out, spec.ForAPerson...)
}

// ProofRun is how one command of a proof ended.
type ProofRun struct {
	ExitCode int
	TimedOut bool
	// Output is what it printed, or the end of it.
	Output string
	// Missing are the files the build should have left and didn't.
	Missing []string
}

// Passes says why r, a command that should succeed, didn't; "" when it did.
func (r ProofRun) Passes() string {
	switch {
	case r.TimedOut:
		return "it ran out of time"
	case r.ExitCode != 0:
		return fmt.Sprintf("it exited with %d", r.ExitCode)
	case len(r.Missing) > 0:
		return "it didn't leave " + strings.Join(r.Missing, ", ")
	}
	return ""
}

// Catches says why r, the check with mistake m in the app, doesn't show that
// the check catches it; "" when it does. passing is what the check prints
// without the mistake.
func (r ProofRun) Catches(m Mistake, passing string) string {
	switch {
	case r.TimedOut:
		return "the check ran out of time, which is no catch"
	case r.ExitCode == 0:
		return "the check passed with the mistake in the app"
	case strings.Contains(passing, m.Expect):
		return fmt.Sprintf("the check prints %q without the mistake too", m.Expect)
	case !strings.Contains(r.Output, m.Expect):
		return fmt.Sprintf("the check failed, but never printed %q, so it may have failed for another reason", m.Expect)
	}
	return ""
}
