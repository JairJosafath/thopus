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
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// An outside account's access to a Unit's repository (#308;
// docs/plans/done/external-agents.md, decisions 7 and 13). While a Crew of the
// Unit names an external Agent where it may stand, the Unit's
// reconciler gives the Agent's account write access to the repository, and
// takes it away once no Crew leads to it: the spot names another Agent, the
// Agent is deleted or names another account, or the Crew is deleted. Each
// account is listed in status.outsideAccounts before its access is given and
// dropped after it is taken away, so a stop between the two leaves an
// account to remove, never one the operator takes for somebody else's. The
// Unit holds outsideAccessFinalizer while one it gave is listed, so
// deleting it takes the access away first; it never strands the deletion,
// by deleteBot's rule.

// outsideAccessFinalizer holds a Unit while an outside account it gave
// write access is listed.
const outsideAccessFinalizer = "factory.thopus.io/outside-access"

// defaultOutsideAccessTimeout is how long a deleted Unit tries to take
// an outside account's access away, as a Problem tries to delete its bot.
const defaultOutsideAccessTimeout = 10 * time.Minute

// outsideAccessRetry is how often a deleted Unit tries again.
const outsideAccessRetry = 30 * time.Second

// Reasons of the Events about an outside account's access.
const (
	eventOutsideAccessGiven      = "OutsideAccessGiven"
	eventOutsideAccessRemoved    = "OutsideAccessRemoved"
	eventOutsideAccessNotRemoved = "OutsideAccessNotRemoved"
	eventOutsideAccessLeft       = "OutsideAccessLeft"
	eventOutsideAccessRefused    = "OutsideAccessRefused"
)

func (r *UnitReconciler) outsideAccessTimeout() time.Duration {
	if r.OutsideAccessTimeout > 0 {
		return r.OutsideAccessTimeout
	}
	return defaultOutsideAccessTimeout
}

// wantedOutside are the external Agents the Unit's Crews name where they
// may stand, each with its account, and every external Agent of the
// namespace, which no two may share.
func (r *UnitReconciler) wantedOutside(ctx context.Context,
	unit *factoryv1beta1.Unit) (wanted, all []model.OutsideAccount, err error) {
	var agents factoryv1beta1.AgentList
	if err := r.List(ctx, &agents, client.InNamespace(unit.Namespace)); err != nil {
		return nil, nil, err
	}
	for _, a := range agents.Items {
		if a.Spec.External != nil && a.DeletionTimestamp.IsZero() {
			all = append(all, model.OutsideAccount{Agent: a.Name, Account: a.Spec.External.Account})
		}
	}
	var crews factoryv1beta1.CrewList
	if err := r.List(ctx, &crews, client.InNamespace(unit.Namespace)); err != nil {
		return nil, nil, err
	}
	for i := range crews.Items {
		crew := &crews.Items[i]
		if crew.Spec.UnitRef.Name != unit.Name || !crew.DeletionTimestamp.IsZero() {
			continue
		}
		// A Crew that stops on an Agent where it may not stand gives nothing.
		refused, outside, err := externalRefused(ctx, r.Client, crew.Namespace, crewSpots(&crew.Spec), true)
		if err != nil {
			return nil, nil, err
		}
		if refused != "" {
			continue
		}
		for _, spot := range outside {
			i := slices.IndexFunc(all, func(a model.OutsideAccount) bool { return a.Agent == spot.Agent })
			if i >= 0 && !slices.ContainsFunc(wanted, func(a model.OutsideAccount) bool { return a.Agent == spot.Agent }) {
				wanted = append(wanted, all[i])
			}
		}
	}
	return wanted, all, nil
}

// ours reports whether the operator gave a's access, or is giving it: an
// account it refused was given nothing.
func ours(a factoryv1beta1.UnitOutsideAccount) bool {
	return a.State != factoryv1beta1.OutsideAccessRefused
}

