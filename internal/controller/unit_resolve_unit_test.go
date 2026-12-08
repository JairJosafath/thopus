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
	"strings"
	"testing"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// #1992, for the Domains a round picks: a round records them on its Problem
// just before it makes its Units, and a Unit's first reconcile may come
// before the cache holds them. The scaffold happens once, so a Unit not yet
// scaffolded reads its Problem from the API server and sees them.
func TestUnitReadsTheDomainsTheCacheDoesNotHoldYet(t *testing.T) {
	t.Parallel()
	scheme := problemScheme(t)
	stale := newHandProblem("apps", "webshop-core")
	fresh := stale.DeepCopy()
	fresh.Status.Domains = []string{"webshop"}
	unit := newUnit("apps", "orders-api", stale.Name, factoryv1beta1.UnitTypeService)
	session := func(o client.Object) []string { return []string{o.(*factoryv1beta1.Session).Spec.UnitRef.Name} }
	cached := fake.NewClientBuilder().WithScheme(scheme).WithObjects(stale, unit).
		WithStatusSubresource(&factoryv1beta1.Unit{}).
		WithIndex(&factoryv1beta1.Session{}, indexUnit, session).Build()
	apiServer := fake.NewClientBuilder().WithScheme(scheme).WithObjects(fresh, unit).Build()
	r := &UnitReconciler{Client: cached, Scheme: scheme, APIReader: apiServer}

	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(unit)}); err != nil {
		t.Fatal(err)
	}
	var got factoryv1beta1.Unit
	if err := cached.Get(context.Background(), client.ObjectKeyFromObject(unit), &got); err != nil {
		t.Fatal(err)
	}
	cond := condition(got.Status.Conditions, factoryv1beta1.ConditionReferencesResolved)
	if cond == nil || !strings.Contains(cond.Message, "Domain webshop") {
		t.Errorf("ReferencesResolved is %v, want it to wait for Domain webshop: the Problem's Domains the cache "+
			"lacks are missed", cond)
	}
}
