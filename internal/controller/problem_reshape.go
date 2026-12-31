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
	"errors"
	"fmt"
	"path"
	"slices"

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// Reshaping a Problem (docs/plans/done/ontology.md, step 5; docs/plans/done/reshape.md):
// the Problem records the reshapes a round proposes, waiting ones under
// Needs you. For one that goes ahead it changes Unit objects only: a split's
// new Unit and a merge's kept Unit name where their code comes from, a
// moved Unit gets its new place. Agents move the code through the round's
// issues; once they are closed, the Problem deletes a merge's Unit and
// clears the others' reshape. The operator writes no code.

// modelReshapes are the Problem's reshapes as the model reads them.
func modelReshapes(status *factoryv1beta1.ProblemStatus) []model.ReshapeRecord {
	out := make([]model.ReshapeRecord, 0, len(status.Reshapes))
	for _, r := range status.Reshapes {
		rec := model.ReshapeRecord{Reshape: model.Reshape{Kind: r.Kind, Unit: r.Unit, Into: r.Into, Why: r.Why},
			Round: int(r.Round), Phase: r.Phase}
		if r.To != nil {
			rec.To = &model.PlanPlace{Repository: r.To.Repository, Path: r.To.Path}
		}
		for _, n := range r.Issues {
			rec.Issues = append(rec.Issues, int(n))
		}
		if r.Since != nil {
			rec.Since = r.Since.Time
		}
		out = append(out, rec)
	}
	return out
}

// statusReshapes are the model's reshapes as the Problem's status keeps them.
func statusReshapes(records []model.ReshapeRecord) []factoryv1beta1.ProblemReshape {
	if len(records) == 0 {
		return nil
	}
	out := make([]factoryv1beta1.ProblemReshape, 0, len(records))
	for _, rec := range records {
		r := factoryv1beta1.ProblemReshape{Kind: rec.Kind, Unit: rec.Unit, Into: rec.Into,
			Why: model.Clip(rec.Why, 1000), Round: int32(rec.Round), Phase: rec.Phase}
		if rec.To != nil {
			r.To = &factoryv1beta1.UnitPlace{Repository: rec.To.Repository, Path: rec.To.Path}
		}
		for _, n := range rec.Issues[:min(len(rec.Issues), model.MaxPlanIssues)] {
			r.Issues = append(r.Issues, int32(n))
		}
		if !rec.Since.IsZero() {
			r.Since = &metav1.Time{Time: rec.Since}
		}
		out = append(out, r)
	}
	return out
}

// recordReshapes writes the reshapes the round's plan proposes into the
// Problem's status before the round changes any Unit, so a restart finds
// what it carries out.
func (r *ProblemReconciler) recordReshapes(ctx context.Context, run *roundApply, plan model.Plan,
	current model.CurrentModel) error {
	status := &run.problem.Status
	next := statusReshapes(model.NextReshapes(modelReshapes(status), plan, current, r.now()))
	if equality.Semantic.DeepEqual(next, status.Reshapes) {
		return nil
	}
	for _, rec := range next {
		if rec.Round == status.Round && !slices.ContainsFunc(status.Reshapes, func(x factoryv1beta1.ProblemReshape) bool {
			return x.Round == rec.Round && x.Kind == rec.Kind && x.Unit == rec.Unit && x.Phase == rec.Phase
		}) {
			logf.FromContext(ctx).Info("Recorded a reshape", "kind", rec.Kind, "unit", rec.Unit, "into", rec.Into,
				"phase", rec.Phase, "round", rec.Round)
		}
	}
	status.Reshapes = next
	if err := r.patchStatusLocked(ctx, run.problem, run.orig); err != nil {
		return err
	}
	*run.orig = *run.problem.DeepCopy()
	return nil
}

