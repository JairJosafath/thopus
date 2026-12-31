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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// #535: a Unit read from a cache that has not seen letGo take
// outsideAccessFinalizer off still shows it, so holdForOutside puts
// nothing on. The record written before the access is given must then
// fail, or the account is given write access while nothing holds the Unit.
func TestAnOutsideAccountIsNotRecordedFromAStaleUnit(t *testing.T) {
	t.Parallel()

	scheme := problemScheme(t)
	unit := &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", "orders-api")}
	controllerutil.AddFinalizer(unit, outsideAccessFinalizer)
	c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&factoryv1beta1.Unit{}).
		WithObjects(unit).Build()
	r := &UnitReconciler{Client: c, Scheme: scheme, APIReader: c}
	ctx := context.Background()

	// The cache's copy, read while the finalizer was on.
	stale := &factoryv1beta1.Unit{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(unit), stale); err != nil {
		t.Fatal(err)
	}
	// letGo, in the reconcile before, took it off.
	current := stale.DeepCopy()
	if err := r.letGo(ctx, current, current.Status.DeepCopy()); err != nil {
		t.Fatal(err)
	}

	if err := r.holdForOutside(ctx, stale); err != nil {
		t.Fatal(err)
	}
	status := stale.Status.DeepCopy()
	setOutsideAccount(&status.OutsideAccounts, factoryv1beta1.UnitOutsideAccount{Agent: "laptop", Account: "outside-dev",
		State: factoryv1beta1.OutsideAccessNotInvited, Message: "Giving the account write access"})
	err := r.recordOutside(ctx, stale, status)
	if !apierrors.IsConflict(err) {
		t.Fatalf("recording the account from a stale Unit returned %v, want a conflict", err)
	}

	var got factoryv1beta1.Unit
	if err := c.Get(ctx, client.ObjectKeyFromObject(unit), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Status.OutsideAccounts) != 0 {
		t.Errorf("the Unit lists %v with no finalizer to hold it", got.Status.OutsideAccounts)
	}

	// From a fresh Unit the finalizer goes on and the record follows.
	if err := r.holdForOutside(ctx, &got); err != nil {
		t.Fatal(err)
	}
	if err := r.recordOutside(ctx, &got, status); err != nil {
		t.Fatal(err)
	}
	if err := c.Get(ctx, client.ObjectKeyFromObject(unit), &got); err != nil {
		t.Fatal(err)
	}
	if !controllerutil.ContainsFinalizer(&got, outsideAccessFinalizer) || len(got.Status.OutsideAccounts) != 1 {
		t.Errorf("finalizers %v, accounts %v: want the finalizer and the one account",
			got.Finalizers, got.Status.OutsideAccounts)
	}
}

// A repository Units share: what another of them gave there stays.
func TestAMovedUnitLeavesWhatAnotherUnitGave(t *testing.T) {
	t.Parallel()
	unit := func(name, repository string, state factoryv1beta1.OutsideAccessState) factoryv1beta1.Unit {
		u := factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", name)}
		u.Spec.GitProviderRef.Name = "forge"
		u.Status.ScaffoldedPlace = &factoryv1beta1.UnitPlace{Repository: repository, Path: name}
		u.Status.OutsideAccounts = []factoryv1beta1.UnitOutsideAccount{{Agent: "laptop", Account: "outside-dev",
			State: state}}
		return u
	}
	moved := unit("orders", "shop", factoryv1beta1.OutsideAccessGiven)
	for _, tt := range []struct {
		name  string
		other factoryv1beta1.Unit
		want  bool
	}{
		{"itself", moved, false},
		{"another there", unit("cart", "shop", factoryv1beta1.OutsideAccessGiven), true},
		{"another there, invited", unit("cart", "shop", factoryv1beta1.OutsideAccessNotInvited), true},
		{"another there, refused", unit("cart", "shop", factoryv1beta1.OutsideAccessRefused), false},
		{"another elsewhere", unit("cart", "cart", factoryv1beta1.OutsideAccessGiven), false},
	} {
		if got := givenByAnother([]factoryv1beta1.Unit{tt.other}, &moved, "shop", "outside-dev"); got != tt.want {
			t.Errorf("%s: givenByAnother() = %v, want %v", tt.name, got, tt.want)
		}
	}
}
