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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// kindCrew is a Crew's kind, as status.created names it.
const kindCrew = "Crew"

// adoptRepository makes the Unit and the Crew spec.adopt asks for, as
// thopus-session adopt proposes them, each once, and says on the Adopted and
// ChecksProposed conditions and in status.adoption what a person has to do
// (docs/design.md, "Adopting from the Problem", #994). It returns when to look
// again. A Problem without spec.adopt has none of it.
func (r *ProblemReconciler) adoptRepository(ctx context.Context, problem *factoryv1beta1.Problem) (ctrl.Result, error) {
	asked := problem.Spec.Adopt
	if asked == nil {
		return ctrl.Result{}, nil
	}
	status := &problem.Status
	if status.Adoption == nil {
		status.Adoption = &factoryv1beta1.ProblemAdoption{}
	}
	status.Adoption.Identity = model.AdoptionIdentity(model.AdoptionInput{Project: problem.Namespace,
		Problem: problem.Name, Unit: asked.Repository}, model.AdoptionFallbackType)
	again := ctrl.Result{RequeueAfter: r.needsInputRecheck()}
	notAdopted := func(reason, message string) {
		r.adoptionCondition(ctx, problem, factoryv1beta1.ConditionAdopted, metav1.ConditionFalse, reason, message)
		status.Adoption.CheckContexts = nil
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionChecksProposed)
	}

	access, accessErr := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, problem.Namespace,
		problem.Spec.GitProviderRef.Name)
	if accessErr == nil {
		status.Adoption.RepositoryURL = access.provider.Repository(asked.Repository).WebURL
	}

	unit, why, err := r.adoptingUnit(ctx, problem)
	if err != nil {
		notAdopted(factoryv1beta1.ReasonFailed, model.Clip(err.Error(), 1000))
		return ctrl.Result{}, err
	}
	if unit == nil {
		notAdopted(why.reason, why.message)
		return again, nil
	}
	if err := r.adoptingCrew(ctx, problem); err != nil {
		return ctrl.Result{}, err
	}
	// The app's settings reach the Crew it made, as a planned app's do.
	if err := r.syncParallel(ctx, problem); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.syncPaused(ctx, problem); err != nil {
		return ctrl.Result{}, err
	}

	if unit.Status.Phase != factoryv1beta1.UnitReady {
		reason, message := adoptionWaits(unit)
		notAdopted(reason, message)
		return again, nil
	}
	r.adoptionCondition(ctx, problem, factoryv1beta1.ConditionAdopted, metav1.ConditionTrue,
		factoryv1beta1.ReasonAdopted, "Unit "+unit.Name+" adopted "+unit.Status.RepositoryURL)
	return r.proposeChecks(ctx, problem, unit, access, accessErr)
}

// notMade says why the operator made no Unit for spec.adopt.
type notMade struct{ reason, message string }

// adoptingUnit returns the Unit that adopts spec.adopt's repository, made now
// or before. It is nil, with why, when another Unit has the name, or when
// the one it made was deleted: a person's delete stays one.
func (r *ProblemReconciler) adoptingUnit(ctx context.Context,
	problem *factoryv1beta1.Problem) (*factoryv1beta1.Unit, notMade, error) {
	name := problem.Spec.Adopt.Repository
	record := factoryv1beta1.ProblemObject{Kind: model.KindUnit, Name: name}
	var unit factoryv1beta1.Unit
	// Live: the cache may lack the one just made, which reads as deleted.
	err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: name}, &unit)
	switch {
	case apierrors.IsNotFound(err) && slices.Contains(problem.Status.Created, record):
		return nil, notMade{factoryv1beta1.ReasonUnitDeleted, fmt.Sprintf("Unit %s was deleted, and the operator "+
			"makes it once: delete this Problem, and make a new one to adopt the repository again", name)}, nil
	case apierrors.IsNotFound(err):
		made := newAdoptingUnit(problem)
		if err := controllerutil.SetControllerReference(problem, made, r.Scheme); err != nil {
			return nil, notMade{}, err
		}
		if err := r.Create(ctx, made); err != nil {
			return nil, notMade{}, fmt.Errorf("making Unit %s, which adopts repository %s: %w", name, name, err)
		}
		logf.FromContext(ctx).Info("Created the Unit that adopts a repository", "unit", name)
		unit = *made
	case err != nil:
		return nil, notMade{}, err
	case !adoptsFor(problem, &unit):
		return nil, notMade{factoryv1beta1.ReasonNameTaken, fmt.Sprintf("Another Unit is named %s already, so this "+
			"Problem makes none: the first one keeps the name and its repository", name)}, nil
	}
	recordCreated(problem, record)
	return &unit, notMade{}, nil
}

