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

package controller

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ontology"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// TestAReleasesFullCheckIsSeen: a Unit whose full check runs before a release
// (docs/design.md, *Checks before a release*) is seen by that check and not by
// main's light one, and a failure is the issue its Crew filed, which asks
// nobody a second time (#819).
func TestAReleasesFullCheckIsSeen(t *testing.T) {
	t.Parallel()
	_, r, git, _, _, _ := issueRound(t, interceptor.Funcs{})
	ctx := context.Background()
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, "apps", "git")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.EnsureRepository(ctx, "linter", ""); err != nil {
		t.Fatal(err)
	}
	git.CommitToMain("apps", "linter", scaffold.Tree{"lint.py": {Data: []byte("lint")}})
	commit := git.MainHead("apps", "linter").Hash
	unit := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", "linter"),
		Status: factoryv1beta1.UnitStatus{Phase: factoryv1beta1.UnitReady},
		Spec:   factoryv1beta1.UnitSpec{GitProviderRef: factoryv1beta1.LocalRef{Name: "git"}}}
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens")}
	problem.Status.ContextCommit = "c1"
	problem.Status.Issues = []factoryv1beta1.ProblemIssue{{N: 1, Number: 7, Repository: "apps/linter", Title: "Lint",
		Cut: &factoryv1beta1.ProblemIssueCut{Unit: "linter", About: []string{"lint"}, Compared: "c1"}}}
	task := &factoryv1beta1.Task{ObjectMeta: objectMeta("apps", "linter-7")}
	task.Spec.Issue, task.Status.MergeCommit = 7, commit
	at := metav1.NewTime(time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC))
	look := func(full factoryv1beta1.CrewFullCheck, was factoryv1beta1.ProblemContextCheck) *unitLook {
		t.Helper()
		full.Commit, full.Time, full.RunURL = commit, at, "http://git.example/runs/1"
		crew := factoryv1beta1.Crew{ObjectMeta: objectMeta("apps", "linter-crew")}
		crew.Spec.UnitRef.Name, crew.Status.FullCheck = "linter", &full
		l := &unitLook{unit: unit, done: []*factoryv1beta1.Task{task}, now: at.Time, check: was, known: true}
		l.check.Unit = unit.Name
		if err := r.lookAtFullCheck(ctx, problem, l, []factoryv1beta1.Crew{crew}); err != nil {
			t.Fatal(err)
		}
		return l
	}
	var none factoryv1beta1.ProblemContextCheck

	passed := look(factoryv1beta1.CrewFullCheck{Run: model.RunSucceeded}, none)
	if n := passed.news; n.Passed.Commit != commit || n.Passed.Run == "" || !n.Passed.At.Equal(at.Time) ||
		len(n.Done) != 1 || n.Done[0].About[0] != "lint" {
		t.Errorf("one that passed: %+v", n)
	}
	if passed.check.State != seenPassing || passed.check.Passed != commit {
		t.Errorf("one that passed is recorded as %+v", passed.check)
	}
	if again := look(factoryv1beta1.CrewFullCheck{Run: model.RunSucceeded}, passed.check); again.news.Passed.Commit != "" {
		t.Errorf("the same result is told twice: %+v", again.news)
	}
	earlier := passed.check
	earlier.Counted = []int32{3}
	if l := look(factoryv1beta1.CrewFullCheck{Run: model.RunSucceeded}, earlier); len(l.news.Done) != 1 || !slices.Equal(l.check.Counted, []int32{7}) {
		t.Errorf("an issue whose merge shows after the look isn't told: %+v, %+v", l.news, l.check)
	}
	if l := look(factoryv1beta1.CrewFullCheck{Run: model.RunFailed}, passed.check); l.news.Fails.Commit != "" || !equality.Semantic.DeepEqual(l.check, passed.check) {
		t.Errorf("a failure the Crew still looks at counts: %+v", l.check)
	}
	failed := look(factoryv1beta1.CrewFullCheck{Run: model.RunFailed, Issue: 12}, passed.check)
	if failed.news.Fails.Commit != commit || failed.check.State != seenFailing || failed.check.Issue != 12 {
		t.Errorf("one that failed: %+v, %+v", failed.news, failed.check)
	}
	problem.Status.ContextChecks = []factoryv1beta1.ProblemContextCheck{failed.check}
	problem.Status.ContextSeen = []factoryv1beta1.ProblemContextSighting{
		{About: "lint/changes/finding", Seen: "missing", Where: "ci/linter", At: "2026-06-01"}}
	if asks, err := r.seenFailing(ctx, problem); err != nil || len(asks) != 0 {
		t.Errorf("what the Crew's issue says is asked again: %+v, %v", asks, err)
	}
	problem.Status.ContextChecks[0].Issue = 0
	if asks, err := r.seenFailing(ctx, problem); err != nil || len(asks) != 1 {
		t.Errorf("a failure without an issue asks %+v, %v; want one question", asks, err)
	}
}

