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

	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// How a Unit in a cluster calls a function on AWS that it uses
// (docs/plans/done/kubernetes-aws.md). The function's side is its callers, rendered
// into infra/operations.ts by its operations update; the caller's side is the
// configuration its argoCD deploys carry, and the condition
// AWSFunctionsConnected. Both come from other Units' status, so a change to
// one Unit wakes the ones it uses and the ones that use it.

// awsFunctionNames are the functions on AWS among the Units unit uses, for its
// scaffold to write the login for: none for a Unit without a Deployment,
// which runs in no cluster, or for a page, which can hold no login.
func (r *UnitReconciler) awsFunctionNames(ctx context.Context, unit *factoryv1beta1.Unit,
	choices factoryv1beta1.UnitChoices) ([]string, error) {
	if choices.Deployment == "" || !model.SignsCalls(string(unit.Spec.Type)) {
		return nil, nil
	}
	functions, err := r.awsFunctions(ctx, unit)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, f := range functions {
		names = append(names, f.Name)
	}
	return names, nil
}

// awsFunctions are the Units unit uses whose Framework takes signed calls,
// sorted by name, each with where it runs.
func (r *UnitReconciler) awsFunctions(ctx context.Context, unit *factoryv1beta1.Unit) ([]model.AWSFunction, error) {
	names := usedUnits(unit)
	slices.Sort(names)
	var out []model.AWSFunction
	for _, name := range slices.Compact(names) {
		var used factoryv1beta1.Unit
		found, err := r.lookup(ctx, unit.Namespace, name, &used)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		takes := used.Status.SignedCalls
		if !takes {
			if takes, err = r.frameworkTakesSignedCalls(ctx, &used); err != nil {
				return nil, err
			}
		}
		if !takes {
			continue
		}
		f := model.AWSFunction{Name: name, TakesCallers: used.Status.SignedCalls ||
			used.Status.Phase != factoryv1beta1.UnitReady}
		for _, e := range used.Spec.Deploy {
			var dt factoryv1beta1.DeployTarget
			found, err := r.lookup(ctx, unit.Namespace, e.Target, &dt)
			if err != nil {
				return nil, err
			}
			if !found || dt.Spec.CloudFormation == nil {
				continue
			}
			d := model.AWSFunctionDeploy{Tier: string(dt.Spec.Tier), Region: dt.Spec.CloudFormation.Region}
			for _, s := range used.Status.Deploys {
				if s.Target == e.Target {
					d.URL, d.Roles = s.URL, callerRoles(s.CallerRoles)
				}
			}
			f.Deploys = append(f.Deploys, d)
		}
		out = append(out, f)
	}
	return out, nil
}

// frameworkTakesSignedCalls says the Framework unit names, itself or by its
// Bundle, has signedCalls.
func (r *UnitReconciler) frameworkTakesSignedCalls(ctx context.Context, unit *factoryv1beta1.Unit) (bool, error) {
	name := unit.Choices().Framework
	if name == "" && unit.Spec.BundleRef != nil {
		var bundle factoryv1beta1.Bundle
		found, err := r.lookup(ctx, unit.Namespace, unit.Spec.BundleRef.Name, &bundle)
		if err != nil || !found {
			return false, err
		}
		name = bundle.Spec.FrameworkRef.Name
	}
	if name == "" {
		return false, nil
	}
	var framework factoryv1beta1.Framework
	found, err := r.lookup(ctx, unit.Namespace, name, &framework)
	return found && framework.Spec.SignedCalls, err
}

// clusterTargets are the argoCD targets unit ships to, in spec.deploy's order.
func (r *UnitReconciler) clusterTargets(ctx context.Context, unit *factoryv1beta1.Unit) ([]model.ClusterTarget, error) {
	var out []model.ClusterTarget
	for _, e := range unit.Spec.Deploy {
		var dt factoryv1beta1.DeployTarget
		found, err := r.lookup(ctx, unit.Namespace, e.Target, &dt)
		if err != nil {
			return nil, err
		}
		if found && dt.Spec.ArgoCD != nil {
			out = append(out, clusterTarget(&dt))
		}
	}
	return out, nil
}

