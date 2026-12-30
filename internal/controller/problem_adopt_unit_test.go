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
// repository, and one whose file hasn't said yes gets no hook.
func TestHookRepositoriesLeaveOutAWaitingAdoption994(t *testing.T) {
	t.Parallel()
	unit := func(name string, adopt bool, url string) client.Object {
		u := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", name)}
		u.Spec.GitProviderRef.Name, u.Spec.Adopt, u.Status.RepositoryURL = "forge", adopt, url
		return u
	}
	c := fake.NewClientBuilder().WithScheme(problemScheme(t)).WithObjects(
		unit("scaffolding", false, ""),
		unit("adopted", true, "https://git.example.com/apps/adopted"),
		unit("waiting", true, ""),
	).Build()
	r := &GitProviderReconciler{Client: c}
	got, err := r.hookRepositories(context.Background(),
		&factoryv1beta1.GitProvider{ObjectMeta: objectMeta("apps", "forge")})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"adopted", "scaffolding"}; !slices.Equal(got, want) {
		t.Errorf("hookRepositories() = %v, want %v", got, want)
	}
}
