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

	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// SoftwareSystemReconciler rolls up the state of a system's Units. The
// Project reconciler adopts the SoftwareSystem itself.
type SoftwareSystemReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=factory.thopus.io,resources=softwaresystems,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=factory.thopus.io,resources=softwaresystems/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=softwaresystems/finalizers,verbs=update

// Reconcile counts the system's Units, DataStores and active Sessions.
func (r *SoftwareSystemReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var system factoryv1beta1.SoftwareSystem
	if err := r.Get(ctx, req.NamespacedName, &system); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	inSystem := client.MatchingFields{indexSoftwareSystem: system.Name}
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(system.Namespace), inSystem); err != nil {
		return ctrl.Result{}, err
	}
	var dataStores factoryv1beta1.DataStoreList
	if err := r.List(ctx, &dataStores, client.InNamespace(system.Namespace), inSystem); err != nil {
		return ctrl.Result{}, err
	}

	ready, sessions := 0, 0
	for _, c := range units.Items {
		if c.Status.Phase == factoryv1beta1.UnitReady {
			ready++
		}
		sessions += int(c.Status.ActiveSessions)
	}
	status := system.Status.DeepCopy()
	status.Units = int32(len(units.Items))
	status.ReadyUnits = int32(ready)
	status.DataStores = int32(len(dataStores.Items))
	status.ActiveSessions = int32(sessions)
	status.Summary = model.Summary(ready, len(units.Items), sessions)

	if equality.Semantic.DeepEqual(&system.Status, status) {
		return ctrl.Result{}, nil
	}
	orig := system.DeepCopy()
	system.Status = *status
	return ctrl.Result{}, r.Status().Patch(ctx, &system, client.MergeFrom(orig))
}

// SetupWithManager sets up the controller with the Manager.
func (r *SoftwareSystemReconciler) SetupWithManager(mgr ctrl.Manager) error {
	toSystem := handler.EnqueueRequestsFromMapFunc(func(_ context.Context, obj client.Object) []reconcile.Request {
		var name string
		switch o := obj.(type) {
		case *factoryv1beta1.Unit:
			name = o.Spec.SoftwareSystemRef.Name
		case *factoryv1beta1.DataStore:
			name = o.Spec.SoftwareSystemRef.Name
		}
		return []reconcile.Request{requestFor(obj.GetNamespace(), name)}
	})
	return ctrl.NewControllerManagedBy(mgr).
		For(&factoryv1beta1.SoftwareSystem{}).
		Watches(&factoryv1beta1.Unit{}, toSystem).
		Watches(&factoryv1beta1.DataStore{}, toSystem).
		Named("softwaresystem").
		Complete(r)
}