// clusterTarget is an argoCD DeployTarget as the callers' rules read it.
func clusterTarget(dt *factoryv1beta1.DeployTarget) model.ClusterTarget {
	return model.ClusterTarget{Name: dt.Name, Tier: string(dt.Spec.Tier), Issuer: dt.Spec.ArgoCD.TokenIssuer,
		Namespace: dt.Spec.ArgoCD.Destination.Namespace}
}

// connectAWSFunctions brings both sides of unit's calls up to date: the
// callers its repository lets in, with its operations, and what is known of
// the functions it uses, with its condition. failed says the operations
// update met a Git error.
func (r *UnitReconciler) connectAWSFunctions(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus, live func() bool) (functions model.AWSFunctionsFacts, failed bool, err error) {
	callers, err := r.wantedCallers(ctx, unit, status)
	if err != nil {
		return functions, false, err
	}
	failed = r.updateOperations(ctx, unit, status, callers, live)
	functions, err = r.awsFunctionsFacts(ctx, unit, status)
	if err != nil {
		return functions, failed, err
	}
	r.reportAWSFunctions(unit, status, functions)
	return functions, failed, nil
}

// awsFunctionsFacts are what decides how unit reaches the functions it uses:
// empty for one that runs in no cluster.
func (r *UnitReconciler) awsFunctionsFacts(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) (model.AWSFunctionsFacts, error) {
	facts := model.AWSFunctionsFacts{Unit: unit.Name, Type: string(unit.Spec.Type), Login: status.AWSFunctions}
	if unit.Choices().Deployment == "" {
		return facts, nil
	}
	var err error
	if facts.Functions, err = r.awsFunctions(ctx, unit); err != nil {
		return facts, err
	}
	facts.Targets, err = r.clusterTargets(ctx, unit)
	return facts, err
}

// reportAWSFunctions sets AWSFunctionsConnected on a Unit in a cluster that
// uses a function on AWS, and removes it from any other.
func (r *UnitReconciler) reportAWSFunctions(unit *factoryv1beta1.Unit, status *factoryv1beta1.UnitStatus,
	facts model.AWSFunctionsFacts) {
	if len(facts.Functions) == 0 {
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionAWSFunctionsConnected)
		return
	}
	ok, reason, message := model.AWSFunctionsCondition(facts)
	value := metav1.ConditionFalse
	if ok {
		value = metav1.ConditionTrue
	}
	r.condition(unit, status, factoryv1beta1.ConditionAWSFunctionsConnected, value, reason, message)
}

// wantedCallers are the Units in a cluster that may call unit, a function on
// AWS whose stack makes them roles: those that use it, and whose scaffold
// wrote the login for it, at each target whose cluster AWS can trust.
func (r *UnitReconciler) wantedCallers(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) (model.CallerSet, error) {
	if !status.SignedCalls {
		return "", nil
	}
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(unit.Namespace),
		client.MatchingFields{indexUses: unit.Name}); err != nil {
		return "", err
	}
	var callers []model.Caller
	for i := range units.Items {
		u := &units.Items[i]
		if !u.DeletionTimestamp.IsZero() || !slices.Contains(u.Status.AWSFunctions, unit.Name) {
			continue
		}
		targets, err := r.clusterTargets(ctx, u)
		if err != nil {
			return "", err
		}
		callers = append(callers, model.CallersAt(u.Name, targets)...)
	}
	return model.Callers(callers), nil
}

// recordScaffoldedCalls records, before the scaffold in render is pushed,
// which functions its repository has the login for and whether its stack
// makes roles, so an attempt that finds the push done still knows. files are
// render's, in unit's folder.
func (r *UnitReconciler) recordScaffoldedCalls(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus, render modelfacts.Render, framework model.CatalogEntry) error {
	var functions []string
	if hasFile(render.Result.Files, unitFile(unit, model.AWSFunctionsFile)) {
		functions = render.Input.AWSFunctions
	}
	if slices.Equal(functions, status.AWSFunctions) && status.SignedCalls == framework.SignedCalls {
		return nil
	}
	status.AWSFunctions, status.SignedCalls = functions, framework.SignedCalls
	return r.writeStatus(ctx, unit, status)
}

func hasFile(tree scaffold.Tree, path string) bool {
	_, ok := tree[path]
	return ok
}