// outsideAccess brings status.outsideAccounts and the accounts' access on
// the host up to what the Unit's Crews name. Each change is written to
// the status at once: a record is written before access is given, and
// cleared after it is taken away. A host that fails is asked again at the
// checks' recheck; an account waiting for its invitation too.
func (r *UnitReconciler) outsideAccess(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) (ctrl.Result, error) {
	wanted, all, err := r.wantedOutside(ctx, unit)
	if err != nil {
		return ctrl.Result{}, err
	}
	if len(wanted) == 0 && len(status.OutsideAccounts) == 0 {
		return ctrl.Result{}, r.letGo(ctx, unit, status)
	}
	log := logf.FromContext(ctx)
	git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, unit.Namespace,
		unit.Spec.GitProviderRef.Name)
	if err != nil {
		log.Info("Could not reach the Git host for the outside accounts' access; trying again", "error", err.Error())
		return ctrl.Result{RequeueAfter: r.checksRecheck()}, nil
	}
	provider := git.provider
	repo, err := unitRepository(provider, unit)
	if err != nil {
		return ctrl.Result{}, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.scaffoldTimeout())
	defer cancel()
	again := false

	// Taken away first: an account no Crew leads to any more.
	for _, a := range slices.Clone(status.OutsideAccounts) {
		if slices.Contains(wanted, model.OutsideAccount{Agent: a.Agent, Account: a.Account}) {
			continue
		}
		if ours(a) {
			if err := provider.RemoveAccountAccess(gitCtx, repo, a.Account); err != nil {
				log.Info("Could not take an outside account's access away; trying again", "account", a.Account,
					"error", err.Error())
				again = true
				continue
			}
			r.outsideEvent(unit, corev1.EventTypeNormal, eventOutsideAccessRemoved, "RemoveAccess",
				fmt.Sprintf("Took account %s's write access to %s away: no Crew of the Unit names Agent %s "+
					"with it any more", a.Account, repo.Name, a.Agent))
		}
		status.OutsideAccounts = slices.DeleteFunc(status.OutsideAccounts,
			func(o factoryv1beta1.UnitOutsideAccount) bool { return o.Agent == a.Agent })
		if err := r.writeStatus(ctx, unit, status); err != nil {
			return ctrl.Result{}, err
		}
	}

	operator := cmp.Or(git.gitProvider.Status.OperatorLogin, git.creds.Username)
	for _, want := range wanted {
		i := slices.IndexFunc(status.OutsideAccounts, func(o factoryv1beta1.UnitOutsideAccount) bool {
			return o.Agent == want.Agent
		})
		if i >= 0 && ours(status.OutsideAccounts[i]) {
			if status.OutsideAccounts[i].State == factoryv1beta1.OutsideAccessNotInvited {
				again = r.readInvited(gitCtx, provider, repo, &status.OutsideAccounts[i]) || again
			}
			continue
		}
		entry, give := r.judgeAccount(gitCtx, provider, repo, want, operator, unit.Namespace, all)
		if !give && entry.Reason == "" {
			log.Info("Could not read an outside account's access; trying again", "account", want.Account,
				"error", entry.Message)
			again = true
			continue
		}
		if !give {
			if i < 0 || status.OutsideAccounts[i] != entry {
				r.outsideEvent(unit, corev1.EventTypeWarning, eventOutsideAccessRefused, "GiveAccess",
					entry.Message)
			}
			setOutsideAccount(status, entry)
			continue
		}
		// Recorded before it is given, the finalizer on before the record.
		if err := r.holdForOutside(ctx, unit); err != nil {
			return ctrl.Result{}, err
		}
		entry.State, entry.Message = factoryv1beta1.OutsideAccessNotInvited, "Giving the account write access"
		setOutsideAccount(status, entry)
		if err := r.recordOutside(ctx, unit, status); err != nil {
			return ctrl.Result{}, err
		}
		if err := provider.GiveWriteAccess(gitCtx, repo, want.Account); err != nil {
			log.Info("Could not give an outside account write access; trying again", "account", want.Account,
				"error", err.Error())
			again = true
			continue
		}
		j := slices.IndexFunc(status.OutsideAccounts, func(o factoryv1beta1.UnitOutsideAccount) bool {
			return o.Agent == want.Agent
		})
		again = r.readInvited(gitCtx, provider, repo, &status.OutsideAccounts[j]) || again
		r.outsideEvent(unit, corev1.EventTypeNormal, eventOutsideAccessGiven, "GiveAccess",
			fmt.Sprintf("Gave account %s of external Agent %s write access to %s", want.Account, want.Agent, repo.Name))
	}
	if err := r.letGo(ctx, unit, status); err != nil {
		return ctrl.Result{}, err
	}
	if again {
		return ctrl.Result{RequeueAfter: r.checksRecheck()}, nil
	}
	return ctrl.Result{}, nil
}

