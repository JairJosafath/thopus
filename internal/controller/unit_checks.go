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
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
)

// defaultUnitChecksRecheck is how often a Ready Unit reads its checks
// again. The Git host doesn't call back, so this is polled.
const defaultUnitChecksRecheck = time.Minute

func (r *UnitReconciler) checksRecheck() time.Duration {
	if r.ChecksRecheck > 0 {
		return r.ChecksRecheck
	}
	return defaultUnitChecksRecheck
}

// refreshChecks reads the latest CI result on the default branch into status.
// A Git error keeps the last known result: checks are a report, not a step.
// For a Unit that adopts its repository with no Standard the checks
// main's head reports also decide whether main is protected (protectAdopted).
func (r *UnitReconciler) refreshChecks(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) ctrl.Result {
	bare := adoptsBare(unit)
	if !bare {
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionProtected)
	}
	if !bare && !model.Protected(unit.Choices().Standard != "", false) {
		return ctrl.Result{}
	}
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, unit.Namespace, unit.Spec.GitProviderRef.Name)
	if err == nil {
		var checks ports.CheckStatus
		gitCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		repo := provider.Repository(unit.Repository())
		checks, err = provider.CombinedStatus(gitCtx, repo, ports.DefaultBranch)
		if err == nil {
			status.Checks = &factoryv1beta1.CheckStatus{Commit: checks.Commit, State: checks.State, URL: checks.URL}
			if bare {
				err = protectAdopted(gitCtx, r.Client, provider, repo, unit, status, checks.Contexts)
			}
		}
		cancel()
	}
	if err != nil {
		logf.FromContext(ctx).Info("Could not read checks", "error", err.Error())
	}
	return ctrl.Result{RequeueAfter: hostRecheck(ctx, r.checksRecheck())}
}

// providerFor returns the Provider for a GitProvider in namespace ns, with its
// credentials read straight from the API server.
func providerFor(ctx context.Context, c client.Client, apiReader client.Reader, git GitClient,
	ns, name string) (interface {
	ports.GitHost
	ports.Issues
	ports.CI
	ports.AgentAccess
	ports.Registry
}, error) {
	access, err := gitAccessFor(ctx, c, apiReader, git, ns, name)
	return access.provider, err
}

// gitAccess is a GitProvider, its credentials, the Provider built from them
// and its CI system.
type gitAccess struct {
	gitProvider *factoryv1beta1.GitProvider
	creds       ports.Credentials
	provider    interface {
		ports.GitHost
		ports.Issues
		ports.CI
		ports.AgentAccess
		ports.Registry
	}
	ci model.CI
}

// factoryAccount reports whether user is one of the factory's own accounts
// on unit's repository (model.FactoryAccount), whose review is no person's.
// The operator is the login its Secret names and the one the host said the
// token is of: a Secret with another username must not make the operator's
// own approval a person's (#369).
func (g gitAccess) factoryAccount(user string, unit *factoryv1beta1.Unit) bool {
	outside := outsideAccounts(unit)
	return model.FactoryAccount(user, g.creds.Username, unit.Namespace, outside...) ||
		model.FactoryAccount(user, g.gitProvider.Status.OperatorLogin, unit.Namespace, outside...)
}

// gitAccessFor reads a GitProvider in namespace ns and its credentials, straight
// from the API server, and builds its Provider.
func gitAccessFor(ctx context.Context, c client.Client, apiReader client.Reader, git GitClient,
	ns, name string) (gitAccess, error) {
	var provider factoryv1beta1.GitProvider
	if err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: name}, &provider); err != nil {
		return gitAccess{}, fmt.Errorf("GitProvider %s: %w", name, err)
	}
	creds, secret, found, err := readProviderSecret(ctx, apiReader, &provider)
	if err != nil {
		return gitAccess{}, err
	}
	if !found {
		return gitAccess{}, fmt.Errorf("secret %s of GitProvider %s not found",
			provider.Spec.CredentialsSecretRef.Name, name)
	}
	packages, err := packagesWithTokens(ctx, apiReader, &provider)
	if err != nil {
		return gitAccess{}, fmt.Errorf("GitProvider %s: %w", name, err)
	}
	cfg := modelfacts.Config(&provider, creds)
	cfg.Packages, cfg.Secret = packages, secret
	p, err := git.Provider(cfg)
	if err != nil {
		return gitAccess{}, err
	}
	ci, err := modelfacts.CI(&provider)
	if err != nil {
		return gitAccess{}, err
	}
	return gitAccess{gitProvider: &provider, creds: creds, provider: p, ci: ci}, nil
}

