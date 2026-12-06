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
	"slices"
	"time"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// Units that share a repository (docs/plans/ontology.md, step 2; #270).

// placedUnit is the Unit as model.PlaceConflict reads it; view is the Unit
// as the scaffold reads its choices.
func placedUnit(unit, view *factoryv1beta1.Unit) model.PlacedUnit {
	choices := view.Choices()
	return model.PlacedUnit{Name: unit.Name, Repository: unit.Repository(), Path: unit.Path(),
		Scaffolded: unit.Status.Phase == factoryv1beta1.UnitReady, Created: unit.CreationTimestamp.Time, Problem: unit.Spec.ProblemRef.Name,
		GitProvider: unit.Spec.GitProviderRef.Name, Standard: choices.Standard, Deployment: choices.Deployment}
}

// placeConflict is why the Unit can't have its place, given the other Units
// of its namespace (model.PlaceConflict): its condition's reason and message,
// "" when it can.
func (r *UnitReconciler) placeConflict(ctx context.Context, unit, view *factoryv1beta1.Unit) (string, string, error) {
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(unit.Namespace)); err != nil {
		return "", "", err
	}
	others := make([]model.PlacedUnit, 0, len(units.Items))
	for i := range units.Items {
		o := &units.Items[i]
		if o.Name == unit.Name || !o.DeletionTimestamp.IsZero() || o.Repository() != unit.Repository() ||
			lostPlace(o) {
			continue
		}
		others = append(others, placedUnit(o, o))
	}
	reason, message := model.PlaceConflict(placedUnit(unit, view), others)
	switch reason {
	case model.PlaceOverlaps:
		reason = factoryv1beta1.ReasonPlaceOverlaps
	case model.StackDiffers:
		reason = factoryv1beta1.ReasonStackDiffers
	}
	return reason, message, nil
}

// lostPlace says the Unit failed for its place: it takes no place from a
// Unit after it.
func lostPlace(unit *factoryv1beta1.Unit) bool {
	if unit.Status.Phase != factoryv1beta1.UnitFailed {
		return false
	}
	cond := apimeta.FindStatusCondition(unit.Status.Conditions, factoryv1beta1.ConditionScaffolded)
	return cond != nil && slices.Contains([]string{factoryv1beta1.ReasonPlaceOverlaps,
		factoryv1beta1.ReasonStackDiffers, factoryv1beta1.ReasonNotShared}, cond.Reason)
}

