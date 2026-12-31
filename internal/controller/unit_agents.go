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
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The end of the access a Unit's own agents have on its Git host
// (docs/plans/done/nothing-left-behind.md). A Task gives it in the Unit's
// repository (ensureAgentGit), after it put unitAgentsFinalizer on the Unit;
// the Unit's reconciler takes it away when the Unit is deleted, and in the
// repository a moved Unit leaves. All of the Unit's Agents work as the one
// account, so an Agent that goes takes nothing with it. It never strands a
// deletion, by deleteBot's rule.

// unitAgentsFinalizer holds a Unit whose agents were given access to its
// repository, until that access has ended.
const unitAgentsFinalizer = "factory.thopus.io/unit-agents"

// Reasons of the Events about the access of a Unit's agents.
const (
	eventAgentAccessNotEnded = "AgentAccessNotEnded"
	eventAgentAccessLeft     = "AgentAccessLeft"
)

// errNoAgentPlace says why the agents of a Unit get no access now: the Unit is
// being deleted, or on its way to another repository.
type errNoAgentPlace struct{ why string }

func (e errNoAgentPlace) Error() string { return e.why }

// agentPlace returns unit as the API server has it now, or an errNoAgentPlace
// when its agents may have no access in repo.
func agentPlace(ctx context.Context, live client.Reader, unit *factoryv1beta1.Unit,
	repo ports.Repository) (*factoryv1beta1.Unit, error) {
	var now factoryv1beta1.Unit
	err := live.Get(ctx, client.ObjectKeyFromObject(unit), &now)
	switch {
	case apierrors.IsNotFound(err), err == nil && (now.UID != unit.UID || !now.DeletionTimestamp.IsZero()):
		return nil, errNoAgentPlace{fmt.Sprintf("Unit %s is being deleted, so its agents get no access", unit.Name)}
	case err != nil:
		return nil, err
	case now.Moving() || madeIn(&now) != repo.Name:
		return nil, errNoAgentPlace{fmt.Sprintf("Unit %s moves to %s, where its agents get access next", unit.Name,
			now.PlaceString())}
	}
	return &now, nil
}

// holdForAgents puts unitAgentsFinalizer on the Unit before its agents get
// access to repo, so its deletion waits for releaseAgents.
func (r *TaskReconciler) holdForAgents(ctx context.Context, unit *factoryv1beta1.Unit, repo ports.Repository) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		now, err := agentPlace(ctx, r.APIReader, unit, repo)
		if err != nil {
			return err
		}
		return hold(ctx, r.Client, now, unitAgentsFinalizer)
	})
}

// giveAgentAccess gives user access to repo. A Unit that was deleted or moved
// meanwhile may have had its agents' access ended before this gave it, so it
// is taken away again.
func (r *TaskReconciler) giveAgentAccess(ctx context.Context, unit *factoryv1beta1.Unit, provider ports.AgentAccess,
	repo ports.Repository, user string) (ports.Credentials, error) {
	creds, err := provider.EnsureAgentAccess(ctx, repo, user)
	if err != nil {
		return ports.Credentials{}, err
	}
	if _, err := agentPlace(ctx, r.APIReader, unit, repo); err != nil {
		return ports.Credentials{}, errors.Join(err, provider.RemoveAgentAccess(ctx, repo, user))
	}
	return creds, nil
}

// hold puts finalizer on the Unit. The patch is locked, as it writes the whole
// list of finalizers.
func hold(ctx context.Context, c client.Client, unit *factoryv1beta1.Unit, finalizer string) error {
	if controllerutil.ContainsFinalizer(unit, finalizer) {
		return nil
	}
	held := unit.DeepCopy()
	controllerutil.AddFinalizer(held, finalizer)
	if err := c.Patch(ctx, held, client.MergeFromWithOptions(unit, client.MergeFromWithOptimisticLock{})); err != nil {
		return err
	}
	unit.Finalizers, unit.ResourceVersion = held.Finalizers, held.ResourceVersion
	return nil
}

