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

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	portsfake "github.com/JairJosafath/thopus/internal/ports/fake"
)

// A Problem that leaves a repository takes nothing of it along: its Units'
// slices and the commit its context was read at are of the old one.
func TestAProblemLeavesARepository(t *testing.T) {
	t.Parallel()
	provider := portsfake.New().For(ports.Config{URL: "https://git.example.com", Owner: "apps"})
	old, own := provider.Repository("problem-shop"), provider.Repository(model.ProblemRepositoryApart("apps", "shop"))
	problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "shop")}
	problem.Status.RepositoryURL, problem.Status.ContextCommit = old.WebURL, "c1"
	unit := func(name, of string) *factoryv1beta1.Unit {
		u := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", name)}
		u.Spec.ProblemRef.Name = of
		u.Status.Context = &factoryv1beta1.UnitContextStatus{Repository: old.Name}
		return u
	}
	c := fake.NewClientBuilder().WithScheme(problemScheme(t)).WithStatusSubresource(&factoryv1beta1.Unit{}).
		WithObjects(unit("cart", "shop"), unit("other", "another")).Build()
	r := &ProblemReconciler{Client: c}

	if err := r.leaveRepository(t.Context(), t.Context(), provider, problem, old); err != nil {
		t.Fatal(err)
	}
	if problem.Status.ContextCommit != "c1" {
		t.Error("a Problem that stays lost its context's commit")
	}
	if err := r.leaveRepository(t.Context(), t.Context(), provider, problem, own); err != nil {
		t.Fatal(err)
	}
	if got := problem.Status.ContextCommit; got != "" {
		t.Errorf("status.contextCommit = %q, a commit of the repository it left", got)
	}
	for name, want := range map[string]bool{"cart": false, "other": true} {
		var got factoryv1beta1.Unit
		if err := c.Get(t.Context(), client.ObjectKey{Namespace: "apps", Name: name}, &got); err != nil {
			t.Fatal(err)
		}
		if (got.Status.Context != nil) != want {
			t.Errorf("Unit %s's slice: %v, want one: %v", name, got.Status.Context, want)
		}
	}
}

// The hook is on the repository a Problem works in, and leaves the one of its
// first name where that isn't it.
func TestTheHookFollowsAProblemsRepository(t *testing.T) {
	t.Parallel()
	first, apart := model.ProblemRepository("shop"), model.ProblemRepositoryApart("apps", "shop")
	for _, tt := range []struct {
		name, url      string
		repos, without []string
	}{
		{"none yet", "", nil, nil},
		{"the first name", "https://git.example.com/apps/" + first, []string{first}, nil},
		{"a name of its own", "https://git.example.com/apps/" + apart, []string{apart}, []string{first}},
	} {
		problem := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", "shop")}
		problem.Spec.Idea, problem.Spec.GitProviderRef.Name = "A shop.", "forge"
		problem.Status.RepositoryURL = tt.url
		gp := &factoryv1beta1.GitProvider{ObjectMeta: objectMeta("apps", "forge")}
		c := fake.NewClientBuilder().WithScheme(problemScheme(t)).WithObjects(problem, gp).Build()
		repos, without, err := (&GitProviderReconciler{Client: c}).hookRepositories(t.Context(), gp)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(repos, tt.repos) || !slices.Equal(without, tt.without) {
			t.Errorf("%s: hookRepositories() = %v, %v; want %v, %v", tt.name, repos, without, tt.repos, tt.without)
		}
	}
}
