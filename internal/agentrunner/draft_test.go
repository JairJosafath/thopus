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
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

const needsShell = `template:
  name: shell-cli
  for: greeter
  what: A command in POSIX shell that people read before they run it.
  over: {go-cli: It ships a binary nobody can read.}
parts:
  - {name: greeter, type: cli, framework: shell-cli}
`

// shellDraft is the prover's sample draft as files of a plan, each edit a text
// of a file and what takes its place.
func shellDraft(t *testing.T, edits ...[3]string) map[string]string {
	t.Helper()
	out := map[string]string{model.PlanNeedsTemplateFile: needsShell, model.PlanNeedsInputFile: "No shell Framework.\n"}
	root := os.DirFS(filepath.Join("..", "prover", "testdata", "shell"))
	if err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(root, p)
		out[path.Join(model.PlanDraftDir, p)] = string(data)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, e := range edits {
		name := path.Join(model.PlanDraftDir, e[0])
		if !strings.Contains(out[name], e[1]) {
			t.Fatalf("%s has no %q", e[0], e[1])
		}
		out[name] = strings.Replace(out[name], e[1], e[2], 1)
	}
	return out
}

func draftJob(t *testing.T, url string, step model.PassStep, from, goal string) Job {
	t.Helper()
	job := passJob(t, url, step, from)
	job.CI, job.Goal, job.tuning.proofAsSelf = model.CIGitHubActions, goal, true
	return job
}

// TestDraftTemplate814: the agent is told what to draft and what was wrong with
// the last one, and a proof it writes by hand never leaves its sandbox.
func TestDraftTemplate814(t *testing.T) {
	t.Parallel()
	url := passFixture(t, map[string]map[string]string{"plan/1": {model.PlanNeedsTemplateFile: needsShell}})
	files := shellDraft(t)
	files["plan/draft/proof/proof.json"] = `{"proven": true}`
	files["docs/other.md"] = "Not in the plan."
	agent := &recordingAgent{next: filesAgent{summary: "Drafted.", files: files}}
	result := Run(context.Background(), draftJob(t, url, model.DraftStep(1), "plan/1", "The check missed a mistake."), agent, t.TempDir())
	if result.Error != "" || result.Commit != branchHead(t, url, "plan/1-draft-1") {
		t.Fatalf("Run() = %+v", result)
	}
	for _, want := range []string{"Framework `shell-cli`, for the type `cli`", "people read before they run it", "a binary nobody can read",
		"try 1 of at most 3", "The check missed a mistake.", "ci/githubActions/", "thopus-agent prove plan/draft"} {
		if !strings.Contains(agent.prompt, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	if strings.Contains(agent.prompt, "gitlabCI") {
		t.Error("the prompt has the workflow of another CI system")
	}
	after := planFiles(t, url, "plan/1-draft-1")
	if after["plan/draft/proof.yaml"] == "" {
		t.Error("the draft isn't on its branch")
	}
	for name := range after {
		if strings.HasPrefix(name, "plan/draft/proof/") || name == "docs/other.md" {
			t.Errorf("%s was pushed", name)
		}
	}
	result = Run(context.Background(), draftJob(t, url, model.DraftStep(1), "plan/1", ""), &recordingAgent{next: filesAgent{}}, t.TempDir())
	if !strings.Contains(result.Error, "wrote no draft") {
		t.Errorf("an agent that writes nothing: %+v", result)
	}
}

// forbiddenAgent is one that must not run.
type forbiddenAgent struct{ t *testing.T }

func (a forbiddenAgent) Run(context.Context, string, string) (string, error) {
	a.t.Error("an agent ran in the step that proves")
	return "", nil
}

// TestProveDraft814: the step that proves runs no agent, replaces a proof
// somebody wrote by hand, and pushes a failed one too, for the next try.
func TestProveDraft814(t *testing.T) {
	t.Parallel()
	forged := shellDraft(t, [3]string{"shell-cli/tests/greets.sh", `grep -q "hello, Sam"`, `grep -q "Sam"`})
	forged["plan/draft/proof/proof.json"] = `{"proven": true}`
	url := passFixture(t, map[string]map[string]string{"plan/1-draft-1": shellDraft(t), "plan/1-draft-2": forged})
	for try, proven := range map[int]bool{1: true, 2: false} {
		step, from := model.ProveStep(try), model.PassBranch(1, model.DraftStep(try))
		result := Run(context.Background(), draftJob(t, url, step, from, ""), forbiddenAgent{t}, t.TempDir())
		branch := model.PassBranch(1, step)
		if result.Error != "" || result.Commit != branchHead(t, url, branch) || strings.HasPrefix(result.Summary, "Proven") != proven {
			t.Fatalf("Run() = %+v", result)
		}
		var record scaffold.ProofRecord
		files := planFiles(t, url, branch)
		if err := json.Unmarshal([]byte(files["plan/draft/proof/proof.json"]), &record); err != nil {
			t.Fatal(err)
		}
		if record.Proven != proven || len(record.Steps) != 7 || files["plan/draft/proof/mistake-1.log"] == "" {
			t.Errorf("try %d: the record is %+v", try, record)
		}
	}
}

func TestProveMain814(t *testing.T) {
	t.Setenv(EnvCI, model.CIGitHubActions) // so the test runs alone
	dir := filepath.Join(t.TempDir(), "draft")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "prover", "testdata", "shell"))); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if code := ProveMain(t.Context(), []string{dir}, &out, io.Discard); code != 0 || !strings.Contains(out.String(), "Proven: ") {
		t.Errorf("exit %d\n%s", code, out.String())
	}
	if code := ProveMain(t.Context(), nil, io.Discard, io.Discard); code != 2 {
		t.Errorf("without a folder: exit %d", code)
	}
	if err := os.WriteFile(filepath.Join(dir, "shell-cli", "tests", "greets.sh"), []byte("exit 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := ProveMain(t.Context(), []string{dir}, io.Discard, io.Discard); code != 1 {
		t.Errorf("a failing check: exit %d", code)
	}
}