// unitCallers is a set of callers as status records it, and callerSet back.
func unitCallers(set model.CallerSet) []factoryv1beta1.UnitCaller {
	callers := set.List()
	if len(callers) == 0 {
		return nil
	}
	out := make([]factoryv1beta1.UnitCaller, 0, len(callers))
	for _, c := range callers {
		out = append(out, factoryv1beta1.UnitCaller{ID: c.ID(), Unit: c.Unit,
			Tier: factoryv1beta1.DeployTier(c.Tier), Issuer: c.Issuer, Namespace: c.Namespace,
			ServiceAccount: c.ServiceAccount})
	}
	return out
}

func callerSet(callers []factoryv1beta1.UnitCaller) model.CallerSet {
	out := make([]model.Caller, 0, len(callers))
	for _, c := range callers {
		out = append(out, model.Caller{Unit: c.Unit, Tier: string(c.Tier), Issuer: c.Issuer,
			Namespace: c.Namespace, ServiceAccount: c.ServiceAccount})
	}
	return model.Callers(out)
}

// callerRoles are a deploy's roles as the model reads them, and
// unitCallerRoles back.
func callerRoles(roles []factoryv1beta1.UnitCallerRole) model.CallerRoles {
	byID := map[string]string{}
	for _, role := range roles {
		byID[role.ID] = role.RoleARN
	}
	return model.NewCallerRoles(byID)
}

func unitCallerRoles(roles model.CallerRoles) []factoryv1beta1.UnitCallerRole {
	byID := roles.Map()
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	out := make([]factoryv1beta1.UnitCallerRole, 0, len(ids))
	for _, id := range ids {
		out = append(out, factoryv1beta1.UnitCallerRole{ID: id, RoleARN: byID[id]})
	}
	return out
}

// callNeighbours are the Units whose calls a change to unit touches: the ones
// it uses and the ones among units that use it.
func callNeighbours(unit *factoryv1beta1.Unit, units []factoryv1beta1.Unit) []reconcile.Request {
	var reqs []reconcile.Request
	for _, name := range usedUnits(unit) {
		reqs = append(reqs, requestFor(unit.Namespace, name))
	}
	for i := range units {
		if slices.Contains(usedUnits(&units[i]), unit.Name) {
			reqs = append(reqs, requestFor(units[i].Namespace, units[i].Name))
		}
	}
	return reqs
}

// callNeighbourUnits wakes the Units that call, or are called by, a Unit that
// changed.
func callNeighbourUnits(c client.Client) handler.EventHandler {
	return handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
		unit, ok := obj.(*factoryv1beta1.Unit)
		if !ok {
			return nil
		}
		var users factoryv1beta1.UnitList
		if err := c.List(ctx, &users, client.InNamespace(unit.Namespace),
			client.MatchingFields{indexUses: unit.Name}); err != nil {
			return nil
		}
		return callNeighbours(unit, users.Items)
	})
}

// callsChanged passes a Unit made or deleted, and a change to what the Units
// it calls, or that call it, read of it: whom it uses, where it ships, its
// scaffold's calls, and its address and roles.
func callsChanged() builder.WatchesOption {
	type place struct {
		target, url string
		roles       model.CallerRoles
	}
	places := func(u *factoryv1beta1.Unit) []place {
		out := make([]place, 0, len(u.Status.Deploys))
		for _, d := range u.Status.Deploys {
			out = append(out, place{d.Target, d.URL, callerRoles(d.CallerRoles)})
		}
		return out
	}
	return builder.WithPredicates(predicate.Funcs{
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			was, ok1 := e.ObjectOld.(*factoryv1beta1.Unit)
			is, ok2 := e.ObjectNew.(*factoryv1beta1.Unit)
			return !ok1 || !ok2 || was.DeletionTimestamp.IsZero() != is.DeletionTimestamp.IsZero() ||
				was.Status.Phase != is.Status.Phase || was.Status.SignedCalls != is.Status.SignedCalls ||
				!slices.Equal(was.Status.AWSFunctions, is.Status.AWSFunctions) ||
				!equality.Semantic.DeepEqual(was.Spec.Uses, is.Spec.Uses) ||
				!equality.Semantic.DeepEqual(was.Spec.Deploy, is.Spec.Deploy) ||
				!slices.Equal(places(was), places(is))
		},
	})
}