// leaveOldPlace takes away the access the operator gave outside accounts in
// the repository a moved Unit leaves, before its status names the new one: the
// record goes with it, and outsideAccess gives the accounts theirs in the new
// repository. An account that another Unit made in the old one lists keeps it.
// While the host fails, the move waits.
func (r *UnitReconciler) leaveOldPlace(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) error {
	old := status.ScaffoldedPlace
	if old == nil || old.Repository == "" || old.Repository == unit.Repository() ||
		len(status.OutsideAccounts) == 0 {
		return nil
	}
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(unit.Namespace)); err != nil {
		return err
	}
	git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, unit.Namespace, unit.Spec.GitProviderRef.Name)
	if err != nil {
		return err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.scaffoldTimeout())
	defer cancel()
	repo := git.provider.Repository(old.Repository)
	for _, a := range slices.Clone(status.OutsideAccounts) {
		if ours(a) && !givenByAnother(units.Items, unit, old.Repository, a.Account) {
			if err := git.provider.RemoveAccountAccess(gitCtx, repo, a.Account); err != nil {
				return fmt.Errorf("taking account %s's access to %s away: %w", a.Account, repo.Name, err)
			}
			r.outsideEvent(unit, corev1.EventTypeNormal, eventOutsideAccessRemoved, "RemoveAccess",
				fmt.Sprintf("Took account %s's write access to %s away: the Unit moved to %s", a.Account,
					repo.Name, unit.PlaceString()))
		}
		status.OutsideAccounts = slices.DeleteFunc(status.OutsideAccounts,
			func(o factoryv1beta1.UnitOutsideAccount) bool { return o.Agent == a.Agent })
	}
	return nil
}

// givenByAnother reports whether another Unit made in repository, on unit's
// GitProvider, gave account its access there too.
func givenByAnother(units []factoryv1beta1.Unit, unit *factoryv1beta1.Unit, repository, account string) bool {
	return slices.ContainsFunc(units, func(u factoryv1beta1.Unit) bool {
		return u.Name != unit.Name && u.Spec.GitProviderRef.Name == unit.Spec.GitProviderRef.Name &&
			u.Status.ScaffoldedPlace != nil && u.Status.ScaffoldedPlace.Repository == repository &&
			slices.ContainsFunc(u.Status.OutsideAccounts, func(a factoryv1beta1.UnitOutsideAccount) bool {
				return ours(a) && a.Account == account
			})
	})
}

// judgeAccount says whether want's account may be given write access, and
// the record of it: refused for decision 7's reasons, with nothing given.
// A host that fails the read refuses nothing yet: give is false, with no
// reason, and the message says what failed.
func (r *UnitReconciler) judgeAccount(ctx context.Context, provider ports.GitHost, repo ports.Repository,
	want model.OutsideAccount, operator, project string,
	all []model.OutsideAccount) (factoryv1beta1.UnitOutsideAccount, bool) {
	entry := factoryv1beta1.UnitOutsideAccount{Agent: want.Agent, Account: want.Account,
		State: factoryv1beta1.OutsideAccessRefused}
	if reason, message := model.AccountClaimed(want, operator, project, all); reason != "" {
		entry.Reason, entry.Message = reason, message
		return entry, false
	}
	access, err := provider.AccountAccess(ctx, repo, want.Account)
	switch {
	case errors.Is(err, ports.ErrNoSuchAccount):
		entry.Reason, entry.Message = model.ReasonAccountNotFound, fmt.Sprintf("Agent %s names account %s, "+
			"which the Git host does not have: %v", want.Agent, want.Account, err)
		return entry, false
	case err != nil:
		entry.Message = fmt.Sprintf("Could not read account %s's access to the repository: %v", want.Account, err)
		return entry, false
	}
	if reason, message := model.AccessRefused(want, string(access), false); reason != "" {
		entry.Reason, entry.Message = reason, message
		return entry, false
	}
	return entry, true
}