// applyReshapes names on each Unit a going reshape changes where its code
// comes from, and gives a moved Unit its new place. A Unit that already
// names this round's reshape is left alone, so a restart never reads the
// moved place as the old one. A split's new Unit the cache doesn't show
// yet is changed at a later reconcile, before its Crew files anything.
func (r *ProblemReconciler) applyReshapes(ctx context.Context, run *roundApply, goes []model.Reshape,
	before []model.PlanObject) error {
	round := int(run.problem.Status.Round)
	for name, want := range model.ReshapeTargets(goes, before, round) {
		var unit factoryv1beta1.Unit
		err := r.Get(ctx, client.ObjectKey{Namespace: run.problem.Namespace, Name: name}, &unit)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		if unit.Spec.Reshape != nil && int(unit.Spec.Reshape.Round) == round {
			continue
		}
		var source factoryv1beta1.Unit
		if err := r.Get(ctx, client.ObjectKey{Namespace: unit.Namespace, Name: want.From.Unit}, &source); err != nil {
			return fmt.Errorf("reading Unit %s, where Unit %s's code comes from: %w", want.From.Unit, name, err)
		}
		if want.Kind == model.ReshapeMerge {
			// Before the Unit names the reshape, which is what a restart goes by.
			if err := r.mergeRules(ctx, run.problem, want.From.Unit, name); err != nil {
				return err
			}
		}
		orig := unit.DeepCopy()
		unit.Spec.Reshape = &factoryv1beta1.UnitReshape{Round: int32(round), Kind: want.Kind,
			From: factoryv1beta1.UnitReshapeSource{Unit: want.From.Unit, Repository: want.From.Place.Repository,
				Path: want.From.Place.Path, RepositoryURL: source.Status.RepositoryURL}}
		if want.Kind == model.ReshapeMove {
			i := slices.IndexFunc(goes, func(g model.Reshape) bool { return g.Kind == model.ReshapeMove && g.Unit == name })
			to := goes[i].To
			unit.Spec.Place = &factoryv1beta1.UnitPlace{Repository: to.Repository, Path: to.Path}
		}
		if err := r.Patch(ctx, &unit, client.MergeFrom(orig)); err != nil {
			return fmt.Errorf("reshaping Unit %s: %w", name, err)
		}
		logf.FromContext(ctx).Info("Reshaped a Unit", "unit", name, "kind", want.Kind, "from", want.From.Unit,
			"place", fmt.Sprintf("%s/%s", unit.Repository(), unit.Path()), "round", round)
	}
	return nil
}

// finishReshapes ends the reshapes whose issues are all closed: a merge's
// Unit is deleted, the reshape cleared from the Units that name it, and it
// is Done. An issue the Git host can't read keeps it carried out, and the
// next reconcile reads it again.
func (r *ProblemReconciler) finishReshapes(ctx context.Context, problem *factoryv1beta1.Problem) error {
	status := &problem.Status
	if !slices.ContainsFunc(status.Reshapes, func(x factoryv1beta1.ProblemReshape) bool {
		return x.Phase == model.ReshapeCarrying && (x.Round < status.Round || roundOver(status))
	}) {
		return nil
	}
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, problem.Namespace, problem.Spec.GitProviderRef.Name)
	if err != nil {
		return err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	var errs []error
	for i := range status.Reshapes {
		rec := &status.Reshapes[i]
		if rec.Phase != model.ReshapeCarrying || (rec.Round == status.Round && !roundOver(status)) {
			continue
		}
		issues := make([]model.ReshapeIssue, 0, len(rec.Issues))
		for _, n := range rec.Issues {
			issue := model.ReshapeIssue{N: int(n)}
			j := slices.IndexFunc(status.Issues, func(x factoryv1beta1.ProblemIssue) bool {
				return x.Round == rec.Round && x.N == n
			})
			if j >= 0 {
				issue.Filed = true
				filed := status.Issues[j]
				got, err := provider.GetIssue(gitCtx, provider.Repository(path.Base(filed.Repository)), int(filed.Number))
				if err != nil && !errors.Is(err, ports.ErrIssueNotFound) {
					errs = append(errs, err)
					continue
				}
				issue.Closed = err != nil || got.State == stateClosed
			}
			issues = append(issues, issue)
		}
		if len(issues) != len(rec.Issues) || !model.ReshapeFinished(issues) {
			continue
		}
		if err := r.endReshape(ctx, problem, rec); err != nil {
			errs = append(errs, err)
			continue
		}
		rec.Phase, rec.Since = model.ReshapeDone, &metav1.Time{Time: r.now()}
		logf.FromContext(ctx).Info("Reshape done", "kind", rec.Kind, "unit", rec.Unit, "into", rec.Into,
			"round", rec.Round)
	}
	return errors.Join(errs...)
}

