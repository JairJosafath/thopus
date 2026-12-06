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

	meta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// reportBundleCurrent sets BundleCurrent on a Ready Unit naming a Bundle:
// True while the Bundle still names the entries it scaffolded from, False with
// reason BundleChanged listing the sides that differ, or saying the Bundle is
// gone. It changes nothing else: a changed Bundle is reported, never applied
// (docs/plans/done/catalog-bundles.md, decision 6; #1621). A Unit naming its
// sides has no such condition.
func (r *UnitReconciler) reportBundleCurrent(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) {
	scaffolded := status.Bundle
	if unit.Spec.BundleRef == nil || scaffolded == nil {
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionBundleCurrent)
		return
	}
	var bundle factoryv1beta1.Bundle
	found, err := r.lookup(ctx, unit.Namespace, unit.Spec.BundleRef.Name, &bundle)
	if err != nil {
		// Left as it was: the next pass reads it again.
		logf.FromContext(ctx).Error(err, "Could not read the Unit's Bundle", "bundle", unit.Spec.BundleRef.Name)
		return
	}
	if !found {
		r.condition(unit, status, factoryv1beta1.ConditionBundleCurrent, metav1.ConditionFalse,
			factoryv1beta1.ReasonBundleChanged, "Bundle "+unit.Spec.BundleRef.Name+" is gone")
		return
	}
	changes := model.BundleChanges(
		model.Bundle{Name: scaffolded.Name, Framework: scaffolded.Framework, Standard: scaffolded.Standard,
			Compute: scaffolded.Compute, Deployment: scaffolded.Deployment},
		model.Bundle{Name: bundle.Name, Framework: bundle.Spec.FrameworkRef.Name, Standard: refName(bundle.Spec.StandardRef),
			Compute: refName(bundle.Spec.ComputeRef), Deployment: refName(bundle.Spec.DeploymentRef)})
	if len(changes) > 0 {
		r.condition(unit, status, factoryv1beta1.ConditionBundleCurrent, metav1.ConditionFalse,
			factoryv1beta1.ReasonBundleChanged, strings.Join(changes, "; "))
		return
	}
	r.condition(unit, status, factoryv1beta1.ConditionBundleCurrent, metav1.ConditionTrue, factoryv1beta1.ReasonUpToDate, "")
}
