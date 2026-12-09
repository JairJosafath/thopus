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
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// planEnv is a plan job's environment: no goal, no Unit.
func planEnv(overrides map[string]string) func(string) string {
	base := map[string]string{
		EnvRole: RolePlan, EnvBranch: "", EnvGoal: "", EnvUnit: "", EnvProblem: "cel-lens",
		EnvRepoURL: "http://gitea/apps/problem-cel-lens.git", EnvTask: "cel-lens-1",
	}
	maps.Copy(base, overrides)
	return env(base)
}

func TestJobFromEnvPlan(t *testing.T) {
	t.Parallel()
	job, err := JobFromEnv(planEnv(map[string]string{EnvRound: "3"}))
	if err != nil {
		t.Fatalf("JobFromEnv() error = %v", err)
	}
	if job.Role != RolePlan || job.Problem != "cel-lens" || job.Branch != "plan/3" || job.Round != 3 {
		t.Errorf("job = role %q, problem %q, branch %q, round %d", job.Role, job.Problem, job.Branch, job.Round)
	}
	if job, err = JobFromEnv(planEnv(map[string]string{EnvBranch: "plan/1"})); err != nil || job.Branch != "plan/1" {
		t.Errorf("JobFromEnv(branch plan/1) = %q, %v", job.Branch, err)
	}

	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"no problem", map[string]string{EnvProblem: ""}, "missing THOPUS_PROBLEM"},
		{"another branch", map[string]string{EnvBranch: "task/add-crop"}, "a plan of round 1 goes to plan/1"},
		{"another round's branch", map[string]string{EnvBranch: "plan/2"}, "goes to plan/1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := JobFromEnv(planEnv(tt.env)); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("JobFromEnv() error = %v, want %q", err, tt.want)
			}
		})
	}
}

// problemRepo is a problem repository as the operator keeps it on main, with an
// earlier round's plan merged.
func problemRepo(t *testing.T) string {
	t.Helper()
	return bareRepo(t, map[string]string{
		model.ProblemFile:          "# cel-lens\n\nA tool that explains CEL rules.\n",
		model.PlannerGuide:         "Plan the problem.\n",
		model.WorkspaceModelFile:   "---\napiVersion: factory.thopus.io/v1beta1\nkind: Project\nmetadata:\n  name: apps\n",
		model.WorkspaceCatalogFile: "frameworks: []\n",
		model.WorkspaceUnitsFile:   "- name: cli\n  repository: http://gitea/apps/cli\n  openIssues: []\n",
		"plan/choices.md":          "- Round 1 chose a CLI.\n",
		"plan/issues/01-cli.md":    "---\ntitle: Round 1's issue\n---\nOld.\n",
	})
}

func planJob(t *testing.T, url string, round int) Job {
	t.Helper()
	job, err := JobFromEnv(planEnv(map[string]string{EnvRepoURL: url, EnvRound: strconv.Itoa(round)}))
	if err != nil {
		t.Fatal(err)
	}
	return job
}

// recordingAgent records the prompt, then does what next does.
type recordingAgent struct {
	prompt string
	next   Agent
}

func (a *recordingAgent) Run(ctx context.Context, dir, prompt string) (string, error) {
	a.prompt = prompt
	return a.next.Run(ctx, dir, prompt)
}

