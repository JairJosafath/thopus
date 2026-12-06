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
	"fmt"

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
)

// RelationshipReconciler makes a Relationship a child of its source element,
// checks both ends exist, and reports whether a Unit to DataStore link was
// applied at scaffold time.
type RelationshipReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=factory.thopus.io,resources=relationships,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=factory.thopus.io,resources=relationships/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=relationships/finalizers,verbs=update

// Reconcile adopts the Relationship and updates its conditions.
func (r *RelationshipReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var rel factoryv1beta1.Relationship
	if err := r.Get(ctx, req.NamespacedName, &rel); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	source, err := r.getElement(ctx, rel.Namespace, rel.Spec.Source)
	if err != nil {
		return ctrl.Result{}, err
	}
	target, err := r.getElement(ctx, rel.Namespace, rel.Spec.Target)
	if err != nil {
		return ctrl.Result{}, err
	}

	var missing []string
	if source == nil {
		missing = append(missing, fmt.Sprintf("%s %s", rel.Spec.Source.Kind, rel.Spec.Source.Name))
	} else if err := adopt(ctx, r.Client, r.Scheme, source, &rel, projectLabels(rel.Namespace)); err != nil {
		return ctrl.Result{}, err
	}
	if target == nil {
		missing = append(missing, fmt.Sprintf("%s %s", rel.Spec.Target.Kind, rel.Spec.Target.Name))
	}

	status := rel.Status.DeepCopy()
	if len(missing) > 0 {
		setCondition(&status.Conditions, rel.Generation, factoryv1beta1.ConditionReferencesResolved,
			metav1.ConditionFalse, factoryv1beta1.ReasonNotFound, notFoundMessage(missing))
	} else {
		setCondition(&status.Conditions, rel.Generation, factoryv1beta1.ConditionReferencesResolved,
			metav1.ConditionTrue, factoryv1beta1.ReasonResolved, "")
	}

	if toModel(rel).ChangesScaffold() {
		unit, _ := source.(*factoryv1beta1.Unit)
		dataStore, _ := target.(*factoryv1beta1.DataStore)
		setApplied(status, &rel, unit, dataStore)
	} else {
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionApplied)
	}

	if equality.Semantic.DeepEqual(&rel.Status, status) {
		return ctrl.Result{}, nil
	}
	orig := rel.DeepCopy()
	rel.Status = *status
	return ctrl.Result{}, r.Status().Patch(ctx, &rel, client.MergeFrom(orig))
}

// setApplied reports whether the source Unit's scaffold included this link.
// dataStore is nil when the target is gone.
func setApplied(status *factoryv1beta1.RelationshipStatus, rel *factoryv1beta1.Relationship,
	unit *factoryv1beta1.Unit, dataStore *factoryv1beta1.DataStore) {
	facts := model.ScaffoldedRelationship{Name: rel.Name, DataStore: rel.Spec.Target.Name}
	if unit != nil {
		facts.UnitReady = unit.Status.Phase == factoryv1beta1.UnitReady
		facts.AppliedNames = unit.Status.AppliedRelationships
		for _, a := range unit.Status.AppliedConnectors {
			facts.AppliedRecords = append(facts.AppliedRecords,
				model.AppliedRelationship{Name: a.Relationship, DataStore: a.DataStore, Connector: a.Connector})
		}
	}
	if dataStore != nil {
		facts.Connector = dataStore.Spec.ConnectorRef.Name
	}
	switch model.RelationshipApplied(facts) {
	case model.AppliedWaiting:
		setCondition(&status.Conditions, rel.Generation, factoryv1beta1.ConditionApplied, metav1.ConditionUnknown,
			factoryv1beta1.ReasonWaiting, "the Connector is applied when the Unit is scaffolded")
	case model.AppliedAtScaffold:
		setCondition(&status.Conditions, rel.Generation, factoryv1beta1.ConditionApplied, metav1.ConditionTrue,
			factoryv1beta1.ReasonAppliedAtScaffold, "the Connector was part of the scaffold")
	case model.AddedAfterScaffold:
		setCondition(&status.Conditions, rel.Generation, factoryv1beta1.ConditionApplied, metav1.ConditionFalse,
			factoryv1beta1.ReasonAddedAfterScaffold,
			fmt.Sprintf("%s was scaffolded before this Relationship existed; scaffolding happens once",
				unit.Name))
	}
}

// getElement returns the story element a ref points to, or nil if it doesn't exist.
func (r *RelationshipReconciler) getElement(ctx context.Context, namespace string, ref factoryv1beta1.ElementRef) (client.Object, error) {
	var obj client.Object
	switch ref.Kind {
	case factoryv1beta1.ElementPerson:
		obj = &factoryv1beta1.Person{}
	case factoryv1beta1.ElementSoftwareSystem:
		obj = &factoryv1beta1.SoftwareSystem{}
	case factoryv1beta1.ElementUnit:
		obj = &factoryv1beta1.Unit{}
	case factoryv1beta1.ElementDataStore:
		obj = &factoryv1beta1.DataStore{}
	default:
		return nil, fmt.Errorf("unknown element kind %q", ref.Kind)
	}
	err := r.Get(ctx, types.NamespacedName{Namespace: namespace, Name: ref.Name}, obj)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return obj, nil
}

// toModel converts a Relationship into the plain value the business rules use.
func toModel(rel factoryv1beta1.Relationship) model.Relationship {
	return modelfacts.Relationship(rel)
}

// SetupWithManager sets up the controller with the Manager. Any element appearing,
// disappearing or (for Units) finishing its scaffold affects the links to it.
func (r *RelationshipReconciler) SetupWithManager(mgr ctrl.Manager) error {
	toRelationships := func(kind factoryv1beta1.ElementKind) handler.EventHandler {
		return handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
			var rels factoryv1beta1.RelationshipList
			if err := mgr.GetClient().List(ctx, &rels, client.InNamespace(obj.GetNamespace()),
				client.MatchingFields{indexElement: elementKey(kind, obj.GetName())}); err != nil {
				return nil
			}
			reqs := make([]reconcile.Request, 0, len(rels.Items))
			for _, rel := range rels.Items {
				reqs = append(reqs, requestFor(rel.Namespace, rel.Name))
			}
			return reqs
		})
	}
	return ctrl.NewControllerManagedBy(mgr).
		For(&factoryv1beta1.Relationship{}).
		Watches(&factoryv1beta1.Person{}, toRelationships(factoryv1beta1.ElementPerson), createOrDelete()).
		Watches(&factoryv1beta1.SoftwareSystem{}, toRelationships(factoryv1beta1.ElementSoftwareSystem), createOrDelete()).
		Watches(&factoryv1beta1.DataStore{}, toRelationships(factoryv1beta1.ElementDataStore), createOrDelete()).
		Watches(&factoryv1beta1.Unit{}, toRelationships(factoryv1beta1.ElementUnit)).
		Named("relationship").
		Complete(r)
}