// adoptsFor reports whether unit is the one problem's spec.adopt asked for:
// this Problem's, not one of a Problem that had its name before.
func adoptsFor(problem *factoryv1beta1.Problem, unit *factoryv1beta1.Unit) bool {
	owner := metav1.GetControllerOf(unit)
	return askedToAdopt(unit, problem) && unit.Spec.ProblemRef.Name == problem.Name &&
		unit.DeletionTimestamp.IsZero() && (owner == nil || owner.UID == problem.UID)
}

// newAdoptingUnit is the Unit thopus-session adopt proposes for
// problem's spec.adopt: nothing of the catalog, on the Problem's GitProvider.
func newAdoptingUnit(problem *factoryv1beta1.Problem) *factoryv1beta1.Unit {
	asked := problem.Spec.Adopt
	return &factoryv1beta1.Unit{
		ObjectMeta: metav1.ObjectMeta{Namespace: problem.Namespace, Name: asked.Repository,
			Labels: map[string]string{factoryv1beta1.LabelProblem: problem.Name}},
		Spec: factoryv1beta1.UnitSpec{
			ProblemRef:     factoryv1beta1.LocalRef{Name: problem.Name},
			DisplayName:    asked.Repository,
			Type:           model.AdoptionFallbackType,
			GitProviderRef: problem.Spec.GitProviderRef,
			Adopt:          true,
			CheckCommand:   asked.CheckCommand,
			CheckContexts:  slices.Clone(asked.CheckContexts),
		},
	}
}

// adoptingCrew makes the Crew of the Unit that adopts spec.adopt's
// repository, once: the Problem's Agents, and every change held for a person
// whatever the Problem's crewDefaults say, since this is code people wrote. A
// Crew of that name that is there already is left as it is.
func (r *ProblemReconciler) adoptingCrew(ctx context.Context, problem *factoryv1beta1.Problem) error {
	name := problem.Spec.Adopt.Repository
	record := factoryv1beta1.ProblemObject{Kind: kindCrew, Name: name}
	if slices.Contains(problem.Status.Created, record) {
		return nil
	}
	crew := &factoryv1beta1.Crew{
		ObjectMeta: metav1.ObjectMeta{Namespace: problem.Namespace, Name: name,
			Labels: map[string]string{factoryv1beta1.LabelProblem: problem.Name}},
		Spec: factoryv1beta1.CrewSpec{
			UnitRef:        factoryv1beta1.LocalRef{Name: name},
			Implementer:    problem.Spec.Agents.Implementer,
			Reviewer:       problem.Spec.Agents.Reviewer,
			Parallel:       problemParallel(problem),
			ReleaseCadence: problemCadence(problem),
			Approval:       []factoryv1beta1.ApprovalRule{{Require: factoryv1beta1.ApprovalPerson}},
		},
	}
	setCrewDefaults(crew, problem)
	if problem.Spec.Paused {
		markPaused(crew, problem.Spec.PauseRuns)
	}
	err := r.Create(ctx, crew)
	if apierrors.IsAlreadyExists(err) {
		// Made by a reconcile whose status write was lost, or a person's own.
		var there factoryv1beta1.Crew
		if err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(crew), &there); err != nil {
			return client.IgnoreNotFound(err)
		}
		if there.Labels[factoryv1beta1.LabelProblem] == problem.Name {
			recordCreated(problem, record)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("making the Crew of Unit %s: %w", name, err)
	}
	logf.FromContext(ctx).Info("Created the Crew of an adopted repository", "crew", name)
	recordCreated(problem, record)
	return nil
}

// recordCreated adds o to status.created, once.
func recordCreated(problem *factoryv1beta1.Problem, o factoryv1beta1.ProblemObject) {
	if !slices.Contains(problem.Status.Created, o) {
		problem.Status.Created = append(problem.Status.Created, o)
	}
}