// planFiles returns every file of branch, by path.
func planFiles(t *testing.T, url, branch string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "clone", "--quiet", "--branch", branch, url, dir).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v: %s", err, out)
	}
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.Name() == ".git" {
				return filepath.SkipDir
			}
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		data, err := os.ReadFile(path)
		files[rel] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestRunPlanPushesOnlyThePlan(t *testing.T) {
	t.Parallel()
	url := problemRepo(t)
	agent := &recordingAgent{next: filesAgent{summary: "One CLI and one issue.", files: map[string]string{
		model.PlanChoicesFile:   "- A CLI, since the idea is a tool.\n",
		model.PlanModelFile:     "apiVersion: factory.thopus.io/v1beta1\nkind: Project\nmetadata:\n  name: apps\n",
		"plan/issues/01-cli.md": "---\ntitle: Explain a rule\n---\nBody.\n",
		model.ProblemFile:       "The planner may not rewrite the problem.\n",
		"notes.md":              "Nor add files outside plan/.\n",
	}}}

	result := Run(context.Background(), planJob(t, url, 2), agent, t.TempDir())
	if result.Error != "" || result.Role != RolePlan || result.Summary != "One CLI and one issue." {
		t.Fatalf("Run() = %+v", result)
	}
	if got := branchHead(t, url, "plan/2"); got != result.Commit {
		t.Errorf("plan/2 head = %q, want the result's commit %q", got, result.Commit)
	}
	files := planFiles(t, url, "plan/2")
	if files[model.ProblemFile] != "# cel-lens\n\nA tool that explains CEL rules.\n" {
		t.Errorf("problem.md = %q, want main's", files[model.ProblemFile])
	}
	if _, ok := files["notes.md"]; ok {
		t.Error("notes.md, outside plan/, was pushed")
	}
	if files["plan/issues/01-cli.md"] != "---\ntitle: Explain a rule\n---\nBody.\n" ||
		files[model.PlanChoicesFile] != "- A CLI, since the idea is a tool.\n" {
		t.Errorf("plan = %v, want this round's", files)
	}
	for _, want := range []string{"Plan the problem.", "A tool that explains CEL rules.", "problem \"cel-lens\"", "plan/2"} {
		if !strings.Contains(agent.prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, agent.prompt)
		}
	}

	// A rerun of the round replaces its branch, and drops what an earlier run left.
	again := Run(context.Background(), planJob(t, url, 2), filesAgent{files: map[string]string{
		model.PlanNeedsInputFile: "Which Git host should the CLI's releases go to, and why?\n",
	}}, t.TempDir())
	if again.Error != "" {
		t.Fatalf("rerun = %+v", again)
	}
	files = planFiles(t, url, "plan/2")
	if _, ok := files["plan/issues/01-cli.md"]; ok || files[model.PlanNeedsInputFile] == "" {
		t.Errorf("rerun plan = %v, want only needs-input.md", files)
	}
}