// readInvited reads the access the operator gave a: write makes it Given;
// none, an invitation not accepted yet (GitHub), NotInvited. It reports
// whether to look again.
func (r *UnitReconciler) readInvited(ctx context.Context, provider ports.GitHost, repo ports.Repository,
	a *factoryv1beta1.UnitOutsideAccount) bool {
	access, err := provider.AccountAccess(ctx, repo, a.Account)
	switch {
	case err != nil:
		return true
	case access == ports.AccessWrite || access == ports.AccessAdmin:
		a.State, a.Reason, a.Message = factoryv1beta1.OutsideAccessGiven, "", ""
		return false
	}
	a.State, a.Reason = factoryv1beta1.OutsideAccessNotInvited, model.ReasonAccountNotInvited
	a.Message = fmt.Sprintf("Invited account %s to %s; it has not accepted yet", a.Account, repo.Name)
	return true
}

// setOutsideAccount puts entry in the list, in its Agent's place.
func setOutsideAccount(status *factoryv1beta1.UnitStatus, entry factoryv1beta1.UnitOutsideAccount) {
	for i := range status.OutsideAccounts {
		if status.OutsideAccounts[i].Agent == entry.Agent {
			status.OutsideAccounts[i] = entry
			return
		}
	}
	status.OutsideAccounts = append(status.OutsideAccounts, entry)
	slices.SortFunc(status.OutsideAccounts, func(a, b factoryv1beta1.UnitOutsideAccount) int {
		return strings.Compare(a.Agent, b.Agent)
	})
}

// holdForOutside puts outsideAccessFinalizer on the Unit before its
// first account is recorded.
func (r *UnitReconciler) holdForOutside(ctx context.Context, unit *factoryv1beta1.Unit) error {
	if controllerutil.ContainsFinalizer(unit, outsideAccessFinalizer) {
		return nil
	}
	held := unit.DeepCopy()
	controllerutil.AddFinalizer(held, outsideAccessFinalizer)
	if err := r.Patch(ctx, held, client.MergeFromWithOptions(unit, client.MergeFromWithOptimisticLock{})); err != nil {
		return err
	}
	unit.Finalizers, unit.ResourceVersion = held.Finalizers, held.ResourceVersion
	return nil
}

// recordOutside writes the status that lists an account before its access
// is given, on the Unit's resourceVersion (#535). holdForOutside trusts the
// Unit it is handed; one read from a cache that has not seen letGo take
// the finalizer off still shows it, and a record written without the lock
// would give the access while nothing holds the Unit. With the lock that
// write conflicts, and the reconcile tries again from a fresh Unit.
func (r *UnitReconciler) recordOutside(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) error {
	status.ObservedGeneration = unit.Generation
	keepContext(unit, status)
	orig := unit.DeepCopy()
	unit.Status = *status
	if err := r.Status().Patch(ctx, unit, client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{})); err != nil {
		unit.Status = orig.Status
		return err
	}
	return nil
}

// letGo takes outsideAccessFinalizer off once no account the operator gave
// is listed, after the status that says so is written.
func (r *UnitReconciler) letGo(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) error {
	if !controllerutil.ContainsFinalizer(unit, outsideAccessFinalizer) ||
		slices.ContainsFunc(status.OutsideAccounts, ours) {
		return nil
	}
	if err := r.writeStatus(ctx, unit, status); err != nil {
		return err
	}
	orig := unit.DeepCopy()
	controllerutil.RemoveFinalizer(unit, outsideAccessFinalizer)
	if err := r.Patch(ctx, unit, client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{})); err != nil {
		return client.IgnoreNotFound(err)
	}
	return nil
}

