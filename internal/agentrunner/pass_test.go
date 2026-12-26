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
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// passFixture is a problem repository whose round 1 has an accepted plan that
// writes typed files, on the branches given.
func passFixture(t *testing.T, branches map[string]map[string]string) string {
	t.Helper()
	workspace, err := model.ProblemWorkspaceFiles(model.ProblemWorkspace{
		Problem: "bakery", Idea: "SECRET IDEA: people reserve bread.", GitProvider: "host",
		Catalog: []model.CatalogEntry{{Side: model.SideFramework, Name: "go-cli", SupportedTypes: []string{model.TypeCLI}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	url := bareRepo(t, workspace)
	plan, err := model.StandInPlan(workspace)
	if err != nil {
		t.Fatal(err)
	}
	plan["plan/context/loaf.md"] = "---\nname: loaf\nunits: [bakery]\nkind: Record\ncore: thing\n---\nOne loaf of the day.\n"
	plan["plan/context/reserve.md"] = "---\nname: reserve\nunits: [bakery]\nkind: Step\ncore: action\n" +
		"links: [{to: loaf, as: changes}]\n---\nA caller has a loaf kept.\n"
	plan["plan/context/bread-for-all.md"] = "---\nname: bread-for-all\nunits: [bakery]\nkind: Goal\ncore: goal\n---\nAll have bread.\n"
	for branch, more := range branches {
		dir := t.TempDir()
		git := func(args ...string) {
			t.Helper()
			cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v: %s", args, err, out)
			}
		}
		git("clone", "--quiet", url, ".")
		git("checkout", "--quiet", "-b", branch)
		for _, files := range []map[string]string{plan, more} {
			for name, data := range files {
				if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
		git("add", "--all")
		git("commit", "--quiet", "-m", "A plan")
		git("push", "--quiet", "origin", branch)
	}
	return url
}

func passJob(t *testing.T, url string, step model.PassStep, from string) Job {
	t.Helper()
	job, err := JobFromEnv(planEnv(map[string]string{EnvRepoURL: url, EnvProblem: "bakery", EnvPlanStep: string(step), EnvPlanFrom: from}))
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func TestJobFromEnvPass809(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ step, from, branch, want string }{
		{"close", "plan/1", "plan/1-close", ""},
		{"read-again", "plan/1-ask", "", ""},
		{"close", "plan/1", "plan/1", "goes to plan/1-close"},
		{"", "", "plan/1-close", "goes to plan/1"},
		{"close", "", "", "go together"},
		{"", "plan/1", "", "go together"},
		{"look-up", "plan/1", "", ""},
		{"fourth", "plan/1", "", "is no step an agent does"},
	} {
		job, err := JobFromEnv(planEnv(map[string]string{EnvPlanStep: tt.step, EnvPlanFrom: tt.from, EnvBranch: tt.branch}))
		if tt.want == "" && (err != nil || job.Branch != "plan/1-"+tt.step) ||
			tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("%+v: branch %q, %v", tt, job.Branch, err)
		}
	}
}

// A pass starts from the plan as it was accepted, and is told what is missing.
func TestRunPassClose809(t *testing.T) {
	t.Parallel()
	url := passFixture(t, map[string]map[string]string{"plan/1": nil})
	before := planFiles(t, url, "plan/1")
	agent := &recordingAgent{next: filesAgent{summary: "Asked one.", files: map[string]string{
		"plan/context/who.md": "---\nname: who\nunits: [bakery]\nkind: Question\ncore: question\nabout: [reserve]\nassume: The caller.\n---\nWho reserves?\n",
	}}}
	result := Run(context.Background(), passJob(t, url, model.StepClose, "plan/1"), agent, t.TempDir())
	if result.Error != "" || result.Commit != branchHead(t, url, "plan/1-close") {
		t.Fatalf("Run() = %+v", result)
	}
	if strings.Contains(agent.prompt, "Write the whole plan") {
		t.Error("the pass is told to plan again")
	}
	for _, want := range []string{"SECRET IDEA", "# Pass 1 of at most 3", "- bread-for-all: "} {
		if !strings.Contains(agent.prompt, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, agent.prompt)
		}
	}
	after := planFiles(t, url, "plan/1-close")
	if after["plan/context/who.md"] == "" || len(after) != len(before)+1 {
		t.Errorf("the pass left %d files of %d", len(after), len(before))
	}
	if len(planFiles(t, url, "plan/1")) != len(before) {
		t.Error("the pass changed the plan it started from")
	}
}

// lookingAgent notes what the folder it works in holds, then does what next does.
type lookingAgent struct {
	recordingAgent
	saw  []string
	bare bool
}

func (a *lookingAgent) Run(ctx context.Context, dir, prompt string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		a.saw = append(a.saw, e.Name())
	}
	a.bare = ctx.Value(bareEnviron{}) != nil
	return a.recordingAgent.Run(ctx, dir, prompt)
}

func TestRunPassRead809(t *testing.T) {
	t.Parallel()
	url := passFixture(t, map[string]map[string]string{"plan/1": nil})
	finding := `{"told": {"what": "a bakery"}, "findings": [{"places": ["loaf"], "kind": "wrong", "story": "Ann comes too late.", "change": "Say until when."}]}`
	agent := &lookingAgent{recordingAgent: recordingAgent{next: filesAgent{files: map[string]string{
		model.FindingsFile: finding, "plan/context/loaf.md": "The reader changes no file.",
	}}}}
	result := Run(context.Background(), passJob(t, url, model.StepRead, "plan/1"), agent, t.TempDir())
	if result.Error != "" || result.Commit != branchHead(t, url, "plan/1-read") {
		t.Fatalf("Run() = %+v", result)
	}
	if len(agent.saw) > 0 || !agent.bare {
		t.Errorf("the reader saw %v, its environment bare: %t", agent.saw, agent.bare)
	}
	if !strings.Contains(agent.prompt, "One loaf of the day.") {
		t.Error("the reader didn't get the files")
	}
	for _, not := range []string{"SECRET IDEA", "reserve bread", url, "Pass 2"} {
		if strings.Contains(agent.prompt, not) {
			t.Errorf("the reader is told %q", not)
		}
	}
	before, after := planFiles(t, url, "plan/1"), planFiles(t, url, "plan/1-read")
	if !strings.Contains(after[model.PlanFindingsFile], "Ann comes too late.") || len(after) != len(before)+1 ||
		after["plan/context/loaf.md"] != before["plan/context/loaf.md"] {
		t.Errorf("the reading left %v", after)
	}

	// The last pass gets the findings, and what wasn't told.
	last := &recordingAgent{next: filesAgent{files: map[string]string{model.PlanAnswersFile: "- {to: \"1\", did: no, why: w}\n"}}}
	if result := Run(context.Background(), passJob(t, url, model.StepAsk, "plan/1-read"), last, t.TempDir()); result.Error != "" {
		t.Fatalf("Run(ask) = %+v", result)
	}
	for _, want := range []string{"Ann comes too late.", "- **cost**: "} {
		if !strings.Contains(last.prompt, want) {
			t.Errorf("the last pass isn't told %q", want)
		}
	}
	// It changed no typed file, so there is nothing to read again.
	again := Run(context.Background(), passJob(t, url, model.StepReadAgain, "plan/1-ask"), agent, t.TempDir())
	if !strings.Contains(again.Error, "nothing to read again") {
		t.Errorf("Run(read-again) = %+v", again)
	}
}

func TestRunPassReadAgain809(t *testing.T) {
	t.Parallel()
	url := passFixture(t, map[string]map[string]string{"plan/1-read": nil, "plan/1-ask": {
		"plan/context/loaf.md": "---\nname: loaf\nunits: [bakery]\nkind: Record\ncore: thing\n---\nKept until noon.\n"}})
	agent := &recordingAgent{next: FakeAgent{Role: RolePlan, Step: model.StepReadAgain}}
	result := Run(context.Background(), passJob(t, url, model.StepReadAgain, "plan/1-ask"), agent, t.TempDir())
	if result.Error != "" || !strings.Contains(agent.prompt, "These files were just changed: loaf.") {
		t.Errorf("Run() = %+v, prompt:\n%s", result, agent.prompt)
	}
}

// The correction is told what was found wrong, and nothing else of the reading (#820).
func TestRunPassCorrect820(t *testing.T) {
	t.Parallel()
	url := passFixture(t, map[string]map[string]string{"plan/1-read-again": {
		"plan/context/loaf.md": "---\nname: loaf\nunits: [bakery]\nkind: Record\ncore: thing\n---\nKept until noon.\n",
		model.PlanFindingsFile: `{"told": {"what": "a bakery"}, "findings": [
{"places": ["loaf"], "kind": "missing", "story": "Nobody bakes it.", "change": "Name the baker."},
{"places": ["loaf"], "kind": "wrong", "story": "Noon is too early.", "change": "Keep it until six."}]}`}})
	agent := &recordingAgent{next: filesAgent{files: map[string]string{model.PlanAnswersFile: "- {to: \"2\", did: no, why: w}\n"}}}
	result := Run(context.Background(), passJob(t, url, model.StepCorrect, "plan/1-read-again"), agent, t.TempDir())
	if result.Error != "" || result.Commit == "" {
		t.Fatalf("Run(correct) = %+v", result)
	}
	if !strings.Contains(agent.prompt, "- **2**: wrong, in loaf. Noon is too early.") || strings.Contains(agent.prompt, "Nobody bakes it.") ||
		strings.Contains(agent.prompt, "- **cost**: ") {
		t.Errorf("the correction isn't told just what is wrong:\n%s", agent.prompt)
	}
}

// A correction that was sent back once keeps what stands (#820).
func TestRunPassCorrectSettles820(t *testing.T) {
	t.Parallel()
	const loaf, step = "plan/context/loaf.md", "plan/context/reserve.md"
	from := map[string]string{model.PlanFindingsFile: `{"told": {"what": "a bakery"}, "findings": [
{"places": ["loaf"], "kind": "wrong", "story": "It isn't of the day.", "change": "One loaf of the week."},
{"places": ["reserve"], "kind": "wrong", "story": "A caller can't.", "change": "A visitor has a loaf kept."}]}`}
	url := passFixture(t, map[string]map[string]string{"plan/1-read-again": from})
	before := planFiles(t, url, "plan/1-read-again")
	wrote := map[string]string{
		loaf:                  strings.Replace(before[loaf], "day", "week", 1),
		step:                  strings.Replace(before[step], "A caller", "A visitor", 1) + "\nA thought of its own.\n",
		"plan/context/new.md": strings.ReplaceAll(before[loaf], "loaf", "new"),
		model.PlanAnswersFile: "- {to: \"1\", did: fixed, in: [" + loaf + "]}\n- {to: \"2\", did: fixed, in: [" + step + "]}\n",
	}
	for feedback, want := range map[string]string{"": wrote[step], "The Problem refused the plan": before[step]} {
		job := passJob(t, url, model.StepCorrect, "plan/1-read-again")
		job.Feedback = feedback
		result := Run(context.Background(), job, &recordingAgent{next: filesAgent{files: wrote}}, t.TempDir())
		if result.Error != "" {
			t.Fatalf("Run(correct) = %+v", result)
		}
		got := planFiles(t, url, "plan/1-correct")
		_, more := got["plan/context/new.md"]
		if strings.TrimSpace(got[step]) != strings.TrimSpace(want) || strings.TrimSpace(got[loaf]) != strings.TrimSpace(wrote[loaf]) || more != (feedback == "") {
			t.Errorf("after feedback %q: %v", feedback, got)
		}
		if fell := strings.Contains(got[model.PlanAnswersFile], "did: refused"); fell != (feedback != "") {
			t.Errorf("after feedback %q the answers are:\n%s", feedback, got[model.PlanAnswersFile])
		}
	}
}

func TestRunPassReadFailures809(t *testing.T) {
	t.Parallel()
	url := passFixture(t, map[string]map[string]string{"plan/1": nil})
	for i, tt := range []struct{ text, want string }{{"", "wrote no findings.json"}, {"All good.", "the reader's findings.json: "}} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			files := map[string]string{model.FindingsFile: tt.text}
			if tt.text == "" {
				files = nil
			}
			result := Run(context.Background(), passJob(t, url, model.StepRead, "plan/1"), filesAgent{files: files}, t.TempDir())
			if !strings.Contains(result.Error, tt.want) || result.Commit != "" {
				t.Errorf("Run() = %+v, want %q", result, tt.want)
			}
		})
	}
}