// adoptionWaits says why the Unit that adopts isn't Ready: the first of its
// conditions, in the order it goes through them, that is False.
func adoptionWaits(unit *factoryv1beta1.Unit) (reason, message string) {
	for _, kind := range []string{factoryv1beta1.ConditionReferencesResolved, factoryv1beta1.ConditionChoicesValid,
		factoryv1beta1.ConditionRepositoryCreated, factoryv1beta1.ConditionScaffolded} {
		if c := meta.FindStatusCondition(unit.Status.Conditions, kind); c != nil && c.Status == metav1.ConditionFalse {
			return c.Reason, c.Message
		}
	}
	return factoryv1beta1.ReasonAdopting, "Unit " + unit.Name + " has not looked at the repository yet"
}

// proposeChecks says on ChecksProposed, and in status.adoption.checkContexts,
// which checks a person could have main require, while main reports none for one
// the Unit names. Only a repository that was adopted is read. The operator
// never takes its own proposal: which checks guard main is a person's choice.
func (r *ProblemReconciler) proposeChecks(ctx context.Context, problem *factoryv1beta1.Problem,
	unit *factoryv1beta1.Unit, access gitAccess, accessErr error) (ctrl.Result, error) {
	status := &problem.Status
	say := func(s metav1.ConditionStatus, reason, message string, contexts []string) {
		status.Adoption.CheckContexts = contexts
		r.adoptionCondition(ctx, problem, factoryv1beta1.ConditionChecksProposed, s, reason, model.Clip(message, 1000))
	}
	if !adoptsBare(unit) || awaitsFile(unit) {
		status.Adoption.CheckContexts = nil
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionChecksProposed)
		return ctrl.Result{}, nil
	}
	if adoptedChecks(unit) {
		// The Unit's Protected condition moving wakes the Problem.
		say(metav1.ConditionFalse, factoryv1beta1.ReasonChecksFound, "main requires the checks the Unit names", nil)
		return ctrl.Result{}, nil
	}
	again := ctrl.Result{RequeueAfter: r.needsInputRecheck()}
	contexts, message, err := readProposedChecks(ctx, unit, access, accessErr)
	switch {
	case err != nil:
		// The last proposal stays: a Git host that fails says nothing of it.
		logf.FromContext(ctx).Info("Could not read the checks to propose", "unit", unit.Name, "error", err.Error())
	case len(contexts) > 0:
		say(metav1.ConditionTrue, factoryv1beta1.ReasonChecksProposed, message, contexts)
	default:
		say(metav1.ConditionFalse, factoryv1beta1.ReasonNoChecksToPropose, message, nil)
	}
	return again, nil
}

// readProposedChecks reads the workflows on main and the checks its head
// reports, and returns model.ProposeChecks of them.
func readProposedChecks(ctx context.Context, unit *factoryv1beta1.Unit, access gitAccess,
	accessErr error) ([]string, string, error) {
	if accessErr != nil {
		return nil, "", accessErr
	}
	gitCtx, cancel := context.WithTimeout(ctx, defaultGitTimeout)
	defer cancel()
	repo := access.provider.Repository(unit.Repository())
	files := scaffold.Tree{}
	var reported ports.CheckStatus
	if reads := model.CheckReads(access.ci); len(reads) > 0 {
		var err error
		if files, _, err = access.provider.ReadFiles(gitCtx, repo, ports.DefaultBranch, reads); err != nil {
			return nil, "", err
		}
		if reported, err = access.provider.CombinedStatus(gitCtx, repo, ports.DefaultBranch); err != nil {
			return nil, "", err
		}
	}
	text := make(map[string]string, len(files))
	for path, file := range files {
		text[path] = string(file.Data)
	}
	contexts, message := model.ProposeChecks(access.ci, text, reported.Contexts)
	return contexts, message, nil
}

// adoptionCondition sets one of spec.adopt's conditions, and logs when its
// reason changes.
func (r *ProblemReconciler) adoptionCondition(ctx context.Context, problem *factoryv1beta1.Problem, kind string,
	s metav1.ConditionStatus, reason, message string) {
	if cur := meta.FindStatusCondition(problem.Status.Conditions, kind); cur == nil || cur.Reason != reason {
		logf.FromContext(ctx).Info("Set a condition", "condition", kind, "reason", reason, "message", message)
	}
	setCondition(&problem.Status.Conditions, problem.Generation, kind, s, reason, message)
}
