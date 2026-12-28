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

// Package prover runs the proof of a draft template (docs/guides/template-authoring.md):
// it renders, builds, passes its own check, and fails that check for each
// mistake the draft's proof.yaml plants. internal/scaffold has the rules;
// hack/prove runs it for a person and thopus-agent for a drafted template.
package prover

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// Options say what to prove and how.
type Options struct {
	// Draft is the folder of the draft, whose proof/ the proof replaces, and
	// Templates one with the catalog's templates, for a layer the draft doesn't
	// have; "" has none.
	Draft, Templates string
	// CI is the CI system the app is rendered for.
	CI model.CI
	// Image replaces the draft's own image.
	Image  string
	Runner Runner
}

// Prove proves a draft and keeps the record in its proof/. It says each step on
// stdout as it ends. The error is one of the proof's own, or of a draft there is
// nothing to prove of; a draft that isn't proven is a record that says so.
func Prove(ctx context.Context, o Options, stdout io.Writer) (scaffold.ProofRecord, error) {
	var none scaffold.ProofRecord
	// The draft's paths are followed through a Root, so a link in it reads or
	// writes nothing outside it.
	draft, err := os.OpenRoot(o.Draft)
	if err != nil {
		return none, err
	}
	defer func() { _ = draft.Close() }()
	// Whatever happens next, the last proof isn't this draft's any more.
	if err := removeProof(draft); err != nil {
		return none, err
	}
	data, err := draft.ReadFile(scaffold.ProofFile)
	if err != nil {
		return none, err
	}
	spec, err := scaffold.ParseProofSpec(data)
	if err != nil {
		return none, err
	}
	if o.Image != "" {
		if problem := model.PinnedImageProblem(o.Image); problem != "" {
			return none, fmt.Errorf("-image: %s", problem)
		}
		spec.Image = o.Image
	}
	p := proof{spec: spec, runner: o.Runner, stdout: stdout, ci: o.CI}
	p.runner.image = spec.Image
	if p.runner.image == "" {
		p.runner.image = model.DefaultCIImages().Base
	}
	if spec.Prepare != "" {
		if p.prepare, err = draft.ReadFile(spec.Prepare); err != nil {
			return none, fmt.Errorf("prepare: %w", err)
		}
	}
	var own []scaffold.Layer
	for _, l := range spec.Layers {
		layer, from, err := readLayer(draft, o.Templates, l)
		if err != nil {
			return none, err
		}
		if from == scaffold.ProofFromDraft {
			own = append(own, layer)
		}
		p.layers = append(p.layers, layer)
		p.record.Layers = append(p.record.Layers, scaffold.ProofLayerRecord{Side: l.Side, Template: l.Template, From: from,
			Digest: scaffold.TreeDigest(layer.Files)})
	}
	if len(own) == 0 {
		return none, errors.New("no layer is a folder of the draft, so there is nothing to prove")
	}
	p.guides = scaffold.AgentGuides(own)
	p.record.SpecDigest = scaffold.ProofSpecDigest(data, p.prepare)

	work, err := os.MkdirTemp("", "prove-")
	if err != nil {
		return none, err
	}
	defer func() { _ = wipe(work) }()
	if err := p.runner.open(work); err != nil {
		return none, err
	}
	if err := p.prove(ctx, work); err != nil {
		return none, err
	}
	return p.record, writeProof(draft, p.record, p.logs)
}

// readLayer reads the template of l from the draft, or from the catalog's
// templates when the draft has no folder of that name.
func readLayer(draft *os.Root, templates string, l scaffold.ProofLayer) (scaffold.Layer, string, error) {
	from := scaffold.ProofFromDraft
	folder, err := draft.OpenRoot(l.Template)
	if errors.Is(err, fs.ErrNotExist) && templates != "" {
		from = scaffold.ProofFromCatalog
		folder, err = os.OpenRoot(filepath.Join(templates, l.Template))
	}
	if err != nil {
		return scaffold.Layer{}, "", fmt.Errorf("%s %s: %w", l.Side, l.Template, err)
	}
	defer func() { _ = folder.Close() }()
	files, err := scaffold.ReadTree(folder.FS())
	if err != nil {
		return scaffold.Layer{}, "", fmt.Errorf("%s %s: %w", l.Side, l.Template, err)
	}
	name := l.Template
	if l.Side == model.SideDomain {
		// As hack/render: a Domain's folder is <name>-domain.
		name = strings.TrimSuffix(name, "-domain")
	}
	return scaffold.Layer{Side: l.Side, Name: name, Ref: from, Files: files}, from, nil
}

// proof is one proof as it runs.
type proof struct {
	spec    scaffold.ProofSpec
	layers  []scaffold.Layer
	ci      model.CI
	guides  []string
	prepare []byte
	runner  Runner
	stdout  io.Writer

	record scaffold.ProofRecord
	logs   map[string]string
}

