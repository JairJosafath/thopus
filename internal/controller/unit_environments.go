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

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// reportTestEnvironments sets TestEnvironments on a Ready Unit whose
// Standard or Framework asks for test environments: True when the project
// has each, False, NotInProject, naming the ones it lacks, whose runs go on
// without them (docs/plans/done/test-environments.md, T2). A Unit asking
// for none has no such condition.
func (r *UnitReconciler) reportTestEnvironments(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) {
	asked, err := askedEnvironments(ctx, r.Client, unit)
	if err != nil {
		logf.FromContext(ctx).Error(err, "Failed to read the test environments the Unit's Standard and Framework ask for")
		return
	}
	if len(asked) == 0 {
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionTestEnvironments)
		return
	}
	var list factoryv1beta1.TestEnvironmentList
	if err := r.List(ctx, &list, client.InNamespace(unit.Namespace)); err != nil {
		logf.FromContext(ctx).Error(err, "Failed to list the project's test environments")
		return
	}
	names := make([]string, 0, len(list.Items))
	for _, e := range list.Items {
		names = append(names, e.Name)
	}
	if skipped := model.EnvironmentsOf(nil, asked, names).Skipped; len(skipped) > 0 {
		setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionTestEnvironments,
			metav1.ConditionFalse, model.EnvNotInProject, model.MissingEnvironmentsMessage(skipped))
		return
	}
	setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionTestEnvironments,
		metav1.ConditionTrue, model.EnvPresent, "")
}

// projectEnvironments are the TestEnvironments of namespace ns, as the
// planner and the triager read them (docs/plans/done/test-environments.md, T13).
func projectEnvironments(ctx context.Context, c client.Client, ns string) ([]model.WorkspaceEnvironment, error) {
	var list factoryv1beta1.TestEnvironmentList
	if err := c.List(ctx, &list, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	out := make([]model.WorkspaceEnvironment, 0, len(list.Items))
	for _, e := range list.Items {
		out = append(out, model.WorkspaceEnvironment{Name: e.Name, Description: e.Spec.Description})
	}
	return out, nil
}

// namespaceUnits are the requests of every Unit in obj's
// namespace: a TestEnvironment made or deleted there changes what their
// Standards' asks find.
func namespaceUnits(c client.Client) func(context.Context, client.Object) []reconcile.Request {
	return func(ctx context.Context, obj client.Object) []reconcile.Request {
		var units factoryv1beta1.UnitList
		if err := c.List(ctx, &units, client.InNamespace(obj.GetNamespace())); err != nil {
			return nil
		}
		reqs := make([]reconcile.Request, 0, len(units.Items))
		for _, ct := range units.Items {
			reqs = append(reqs, requestFor(ct.Namespace, ct.Name))
		}
		return reqs
	}
}
