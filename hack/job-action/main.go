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

// Command job-action writes a job of a rendered GitHub workflow as a composite
// action, so a job of this repository's own workflow runs the rendered file's
// steps on GitHub's runner, without a repository to push them to (#369, #375):
//
//	go run ./hack/job-action -workflow DIR/.github/workflows/check.yaml -job check -out DIR/action.yml
//
// GitHub's runner reads the steps, their conditions, expressions and actions
// from the file as it does in the scaffolded repository. What differs, and
// nothing else:
//
//   - The first step must be the checkout. It runs as it is, and checks out the
//     repository the job is of; a step after it puts the rendered repository,
//     $RUNNER_TEMP/rendered.tar, in its place.
//   - A composite action has no job env, so each step gets the job's under its own.
//   - A run step names its shell, the one GitHub takes when a workflow names
//     none: bash -e, or sh -e in a container.
//   - An Actions variable or secret is empty, as in a repository that sets none;
//     a composite action can't read them.
//   - -input EXPRESSION=NAME makes the action's input NAME stand for EXPRESSION,
//     for what the job can't be: a tag, another repository, an earlier job's output.
//   - -output NAME=EXPRESSION adds an output, to tell what a step decided.
//
// It prints the job's container image, empty without one; without -job, the
// workflow's jobs, one a line. What it doesn't know how to carry over, it
// refuses, so a template's new key fails the workflow (On GitHub) instead of
// being left out of what it shows.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "job-action:", err)
		os.Exit(1)
	}
}

// What GitHub runs a step with whose workflow names no shell, on the runner
// and in a container
// (https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax,
// jobs.<job_id>.steps[*].shell and jobs.<job_id>.container). shell: bash is
// another: it adds pipefail.
const (
	defaultShell   = "bash -e {0}"
	containerShell = "sh -e {0}"
)

// place puts the rendered repository where the checkout put this one. The
// workspace folder itself stays, as the runner made it for the job's user.
const place = `find . -mindepth 1 -maxdepth 1 -exec rm -rf {} +
tar -xf "$RUNNER_TEMP/rendered.tar" --no-same-owner
`

type workflow struct {
	Jobs map[string]yaml.Node `yaml:"jobs"`
	Rest map[string]yaml.Node `yaml:",inline"`
}

type job struct {
	Name        string               `yaml:"name"`
	Needs       yaml.Node            `yaml:"needs"`
	If          string               `yaml:"if"`
	RunsOn      string               `yaml:"runs-on"`
	Container   string               `yaml:"container"`
	Timeout     int                  `yaml:"timeout-minutes"`
	Outputs     map[string]string    `yaml:"outputs"`
	Env         map[string]string    `yaml:"env"`
	Permissions map[string]string    `yaml:"permissions"`
	Steps       []step               `yaml:"steps"`
	Rest        map[string]yaml.Node `yaml:",inline"`
}

type step struct {
	Name  string               `yaml:"name,omitempty"`
	ID    string               `yaml:"id,omitempty"`
	If    string               `yaml:"if,omitempty"`
	Uses  string               `yaml:"uses,omitempty"`
	With  map[string]string    `yaml:"with,omitempty"`
	Env   map[string]string    `yaml:"env,omitempty"`
	Shell string               `yaml:"shell,omitempty"`
	Run   string               `yaml:"run,omitempty"`
	Rest  map[string]yaml.Node `yaml:",inline"`
}

type action struct {
	Name        string            `yaml:"name"`
	Description string            `yaml:"description"`
	Inputs      map[string]input  `yaml:"inputs,omitempty"`
	Outputs     map[string]output `yaml:"outputs,omitempty"`
	Runs        struct {
		Using string `yaml:"using"`
		Steps []step `yaml:"steps"`
	} `yaml:"runs"`
}

type input struct {
	Description string `yaml:"description"`
	Required    bool   `yaml:"required"`
}

type output struct {
	Description string `yaml:"description"`
	Value       string `yaml:"value"`
}

// inputs are the expressions an input of the action stands for, by expression.
type inputs map[string]string

