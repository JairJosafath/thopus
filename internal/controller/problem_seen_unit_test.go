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
	"slices"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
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
		Spec: factoryv1beta1.UnitSpec{GitProviderRef: factoryv1beta1.LocalRef{Name: "git"}}}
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