// endReshape deletes a merge's Unit, once its Crews' rules hold for the one that
// is kept, and clears the reshape from the Unit that names it.
func (r *ProblemReconciler) endReshape(ctx context.Context, problem *factoryv1beta1.Problem,
	rec *factoryv1beta1.ProblemReshape) error {
	if rec.Kind == model.ReshapeMerge {
		if err := r.mergeRules(ctx, problem, rec.Unit, rec.Into); err != nil {
			return err
		}
	}
	target := rec.Into
	if rec.Kind == model.ReshapeMove {
		target = rec.Unit
	}
	var unit factoryv1beta1.Unit
	err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: target}, &unit)
	switch {
	case err == nil && unit.Spec.Reshape != nil && unit.Spec.Reshape.Round == rec.Round:
		orig := unit.DeepCopy()
		unit.Spec.Reshape = nil
		if err := r.Patch(ctx, &unit, client.MergeFrom(orig)); err != nil {
			return err
		}
	case err != nil && !apierrors.IsNotFound(err):
		return err
	}
	if rec.Kind != model.ReshapeMerge {
		return nil
	}
	away := &factoryv1beta1.Unit{ObjectMeta: metav1.ObjectMeta{Namespace: problem.Namespace, Name: rec.Unit}}
	if err := r.Delete(ctx, away); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	logf.FromContext(ctx).Info("Deleted a merged Unit", "unit", rec.Unit, "into", rec.Into, "round", rec.Round)
	return nil
}

// splitRules are the approval rules that crew inherits when the round makes its Unit by
// a split: those of the Crews of the Unit its code comes from. The Problem's record says
// which Unit that is, as it is written before the new one is made.
func (r *ProblemReconciler) splitRules(ctx context.Context, problem *factoryv1beta1.Problem, crew *factoryv1beta1.Crew) (
	[]factoryv1beta1.InheritedApproval, error) {
	i := slices.IndexFunc(problem.Status.Reshapes, func(s factoryv1beta1.ProblemReshape) bool {
		return s.Kind == model.ReshapeSplit && s.Into == crew.Spec.UnitRef.Name && s.Phase == model.ReshapeCarrying
	})
	if i < 0 {
		return nil, nil
	}
	from, err := r.crewsOfUnit(ctx, crew.Namespace, problem.Status.Reshapes[i].Unit)
	if err != nil {
		return nil, err
	}
	return inheritedApproval(crew, from, problem)
}

// mergeRules has the Crews of the Unit a merge keeps inherit the approval rules of the
// Crews of the Unit that goes away. A Crew that has them already isn't written, so it
// is safe to do again. It is done before any code comes over and once more before the
// Unit is deleted, for rules set in between.
func (r *ProblemReconciler) mergeRules(ctx context.Context, problem *factoryv1beta1.Problem, away, into string) error {
	from, err := r.crewsOfUnit(ctx, problem.Namespace, away)
	if err != nil {
		return err
	}
	kept, err := r.crewsOfUnit(ctx, problem.Namespace, into)
	if err != nil {
		return err
	}
	for i := range kept {
		crew := &kept[i]
		inherited, err := inheritedApproval(crew, from, problem)
		if err != nil {
			return err
		}
		if len(inherited) == len(crew.Spec.InheritedApproval) {
			continue
		}
		orig := crew.DeepCopy()
		crew.Spec.InheritedApproval = inherited
		// The lock: a list that a person takes away meanwhile isn't written back unseen.
		if err := r.Patch(ctx, crew, client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{})); err != nil {
			return fmt.Errorf("giving Crew %s the approval rules of Unit %s: %w", crew.Name, away, err)
		}
		logf.FromContext(ctx).Info("Gave a Crew the approval rules of a merged Unit", "crew", crew.Name, "from", away,
			"lists", len(inherited))
	}
	return nil
}

// crewsOfUnit are the Crews of a Unit.
func (r *ProblemReconciler) crewsOfUnit(ctx context.Context, namespace, unit string) ([]factoryv1beta1.Crew, error) {
	var list factoryv1beta1.CrewList
	err := r.List(ctx, &list, client.InNamespace(namespace), client.MatchingFields{indexUnit: unit})
	return list.Items, err
}
