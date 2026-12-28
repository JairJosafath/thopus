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

// Command prove shows that a draft template works (docs/guides/template-authoring.md):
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
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/prover"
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
	prover.Options
	ci string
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
	flags.StringVar(&o.Templates, "templates", "templates", "folder with the catalog's templates, for a layer the draft "+
		"doesn't have")
	flags.StringVar(&o.ci, "ci", ci.Name, "the CI system the app is rendered for")
	flags.StringVar(&o.Image, "image", "", "the pinned image the commands run in, in place of the draft's own")
	flags.StringVar(&o.Runner.Tool, "container-tool", "docker", "the command that runs the container")
	flags.BoolVar(&o.Runner.OnHost, "on-host", false, "run the draft's commands here, without a container: only on a "+
		"machine that holds no credential and nothing to lose")
	flags.DurationVar(&o.Runner.Timeout, "timeout", 20*time.Minute, "how long each command may take")
	flags.Func("pass-env", "give the commands this variable of yours, such as HTTPS_PROXY; never a credential "+
		"(repeatable)", func(name string) error {
		if problem := prover.EnvProblem(name, os.Getenv(name)); problem != "" {
			return errors.New(problem)
		}
		o.Runner.Passed = append(o.Runner.Passed, name)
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
	o.Draft = flags.Arg(0)
	return o, nil
}

func run(ctx context.Context, name string, args []string, stdout, stderr io.Writer) error {
	o, err := parse(name, args, stderr)
	if err != nil {
		return err
	}
	if o.CI, err = model.CIByName(o.ci); err != nil {
		return err
	}
	record, err := prover.Prove(ctx, o.Options, stdout)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "\n%s\nKept in %s\n", prover.Summary(record), filepath.Join(o.Draft, scaffold.ProofDir))
	if !record.Proven {
		return errNotProven
	}
	return nil
}