// holdAgentsFromBefore puts unitAgentsFinalizer on a Unit whose agents got
// their access from a release that put none on: its Secret is there. It looks
// once for each Unit, as a Task puts the finalizer on from now on.
func (r *UnitReconciler) holdAgentsFromBefore(ctx context.Context, unit *factoryv1beta1.Unit) error {
	if _, looked := r.agentsHeld.Load(unit.UID); looked {
		return nil
	}
	if !controllerutil.ContainsFinalizer(unit, unitAgentsFinalizer) {
		var secret corev1.Secret
		err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: unit.Namespace, Name: agentGitSecret(unit.Name)}, &secret)
		if client.IgnoreNotFound(err) != nil {
			return err
		}
		if err == nil {
			if err := hold(ctx, r.Client, unit, unitAgentsFinalizer); err != nil {
				return err
			}
		}
	}
	r.agentsHeld.Store(unit.UID, true)
	return nil
}

// release ends what a deleted Unit gave on its Git host, then lets it go.
func (r *UnitReconciler) release(ctx context.Context, unit *factoryv1beta1.Unit) (ctrl.Result, error) {
	outside, outsideErr := r.releaseOutsideAccess(ctx, unit)
	agents, agentsErr := r.releaseAgents(ctx, unit)
	if err := errors.Join(outsideErr, agentsErr); err != nil {
		return ctrl.Result{}, err
	}
	return sooner(outside, agents), nil
}

// releaseAgents ends the access of a deleted Unit's agents, then takes
// unitAgentsFinalizer off. The repository stays. With its GitProvider gone
// there is no host to ask, and the access is left at once. A host that fails is
// asked again every 30 seconds until the namespace is terminating or
// OutsideAccessTimeout has passed since the deletion; then it is left too. An
// AgentAccessLeft Event says what is left.
func (r *UnitReconciler) releaseAgents(ctx context.Context, unit *factoryv1beta1.Unit) (ctrl.Result, error) {
	if !controllerutil.ContainsFinalizer(unit, unitAgentsFinalizer) {
		return ctrl.Result{}, nil
	}
	log := logf.FromContext(ctx)
	// Where they have it: a move's new place is not that yet.
	repository := cmp.Or(madeIn(unit), unit.Repository())
	var gp factoryv1beta1.GitProvider
	err := r.Get(ctx, client.ObjectKey{Namespace: unit.Namespace, Name: unit.Spec.GitProviderRef.Name}, &gp)
	if err != nil && !apierrors.IsNotFound(err) {
		return ctrl.Result{}, err
	}
	user, why := model.AgentUsername(unit.Namespace, unit.Name), ""
	if err != nil {
		why = fmt.Sprintf("GitProvider %s is gone, so no host could be asked", unit.Spec.GitProviderRef.Name)
	} else {
		var ended string
		ended, err = r.endAgentAccess(ctx, unit, repository)
		user = cmp.Or(ended, user)
		if refused, ok := errors.AsType[*ports.AgentAccessUnavailable](err); ok {
			// Not an account the operator made: nobody is told to delete it.
			log.Info("Left an account that isn't the operator's on the Git host", "user", user, "reason", refused.Message)
			r.outsideEvent(unit, corev1.EventTypeWarning, eventAgentAccessLeft, "LeaveAccess",
				fmt.Sprintf("Left account %s on the Git host as it is: %s.", user, refused.Message))
		} else if err != nil {
			gaveUp := r.giveUpOnOutside(ctx, unit)
			if gaveUp == "" {
				deadline := unit.DeletionTimestamp.Add(r.outsideAccessTimeout())
				log.Info("Could not end the access of a deleted Unit's agents; trying again", "user", user,
					"error", err.Error(), "until", deadline.UTC().Format(time.RFC3339))
				r.outsideEvent(unit, corev1.EventTypeWarning, eventAgentAccessNotEnded, "EndAccess", fmt.Sprintf(
					"Could not end the access of the agents' account %s to %s: %v. Trying again until %s, then it is "+
						"left there.", user, repository, err, deadline.UTC().Format(time.RFC3339)))
				return ctrl.Result{RequeueAfter: min(outsideAccessRetry, max(time.Until(deadline), time.Second))}, nil
			}
			why = fmt.Sprintf("ending it failed (%v), and %s", err, gaveUp)
		}
	}
	if why != "" {
		log.Info("Left the access of a deleted Unit's agents on the Git host", "user", user, "reason", why)
		r.outsideEvent(unit, corev1.EventTypeWarning, eventAgentAccessLeft, "LeaveAccess", fmt.Sprintf(
			"Left the access of the agents' account %s to %s: %s. Delete the account, or its access tokens, on the Git "+
				"host by hand.", user, repository, why))
	}
	orig := unit.DeepCopy()
	controllerutil.RemoveFinalizer(unit, unitAgentsFinalizer)
	return ctrl.Result{}, client.IgnoreNotFound(r.Patch(ctx, unit,
		client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{})))
}

