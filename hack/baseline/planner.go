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
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
)

const project = "baseline"

// setup is what a fresh install of the chart gives a planner.
type setup struct {
	// gitProvider is the one a Problem that names none gets.
	gitProvider  string
	plannerModel string
	catalog      []model.CatalogEntry
	environments []model.WorkspaceEnvironment
}

// readSetup reads the setup from the chart and the Problem's CRD of the repository at root.
func readSetup(root string) (setup, error) {
	s, err := readChart(filepath.Join(root, "dist", "chart", "values.yaml"))
	if err != nil {
		return setup{}, err
	}
	crd := filepath.Join(root, "config", "crd", "bases", "factory.thopus.io_problems.yaml")
	s.gitProvider, err = defaultGitProvider(crd)
	return s, err
}

// defaultGitProvider is the default of a Problem's spec.gitProviderRef.
func defaultGitProvider(path string) (string, error) {
	type schema struct {
		Properties map[string]yaml.Node
	}
	var crd struct {
		Spec struct {
			Versions []struct {
				Schema struct {
					OpenAPI struct {
						Properties struct{ Spec schema }
					} `yaml:"openAPIV3Schema"`
				}
			}
		}
	}
	data, err := os.ReadFile(path) //nolint:gosec // the repository's own CRD
	if err != nil {
		return "", err
	}
	if err := yaml.Unmarshal(data, &crd); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	for _, v := range crd.Spec.Versions {
		var ref struct{ Default struct{ Name string } }
		node := v.Schema.OpenAPI.Properties.Spec.Properties["gitProviderRef"]
		if err := node.Decode(&ref); err == nil && ref.Default.Name != "" {
			return ref.Default.Name, nil
		}
	}
	return "", fmt.Errorf("%s gives gitProviderRef no default", path)
}

func readChart(path string) (setup, error) {
	var v struct {
		Catalog struct {
			Entries []struct {
				Kind, Name, Ref string
				Spec            struct {
					Description         string
					SupportedTypes      []string `yaml:"supportedTypes"`
					SupportedFrameworks []string `yaml:"supportedFrameworks"`
					WiredBy             []string `yaml:"wiredBy"`
					ChecksBeforeRelease bool     `yaml:"checksBeforeRelease"`
					DeploysItself       bool     `yaml:"deploysItself"`
					ReadsOperations     bool     `yaml:"readsOperations"`
				}
			}
		}
		Agents struct{ Planner struct{ Model string } }
		// A project of the chart gets its browser.
		TestEnvironments struct {
			Browser struct {
				Enabled     bool
				Description string
			}
		} `yaml:"testEnvironments"`
	}
	data, err := os.ReadFile(path) //nolint:gosec // the repository's own chart
	if err != nil {
		return setup{}, err
	}
	if err := yaml.Unmarshal(data, &v); err != nil {
		return setup{}, fmt.Errorf("%s: %w", path, err)
	}
	s := setup{plannerModel: v.Agents.Planner.Model}
	for _, e := range v.Catalog.Entries {
		s.catalog = append(s.catalog, model.CatalogEntry{Side: e.Kind, Name: e.Name, TemplateRef: e.Ref,
			Description: e.Spec.Description, SupportedTypes: e.Spec.SupportedTypes,
			SupportedFrameworks: e.Spec.SupportedFrameworks, WiredBy: e.Spec.WiredBy,
			ChecksBeforeRelease: e.Spec.ChecksBeforeRelease, DeploysItself: e.Spec.DeploysItself,
			ReadsOperations: e.Spec.ReadsOperations})
	}
	if b := v.TestEnvironments.Browser; b.Enabled {
		s.environments = []model.WorkspaceEnvironment{{Name: "browser", Description: b.Description}}
	}
	if s.plannerModel == "" || len(s.catalog) == 0 {
		return setup{}, fmt.Errorf("%s has no agents.planner.model or no catalog.entries", path)
	}
	return s, nil
}

func (s setup) workspace(i idea) (map[string]string, error) {
	return model.ProblemWorkspaceFiles(model.ProblemWorkspace{Problem: i.ID, Idea: i.Idea, Namespace: project,
		GitProvider: s.gitProvider, Catalog: s.catalog, Environments: s.environments,
		Autopilot: model.AutopilotMode(""), Preferences: model.Preferences{Layout: model.Layout("", "")}})
}

// refusals is every reason thopus would not apply the plan.
func (s setup) refusals(i idea, files map[string]string) []string {
	plan, err := model.ParsePlan(files)
	if err != nil {
		return []string{err.Error()}
	}
	if plan.NeedsInput != "" {
		return nil
	}
	var out []string
	for _, r := range model.CheckPlan(plan, model.CurrentModel{Namespace: project, Problem: i.ID, Catalog: s.catalog,
		GitProvider: s.gitProvider, NewPrompt: true, Round: 1, Autopilot: model.AutopilotMode(""),
		Layout: model.Layout("", ""), Said: []string{i.Idea}}) {
		out = append(out, r.String())
	}
	return out
}

// leftOut are variables of this shell that would change how Claude Code
// works in a run: a session's own, and a person's picks. The login stays,
// whatever it is; no value is read.
var leftOut = []string{"CLAUDECODE", "CLAUDE_ADDITIONAL_DIRECTORIES", "CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD",
	"CLAUDE_EFFORT", "CLAUDE_CODE_EFFORT_LEVEL", "CLAUDE_CODE_SUBAGENT_MODEL", "CLAUDE_CODE_DISABLE_THINKING",
	"MAX_THINKING_TOKENS", "ANTHROPIC_MODEL"}