// set adds the input value, EXPRESSION=NAME, asks for.
func (i inputs) set(value string) error {
	expression, name, ok := strings.Cut(value, "=")
	if !ok || !inputName.MatchString(name) || expression == "" {
		return errors.New("want EXPRESSION=NAME")
	}
	i[expression] = name
	return nil
}

var (
	inputName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	checkout  = regexp.MustCompile(`^actions/checkout@[0-9a-f]{40}$`)
	// What the templates write for the runner and the image: an Actions
	// variable, else the literal.
	orLiteral = regexp.MustCompile(`^\$\{\{ vars\.[A-Z_]+ \|\| '([^']+)' \}\}$`)
	// An expression in a text, a literal in an expression, and a context's
	// property.
	expression = regexp.MustCompile(`\$\{\{(.*?)\}\}`)
	literal    = regexp.MustCompile(`'(?:[^']|'')*'`)
	property   = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_-]*(?:\.[A-Za-z_][A-Za-z0-9_-]*)+`)
)

// property's value: an input where one stands for it, empty for an Actions
// variable or secret, itself for what a composite action reads as a job does.
func (i inputs) property(name string) (string, error) {
	if in, ok := i[name]; ok {
		return "inputs." + in, nil
	}
	switch context, _, _ := strings.Cut(name, "."); context {
	case "vars", "secrets":
		return "''", nil
	case "github", "steps", "runner", "job", "env":
		return name, nil
	}
	return "", fmt.Errorf("the expression reads %s, which the action can't: give it an -input", name)
}

// expression rewrites the inside of one expression, leaving its literals.
func (i inputs) expression(text string) (string, error) {
	var out strings.Builder
	var failed error
	outside := func(part string) {
		out.WriteString(property.ReplaceAllStringFunc(part, func(name string) string {
			value, err := i.property(name)
			failed = errors.Join(failed, err)
			return value
		}))
	}
	at := 0
	for _, m := range literal.FindAllStringIndex(text, -1) {
		outside(text[at:m[0]])
		out.WriteString(text[m[0]:m[1]])
		at = m[1]
	}
	outside(text[at:])
	return out.String(), failed
}

// text rewrites each expression of a text.
func (i inputs) text(s string) (string, error) {
	var failed error
	out := expression.ReplaceAllStringFunc(s, func(e string) string {
		inner, err := i.expression(e[3 : len(e)-2])
		failed = errors.Join(failed, err)
		return "${{" + inner + "}}"
	})
	return out, failed
}

func (i inputs) texts(m map[string]string) (map[string]string, error) {
	if len(m) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		value, err := i.text(v)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		out[k] = value
	}
	return out, nil
}

// step is s as a step of the action, with the job's env under its own.
func (i inputs) step(s step, env map[string]string, shell string) (step, error) {
	if len(s.Rest) > 0 {
		return step{}, fmt.Errorf("has %q, which job-action doesn't carry over", slices.Sorted(maps.Keys(s.Rest)))
	}
	all := maps.Clone(env)
	if all == nil {
		all = map[string]string{}
	}
	maps.Copy(all, s.Env)
	var errs [4]error
	s.Env, errs[0] = i.texts(all)
	s.With, errs[1] = i.texts(s.With)
	s.Run, errs[2] = i.text(s.Run)
	if inner, ok := strings.CutPrefix(s.If, "${{"); ok {
		s.If = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(inner), "}}"))
	}
	s.If, errs[3] = i.expression(s.If)
	if s.Run != "" && s.Shell == "" {
		s.Shell = shell
	}
	return s, errors.Join(errs[:]...)
}

// convert returns job id of the workflow w as an action, with outputs beside
// the job's own, and the image it runs in.
func convert(w workflow, id string, in inputs, outputs map[string]string) (action, string, error) {
	for key := range w.Rest {
		if !slices.Contains([]string{"name", "on", "permissions", "concurrency"}, key) {
			return action{}, "", fmt.Errorf("the workflow has %q, which job-action doesn't carry over", key)
		}
	}
	node, ok := w.Jobs[id]
	if !ok {
		return action{}, "", fmt.Errorf("no job %s; the workflow has %q", id, slices.Sorted(maps.Keys(w.Jobs)))
	}
	var j job
	if err := node.Decode(&j); err != nil {
		return action{}, "", fmt.Errorf("job %s: %w", id, err)
	}
	if len(j.Rest) > 0 {
		return action{}, "", fmt.Errorf("job %s has %q, which job-action doesn't carry over", id,
			slices.Sorted(maps.Keys(j.Rest)))
	}
	if m := orLiteral.FindStringSubmatch(j.RunsOn); m == nil || m[1] != "ubuntu-latest" {
		return action{}, "", fmt.Errorf("job %s runs on %s; the workflow that runs the action is on ubuntu-latest",
			id, j.RunsOn)
	}
	image, shell := "", defaultShell
	if j.Container != "" {
		shell = containerShell
		m := orLiteral.FindStringSubmatch(j.Container)
		if m == nil {
			return action{}, "", fmt.Errorf("job %s runs in %s, not an Actions variable or an image", id, j.Container)
		}
		image = m[1]
	}
	if len(j.Steps) == 0 || !checkout.MatchString(j.Steps[0].Uses) || len(j.Steps[0].With) > 0 {
		return action{}, "", fmt.Errorf("job %s doesn't start with actions/checkout at a commit, as it is", id)
	}

	a := action{Name: "Job " + id, Description: "Job " + id + " of a rendered workflow, by hack/job-action"}
	a.Runs.Using = "composite"
	for n, s := range j.Steps {
		converted, err := in.step(s, j.Env, shell)
		if err != nil {
			return action{}, "", fmt.Errorf("job %s, step %d (%s): %w", id, n+1, s.Name, err)
		}
		a.Runs.Steps = append(a.Runs.Steps, converted)
		if n == 0 {
			a.Runs.Steps = append(a.Runs.Steps, step{Name: "The rendered repository in this one's place",
				Shell: defaultShell, Run: place})
		}
	}
	if len(in) > 0 {
		a.Inputs = map[string]input{}
	}
	for expression, name := range in {
		a.Inputs[name] = input{Description: expression, Required: true}
	}
	values, err := in.texts(j.Outputs)
	if err != nil {
		return action{}, "", fmt.Errorf("job %s, outputs: %w", id, err)
	}
	if values == nil {
		values = map[string]string{}
	}
	for name, expression := range outputs {
		values[name] = "${{ " + expression + " }}"
	}
	if len(values) > 0 {
		a.Outputs = map[string]output{}
	}
	for name, value := range values {
		a.Outputs[name] = output{Description: "The job's output " + name, Value: value}
	}
	return a, image, nil
}

func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("job-action", flag.ContinueOnError)
	flags.SetOutput(stderr)
	file := flags.String("workflow", "", "the rendered workflow")
	id := flags.String("job", "", "the job's id")
	out := flags.String("out", "", "the action.yml to write")
	in := inputs{}
	flags.Func("input", "EXPRESSION=NAME: the input NAME stands for EXPRESSION; more than once", in.set)
	outputs := map[string]string{}
	flags.Func("output", "NAME=EXPRESSION: one more output; more than once", func(value string) error {
		name, expression, ok := strings.Cut(value, "=")
		if !ok || !inputName.MatchString(name) || expression == "" {
			return errors.New("want NAME=EXPRESSION")
		}
		outputs[name] = expression
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *file == "" || (*id == "") != (*out == "") {
		return errors.New("-workflow is required, and -job and -out go together")
	}
	data, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	var w workflow
	if err := yaml.Unmarshal(data, &w); err != nil {
		return fmt.Errorf("%s: %w", *file, err)
	}
	if *id == "" {
		_, err := fmt.Fprintln(stdout, strings.Join(slices.Sorted(maps.Keys(w.Jobs)), "\n"))
		return err
	}
	a, image, err := convert(w, *id, in, outputs)
	if err != nil {
		return fmt.Errorf("%s: %w", *file, err)
	}
	made, err := yaml.Marshal(a)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil { //nolint:gosec // a folder of a rendered repository
		return err
	}
	if err := os.WriteFile(*out, made, 0o644); err != nil { //nolint:gosec // an action a job's container reads
		return err
	}
	_, err = fmt.Fprintln(stdout, image)
	return err
}