// reportChecksApplied sets ChecksApplied: whether the Unit's Standard runs
// the full check when spec.checks asks. Once scaffolded, that is what the
// repository's CI runs (status.standard.checks): while it differs, the condition
// is False and says why, the update in flight or the stop. A Unit without
// a Standard, or whose Standard isn't there (ReferencesResolved says so), or
// isn't on the main of the repository it adopted yet (awaitsStandard), has no
// such condition; a read error keeps the last one.
func (r *UnitReconciler) reportChecksApplied(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) {
	// #97: a Standard an adopted repository hasn't merged yet runs no check
	// there; StandardUpdated says where its files are.
	if unit.Choices().Standard == "" || awaitsStandard(unit, status) {
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionChecksApplied)
		return
	}
	name := unit.Choices().Standard
	var standard factoryv1beta1.Standard
	found, err := r.lookup(ctx, unit.Namespace, name, &standard)
	if err != nil {
		logf.FromContext(ctx).Info("Could not read Standard", "standard", name, "error", err.Error())
		return
	}
	if !found {
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionChecksApplied)
		return
	}
	asked := string(unit.Spec.Checks)
	effective := model.EffectiveChecks(asked, standard.Spec.ChecksBeforeRelease)
	if status.Phase == factoryv1beta1.UnitReady {
		if runs := recordedChecks(status); runs != effective {
			reason, message := checksNotRunYet(name, status, runs, effective)
			r.condition(unit, status, factoryv1beta1.ConditionChecksApplied, metav1.ConditionFalse, reason, message)
			return
		}
	}
	if asked == model.ChecksBeforeRelease && effective != asked {
		r.condition(unit, status, factoryv1beta1.ConditionChecksApplied, metav1.ConditionFalse,
			factoryv1beta1.ReasonStandardRunsFullChecks, fmt.Sprintf(
				"The Standard %s can't run the full check only before a release; CI runs it on every change", name))
		return
	}
	reason := factoryv1beta1.ReasonEveryChange
	if effective == model.ChecksBeforeRelease {
		reason = factoryv1beta1.ReasonBeforeRelease
	}
	r.condition(unit, status, factoryv1beta1.ConditionChecksApplied, metav1.ConditionTrue, reason, "")
}

// recordedChecks is when the repository's CI runs the full check, as its
// Standard files were last rendered; empty reads as EveryChange.
func recordedChecks(status *factoryv1beta1.UnitStatus) string {
	if status.Standard == nil || status.Standard.Checks == "" {
		return model.ChecksEveryChange
	}
	return string(status.Standard.Checks)
}

// checksNotRunYet says why the repository's CI still runs the full check as
// runs, not as effective, the Unit's checks: an update in flight
// (Pending), its stop, or a Standard the scaffold didn't have. A switch held
// for a missing light check says so in StandardUpdated's words.
func checksNotRunYet(name string, status *factoryv1beta1.UnitStatus, runs, effective string) (string, string) {
	now := "CI runs the full check " + checksWhen(runs)
	if status.Standard == nil || status.Standard.Name != name {
		return factoryv1beta1.ReasonAddedAfterScaffold, fmt.Sprintf(
			"The Standard %s was not part of the scaffold, so its updates don't reach this Unit; %s", name, now)
	}
	update := status.Standard.Update
	if update == nil || updateChecks(update) != effective {
		return factoryv1beta1.ReasonPending, fmt.Sprintf("%s until a Standard update brings it %s", now, checksWhen(effective))
	}
	if update.Stopped == factoryv1beta1.ReasonNoLightCheck {
		if c := meta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionStandardUpdated); c != nil &&
			c.Reason == factoryv1beta1.ReasonNoLightCheck {
			return update.Stopped, c.Message
		}
	}
	if update.Stopped != "" {
		return update.Stopped, fmt.Sprintf("%s: the Standard update that brings it %s stopped (%s); StandardUpdated says why",
			now, checksWhen(effective), update.Stopped)
	}
	if update.PullRequestURL == "" {
		return factoryv1beta1.ReasonPending, fmt.Sprintf("%s until the Standard update that brings it %s merges",
			now, checksWhen(effective))
	}
	return factoryv1beta1.ReasonPending, fmt.Sprintf("%s until pull request %s merges", now, update.PullRequestURL)
}

// updateChecks is when CI runs the full check once update merges; empty reads
// as EveryChange.
func updateChecks(update *factoryv1beta1.StandardUpdateStatus) string {
	if update.Checks == "" {
		return model.ChecksEveryChange
	}
	return string(update.Checks)
}