func TestRunPlanStandIn(t *testing.T) {
	t.Parallel()
	workspace, err := model.ProblemWorkspaceFiles(model.ProblemWorkspace{
		Problem: "notes", Idea: "Notes for a team.", GitProvider: "gitea",
		Catalog: []model.CatalogEntry{{Side: model.SideFramework, Name: "go-cli", SupportedTypes: []string{model.TypeCLI}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	workspace["plan/issues/01-cli.md"] = "---\ntitle: Round 1's issue\n---\nOld.\n"
	url := bareRepo(t, workspace)

	result := Run(context.Background(), planJob(t, url, 2), FakeAgent{Role: RolePlan, Round: 1}, t.TempDir())
	if result.Error != "" {
		t.Fatalf("Run() = %+v", result)
	}
	files := planFiles(t, url, "plan/2")
	plan, err := model.ParsePlan(files)
	if err != nil {
		t.Fatalf("the stand-in's plan doesn't parse: %v", err)
	}
	if len(plan.Objects) != 1 || len(plan.Issues) != 1 || plan.Issues[0].Unit != "notes" {
		t.Errorf("stand-in plan = %+v, want Unit notes, with one issue", plan)
	}
	if _, ok := files["plan/issues/01-cli.md"]; ok {
		t.Error("the earlier round's issue is still in the plan")
	}
}

func TestRunPlanFailures(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	t.Run("no plan", func(t *testing.T) {
		t.Parallel()
		url := problemRepo(t)
		result := Run(ctx, planJob(t, url, 1), filesAgent{files: map[string]string{"notes.md": "x"}}, t.TempDir())
		if !strings.Contains(result.Error, "the planner wrote no plan") || branchHead(t, url, "plan/1") != "" {
			t.Errorf("Run() = %+v, want no plan and no branch", result)
		}
	})
	t.Run("no guide", func(t *testing.T) {
		t.Parallel()
		url := bareRepo(t, map[string]string{model.ProblemFile: "An idea.\n"})
		result := Run(ctx, planJob(t, url, 1), FakeAgent{Role: RolePlan, Round: 1}, t.TempDir())
		if !strings.Contains(result.Error, "no PLANNER.md on main") {
			t.Errorf("Run() = %+v", result)
		}
	})
	t.Run("agent fails", func(t *testing.T) {
		t.Parallel()
		url := problemRepo(t)
		result := Run(ctx, planJob(t, url, 1), failingAgent{err: errors.New("claude ended with an error")}, t.TempDir())
		if !strings.Contains(result.Error, "claude ended with an error") || result.Commit != "" {
			t.Errorf("Run() = %+v", result)
		}
	})
}

func TestPlanPrompt(t *testing.T) {
	t.Parallel()
	job := Job{Role: RolePlan, Problem: "cel-lens", Project: "apps", Branch: "plan/3", Round: 3, MaxRounds: 3,
		Feedback: "Unit/cli: catalog entry go-cli does not exist"}
	prompt := PlanPrompt(job, "The guide.", "The idea.")
	for _, want := range []string{"The guide.", "The idea.", "round 3", "go-cli does not exist", "last round",
		model.PlanNeedsInputFile, "plan/3"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("PlanPrompt() lacks %q:\n%s", want, prompt)
		}
	}
}

// A tending round's planner writes only its answers, the summary and new issues.
func TestPlanPromptTending(t *testing.T) {
	t.Parallel()
	job := Job{Role: RolePlan, Problem: "cel-lens", Project: "apps", Branch: "plan/4", Round: 1}
	prompt := PlanPrompt(job, "The guide.", "# Problem\n\n"+model.TendingHeading+"\n\nNo new prompt.\n")
	for _, want := range []string{"tending round", model.WorkspaceFailedFile, model.PlanFailedFile,
		model.PlanSummaryFile, "plan/4"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("PlanPrompt() lacks %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, model.PlanModelFile) {
		t.Errorf("a tending round's prompt asks for %s:\n%s", model.PlanModelFile, prompt)
	}
}

// PlanPrompt per round kind and approach (#552): only a lean tending round's
// guide is cut, to the core and the failed-issue part, at least 8 KB less; every
// other prompt carries the guide whole, as before.
func TestPlanPromptByRoundAndApproach(t *testing.T) {
	t.Parallel()
	guide := model.PlannerGuideText()
	tending := "# Problem\n\n" + model.TendingHeading + "\n\nNo new prompt.\n"
	idea := "# Problem\n\nA todo list.\n"
	prompt := func(approach, problem string) string {
		return PlanPrompt(Job{Role: RolePlan, Problem: "p", Project: "apps", Branch: "plan/2", Round: 1,
			Approach: approach}, guide, problem)
	}
	whole := strings.TrimSpace(guide)
	for _, tc := range []struct {
		name, approach, problem string
		cut                     bool
	}{
		{name: "default prompt round", approach: model.ApproachDefault, problem: idea},
		{name: "unset approach, tending round", approach: "", problem: tending},
		{name: "default tending round", approach: model.ApproachDefault, problem: tending},
		{name: "lean prompt round", approach: model.ApproachLean, problem: idea},
		{name: "lean tending round", approach: model.ApproachLean, problem: tending, cut: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := prompt(tc.approach, tc.problem)
			if !tc.cut {
				if !strings.Contains(got, "Your guide ("+model.PlannerGuide+"):\n"+whole+"\n") {
					t.Error("the prompt lacks the whole guide")
				}
				if want := prompt("", tc.problem); got != want {
					t.Error("the prompt differs from the default's")
				}
				return
			}
			if saved := len(prompt(model.ApproachDefault, tc.problem)) - len(got); saved < 8*1024 {
				t.Errorf("a lean tending round's prompt is %d bytes smaller, want at least 8 KB", saved)
			}
			for _, want := range []string{"the parts a tending round needs; the rest of it is in the file",
				"12. **A tending round has no new prompt.**", "6. **Write ready issues.**", "This is a tending round"} {
				if !strings.Contains(got, want) {
					t.Errorf("PlanPrompt() lacks %q", want)
				}
			}
			for _, not := range []string{"## Start lean", "## The plan's format"} {
				if strings.Contains(got, not) {
					t.Errorf("PlanPrompt() holds %q", not)
				}
			}
		})
	}
}
