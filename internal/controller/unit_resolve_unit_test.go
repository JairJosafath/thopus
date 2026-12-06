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

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// #1992: a Relationship created just before its Unit may not be in the
// cache yet when the Unit first resolves. The scaffold happens once, so
// resolve reads Relationships from the API server and sees it.
func TestResolveSeesARelationshipTheCacheDoesNotHoldYet(t *testing.T) {
	scheme := problemScheme(t)
	system := newSystem("apps", "webshop-core")
	unit := newUnit("apps", "orders-api", system.Name, factoryv1beta1.UnitTypeService)
	store := newOrdersDB("apps")
	rel := newRelationship("apps", "orders-api-to-orders-db",
		element(factoryv1beta1.ElementUnit, "orders-api"), element(factoryv1beta1.ElementDataStore, "orders-db"))
	other := newRelationship("apps", "billing-to-orders-db",
		element(factoryv1beta1.ElementUnit, "billing"), element(factoryv1beta1.ElementDataStore, "orders-db"))
	cached := fake.NewClientBuilder().WithScheme(scheme).WithObjects(system, unit, store).
		WithIndex(&factoryv1beta1.Relationship{}, indexSource, func(o client.Object) []string {
			source := o.(*factoryv1beta1.Relationship).Spec.Source
			return []string{elementKey(source.Kind, source.Name)}
		}).Build()
	apiServer := fake.NewClientBuilder().WithScheme(scheme).WithObjects(system, unit, store, rel, other).Build()
	r := &UnitReconciler{Client: cached, Scheme: scheme, APIReader: apiServer}

	res, _, err := r.resolve(context.Background(), unit, system)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Use.Relationships) != 1 || res.Use.Relationships[0].Name != rel.Name {
		t.Fatalf("resolve used %v, want only %s: a Relationship the cache lacks is missed", res.Use.Relationships, rel.Name)
	}
	if len(res.Use.Connectors) != 1 || res.Use.Connectors[0] != "postgres" {
		t.Errorf("connectors are %v, want [postgres]", res.Use.Connectors)
	}
}
