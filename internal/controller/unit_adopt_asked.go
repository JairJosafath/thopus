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

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// askedToAdopt reports whether problem's spec.adopt asked for the Unit: whoever
// wrote the Problem may have no right on the repository, so until its own
// .thopus.yaml says yes nothing is made, written or handed out there
// (docs/design.md, "Adopting from the Problem", #994).
func askedToAdopt(unit *factoryv1beta1.Unit, problem *factoryv1beta1.Problem) bool {
	return unit.Spec.Adopt && problem.Spec.Adopt != nil && problem.Spec.Adopt.Repository == unit.Name &&
		unit.Path() == ""
}

// awaitsFile reports whether the Unit adopts a repository that hasn't said yes
// yet, which its empty status.repositoryURL says (adoptAsked): no other
// controller reads or writes there, or hands out a credential for it.
func awaitsFile(unit *factoryv1beta1.Unit) bool {
	return unit.Spec.Adopt && unit.Status.RepositoryURL == ""
}

// adoptedIdentity reads the .thopus.yaml on main of a repository to adopt, and
// says in reason and message why it isn't the Unit's: the repository names its
// project and Unit there.
func adoptedIdentity(gitCtx context.Context, unit *factoryv1beta1.Unit, provider ports.GitHost,
	repo ports.Repository) (id scaffold.Identity, reason, message string, err error) {
	onMain, _, err := provider.ReadFiles(gitCtx, repo, ports.DefaultBranch, []string{scaffold.IdentityPath})
	if errors.Is(err, ports.ErrBranchNotFound) {
		// #1908: the commits History found are on another branch; no retry
		// makes main appear.
		return id, factoryv1beta1.ReasonNoDefaultBranch,
			fmt.Sprintf("Repository %s has commits but no %s branch; an adopted repository names its project and "+
				"Unit and carries its Standard's files on %s, so rename its default branch to %s first",
				repo.WebURL, ports.DefaultBranch, ports.DefaultBranch, ports.DefaultBranch), nil
	}
	if err != nil {
		return id, "", "", err
	}
	identity, found := onMain[scaffold.IdentityPath]
	if !found {
		return id, factoryv1beta1.ReasonIdentityMismatch,
			fmt.Sprintf("Repository %s has no %s on %s; an adopted repository names its project and Unit there",
				repo.WebURL, scaffold.IdentityPath, ports.DefaultBranch), nil
	}
	id, err = scaffold.ParseIdentity(identity.Data)
	if err != nil {
		return id, factoryv1beta1.ReasonIdentityMismatch, fmt.Sprintf("Repository %s: %v", repo.WebURL, err), nil
	}
	if id.Project != unit.Namespace || id.Unit != unit.Name {
		return id, factoryv1beta1.ReasonIdentityMismatch,
			fmt.Sprintf("Repository %s: %s names project %q and unit %q, not %s/%s",
				repo.WebURL, scaffold.IdentityPath, id.Project, id.Unit, unit.Namespace, unit.Name), nil
	}
	return id, "", "", nil
}

// adoptIdentified is adopt with what adoptedIdentity said of the repository of
// a Unit written by hand: another identity, or none, fails the Unit.
func (r *UnitReconciler) adoptIdentified(ctx, gitCtx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus, res modelfacts.Resolved, view *factoryv1beta1.Unit, provider ports.GitHost,
	repo ports.Repository, id scaffold.Identity, reason, message string, err error) (ctrl.Result, error) {
	if err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	if reason != "" {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, reason, message)
	}
	return r.adopt(ctx, gitCtx, unit, status, res, view, provider, repo, id)
}

// adoptAsked is scaffold for a Unit its Problem's spec.adopt asked for: it
// adopts the repository once its .thopus.yaml says yes. Until then it only looks
// for that one file, each ChecksRecheck: it makes no repository and leaves
// status.repositoryURL empty (awaitsFile). Whoever wrote the Problem may not be
// allowed to see the repository, so the condition is the same for one that is
// missing, empty or another project's; the operator's log has which it is.
func (r *UnitReconciler) adoptAsked(ctx context.Context, unit *factoryv1beta1.Unit, res modelfacts.Resolved,
	status *factoryv1beta1.UnitStatus) (ctrl.Result, error) {
	// As scaffold does: the cache can lag behind the write that made it Ready.
	var live factoryv1beta1.Unit
	if err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(unit), &live); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if live.Status.Phase == factoryv1beta1.UnitReady {
		return ctrl.Result{RequeueAfter: hostRecheck(ctx, r.checksRecheck())}, nil
	}
	view := withBundle(unit, res.Bundle)
	// It sits at its repository's root, so it waits for no other Unit.
	reason, message, _, err := r.placeConflict(ctx, unit, view)
	if err != nil {
		return ctrl.Result{}, err
	}
	if reason != "" {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, reason, message)
	}
	provider, err := r.Git.Provider(modelfacts.Config(res.Provider, res.Credentials))
	if err != nil {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionRepositoryCreated, factoryv1beta1.ReasonFailed,
			fmt.Sprintf("GitProvider %s: %v", res.Provider.Name, err))
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.scaffoldTimeout())
	defer cancel()
	repo := provider.Repository(unit.Repository())
	id, why, err := saysYes(gitCtx, unit, provider, repo)
	if err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	if why != "" {
		logf.FromContext(ctx).V(1).Info("Waiting for the repository's identity file", "why", why)
		status.Phase = factoryv1beta1.UnitPending
		status.RepositoryURL = ""
		apimeta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionRepositoryCreated)
		r.condition(unit, status, factoryv1beta1.ConditionScaffolded, metav1.ConditionFalse,
			factoryv1beta1.ReasonWaitingForFile, fmt.Sprintf("Waiting for %s on %s of %s, naming project %s and unit "+
				"%s. The repository may also be missing or empty, have no %s branch, or have a file that names "+
				"others. Nothing touches it until then", scaffold.IdentityPath, ports.DefaultBranch, repo.WebURL,
				unit.Namespace, unit.Name, ports.DefaultBranch))
		// Not hostRecheck: no hook is on the repository yet to say it changed.
		return ctrl.Result{RequeueAfter: r.checksRecheck()}, r.writeStatus(ctx, unit, status)
	}
	status.RepositoryURL = repo.WebURL
	r.condition(unit, status, factoryv1beta1.ConditionRepositoryCreated, metav1.ConditionTrue,
		factoryv1beta1.ReasonCreated, "Repository "+repo.WebURL)
	return r.adopt(ctx, gitCtx, unit, status, res, view, provider, repo, id)
}

// saysYes reads the .thopus.yaml with which repo's people let the Unit's project
// work there, and returns why it doesn't, or "" once it does.
func saysYes(gitCtx context.Context, unit *factoryv1beta1.Unit, provider ports.GitHost,
	repo ports.Repository) (id scaffold.Identity, why string, err error) {
	// Only History tells a repository that isn't there from another error.
	commits, err := provider.History(gitCtx, repo, 1)
	switch {
	case errors.Is(err, ports.ErrRepositoryNotFound):
		return id, err.Error(), nil
	case err != nil:
		return id, "", err
	case len(commits) == 0:
		return id, "The repository has no commits", nil
	}
	id, _, why, err = adoptedIdentity(gitCtx, unit, provider, repo)
	return id, why, err
}