// environ is this shell's environment for a model run, without leftOut, any
// thopus setting, and the person's Git name and address, plus extra.
func environ(extra ...string) []string {
	out := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(leftOut, name) || strings.HasPrefix(name, "THOPUS_") || strings.HasPrefix(name, "GIT_")
	})
	return append(append(out, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1"), extra...)
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	args = append([]string{"-c", "user.name=baseline", "-c", "user.email=baseline@example.invalid",
		"-c", "init.defaultBranch=main"}, args...)
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // git, on folders this command made
	cmd.Dir, cmd.Env = dir, environ()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[6], err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

// commit names the thopus the planner comes from, and says when the working
// tree holds more than it.
func commit(ctx context.Context, root string) string {
	head, err := git(ctx, root, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "unknown"
	}
	// What decides a plan: the planner's guide, rules and runner, and the catalog.
	changed, err := git(ctx, root, "status", "--porcelain", "--", "internal", "cmd", "api", "dist/chart/values.yaml")
	if err != nil || changed != "" {
		return strings.TrimSpace(head) + " with changes"
	}
	return strings.TrimSpace(head)
}

// buildAgent builds thopus-agent, the program of an agent's sandbox.
func buildAgent(ctx context.Context, root, dir string) (string, error) {
	program := filepath.Join(dir, "thopus-agent")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", program, "./cmd/thopus-agent") //nolint:gosec // our own program
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build ./cmd/thopus-agent: %w: %s", err, out)
	}
	return program, nil
}

// plan runs one round of thopus's planner on the idea, in a repository of
// its own that holds what the operator would have written there.
func (w *worker) plan(ctx context.Context, i idea, n int) *planned {
	p := &planned{Idea: i.ID, Run: n}
	fail := func(err error) *planned { p.Failed = err.Error(); return p }
	dir, err := os.MkdirTemp(w.dir, i.ID+"-")
	if err != nil {
		return fail(err)
	}
	origin := filepath.Join(dir, "origin.git")
	if err := w.seed(ctx, i, dir, origin); err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(ctx, w.o.timeout)
	defer cancel()
	result := filepath.Join(dir, "result.json")
	repo := filepath.Join(dir, "repo")
	cmd := exec.CommandContext(ctx, w.agent, "-result", result, "-workdir", repo) //nolint:gosec // our own program
	cmd.Dir = dir
	// The Git identity is made up: the repository is a folder, and takes any.
	cmd.Env = environ(agentrunner.EnvRole+"="+agentrunner.RolePlan, agentrunner.EnvRepoURL+"="+origin,
		agentrunner.EnvProblem+"="+i.ID, agentrunner.EnvProject+"="+project, agentrunner.EnvTask+"="+i.ID+"-plan-1",
		agentrunner.EnvRound+"=1", agentrunner.EnvMaxRounds+"=3", agentrunner.EnvGitUsername+"="+project,
		agentrunner.EnvGitToken+"=none", agentrunner.EnvModel+"="+w.o.planner,
		agentrunner.EnvAgentCommand+"="+w.o.command)
	if w.o.standIn {
		cmd.Env = append(cmd.Env, agentrunner.EnvAgentFake+"=true")
	}
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = time.Minute
	began := time.Now()
	out, runErr := cmd.CombinedOutput()
	p.Minutes = time.Since(began).Minutes()
	data, err := os.ReadFile(result) //nolint:gosec // in our own folder
	if err != nil {
		return fail(fmt.Errorf("thopus-agent left no result: %w: %s", errors.Join(runErr, err), tail(string(out))))
	}
	var r agentrunner.Result
	if err := json.Unmarshal(data, &r); err != nil {
		return fail(fmt.Errorf("thopus-agent's result: %w", err))
	}
	if r.CostMilliUSD != nil {
		p.USD = float64(*r.CostMilliUSD) / 1000
	}
	if r.Error != "" {
		return fail(errors.New(tail(r.Error)))
	}
	if p.Files, err = planFiles(ctx, origin); err != nil {
		return fail(err)
	}
	p.Refused = w.setup.refusals(i, p.Files)
	return p
}

// seed makes the Problem's repository as the operator leaves it before round 1.
func (w *worker) seed(ctx context.Context, i idea, dir, origin string) error {
	files, err := w.setup.workspace(i)
	if err != nil {
		return err
	}
	tree := filepath.Join(dir, "seed")
	for name, text := range files {
		path := filepath.Join(tree, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			return err
		}
	}
	for _, args := range [][]string{
		{"init", "-q", "--bare", origin}, {"init", "-q"}, {"add", "-A"}, {"commit", "-q", "-m", "Problem " + i.ID},
		{"push", "-q", origin, "HEAD:main"},
	} {
		if _, err := git(ctx, tree, args...); err != nil {
			return err
		}
	}
	return nil
}

// planFiles are the files of the plan the planner pushed, by path.
func planFiles(ctx context.Context, origin string) (map[string]string, error) {
	branch := model.PlanBranch(1)
	list, err := git(ctx, origin, "ls-tree", "-r", "--name-only", branch, "--", model.PlanDir+"/")
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for name := range strings.Lines(list) {
		name = strings.TrimSpace(name)
		if files[name], err = git(ctx, origin, "show", branch+":"+name); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// tail is the end of a program's output, which says why it failed.
func tail(s string) string {
	s = strings.TrimSpace(s)
	return s[max(0, len(s)-600):]
}
