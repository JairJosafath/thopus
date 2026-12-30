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
	"crypto/rand"
	"slices"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/adapters/github"
	"github.com/JairJosafath/thopus/internal/adapters/gitlab"
	"github.com/JairJosafath/thopus/internal/ports"
)

// #685: which hosts read a project's other repositories with a credential
// of its own, so where the list of them matters: GitHub alone (the chart's
// host has its case in its adapter, TestNoReadAccess685). A Unit in a
// folder of a shared repository gets what one at a root gets, and is told as
// it is that a GitHub provider without an App gives agents no credential.
func TestReadAccessOfEachHost685(t *testing.T) {
	t.Parallel()
	placed := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", "orders")}
	placed.Spec.Place = &factoryv1beta1.UnitPlace{Repository: "shop", Path: "orders"}
	root := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", "web")}
	config := func(kind string) ports.Config {
		return ports.Config{Kind: kind, URL: "https://git.example.com", Owner: "apps",
			Credentials: ports.Credentials{Username: "operator", Token: rand.Text()}}
	}
	for _, tt := range []struct {
		kind         string
		provider     func(ports.Config) (ports.Provider, error)
		reads, mints bool
	}{
		{"gitlab", gitlab.Client{}.Provider, false, true},
		{"github", github.Client{}.Provider, true, false},
	} {
		t.Run(tt.kind, func(t *testing.T) {
			t.Parallel()
			p, err := tt.provider(config(tt.kind))
			if err != nil {
				t.Fatal(err)
			}
			for _, unit := range []*factoryv1beta1.Unit{root, placed} {
				seen := forUnit(p, unit)
				if _, ok := readAccess(seen); ok != tt.reads {
					t.Errorf("Unit %s: readAccess() = %v, want %v", unit.Name, ok, tt.reads)
				}
				if ok, reason, _ := ports.AgentAccessState(seen); ok != tt.mints {
					t.Errorf("Unit %s: AgentAccessState() = %v, %s; want %v", unit.Name, ok, reason, tt.mints)
				}
			}
		})
	}
}

// #685: a project's repositories are those its Units' code is in, each once,
// however many Units share one, and never a Unit's name that is none.
func TestProjectRepositoriesOfSharedUnits685(t *testing.T) {
	t.Parallel()
	unit := func(name, provider, url string, place, scaffolded *factoryv1beta1.UnitPlace) client.Object {
		u := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", name)}
		if url != "" {
			u.Status.Phase = factoryv1beta1.UnitReady
		}
		u.Spec.GitProviderRef.Name = provider
		u.Spec.Place = place
		u.Status.RepositoryURL, u.Status.ScaffoldedPlace = url, scaffolded
		return u
	}
	in := func(repo, path string) *factoryv1beta1.UnitPlace {
		return &factoryv1beta1.UnitPlace{Repository: repo, Path: path}
	}
	const url = "https://git.example.com/apps/x"
	c := fake.NewClientBuilder().WithScheme(problemScheme(t)).WithObjects(
		unit("orders", "forge", url, in("shop", "orders"), in("shop", "orders")),
		unit("cart", "forge", url, in("shop", "cart"), in("shop", "cart")),
		unit("web", "forge", "https://git.example.com/apps/web", nil, nil),
		unit("moving", "forge", url, in("not-made-yet", "moving"), in("old-home", "moving")),
		unit("unmade", "forge", "", in("unmade-repo", "unmade"), nil),
		unit("elsewhere", "other", url, nil, nil),
		// #994: adopting, and its file hasn't said yes.
		func() client.Object {
			u := unit("waiting", "forge", "", nil, nil)
			u.(*factoryv1beta1.Unit).Spec.Adopt = true
			return u
		}(),
	).Build()
	got, err := projectRepositories(context.Background(), c, "apps", "forge")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"old-home", "shop", "web"}; !slices.Equal(got, want) {
		t.Errorf("projectRepositories() = %v, want %v", got, want)
	}
}
