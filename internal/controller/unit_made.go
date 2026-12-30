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
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// madeIn is the repository the Unit was scaffolded or adopted in, "" while it
// was in none (model.MadeRepository). Whatever the operator reads, writes or
// gives access to for a Unit is this one; unit.Repository(), the one its
// spec names, is for the scaffold that makes it.
func madeIn(unit *factoryv1beta1.Unit) string {
	u := model.MadeUnit{Named: unit.Repository(), Ready: unit.Status.Phase == factoryv1beta1.UnitReady,
		URL: unit.Status.RepositoryURL}
	if p := unit.Status.ScaffoldedPlace; p != nil {
		u.Scaffolded = p.Repository
	}
	return model.MadeRepository(u)
}

// madeWhereNamed says the Unit is Ready in the place its spec names, so work
// may start there: one that a move sent elsewhere since is not, whether or
// not the Unit's own reconcile has seen the move yet.
func madeWhereNamed(unit *factoryv1beta1.Unit) bool {
	return unit.Status.Phase == factoryv1beta1.UnitReady && !unit.Moving() && madeIn(unit) == unit.Repository()
}

// unitRepository is the repository the Unit was made in, on host; an error
// while it was made in none.
func unitRepository(host interface {
	Repository(name string) ports.Repository
}, unit *factoryv1beta1.Unit) (ports.Repository, error) {
	name := madeIn(unit)
	if name == "" {
		return ports.Repository{}, fmt.Errorf("unit %s is not scaffolded yet, so it has no repository", unit.Name)
	}
	return host.Repository(name), nil
}

// settleAddressRetry is how long after a Git host that failed settleAddress
// asks it again.
const settleAddressRetry = 10 * time.Minute

// settleAddress brings status.repositoryURL of a Unit that is not Ready to
// what it says: the address of the repository the Unit was made in, none
// while it was made in none. The operator keeps THOPUS_READ_TOKEN only on
// repositories a Unit was made in, so the one at an address that goes loses
// it first. While the host fails, the address stays, and settleAddress
// returns when to try again; 0 for not. Nothing is touched in a repository the
// Problem's spec.adopt asks for before its file says yes (#994).
func (r *UnitReconciler) settleAddress(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus, problem *factoryv1beta1.Problem) time.Duration {
	if askedToAdopt(unit, problem) && awaitsFile(unit) {
		status.RepositoryURL = ""
		return 0
	}
	at := model.RepositoryOfURL(status.RepositoryURL)
	if at == "" {
		return 0
	}
	if made := madeIn(unit); made != "" {
		// On its way to another place.
		status.RepositoryURL = addressOf(status.RepositoryURL, made)
		return 0
	}
	log := logf.FromContext(ctx)
	if err := r.dropReadToken(ctx, unit, status.RepositoryURL); err != nil {
		if apierrors.IsNotFound(err) {
			return 0 // no GitProvider to ask; a new one starts a reconcile
		}
		log.Error(err, "Could not remove "+ActionsSecretReadToken+"; trying again", "repository", at)
		return settleAddressRetry
	}
	status.RepositoryURL = ""
	return 0
}

// dropReadToken removes THOPUS_READ_TOKEN from the repository at url, on
// the Unit's Git host, unless a Unit of any project was made there.
func (r *UnitReconciler) dropReadToken(ctx context.Context, unit *factoryv1beta1.Unit, url string) error {
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units); err != nil {
		return err
	}
	for i := range units.Items {
		u := &units.Items[i]
		if made := madeIn(u); made != "" && strings.EqualFold(addressOf(u.Status.RepositoryURL, made), url) {
			return nil
		}
	}
	git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, unit.Namespace, unit.Spec.GitProviderRef.Name)
	if err != nil {
		return err
	}
	repo := git.provider.Repository(model.RepositoryOfURL(url))
	secrets, ok := git.provider.(ports.RepositoryActions)
	if !ok || !strings.EqualFold(repo.WebURL, url) {
		return nil // a host that keeps none, or another than the address is on
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.scaffoldTimeout())
	defer cancel()
	if err := secrets.DeleteRepositoryActionsSecret(gitCtx, repo, ActionsSecretReadToken); err != nil {
		return err
	}
	logf.FromContext(ctx).Info("Removed "+ActionsSecretReadToken+" from a repository without a Unit", "url", url)
	return nil
}

// addressOf is url with name as its last part, the repository's, however the
// host spells it when it is the same one.
func addressOf(url, name string) string {
	trimmed := strings.TrimSuffix(url, "/")
	at := model.RepositoryOfURL(url)
	if at == "" || strings.EqualFold(at, name) {
		return trimmed
	}
	return strings.TrimSuffix(trimmed, at) + name
}
