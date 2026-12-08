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
	"reflect"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	portsfake "github.com/JairJosafath/thopus/internal/ports/fake"
)

// #268: the operator and the thopus binary protect main with one rule. What
// protectRepository puts on main is what modelfacts.Protection returns for
// the same objects, so the two cannot drift.
func TestProtectRepositoryPutsModelfactsRule(t *testing.T) {
	t.Parallel()
	const ns = "apps"
	// Any host the factory knows a CI system of; the rule is built the same
	// way on each (TestHostNeutral keeps this file free of one host's name).
	provider := &factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "forge"),
		Spec: factoryv1beta1.GitProviderSpec{Provider: factoryv1beta1.GitProviderKind("github"), URL: "https://forge.example"}}
	strict := &factoryv1beta1.Standard{ObjectMeta: objectMeta(ns, "strict"),
		Spec: factoryv1beta1.StandardSpec{ProtectedPaths: []string{"AGENTS.md", "ruff.toml", "docs/agents/"}}}
	plain := &factoryv1beta1.Standard{ObjectMeta: objectMeta(ns, "plain")}
	withStandard := func(name string, adopt bool) *factoryv1beta1.Unit {
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.GitProviderRef.Name = provider.Name
		if name != "" {
			unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: name}
		}
		unit.Spec.Adopt = adopt
		return unit
	}

	for _, tc := range []struct {
		name     string
		unit     *factoryv1beta1.Unit
		standard *factoryv1beta1.Standard
	}{
		{"a Standard with protected paths", withStandard(strict.Name, false), strict},
		{"a Standard with none", withStandard(plain.Name, false), plain},
		{"an adopted repository with a Standard", withStandard(strict.Name, true), strict},
		{"no Standard", withStandard("", false), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			objs := []client.Object{provider, strict, plain, tc.unit}
			c := fake.NewClientBuilder().WithScheme(problemScheme(t)).WithObjects(objs...).Build()
			git := portsfake.New()
			repo := git.Repository(tc.unit.Name)

			if err := protectRepository(context.Background(), c, git, repo, tc.unit); err != nil {
				t.Fatal(err)
			}
			want, protect, err := modelfacts.Protection(tc.unit, provider, tc.standard)
			if err != nil {
				t.Fatal(err)
			}
			got, tags := git.BranchRule(repo.Owner, repo.Name)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("the operator put %+v on main, modelfacts.Protection gives %+v", got, want)
			}
			var wantTags []string
			if protect {
				wantTags = []string{model.ReleaseTags}
			}
			if !reflect.DeepEqual(tags, wantTags) {
				t.Errorf("protect = %v, tags protected: %v, want %v", protect, tags, wantTags)
			}
			if protect && len(want.ProtectedPaths) == 0 {
				t.Error("the rule protects no path: the comparison shows nothing")
			}
		})
	}
}
