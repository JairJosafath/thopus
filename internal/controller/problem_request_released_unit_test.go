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
	"slices"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// A later release whose publishing failed doesn't hide one that went out.
func TestNotePublished(t *testing.T) {
	t.Parallel()
	r := &ProblemReconciler{}
	problem := &factoryv1beta1.Problem{ObjectMeta: metav1.ObjectMeta{Namespace: "ns", Name: "cel-lens"}}
	release := func(tag, state string) *factoryv1beta1.CrewRelease {
		return &factoryv1beta1.CrewRelease{Tag: tag, Publish: &factoryv1beta1.CrewReleasePublish{State: state, URL: "u/" + tag}}
	}
	steps := []struct {
		last *factoryv1beta1.CrewRelease
		want model.Shipped
	}{
		{nil, model.Shipped{}},
		{release("v0.1.0", "Pending"), model.Shipped{}},
		{release("v0.1.0", model.PublishPublished), model.Shipped{Tag: "v0.1.0", URL: "u/v0.1.0"}},
		{release("v0.2.0", "Failed"), model.Shipped{Tag: "v0.1.0", URL: "u/v0.1.0"}},
		{release("v0.2.0", model.PublishPublished), model.Shipped{Tag: "v0.2.0", URL: "u/v0.2.0"}},
	}
	for i, s := range steps {
		if got := r.notePublished(problem, "linter", s.last); got != s.want {
			t.Errorf("step %d: notePublished = %v, want %v", i, got, s.want)
		}
	}
	if got := r.notePublished(problem, "server", nil); got != (model.Shipped{}) {
		t.Errorf("another Unit's = %v, want none", got)
	}
}

// #161: the released comment names the merged pull request of each issue a
// request became, as the Task that merged its work recorded it; an issue no
// Task merged, a failed Task's and another Unit's are not named.
func TestMergedPulls(t *testing.T) {
	t.Parallel()
	problem := &factoryv1beta1.Problem{Status: factoryv1beta1.ProblemStatus{Issues: []factoryv1beta1.ProblemIssue{
		{Repository: "cel-lens/linter", Number: 4, URL: "https://git.test/cel-lens/linter/issues/4"},
		{Repository: "cel-lens/linter", Number: 5, URL: "https://git.test/cel-lens/linter/issues/5"},
		{Repository: "cel-lens/server", Number: 4, URL: "https://git.test/cel-lens/server/issues/4"}}}}
	task := func(unit string, issue int32, phase factoryv1beta1.TaskPhase, pull int32, url string) factoryv1beta1.Task {
		return factoryv1beta1.Task{
			Spec:   factoryv1beta1.TaskSpec{UnitRef: factoryv1beta1.LocalRef{Name: unit}, Issue: issue},
			Status: factoryv1beta1.TaskStatus{Phase: phase, PullRequest: pull, PullRequestURL: url}}
	}
	tasks := []factoryv1beta1.Task{
		task("linter", 4, factoryv1beta1.TaskFailed, 8, "https://git.test/cel-lens/linter/pulls/8"),
		task("linter", 4, factoryv1beta1.TaskMerged, 9, "https://git.test/cel-lens/linter/pulls/9"),
		task("server", 5, factoryv1beta1.TaskMerged, 3, "https://git.test/cel-lens/server/pulls/3"),
	}
	got := mergedPulls(problem, []string{"linter#4", "linter#5", "server#4"}, tasks)
	want := []model.Merged{
		{Issue: "https://git.test/cel-lens/linter/issues/4", Pull: "https://git.test/cel-lens/linter/pulls/9"},
		{Issue: "https://git.test/cel-lens/linter/issues/5"},
		{Issue: "https://git.test/cel-lens/server/issues/4"}}
	if !slices.Equal(got, want) {
		t.Errorf("mergedPulls() =\n%+v\nwant\n%+v", got, want)
	}
}
