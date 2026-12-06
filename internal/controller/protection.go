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
	"slices"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// adoptsBare reports whether the Unit adopts its repository with no
// Standard: its checks are the repository's own, which the Unit names
// (docs/plans/done/adopt-existing.md, step 2; #95).
func adoptsBare(unit *factoryv1beta1.Unit) bool {
	return unit.Spec.Adopt && unit.Choices().Standard == ""
}

// adoptedChecks reports whether the default branch of a Unit that
// adopts its repository with no Standard is protected by the repository's
// own checks: its Protected condition, which protectAdopted keeps, is True.
func adoptedChecks(unit *factoryv1beta1.Unit) bool {
	return adoptsBare(unit) && apimeta.IsStatusConditionTrue(unit.Status.Conditions,
		factoryv1beta1.ConditionProtected)
}

// unitCIOf is ci, a Git host's CI system, as the Unit uses it: with
// the Unit's own check contexts and the system's fallback workflow
// paths when it adopts its repository with no Standard (model.CI.ForAdopted).
func unitCIOf(ci model.CI, unit *factoryv1beta1.Unit) model.CI {
	if adoptsBare(unit) {
		return ci.ForAdopted(unit.Spec.CheckContexts)
	}
	return ci
}

// unitCI returns the CI system the Unit's repository runs.
func unitCI(ctx context.Context, c client.Reader, unit *factoryv1beta1.Unit) (model.CI, error) {
	var gp factoryv1beta1.GitProvider
	key := client.ObjectKey{Namespace: unit.Namespace, Name: unit.Spec.GitProviderRef.Name}
	if err := c.Get(ctx, key, &gp); err != nil {
		return model.CI{}, fmt.Errorf("GitProvider %s: %w", key.Name, err)
	}
	ci, err := modelfacts.CI(&gp)
	return unitCIOf(ci, unit), err
}

// protectedPaths returns the paths agents may not change in the Unit: the
// platform's for its CI system and its Standard's.
func protectedPaths(ctx context.Context, c client.Reader, unit *factoryv1beta1.Unit) ([]string, error) {
	_, rule, err := protection(ctx, c, unit)
	return rule.ProtectedPaths, err
}

// protection returns the Unit's CI system and the rule its default
// branch is protected with, which modelfacts.Rule builds, as it does for the
// thopus binary (#268). Its ProtectedPaths are the paths agents may not
// change in the Unit.
func protection(ctx context.Context, c client.Reader,
	unit *factoryv1beta1.Unit) (model.CI, ports.BranchRule, error) {
	ci, err := unitCI(ctx, c, unit)
	if err != nil {
		return model.CI{}, ports.BranchRule{}, err
	}
	var standard []string
	if name := unit.Choices().Standard; name != "" {
		var s factoryv1beta1.Standard
		if err := c.Get(ctx, client.ObjectKey{Namespace: unit.Namespace, Name: name}, &s); err != nil {
			return model.CI{}, ports.BranchRule{}, fmt.Errorf("reading Standard %s: %w", name, err)
		}
		standard = s.Spec.ProtectedPaths
	}
	if unit.Path() != "" {
		// #270: each Unit's .thopus.yaml in its folder is the operator's, as
		// the root's is. The repository has one rule, so it names them all.
		var units factoryv1beta1.UnitList
		if err := c.List(ctx, &units, client.InNamespace(unit.Namespace)); err != nil {
			return model.CI{}, ports.BranchRule{}, fmt.Errorf("listing the Units of repository %s: %w",
				unit.Repository(), err)
		}
		standard = slices.Clone(standard)
		for i := range units.Items {
			if u := &units.Items[i]; u.Repository() == unit.Repository() && u.Path() != "" {
				standard = append(standard, scaffold.UnitIdentityPath(u.Path()))
			}
		}
	}
	return ci, modelfacts.Rule(ci, standard), nil
}