// leaveOldAgents ends the access of a moved Unit's agents in the repository it
// leaves, before its status names the new one, where the next run gives them
// theirs. While the host fails, the move waits.
func (r *UnitReconciler) leaveOldAgents(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) error {
	old := status.ScaffoldedPlace
	if old == nil || old.Repository == "" || old.Repository == unit.Repository() ||
		!controllerutil.ContainsFinalizer(unit, unitAgentsFinalizer) {
		return nil
	}
	user, err := r.endAgentAccess(ctx, unit, old.Repository)
	if _, ok := errors.AsType[*ports.AgentAccessUnavailable](err); ok {
		return nil // Not an account the operator made, so it gave it nothing.
	}
	if err != nil {
		return fmt.Errorf("ending the access of the agents' account %s to %s: %w", user, old.Repository, err)
	}
	return nil
}

// endAgentAccess ends the access of the Unit's agents to repository, and
// returns the account they have there, "" for none. A repository that is gone
// took the access with it on a host whose agents have no account of their own.
func (r *UnitReconciler) endAgentAccess(ctx context.Context, unit *factoryv1beta1.Unit,
	repository string) (string, error) {
	git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, unit.Namespace, unit.Spec.GitProviderRef.Name)
	if err != nil {
		return "", err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.scaffoldTimeout())
	defer cancel()
	repo := git.provider.Repository(repository)
	_, accounts := agentAccounts(git.provider)
	user, err := findAgentAccount(gitCtx, git.provider, repo, unit.Namespace, unit.Name)
	if err != nil || user == "" {
		return "", err
	}
	log := logf.FromContext(ctx).WithValues("user", user, "repository", repository)
	other, err := r.sharesAgentAccount(ctx, unit, repository, accounts)
	if err != nil {
		return user, err
	}
	if other != "" {
		log.Info("Kept the access of a Unit's agents, which another has too", "other", other)
		return user, nil
	}
	if err := git.provider.RemoveAgentAccess(gitCtx, repo, user); err != nil {
		if !accounts {
			if _, gone := git.provider.RepositoryDescription(gitCtx, repo); errors.Is(gone, ports.ErrRepositoryNotFound) {
				log.Info("The repository of a Unit's agents is gone, and their access with it")
				return user, nil
			}
		}
		return user, err
	}
	log.Info("Ended the access of a Unit's agents")
	return user, nil
}

// sharesAgentAccount names who else works in repository as the account of the
// Unit's agents, "" for nobody: the planner of the Problem whose repository has
// the Unit's name, or, on a host whose agents have no account that is theirs
// alone, a Unit of another project whose agents have the same name.
func (r *UnitReconciler) sharesAgentAccount(ctx context.Context, unit *factoryv1beta1.Unit, repository string,
	accounts bool) (string, error) {
	var problems factoryv1beta1.ProblemList
	if err := r.List(ctx, &problems, client.InNamespace(unit.Namespace)); err != nil {
		return "", err
	}
	for _, p := range problems.Items {
		if p.DeletionTimestamp.IsZero() && model.ProblemRepository(p.Name) == unit.Name {
			return "Problem " + p.Name, nil
		}
	}
	if accounts {
		return "", nil
	}
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units); err != nil {
		return "", err
	}
	user := model.AgentUsername(unit.Namespace, unit.Name)
	i := slices.IndexFunc(units.Items, func(u factoryv1beta1.Unit) bool {
		return u.UID != unit.UID && u.DeletionTimestamp.IsZero() && madeIn(&u) == repository &&
			u.Status.RepositoryURL == unit.Status.RepositoryURL && model.AgentUsername(u.Namespace, u.Name) == user
	})
	if i < 0 {
		return "", nil
	}
	return fmt.Sprintf("Unit %s of project %s", units.Items[i].Name, units.Items[i].Namespace), nil
}