// scaffoldInFolder scaffolds a Unit whose place is a folder of a shared
// repository: the first Unit's scaffold is the repository's first commit,
// with the root's layer; each later Unit's is a pull request the operator
// opens and merges at once, as main is protected by then and the operator
// writes there only by pull request. Like a scaffold at the root it happens
// once and is safe to retry: a Unit whose .thopus.yaml main already has in
// its folder is recognised, and a repository that is not a shared one of its
// Problem fails the Unit.
func (r *UnitReconciler) scaffoldInFolder(ctx, gitCtx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus, res modelfacts.Resolved, view *factoryv1beta1.Unit, provider ports.GitHost,
	repo ports.Repository, failed bool) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	commits, err := provider.History(gitCtx, repo, 2)
	if err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	self := scaffold.RepositoryUnit{Name: unit.Name, Path: unit.Path()}
	units := []scaffold.RepositoryUnit{self}
	first := len(commits) == 0
	var base string
	if !first {
		own := scaffold.UnitIdentityPath(unit.Path())
		var onMain scaffold.Tree
		onMain, base, err = provider.ReadFiles(gitCtx, repo, ports.DefaultBranch, []string{scaffold.IdentityPath, own})
		if err != nil {
			return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
		}
		if f, ok := onMain[own]; ok {
			// The first Unit's scaffold is the only commit until another joins.
			info, _ := scaffold.ParseCommitMessage(commits[0].Message)
			made := len(commits) == 1 && info.Unit == unit.Namespace+"/"+unit.Name
			return r.recoverInFolder(ctx, gitCtx, unit, status, res, view, provider, repo, f.Data, made)
		}
		root, err := scaffold.SharedRoot(onMain, unit.Namespace, unit.Spec.ProblemRef.Name)
		if err != nil {
			return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, factoryv1beta1.ReasonNotShared,
				fmt.Sprintf("Repository %s: %v; a Unit in a folder joins only a repository thopus made for "+
					"the Units of its Problem in folders", repo.WebURL, err))
		}
		units = append(units, root.Units...)
	}

	layers, err := modelfacts.FetchLayers(gitCtx, r.Git, res)
	if reason, ok := templateFailure(err); ok {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, reason, err.Error())
	}
	if err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	ci, err := modelfacts.CI(res.Provider)
	if err != nil {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, factoryv1beta1.ReasonFailed, err.Error())
	}
	license, err := r.resolveLicense(ctx, unit)
	if err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	render, err := modelfacts.BuildInFolder(view, res, layers, ci, repo, license,
		modelfacts.Settings{CIImages: r.CIImages, Options: r.ScaffoldOptions}, units, first)
	if err != nil {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, scaffoldFailure(err), err.Error())
	}
	if failed {
		if err := r.showScaffolding(ctx, unit, status); err != nil {
			return ctrl.Result{}, err
		}
	}
	files := render.Result.Files
	author := ports.Signature{Name: scaffold.AuthorName, Email: scaffold.AuthorEmail, When: time.Now()}
	if first {
		if _, err := provider.PushInitialCommit(gitCtx, repo, files, render.Message, author); err != nil {
			return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
		}
	} else if err := r.mergeScaffold(gitCtx, unit, provider, repo, base, render, author); err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	if err := protectRepository(gitCtx, r.Client, provider, repo, view); err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	how := "Pushed the initial commit"
	if !first {
		how = "Merged the scaffold pull request"
	}
	status.KeepsRepositoryRoot = first
	log.Info("Scaffolded Unit into its folder", "url", repo.WebURL, "path", unit.Path(), "files", len(files),
		"first", first)
	return r.ready(ctx, unit, status, res.Choices.Standard,
		model.ScaffoldedRef(render.Result.ScaffoldedFrom, res.Choices.Standard), render.Result.ScaffoldedFrom,
		render.Input.Domains, res.Connectors, render.Input.Checks, r.ciImages(),
		modelfacts.FrameworkEntry(res.Entries).ReadsOperations,
		fmt.Sprintf("%s with %d files into %s/ of %s", how, len(files), unit.Path(), repo.WebURL))
}

// mergeScaffold opens the pull request that brings a later Unit's folder,
// and the root's files naming it, into its shared repository, and merges
// it as the operator, past the rule its own checks would hold it to: a
// scaffold lands unchecked, as a first commit does, and CI checks main
// after it. The branch is pushed again on every attempt, from main as it
// is, so a pull request left open by an attempt that failed is brought up
// to date.
func (r *UnitReconciler) mergeScaffold(ctx context.Context, unit *factoryv1beta1.Unit, provider ports.GitHost,
	repo ports.Repository, base string, render modelfacts.Render, author ports.Signature) error {
	branch := scaffold.ScaffoldBranch(unit.Name)
	head, err := provider.PushBranch(ctx, repo, base, branch, render.Result.Files, nil, render.Message, author)
	if err != nil {
		return fmt.Errorf("pushing %s: %w", branch, err)
	}
	title, body := scaffold.ScaffoldPullRequest(render.Input)
	pr, err := provider.OpenPullRequest(ctx, repo, branch, ports.DefaultBranch, title, body)
	if err != nil {
		return fmt.Errorf("opening the scaffold pull request: %w", err)
	}
	if err := provider.ForceMergePullRequest(ctx, repo, pr.Number, head, title, render.Message); err != nil {
		return fmt.Errorf("merging scaffold pull request #%d: %w", pr.Number, err)
	}
	return nil
}

