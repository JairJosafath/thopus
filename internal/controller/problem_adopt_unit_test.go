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

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// #994: a host whose owner is a user's account is hooked repository by
// repository. One a Problem's spec.adopt asks for is in neither list until its
// file says yes: the operator doesn't even look for an old hook of its own there.
func TestHookRepositoriesLeaveOutAWaitingAdoption994(t *testing.T) {
	t.Parallel()
	unit := func(name, problem string, phase factoryv1beta1.UnitPhase) client.Object {
		u := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", name)}
		u.Spec.GitProviderRef.Name, u.Spec.ProblemRef.Name, u.Spec.Adopt = "forge", problem, true
		u.Status.Phase = phase
		return u
	}
	problem := func(name, repository string) client.Object {
		p := &factoryv1beta1.Problem{ObjectMeta: objectMeta("apps", name)}
		if repository != "" {
			p.Spec.Adopt = &factoryv1beta1.ProblemAdopt{Repository: repository}
		}
		return p
	}
	c := fake.NewClientBuilder().WithScheme(problemScheme(t)).WithObjects(
		problem("asks-adopted", "adopted"), unit("adopted", "asks-adopted", factoryv1beta1.UnitReady),
		problem("asks-waiting", "waiting"), unit("waiting", "asks-waiting", factoryv1beta1.UnitPending),
		problem("by-hand", ""), unit("failed", "by-hand", factoryv1beta1.UnitFailed),
	).Build()
	r := &GitProviderReconciler{Client: c}
	repos, without, err := r.hookRepositories(context.Background(),
		&factoryv1beta1.GitProvider{ObjectMeta: objectMeta("apps", "forge")})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"adopted"}; !slices.Equal(repos, want) {
		t.Errorf("hookRepositories() repos = %v, want %v", repos, want)
	}
	if want := []string{"failed"}; !slices.Equal(without, want) {
		t.Errorf("hookRepositories() without = %v, want %v", without, want)
	}
}
