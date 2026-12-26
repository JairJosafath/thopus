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

package agentrunner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
)

// The passes over a round's plan (#809; docs/design.md, "At most three
// passes"). The operator says which step a run does; what the step is asked is
// worked out here, from the files the operator accepted.

// startPass puts the plan the pass starts from in the working tree, unless a
// checkpoint did, and returns what the planner is asked to do with it.
func startPass(ctx context.Context, job Job, r *repo, fresh bool) (string, error) {
	files, err := r.passFiles(ctx, job, job.PlanFrom)
	if err != nil {
		return "", err
	}
	state, err := model.ReadPassState(files)
	if err != nil {
		return "", err
	}
	var items []model.PassItem
	if job.PlanStep == model.StepAsk || job.PlanStep == model.StepCorrect {
		var reading model.Reading
		if items, reading, err = state.Items(files); err != nil {
			return "", err
		}
		if job.PlanStep == model.StepCorrect {
			items = model.WrongItems(reading)
		}
	}
	if fresh {
		if _, err := r.git(ctx, r.dir, "checkout", "origin/"+job.PlanFrom, "--", model.PlanDir); err != nil {
			return "", err
		}
	}
	return model.PassPrompt(job.PlanStep, state.Gaps(), items), nil
}

// settleCorrection takes back what can't stand of a correction that was sent
// back once, so that one refused file doesn't take the others with it (#820).
// The operator checks what is left as it checks any correction.
func settleCorrection(ctx context.Context, job Job, r *repo) error {
	before, err := r.passFiles(ctx, job, job.PlanFrom)
	if err != nil {
		return err
	}
	after := maps.Clone(before)
	maps.DeleteFunc(after, func(name, _ string) bool { return strings.HasPrefix(name, model.PlanDir+"/") })
	root, err := os.OpenRoot(r.dir)
	if err != nil {
		return err
	}
	defer root.Close() //nolint:errcheck // only read and written through
	err = fs.WalkDir(root.FS(), model.PlanDir, func(name string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		text, err := root.ReadFile(name)
		after[name] = string(text)
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil // pushPlan says there is no plan
	}
	if err != nil {
		return err
	}
	settled, fell, err := model.SettleCorrection(before, after)
	if err != nil || len(fell) == 0 {
		return err
	}
	for name := range after {
		if _, ok := settled[name]; !ok {
			if err := root.Remove(name); err != nil {
				return err
			}
		}
	}
	for name, text := range settled {
		if was, ok := after[name]; ok && was == text || !strings.HasPrefix(name, model.PlanDir+"/") {
			continue
		}
		if err := root.WriteFile(name, []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// passFiles are the plan/ of a pushed branch and the context/ of the base, by path.
func (r *repo) passFiles(ctx context.Context, job Job, branch string) (map[string]string, error) {
	files := map[string]string{}
	for ref, dir := range map[string]string{"origin/" + branch: model.PlanDir, "origin/" + job.Base: model.ContextDir} {
		list, err := r.git(ctx, r.dir, "ls-tree", "-r", "-z", "--name-only", ref, "--", dir+"/")
		if err != nil {
			return nil, err
		}
		for name := range strings.SplitSeq(list, "\x00") {
			if name == "" {
				continue
			}
			if files[name], err = r.git(ctx, r.dir, "show", ref+":"+name); err != nil {
				return nil, err
			}
		}
	}
	return files, nil
}

// readFresh has an agent read the plan's typed files without anything else to
// go by. It works in an empty folder: the clone, which holds the idea, is gone
// while it reads, and its environment names no Problem and no repository. Then
// the plan is cloned again and pushed with what the agent found.
func readFresh(ctx context.Context, job Job, agent Agent, r *repo, prog *runProgress, result Result) Result {
	fail := func(err error) Result {
		result.Error = err.Error()
		return result
	}
	files, err := r.passFiles(ctx, job, job.PlanFrom)
	if err != nil {
		return fail(err)
	}
	state, err := model.ReadPassState(files)
	if err != nil {
		return fail(err)
	}
	was := files
	if from := model.PlanBranch(job.Round); job.PlanStep == model.StepRead && job.PlanFrom != from {
		if was, err = r.passFiles(ctx, job, from); err != nil {
			return fail(err)
		}
	}
	var changed []string
	if job.PlanStep == model.StepReadAgain {
		// The plan the reader before it read, which the last pass started from.
		before, err := r.passFiles(ctx, job, model.PassBranch(job.Round, model.StepRead))
		if err != nil {
			return fail(err)
		}
		old, err := model.ReadPassState(before)
		if err != nil {
			return fail(err)
		}
		was = before
		changed = model.ChangedTyped(old.After, state.After)
		if len(changed) == 0 {
			return fail(errors.New("the last pass changed no typed file, so there is nothing to read again"))
		}
	}
	// A reading takes a minute: one that is stopped starts over, as there is no
	// clone to keep.
	prog.repo = nil
	if err := emptyDir(r.dir); err != nil {
		return fail(err)
	}
	prompt := model.ReaderPrompt(model.ReaderText(state.After, state.Units, changed))
	summary, err := agent.Run(withBareEnviron(ctx), r.dir, prompt)
	result.Summary = shorten(summary, maxPlanSummary)
	if err != nil {
		return agentFailed(job, result, err)
	}
	raw, err := os.ReadFile(filepath.Join(r.dir, model.FindingsFile))
	if err != nil {
		return fail(fmt.Errorf("the reader wrote no %s", model.FindingsFile))
	}
	reading, _, err := model.ParseFindings(string(raw), state.After, state.Units)
	if err != nil {
		return fail(fmt.Errorf("the reader's %s: %w", model.FindingsFile, err))
	}
	text, err := model.WriteFindings(state.AddContradictions(reading, was, files))
	if err != nil {
		return fail(err)
	}
	if r, err = planAgain(ctx, job, r.dir); err != nil {
		return fail(err)
	}
	//nolint:gosec // in the checkout
	if err := os.WriteFile(filepath.Join(r.dir, filepath.FromSlash(model.PlanFindingsFile)), []byte(text), 0o644); err != nil {
		return fail(err)
	}
	return pushPlan(ctx, job, r, result)
}

// planAgain clones the repository anew in dir, whatever is there, with the plan
// the pass started from.
func planAgain(ctx context.Context, job Job, dir string) (*repo, error) {
	if err := emptyDir(dir); err != nil {
		return nil, err
	}
	r, err := clone(ctx, job, dir)
	if err != nil {
		return nil, err
	}
	return r, r.startFrom(ctx, job.PlanFrom)
}

// emptyDir takes everything out of a folder, which itself may be a mount.
func emptyDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, path.Base(e.Name()))); err != nil {
			return err
		}
	}
	return nil
}

type bareEnviron struct{}

// withBareEnviron marks a call whose agent isn't told what it works on.
func withBareEnviron(ctx context.Context) context.Context {
	return context.WithValue(ctx, bareEnviron{}, true)
}

// agentEnviron is thopus-agent's own environment for the agent it starts: all
// of it, or under withBareEnviron without the job, whose variables name the
// Problem, its repository and the round.
func agentEnviron(ctx context.Context) []string {
	env := os.Environ()
	if ctx.Value(bareEnviron{}) == nil {
		return env
	}
	return slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "THOPUS_") })
}