// recoverInFolder records a scaffold an earlier attempt finished: main has
// the Unit's .thopus.yaml in its folder, data.
func (r *UnitReconciler) recoverInFolder(ctx, gitCtx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus, res modelfacts.Resolved, view *factoryv1beta1.Unit, provider ports.GitHost,
	repo ports.Repository, data []byte, made bool) (ctrl.Result, error) {
	id, err := scaffold.ParseIdentity(data)
	if err == nil && (id.Project != unit.Namespace || id.Unit != unit.Name) {
		err = fmt.Errorf("it names project %q and unit %q, not %s/%s", id.Project, id.Unit, unit.Namespace, unit.Name)
	}
	if err != nil {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, factoryv1beta1.ReasonForeignCommits,
			fmt.Sprintf("Repository %s: %s: %v", repo.WebURL, scaffold.UnitIdentityPath(unit.Path()), err))
	}
	logf.FromContext(ctx).Info("Found the Unit's folder from an earlier attempt", "url", repo.WebURL,
		"path", unit.Path())
	if err := protectRepository(gitCtx, r.Client, provider, repo, view); err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	status.KeepsRepositoryRoot = made
	standard := res.Choices.Standard
	return r.ready(ctx, unit, status, standard, model.ScaffoldedRef(id.ScaffoldedFrom, standard), id.ScaffoldedFrom,
		res.Domains, id.Connectors, id.Checks, r.ciImages(), modelfacts.FrameworkEntry(res.Entries).ReadsOperations,
		fmt.Sprintf("Found the Unit's folder %s/ from an earlier attempt", unit.Path()))
}

// scaffoldFailure is the reason a render's error fails the Unit with.
func scaffoldFailure(err error) string {
	switch {
	case isType[*scaffold.ConflictError](err):
		return factoryv1beta1.ReasonLayerConflict
	case isType[*scaffold.UnsupportedCIError](err):
		return factoryv1beta1.ReasonUnsupportedCI
	case isType[*scaffold.DomainNotMarkdownError](err):
		return factoryv1beta1.ReasonDomainNotMarkdown
	case isType[*scaffold.DomainNoReadmeError](err):
		return factoryv1beta1.ReasonDomainNoReadme
	}
	return factoryv1beta1.ReasonFailed
}

func isType[T error](err error) bool {
	_, ok := errors.AsType[T](err)
	return ok
}

// unitFile is where the file p of a Unit's own layers is in its repository:
// in its folder, when it has one.
func unitFile(unit *factoryv1beta1.Unit, p string) string {
	if unit.Path() == "" {
		return p
	}
	return unit.Path() + "/" + p
}

// unitBranch is the operator's branch name for one of the Unit's own pull
// requests: in a shared repository, named after the Unit too, so two
// Units' pull requests never share a branch.
func unitBranch(unit *factoryv1beta1.Unit, branch string) string {
	if unit.Path() == "" {
		return branch
	}
	return branch + "-" + unit.Name
}

// repositoryKeeper is the Unit of a shared repository whose Standard
// updates keep the root's Standard files: the one whose scaffold made the
// repository, or, once that one is gone, the scaffolded Unit that took it
// first. A Unit at its repository's root keeps its own.
func (r *UnitReconciler) repositoryKeeper(ctx context.Context, unit *factoryv1beta1.Unit) (string, error) {
	if unit.Path() == "" || unit.Status.KeepsRepositoryRoot {
		return unit.Name, nil
	}
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(unit.Namespace)); err != nil {
		return "", err
	}
	keeper := placedUnit(unit, unit)
	for i := range units.Items {
		o := &units.Items[i]
		if o.Repository() != unit.Repository() || !o.DeletionTimestamp.IsZero() ||
			o.Status.Phase != factoryv1beta1.UnitReady {
			continue
		}
		if o.Status.KeepsRepositoryRoot {
			return o.Name, nil
		}
		if p := placedUnit(o, o); model.TookFirst(p, keeper) {
			keeper = p
		}
	}
	return keeper.Name, nil
}