// step is one command of a proof in a fresh copy of the app.
type step struct {
	name, log, command string
	files              scaffold.Tree
	produces           []string
	// judge says why the run doesn't show what the step is for, or "".
	judge func(scaffold.ProofRun) string
}

// prove renders the draft and runs its steps under work. The error is one of
// this command's own; what is wrong with the draft is in the record.
func (p *proof) prove(ctx context.Context, work string) error {
	p.logs = map[string]string{}
	p.record.Date = time.Now().UTC().Format(time.RFC3339)
	p.record.Release = model.ToolchainRelease
	p.record.Unit = p.spec.Unit
	p.record.RanIn, p.record.Image = scaffold.ProofInContainer, p.runner.image
	if p.runner.OnHost {
		p.record.RanIn, p.record.Image = scaffold.ProofOnHost, ""
	}
	p.record.PassedEnv = p.runner.Passed
	p.record.AgentGuides = p.guides

	root, shared, err := scaffold.RenderProof(p.spec, p.layers, p.ci)
	p.add(scaffold.ProofStepRender, "", 0, reason(err))
	images := model.DefaultCIImages()
	p.record.ForAPerson = scaffold.PersonChecks(p.spec, root, p.guides, []string{images.Base, images.Go})
	if err != nil {
		return nil
	}

	home := filepath.Join(work, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		return err
	}
	if p.spec.Prepare != "" {
		ok, _, err := p.runStep(ctx, work, step{name: scaffold.ProofStepPrepare, log: "prepare.log", command: `sh "$HOME/.prepare.sh"`,
			judge: scaffold.ProofRun.Passes})
		if err != nil || !ok {
			return err
		}
		if err := os.Rename(filepath.Join(work, "run", "home"), home+"-prepared"); err != nil {
			return err
		}
		if err := wipe(home); err != nil {
			return err
		}
		if err := os.Rename(home+"-prepared", home); err != nil {
			return err
		}
		p.prepare = nil
	}
	ok, passing, err := p.runStep(ctx, work, step{name: scaffold.ProofStepCheck, log: "check.log", command: scaffold.ProofCheck,
		files: root, judge: scaffold.ProofRun.Passes})
	if err != nil || !ok {
		return err
	}
	steps := []step{
		{name: scaffold.ProofStepBuild, log: "build.log", command: p.spec.Build, files: root, produces: p.spec.Produces,
			judge: scaffold.ProofRun.Passes},
		{name: scaffold.ProofStepShared, log: "check-shared.log", command: scaffold.ProofCheck,
			files: shared, judge: scaffold.ProofRun.Passes},
	}
	for i, m := range p.spec.Mistakes {
		files, err := scaffold.Plant(root, m)
		if err != nil {
			return err
		}
		steps = append(steps, step{name: scaffold.ProofStepMistake(m), log: fmt.Sprintf("mistake-%d.log", i+1),
			command: scaffold.ProofCheck, files: files,
			judge: func(r scaffold.ProofRun) string { return r.Catches(m, passing) }})
	}
	proven := true
	for _, s := range steps {
		ok, _, err := p.runStep(ctx, work, s)
		if err != nil {
			return err
		}
		proven = proven && ok
	}
	p.record.Proven = proven
	return nil
}

// add records how a step ended.
func (p *proof) add(name, log string, took time.Duration, why string) {
	p.record.Steps = append(p.record.Steps, scaffold.ProofStepRecord{Name: name, OK: why == "", Why: why,
		Seconds: int(took.Round(time.Second).Seconds()), Log: log})
	_, _ = fmt.Fprintln(p.stdout, p.record.Steps[len(p.record.Steps)-1])
}

// runStep runs s in a fresh copy of its files and of the prepared home, always
// at the same path, and records it.
func (p *proof) runStep(ctx context.Context, work string, s step) (bool, string, error) {
	dir := filepath.Join(work, "run")
	if err := wipe(dir); err != nil {
		return false, "", err
	}
	if err := writeApp(ctx, dir, filepath.Join(work, "home"), s.files, p.prepare); err != nil {
		return false, "", err
	}
	if err := p.runner.hand(ctx, dir); err != nil {
		return false, "", err
	}
	started := time.Now()
	result, err := p.runner.run(ctx, dir, s.command)
	if endErr := p.runner.end(); err == nil {
		err = endErr
	}
	if err != nil {
		return false, "", err
	}
	for _, name := range s.produces {
		if !produced(filepath.Join(dir, "app"), name) {
			result.Missing = append(result.Missing, name)
		}
	}
	why := s.judge(result)
	p.logs[s.log] = "$ " + s.command + "\n" + tail(result.Output) + fmt.Sprintf("exit %d\n", result.ExitCode)
	p.add(s.name, s.log, time.Since(started), why)
	return why == "", result.Output, nil
}

func reason(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
