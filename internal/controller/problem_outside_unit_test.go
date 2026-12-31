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
	"crypto/rand"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	portsfake "github.com/JairJosafath/thopus/internal/ports/fake"
)

// forgeObjects are GitProvider forge of ns and its credentials.
func forgeObjects(ns string) []client.Object {
	return []client.Object{
		&corev1.Secret{ObjectMeta: objectMeta(ns, "forge-credentials"),
			Data: map[string][]byte{"username": []byte("c4admin"), "token": []byte(rand.Text())}},
		&factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "forge"), Spec: factoryv1beta1.GitProviderSpec{Provider: factoryv1beta1.GitProviderDefault,
			URL: "http://forge.example", Owner: ns, CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "forge-credentials"}}},
	}
}

// #962: an operator that stopped between opening the round's issue and recording
// it finds the issue again, and never offers a Task's work on one that holds an
// earlier Task's comments.
func TestTheRoundsIssueIsFoundAgain962(t *testing.T) {
	t.Parallel()
	const ns = "apps"
	git := portsfake.New()
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta(ns, "shop"), Spec: factoryv1beta1.ProblemSpec{
		Idea: "A shop.", GitProviderRef: factoryv1beta1.LocalRef{Name: "forge"}}}
	problem.Status.Round = 2
	c := fake.NewClientBuilder().WithScheme(problemScheme(t)).WithStatusSubresource(problem).
		WithObjects(append(forgeObjects(ns), problem)...).Build()
	r := &ProblemReconciler{Client: c, APIReader: c, Scheme: c.Scheme(), Git: fakeGitClient{git}}
	open := func(forget bool) int32 {
		t.Helper()
		read := readProblem(t, c, client.ObjectKeyFromObject(problem))
		if forget {
			read.Status.PlanIssue = nil
		}
		host, repo, _, err := r.planningHost(t.Context(), read)
		if err != nil {
			t.Fatal(err)
		}
		task := &factoryv1beta1.Task{}
		if err := r.openPlanIssue(t.Context(), t.Context(), host, repo, read, read.DeepCopy(), task); err != nil {
			t.Fatal(err)
		}
		if got := readProblem(t, c, client.ObjectKeyFromObject(problem)).Status.PlanIssue; got == nil || got.Number != task.Spec.Issue {
			t.Fatalf("#962 status.planIssue = %v, and the Task names %d", got, task.Spec.Issue)
		}
		return task.Spec.Issue
	}
	first := open(false)
	if again := open(true); again != first {
		t.Errorf("#962 opened issue %d beside %d, which nobody wrote on", again, first)
	}
	repo := ports.Repository{Owner: ns, Name: model.ProblemRepository("shop")}
	git.CommentAs(repo.Owner, repo.Name, int(first), "somebody", "hello")
	second := open(false)
	if second == first {
		t.Errorf("#962 offers on issue %d again, which has comments", first)
	}
	if state := git.Issue(repo.Owner, repo.Name, int(first)).State; state != "closed" {
		t.Errorf("#962 the issue that was used is %s, want closed", state)
	}
}

// #962: a stranger's ended marker on the round's issue doesn't keep the operator
// from saying that the run ended.
func TestTheOperatorSaysThatTheRunEnded962(t *testing.T) {
	t.Parallel()
	git := portsfake.New()
	repo := ports.Repository{Owner: "apps", Name: "problem-shop"}
	n := git.AddIssue(repo.Owner, repo.Name, "Plan round 1", "", nil)
	ended, err := model.EndedMarker(model.EndLeft)
	if err != nil {
		t.Fatal(err)
	}
	git.CommentAs(repo.Owner, repo.Name, n, "somebody", ended)
	host := git.For(ports.Config{Owner: "apps", Credentials: ports.Credentials{Username: "c4admin"}})
	for range 2 { // and says it once
		if err := closePlanIssue(t.Context(), host, repo, n, "c4admin"); err != nil {
			t.Fatal(err)
		}
	}
	said := 0
	comments, err := host.ListIssueComments(t.Context(), repo, n)
	if err != nil {
		t.Fatal(err)
	}
	for _, comment := range comments {
		if comment.Author == "c4admin" {
			said++
		}
	}
	if said != 1 || git.Issue(repo.Owner, repo.Name, n).State != "closed" {
		t.Errorf("#962 the operator said %d times that the run ended; want once, and the issue closed", said)
	}
}