// #819: Git and the status say the same of what was seen. A look at a stale
// copy of the Problem, whose status write would be dropped, leaves seen/ alone,
// and one whose status write is dropped anyway is made up for by the next look,
// with no other news.
func TestWhatWasSeenIsInGitAndTheStatus(t *testing.T) {
	t.Parallel()
	const link = "lint/changes/finding"
	for name, tc := range map[string]struct {
		check factoryv1beta1.ProblemContextCheck
		seen  string
		about []string
		run   string
		want  string
	}{
		"confirmed": {about: []string{"lint"}, run: "success", want: ontology.Confirmed},
		"unplanned": {run: "success", want: "unplanned"},
		"missing": {about: []string{"lint"}, run: "failure", want: ontology.Missing,
			seen:  "- {about: " + link + ", seen: confirmed, where: ci/linter, at: \"2026-06-01\", commit: c0}\n",
			check: factoryv1beta1.ProblemContextCheck{State: seenFailing, Commit: "c0"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, r, git, key, units, _ := issueRound(t, interceptor.Funcs{})
			ctx := context.Background()
			provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, key.Namespace, "git")
			if err != nil {
				t.Fatal(err)
			}
			repo := model.ProblemRepository(key.Name)
			for _, name := range []string{"linter", repo} {
				if _, err := provider.EnsureRepository(ctx, name, ""); err != nil {
					t.Fatal(err)
				}
			}
			files := scaffold.Tree{"context/lint.md": {Data: []byte(lintAction)}, "context/finding.md": {Data: []byte(findingThing)}}
			if tc.seen != "" {
				files[linterSeenAt] = scaffold.File{Data: []byte(tc.seen)}
			}
			git.CommitToMain(key.Namespace, repo, files)
			number := git.AddIssue(key.Namespace, "linter", "Gift cards", "Add them.", nil)
			git.CommitToMain(key.Namespace, "linter", scaffold.Tree{"lint.py": {Data: []byte("lint")}})
			commit := git.MainHead(key.Namespace, "linter").Hash
			git.SetCheckContexts(key.Namespace, "linter", commit, tc.run, map[string]string{"check / check (push)": tc.run})
			git.SetCommitRuns(key.Namespace, "linter", commit, ciRun(1, tc.run, time.Now()))

			units["linter"].Spec.ProblemRef.Name = key.Name
			if err := c.Update(ctx, units["linter"]); err != nil {
				t.Fatal(err)
			}
			task := &factoryv1beta1.Task{ObjectMeta: objectMeta(key.Namespace, "linter-1")}
			task.Spec.UnitRef.Name, task.Spec.Issue = "linter", int32(number)
			task.Status.Phase, task.Status.MergeCommit = factoryv1beta1.TaskMerged, commit
			problem := readProblem(t, c, key)
			problem.Spec.GitProviderRef.Name = "git"
			if err := c.Update(ctx, problem); err != nil {
				t.Fatal(err)
			}
			tc.check.Unit = "linter"
			problem.Status = factoryv1beta1.ProblemStatus{Round: 1, History: []factoryv1beta1.ProblemRound{{Round: 1}},
				Context:       []factoryv1beta1.ProblemContextItem{{Kind: "Step", Name: "lint", Core: "action"}},
				ContextCommit: "c1", ContextChecks: []factoryv1beta1.ProblemContextCheck{tc.check}}
			if tc.about != nil {
				problem.Status.Issues = []factoryv1beta1.ProblemIssue{{N: 1, Number: int32(number), Repository: key.Namespace + "/linter",
					Title: "Lint", Cut: &factoryv1beta1.ProblemIssueCut{Unit: "linter", About: tc.about, Compared: "c1"}}}
			}
			if err := c.Status().Update(ctx, problem); err != nil {
				t.Fatal(err)
			}
			// Main passes, or fails, before the operator has any merge of the Unit:
			// that look, read back as stored, must not keep the first one unseen.
			early := readProblem(t, c, key)
			if err := r.lookAtUnits(ctx, early); err != nil {
				t.Fatal(err)
			}
			if err := c.Status().Update(ctx, early); err != nil {
				t.Fatal(err)
			}
			if err := c.Create(ctx, task); err != nil {
				t.Fatal(err)
			}
			stale := readProblem(t, c, key)
			newer := readProblem(t, c, key)
			newer.Status.Phase = factoryv1beta1.ProblemPlanned
			if err := c.Status().Update(ctx, newer); err != nil {
				t.Fatal(err)
			}
			before := git.MainHead(key.Namespace, repo).Hash
			if err := r.lookAtUnits(ctx, stale); !errors.Is(err, errStaleProblem) {
				t.Errorf("a look at a stale Problem = %v, want errStaleProblem", err)
			}
			if at := git.MainHead(key.Namespace, repo).Hash; at != before {
				t.Fatalf("a look at a stale Problem wrote seen/:\n%s", git.MainFiles(key.Namespace, repo)[linterSeenAt].Data)
			}

			// The status of the first of these is dropped, as nobody writes it.
			for range 2 {
				problem = readProblem(t, c, key)
				if err := r.lookAtUnits(ctx, problem); err != nil {
					t.Fatal(err)
				}
				if !slices.ContainsFunc(problem.Status.ContextSeen, func(s factoryv1beta1.ProblemContextSighting) bool { return s.Seen == tc.want }) {
					t.Errorf("status.contextSeen = %+v, want one that is %s", problem.Status.ContextSeen, tc.want)
				}
				if text := string(git.MainFiles(key.Namespace, repo)[linterSeenAt].Data); !strings.Contains(text, "seen: "+tc.want) {
					t.Errorf("seen/ has no %s:\n%s", tc.want, text)
				}
			}
		})
	}
}