// The reader's program gets nothing that names the work.
func TestAgentEnviron809(t *testing.T) {
	t.Setenv(EnvProblem, "bakery")
	t.Setenv("KEPT", "yes")
	named := func(kv string) bool { return strings.HasPrefix(kv, "THOPUS_") }
	if !slices.ContainsFunc(agentEnviron(context.Background()), named) {
		t.Error("any other agent keeps its environment")
	}
	out, _, err := runCLI(withBareEnviron(context.Background()), t.TempDir(), []string{"env"}, nil, "")
	if err != nil || strings.Contains(string(out), "THOPUS_") || !strings.Contains(string(out), "KEPT=yes") {
		t.Errorf("the reader's environment is %s, %v", out, err)
	}
}

// What a pass changed in one file and left in another goes to the next step
// with the reader's findings, and the reader isn't told of it (#820).
func TestRunPassReadComparesThePlan820(t *testing.T) {
	t.Parallel()
	const loaf, choices = "plan/context/loaf.md", model.PlanChoicesFile
	typed := func(text string) string {
		return "---\nname: loaf\nunits: [bakery]\nkind: Record\ncore: thing\n---\n" + text + "\n"
	}
	was := map[string]string{loaf: typed("The bakery keeps one until 18 hours."), choices: "- The bakery keeps a loaf until 18 hours.\n"}
	now := map[string]string{loaf: typed("The bakery keeps one until 12 hours."), choices: was[choices]}
	for step, branches := range map[model.PassStep][2]string{
		model.StepRead: {"plan/1", "plan/1-close"}, model.StepReadAgain: {"plan/1-read", "plan/1-ask"}} {
		url := passFixture(t, map[string]map[string]string{branches[0]: was, branches[1]: now})
		agent := &recordingAgent{next: FakeAgent{Role: RolePlan, Step: step}}
		result := Run(context.Background(), passJob(t, url, step, branches[1]), agent, t.TempDir())
		if result.Error != "" {
			t.Fatalf("Run(%s) = %+v", step, result)
		}
		found := planFiles(t, url, "plan/1-"+string(step))[model.PlanFindingsFile]
		if !strings.Contains(found, "may still be in `choices.md`") || strings.Contains(agent.prompt, "choices.md") {
			t.Errorf("%s found %s", step, found)
		}
	}
}