// protectRepository makes the Unit's default branch take changes only
// through pull requests that pass its CI system's checks, leave the protected paths alone and
// are merged by the operator, and keeps release tags to the operator. It does
// nothing for a Unit without a Standard, which has no checks to require,
// unless it adopts its repository and main reports the checks it names
// (adoptedChecks). It is safe to repeat, so it also brings older
// repositories up to date.
func protectRepository(ctx context.Context, c client.Reader, provider ports.GitHost,
	repo ports.Repository, unit *factoryv1beta1.Unit) error {
	if !model.Protected(unit.Choices().Standard != "", adoptedChecks(unit)) {
		return nil
	}
	_, rule, err := protection(ctx, c, unit)
	if err != nil {
		return err
	}
	return protectWith(ctx, provider, repo, rule, model.UnitReleaseTags(unit.Path()))
}

// protectWith puts rule on the default branch. Release tags, those matching
// tags, stay the operator's.
func protectWith(ctx context.Context, provider ports.GitHost, repo ports.Repository, rule ports.BranchRule,
	tags string) error {
	if err := provider.ProtectBranch(ctx, repo, ports.DefaultBranch, rule); err != nil {
		return fmt.Errorf("protecting %s: %w", ports.DefaultBranch, err)
	}
	if err := provider.ProtectTags(ctx, repo, tags); err != nil {
		return fmt.Errorf("protecting tags %s: %w", tags, err)
	}
	return nil
}

// protectAdopted keeps the Protected condition of a Unit that adopts
// its repository with no Standard, from contexts, the checks main's head
// reports by context. Once the head reports a check for each of the
// Unit's contexts, it protects main with them and says so; while it
// doesn't, it protects nothing and says what the head reports instead
// (model.AdoptedChecks): a pattern nothing reports would block every merge,
// the people's too. Once main is protected it stays so, and the condition
// with it: the operator never takes a rule away, and a head that has no
// result yet, as after every merge until its run starts, says nothing
// against one. The checks are read again when the Unit's spec changed,
// and the rule put again with what it now names.
func protectAdopted(ctx context.Context, c client.Reader, provider ports.GitHost, repo ports.Repository,
	unit *factoryv1beta1.Unit, status *factoryv1beta1.UnitStatus, contexts map[string]string) error {
	was := apimeta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionProtected)
	if was != nil && was.Status == metav1.ConditionTrue &&
		(was.ObservedGeneration == unit.Generation || len(contexts) == 0) {
		return nil
	}
	_, rule, err := protection(ctx, c, unit)
	if err != nil {
		return err
	}
	ok, message := model.AdoptedChecks(rule.StatusContexts, contexts)
	if !ok {
		if was == nil || was.Status != metav1.ConditionFalse {
			logf.FromContext(ctx).Info("Left an adopted repository's default branch unprotected", "message", message)
		}
		setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionProtected, metav1.ConditionFalse,
			model.ReasonNoMatchingCheck, message)
		return nil
	}
	if err := protectWith(ctx, provider, repo, rule, model.ReleaseTags); err != nil {
		return err
	}
	logf.FromContext(ctx).Info("Protected an adopted repository's default branch", "contexts", rule.StatusContexts,
		"paths", rule.ProtectedPaths)
	setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionProtected, metav1.ConditionTrue,
		model.ReasonProtected, message)
	return nil
}

// unprotected says why the default branch of a Unit that adopts its
// repository with no Standard isn't protected yet, for the Task and the Crew
// that wait for it: its Protected condition's message. Empty for a protected
// one and for any other Unit.
func unprotected(unit *factoryv1beta1.Unit) string {
	if !adoptsBare(unit) || adoptedChecks(unit) {
		return ""
	}
	if cond := apimeta.FindStatusCondition(unit.Status.Conditions, factoryv1beta1.ConditionProtected); cond != nil {
		return cond.Message
	}
	return "the operator hasn't read the checks of its main yet"
}
