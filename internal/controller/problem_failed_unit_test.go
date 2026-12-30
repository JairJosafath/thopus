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
	"testing"

	recordevents "k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// TestIssueFailedEventOnce and TestNeedsYouEventOnce check that what is new gets
// one Event when the first reconcile to see it finds its Problem stale: the
// status that lists it isn't written, so the next one finds it new again, and
// only that one may tell the person (#532's rule).
func TestIssueFailedEventOnce(t *testing.T) {
	t.Parallel()
	oneEvent(t, func(ctx context.Context, r *ProblemReconciler, p *factoryv1beta1.Problem) {
		r.recordFailed(ctx, p, []model.FailedIssue{{Unit: "linter", Number: 1, Title: "Lint rule 1",
			Kind: model.FailedTask, Reason: "Task `linter-1` failed", Tries: 1}}, false)
	})
}

func TestNeedsYouEventOnce(t *testing.T) {
	t.Parallel()
	oneEvent(t, func(ctx context.Context, r *ProblemReconciler, p *factoryv1beta1.Problem) {
		r.listNeedsYou(ctx, p, model.Attention{Waiting: 1, NeedsYou: []model.NeedsYou{{Kind: model.AttentionIssue,
			Name: "linter#1", Question: "Should the Problem try it again?", Recommend: "Try it again."}}})
	})
}

// oneEvent has record find something new in a stale Problem, and then in the
// current one twice, and wants its Event once, with the status that lists it.
func oneEvent(t *testing.T, record func(context.Context, *ProblemReconciler, *factoryv1beta1.Problem)) {
	t.Helper()
	scheme := problemScheme(t)
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "cel-lens")}
	c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(problem).WithObjects(problem).Build()
	recorder := recordevents.NewFakeRecorder(10)
	r := &ProblemReconciler{Client: c, Scheme: scheme, Recorder: recorder}
	read := func() *factoryv1beta1.Problem {
		t.Helper()
		var p factoryv1beta1.Problem
		if err := c.Get(context.Background(), client.ObjectKeyFromObject(problem), &p); err != nil {
			t.Fatal(err)
		}
		return &p
	}
	reconcile := func(p *factoryv1beta1.Problem) {
		t.Helper()
		ctx, orig := withProblemEvents(context.Background()), p.DeepCopy()
		record(ctx, r, p)
		if _, err := r.finishReconcile(ctx, p, orig, ctrl.Result{}, nil); err != nil {
			t.Fatal(err)
		}
	}

	stale, current := read(), read()
	current.Status.Round = 1
	if err := c.Status().Update(context.Background(), current); err != nil {
		t.Fatal(err)
	}
	reconcile(stale)
	if n := len(recorder.Events); n != 0 {
		t.Errorf("%d Events after a refused status write, want none", n)
	}
	reconcile(read())
	reconcile(read())
	if n := len(recorder.Events); n != 1 {
		t.Errorf("%d Events once the status lists it, want one", n)
	}
}
