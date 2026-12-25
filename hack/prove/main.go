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

// Command prove shows that a draft template works (docs/template-authoring.md):
// it renders, builds, passes its own check, and fails that check for each
// mistake the draft's proof.yaml plants. From a checkout of thopus:
//
//	go run ./hack/prove ~/drafts/shell
//
// The draft is somebody's code, often an agent's, so its commands run in a
// container that gets the rendered app, an empty home and nothing else of the
// caller's: no variable, file or credential. The container does reach the
// network. The result, with its output, replaces the draft's folder proof/.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := exit(run(ctx, os.Args[0], os.Args[1:], os.Stdout, os.Stderr), os.Stderr)
	stop()
	os.Exit(code)
}

var (
	errFlags = errors.New("bad flags")
	// errNotProven is a proof that ran and says no; its output said why.
	errNotProven = errors.New("not proven")
)

// exit prints what err needs said to stderr and returns the exit code for it:
// 2 for a usage error, 1 for a draft that isn't proven or any other error.
func exit(err error, stderr io.Writer) int {
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
		return 0
	case errors.Is(err, errFlags):
		return 2
	case errors.Is(err, errNotProven):
		return 1
	}
	_, _ = fmt.Fprintln(stderr, "prove:", err)
	return 1
}

// options are the command's flags.
type options struct {
	draft, templates, ci, image string
	runner                      runner
}

func parse(name string, args []string, stderr io.Writer) (options, error) {
	var o options
	ci, err := model.HostCI(string(factoryv1beta1.GitProviderDefault))
	if err != nil {
		return o, err
	}
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		_, _ = fmt.Fprintf(stderr, "usage: %s [flags] DRAFT\n", name)
		flags.PrintDefaults()
	}
	flags.StringVar(&o.templates, "templates", "templates", "folder with the catalog's templates, for a layer the draft "+
		"doesn't have")
	flags.StringVar(&o.ci, "ci", ci.Name, "the CI system the app is rendered for")
	flags.StringVar(&o.image, "image", "", "the pinned image the commands run in, in place of the draft's own")
	flags.StringVar(&o.runner.tool, "container-tool", "docker", "the command that runs the container")
	flags.BoolVar(&o.runner.onHost, "on-host", false, "run the draft's commands here, without a container: only on a "+
		"machine that holds no credential and nothing to lose")
	flags.DurationVar(&o.runner.timeout, "timeout", 20*time.Minute, "how long each command may take")
	flags.Func("pass-env", "give the commands this variable of yours, such as HTTPS_PROXY; never a credential "+
		"(repeatable)", func(name string) error {
		if problem := envProblem(name, os.Getenv(name)); problem != "" {
			return errors.New(problem)
		}
		o.runner.passed = append(o.runner.passed, name)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return o, err
		}
		return o, errFlags
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return o, errFlags
	}
	o.draft = flags.Arg(0)
	return o, nil
}

func run(ctx context.Context, name string, args []string, stdout, stderr io.Writer) error {
	o, err := parse(name, args, stderr)
	if err != nil {
		return err
	}
	// The draft's paths are followed through a Root, so a link in it reads or
	// writes nothing outside it.
	draft, err := os.OpenRoot(o.draft)
	if err != nil {
		return err
	}
	defer func() { _ = draft.Close() }()
	// Whatever happens next, the last proof isn't this draft's any more.
	if err := removeProof(draft); err != nil {
		return err
	}
	data, err := draft.ReadFile(scaffold.ProofFile)
	if err != nil {
		return err
	}
	spec, err := scaffold.ParseProofSpec(data)
	if err != nil {
		return err
	}
	if o.image != "" {
		if problem := model.PinnedImageProblem(o.image); problem != "" {
			return fmt.Errorf("-image: %s", problem)
		}
		spec.Image = o.image
	}
	p := proof{spec: spec, runner: o.runner, stdout: stdout}
	p.runner.image = spec.Image
	if p.runner.image == "" {
		p.runner.image = model.DefaultCIImages().Base
	}
	if p.ci, err = model.CIByName(o.ci); err != nil {
		return err
	}
	if spec.Prepare != "" {
		if p.prepare, err = draft.ReadFile(spec.Prepare); err != nil {
			return fmt.Errorf("prepare: %w", err)
		}
	}
	var own []scaffold.Layer
	for _, l := range spec.Layers {
		layer, from, err := readLayer(draft, o.templates, l)
		if err != nil {
			return err
		}
		if from == fromDraft {
			own = append(own, layer)
		}
		p.layers = append(p.layers, layer)
		p.record.Layers = append(p.record.Layers, layerRecord{l.Side, l.Template, from, scaffold.TreeDigest(layer.Files)})
	}
	if len(own) == 0 {
		return errors.New("no layer is a folder of the draft, so there is nothing to prove")
	}
	p.guides = scaffold.AgentGuides(own)
	p.record.SpecDigest = scaffold.TreeDigest(scaffold.Tree{
		scaffold.ProofFile: {Data: data}, "prepare": {Data: p.prepare}})

	work, err := os.MkdirTemp("", "prove-")
	if err != nil {
		return err
	}
	defer func() { _ = wipe(work) }()
	if err := p.prove(ctx, work); err != nil {
		return err
	}
	if err := writeProof(draft, p.record, p.logs); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "\n%s\nKept in %s\n", p.record.summary(), filepath.Join(o.draft, scaffold.ProofDir))
	if !p.record.Proven {
		return errNotProven
	}
	return nil
}

// Where a layer of a proof comes from.
const (
	fromDraft   = "draft"
	fromCatalog = "catalog"
)

// readLayer reads the template of l from the draft, or from the catalog's
// templates when the draft has no folder of that name.
func readLayer(draft *os.Root, templates string, l scaffold.ProofLayer) (scaffold.Layer, string, error) {
	from := fromDraft
	folder, err := draft.OpenRoot(l.Template)
	if errors.Is(err, fs.ErrNotExist) {
		from = fromCatalog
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
	runner  runner
	stdout  io.Writer

	record record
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
	p.record.RanIn, p.record.Image = "container", p.runner.image
	if p.runner.onHost {
		p.record.RanIn, p.record.Image = "host", ""
	}
	p.record.PassedEnv = p.runner.passed
	p.record.AgentGuides = p.guides

	root, shared, err := scaffold.RenderProof(p.spec, p.layers, p.ci)
	p.add("render", "", 0, reason(err))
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
		ok, _, err := p.runStep(ctx, work, step{name: "prepare", log: "prepare.log", command: `sh "$HOME/.prepare.sh"`,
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
	ok, passing, err := p.runStep(ctx, work, step{name: "check", log: "check.log", command: scaffold.ProofCheck,
		files: root, judge: scaffold.ProofRun.Passes})
	if err != nil || !ok {
		return err
	}
	steps := []step{
		{name: "build", log: "build.log", command: p.spec.Build, files: root, produces: p.spec.Produces,
			judge: scaffold.ProofRun.Passes},
		{name: "check in a folder of a shared repository", log: "check-shared.log", command: scaffold.ProofCheck,
			files: shared, judge: scaffold.ProofRun.Passes},
	}
	for i, m := range p.spec.Mistakes {
		files, err := scaffold.Plant(root, m)
		if err != nil {
			return err
		}
		steps = append(steps, step{name: "mistake: " + m.Name, log: fmt.Sprintf("mistake-%d.log", i+1),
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
	p.record.Steps = append(p.record.Steps, stepRecord{Name: name, OK: why == "", Why: why,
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
	started := time.Now()
	result, err := p.runner.run(ctx, dir, s.command)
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