// releaseOutsideAccess takes away the access a deleted Unit gave, then
// lets it go. With its GitProvider gone there is no host to ask, and the
// access is left at once. A host that fails is asked again every 30 seconds
// until the namespace is terminating or OutsideAccessTimeout has passed
// since the deletion; then the access is left too. What is left is said in
// an OutsideAccessLeft Event that names the account.
func (r *UnitReconciler) releaseOutsideAccess(ctx context.Context,
	unit *factoryv1beta1.Unit) (ctrl.Result, error) {
	if !controllerutil.ContainsFinalizer(unit, outsideAccessFinalizer) {
		return ctrl.Result{}, nil
	}
	status := unit.Status.DeepCopy()
	var gp factoryv1beta1.GitProvider
	err := r.Get(ctx, client.ObjectKey{Namespace: unit.Namespace, Name: unit.Spec.GitProviderRef.Name}, &gp)
	if apierrors.IsNotFound(err) {
		return ctrl.Result{}, r.leaveOutside(ctx, unit, status,
			fmt.Sprintf("GitProvider %s is gone, so no host could be asked", unit.Spec.GitProviderRef.Name))
	}
	if err != nil {
		return ctrl.Result{}, err
	}
	git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, unit.Namespace, gp.Name)
	var failed error
	if err != nil {
		failed = err
	} else {
		gitCtx, cancel := context.WithTimeout(ctx, r.scaffoldTimeout())
		defer cancel()
		// Where it gave the access: a move's new place is not that yet.
		repo := git.provider.Repository(madeIn(unit))
		for _, a := range slices.Clone(status.OutsideAccounts) {
			if ours(a) {
				if err := git.provider.RemoveAccountAccess(gitCtx, repo, a.Account); err != nil {
					failed = errors.Join(failed, fmt.Errorf("account %s: %w", a.Account, err))
					continue
				}
				r.outsideEvent(unit, corev1.EventTypeNormal, eventOutsideAccessRemoved, "RemoveAccess",
					fmt.Sprintf("Took account %s's write access to %s away: the Unit is deleted", a.Account,
						repo.Name))
			}
			status.OutsideAccounts = slices.DeleteFunc(status.OutsideAccounts,
				func(o factoryv1beta1.UnitOutsideAccount) bool { return o.Agent == a.Agent })
		}
	}
	if failed == nil {
		return ctrl.Result{}, r.letGo(ctx, unit, status)
	}
	if why := r.giveUpOnOutside(ctx, unit); why != "" {
		return ctrl.Result{}, r.leaveOutside(ctx, unit, status,
			fmt.Sprintf("taking it away failed (%v), and %s", failed, why))
	}
	if err := r.writeStatus(ctx, unit, status); err != nil {
		return ctrl.Result{}, err
	}
	deadline := unit.DeletionTimestamp.Add(r.outsideAccessTimeout())
	r.outsideEvent(unit, corev1.EventTypeWarning, eventOutsideAccessNotRemoved, "RemoveAccess", fmt.Sprintf(
		"Could not take the outside accounts' access away: %v. Trying again until %s, then it is left there.",
		failed, deadline.UTC().Format(time.RFC3339)))
	return ctrl.Result{RequeueAfter: min(outsideAccessRetry, max(time.Until(deadline), time.Second))}, nil
}

// giveUpOnOutside says why a deleted Unit stops trying: its namespace is
// terminating, or OutsideAccessTimeout has passed. Empty while it should try
// again.
func (r *UnitReconciler) giveUpOnOutside(ctx context.Context, unit *factoryv1beta1.Unit) string {
	var ns corev1.Namespace
	if err := r.APIReader.Get(ctx, client.ObjectKey{Name: unit.Namespace}, &ns); err == nil &&
		(!ns.DeletionTimestamp.IsZero() || ns.Status.Phase == corev1.NamespaceTerminating) {
		return fmt.Sprintf("namespace %s is terminating", unit.Namespace)
	}
	if time.Since(unit.DeletionTimestamp.Time) >= r.outsideAccessTimeout() {
		return fmt.Sprintf("the Unit has waited %s for it", r.outsideAccessTimeout())
	}
	return ""
}

// leaveOutside lets a deleted Unit go with the access it gave left on
// the host, an OutsideAccessLeft Event naming each account.
func (r *UnitReconciler) leaveOutside(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus, why string) error {
	for _, a := range status.OutsideAccounts {
		if !ours(a) {
			continue
		}
		logf.FromContext(ctx).Info("Left an outside account's access on the Git host", "account", a.Account,
			"reason", why)
		r.outsideEvent(unit, corev1.EventTypeWarning, eventOutsideAccessLeft, "LeaveAccess",
			model.OutsideAccessLeftMessage(a.Account, unit.Name, why))
	}
	status.OutsideAccounts = nil
	return r.letGo(ctx, unit, status)
}

// outsideEvent posts an Event about an outside account's access.
func (r *UnitReconciler) outsideEvent(unit *factoryv1beta1.Unit, eventType, reason, action, note string) {
	if r.Recorder != nil {
		r.Recorder.Eventf(unit, nil, eventType, reason, action, "%s", note)
	}
}
