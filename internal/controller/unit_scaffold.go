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
	"maps"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// GitClient reaches Git hosts and fetches templates. cmd/main.go builds it
// from the Git host adapter of each GitProvider's kind and the Git adapter;
// tests use a fake.
type GitClient interface {
	Provider(cfg ports.Config) (ports.Provider, error)
	// FetchTemplate reads the template at url and ref; a non-empty dir reads
	// only that directory of the repository (template.path, #35).
	FetchTemplate(ctx context.Context, url, ref, dir string, creds *ports.Credentials) (scaffold.Tree, error)
}

// templateFailure is the permanent reason a template fetch failed with, an
// unpinned ref, a path the ref doesn't have or agent guides nobody accepted;
// false for an error a retry may clear.
func templateFailure(err error) (string, bool) {
	switch {
	case errors.Is(err, ports.ErrUnpinnedRef):
		return factoryv1beta1.ReasonUnpinnedRef, true
	case errors.Is(err, ports.ErrTemplatePathNotFound):
		return factoryv1beta1.ReasonTemplatePathNotFound, true
	case errors.Is(err, modelfacts.ErrGuidesNotAccepted):
		return factoryv1beta1.ReasonGuidesNotAccepted, true
	}
	return "", false
}

// defaultScaffoldTimeout bounds one attempt at creating and filling a repository.
const defaultScaffoldTimeout = 2 * time.Minute

func (r *UnitReconciler) scaffoldTimeout() time.Duration {
	if r.ScaffoldTimeout > 0 {
		return r.ScaffoldTimeout
	}
	return defaultScaffoldTimeout
}

// scaffold creates the Unit's repository and pushes the single initial
// commit. It is safe to retry: an empty repository gets the commit, one holding
// only our own commit is recognised, and anything else fails the Unit.
func (r *UnitReconciler) scaffold(ctx context.Context, unit *factoryv1beta1.Unit,
	res modelfacts.Resolved, status *factoryv1beta1.UnitStatus) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	// What the scaffold reads of the Unit's choices: status.bundle is
	// written only with the rest of the status, so a copy carries it.
	view := withBundle(unit, res.Bundle)

	// The cache can lag behind our own status writes. Check the live object, so a
	// reconcile queued during the last attempt doesn't scaffold a second time.
	// That reconcile took the place of the requeue ready asked for, so ask
	// again: a status write alone doesn't bring the Unit back.
	var live factoryv1beta1.Unit
	if err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(unit), &live); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if live.Status.Phase == factoryv1beta1.UnitReady {
		return ctrl.Result{RequeueAfter: hostRecheck(ctx, r.checksRecheck())}, nil
	}

	// Show progress before the slow part. A Failed Unit is read again on
	// every event that reconciles it (#237): it keeps its phase and condition
	// until the attempt knows it will push, so one that fails the same way
	// again never shows Scaffolding in between.
	failed := live.Status.Phase == factoryv1beta1.UnitFailed
	if !failed {
		if err := r.showScaffolding(ctx, unit, status); err != nil {
			return ctrl.Result{}, err
		}
	}

	functions, err := r.awsFunctionNames(ctx, unit, res.Choices)
	if err != nil {
		return ctrl.Result{}, err
	}
	view.Status.AWSFunctions = functions

	// Git calls get a deadline of their own, so the status writes after them still land.
	gitCtx, cancel := context.WithTimeout(ctx, r.scaffoldTimeout())
	defer cancel()

	// #270: units that share a repository each have a folder and one stack;
	// the Unit that took it first keeps it.
	reason, message, waitFor, err := r.placeConflict(ctx, unit, view)
	if err != nil {
		return ctrl.Result{}, err
	}
	if reason != "" {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, reason, message)
	}
	if waitFor != "" {
		// The Unit that took the repository first makes it; this one joins
		// it after, by pull request.
		r.condition(unit, status, factoryv1beta1.ConditionScaffolded, metav1.ConditionFalse,
			factoryv1beta1.ReasonWaitingForRepository, fmt.Sprintf("Waits for Unit %s, which takes repository %s first",
				waitFor, unit.Repository()))
		return ctrl.Result{RequeueAfter: placeWait}, r.writeStatus(ctx, unit, status)
	}

	provider, err := r.Git.Provider(modelfacts.Config(res.Provider, res.Credentials))
	if err != nil {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionRepositoryCreated, factoryv1beta1.ReasonFailed,
			fmt.Sprintf("GitProvider %s: %v", res.Provider.Name, err))
	}

	repo, err := provider.EnsureRepository(gitCtx, unit.Repository(), modelfacts.RepoDescription(unit))
	if err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionRepositoryCreated, err)
	}
	r.condition(unit, status, factoryv1beta1.ConditionRepositoryCreated, metav1.ConditionTrue,
		factoryv1beta1.ReasonCreated, "Repository "+repo.WebURL)
	if unit.Path() != "" {
		return r.scaffoldInFolder(ctx, gitCtx, unit, status, res, view, provider, repo, failed)
	}

	commits, err := provider.History(gitCtx, repo, 2)
	if err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	var info scaffold.CommitInfo
	if len(commits) > 0 {
		info, _ = scaffold.ParseCommitMessage(commits[0].Message) // not ours leaves Unit empty
	}
	switch model.ScaffoldHistory(len(commits), info.Unit, unit.Namespace+"/"+unit.Name,
		unit.Spec.Adopt) {
	case model.HistoryAdopt:
		return r.adopt(ctx, gitCtx, unit, status, res, view, provider, repo)
	case model.HistoryNothingToAdopt:
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, factoryv1beta1.ReasonNothingToAdopt,
			fmt.Sprintf("Repository %s has no commits to adopt; spec.adopt takes over an existing repository, "+
				"it never scaffolds one", repo.WebURL))
	case model.HistoryRecover:
		log.Info("Found initial commit from an earlier attempt", "url", repo.WebURL)
		if err := protectRepository(gitCtx, r.Client, provider, repo, view); err != nil {
			return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
		}
		// The commit records the expansion the push used; the Bundle may
		// have changed since, which is reported, never applied (#1621). An
		// older commit without it keeps the expansion resolved now.
		standard := res.Choices.Standard
		if b := info.Bundle; b != nil {
			status.Bundle = &factoryv1beta1.UnitBundleStatus{Name: b.Name, Framework: b.Framework,
				Standard: b.Standard, Compute: b.Compute, Deployment: b.Deployment}
			standard = b.Standard
		}
		return r.ready(ctx, unit, status, repo, standard, model.ScaffoldedRef(info.ScaffoldedFrom, standard),
			info.ScaffoldedFrom, info.Domains, info.Connectors, info.Checks, info.RenderedCIImages(),
			modelfacts.FrameworkEntry(res.Entries).ReadsOperations,
			"Found the initial commit from an earlier attempt")
	case model.HistoryForeign:
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, factoryv1beta1.ReasonForeignCommits,
			fmt.Sprintf("Repository %s has commits thopus didn't make; it only scaffolds into a new, empty repository",
				repo.WebURL))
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
	render, err := modelfacts.Build(view, res, layers, ci, repo, license,
		modelfacts.Settings{CIImages: r.CIImages, Options: r.ScaffoldOptions})
	if err != nil {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, scaffoldFailure(err), err.Error())
	}

	if failed {
		if err := r.showScaffolding(ctx, unit, status); err != nil {
			return ctrl.Result{}, err
		}
	}
	if err := r.recordScaffoldedCalls(ctx, unit, status, render, modelfacts.FrameworkEntry(res.Entries)); err != nil {
		return ctrl.Result{}, err
	}
	result := render.Result
	author := ports.Signature{Name: scaffold.AuthorName, Email: scaffold.AuthorEmail, When: time.Now()}
	if _, err := provider.PushInitialCommit(gitCtx, repo, result.Files, render.Message, author); err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	if err := protectRepository(gitCtx, r.Client, provider, repo, view); err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	log.Info("Scaffolded repository", "url", repo.WebURL, "files", len(result.Files),
		"scaffoldedFrom", result.ScaffoldedFrom)
	return r.ready(ctx, unit, status, repo, res.Choices.Standard, model.ScaffoldedRef(result.ScaffoldedFrom, res.Choices.Standard),
		result.ScaffoldedFrom, render.Input.Domains, res.Connectors, render.Input.Checks, r.ciImages(),
		modelfacts.FrameworkEntry(res.Entries).ReadsOperations,
		fmt.Sprintf("Pushed the initial commit with %d files", len(result.Files)))
}

// adopt takes over a repository that already has commits (#1888, spec.adopt).
// Nothing is written: main must exist and carry a .thopus.yaml naming this project
// and Unit. When it also carries every file of the Unit's Standard
// with the content the Standard renders for it at its ref, main is protected
// and the Unit is Ready, its Standard recorded at that ref. When it
// doesn't, the Unit is Ready on its identity, its Standard unrecorded
// and main unprotected, and the Standard's files arrive as a pull request
// (#97, adoptStandard). Nothing is recorded as scaffolded. Its spec.operations
// is recorded as it is now, as a recovered scaffold's is.
func (r *UnitReconciler) adopt(ctx, gitCtx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus, res modelfacts.Resolved, view *factoryv1beta1.Unit, provider ports.GitHost,
	repo ports.Repository) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	// Only the Standard is checked, rendered from what a later Standard update
	// renders an adopted Unit with: no Framework ref and no Connectors
	// recorded, so no Framework files and no Connectors.
	standardOnly := res
	standardOnly.Entries = nil
	for _, entry := range res.Entries {
		if entry.Side == model.SideStandard {
			standardOnly.Entries = append(standardOnly.Entries, entry)
		}
	}
	layers, err := modelfacts.FetchLayers(gitCtx, r.Git, standardOnly)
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
	onMain, _, err := provider.ReadFiles(gitCtx, repo, ports.DefaultBranch, []string{scaffold.IdentityPath})
	if errors.Is(err, ports.ErrBranchNotFound) {
		// #1908: the commits History found are on another branch; no retry
		// makes main appear.
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, factoryv1beta1.ReasonNoDefaultBranch,
			fmt.Sprintf("Repository %s has commits but no %s branch; an adopted repository names its project and "+
				"Unit and carries its Standard's files on %s, so rename its default branch to %s first",
				repo.WebURL, ports.DefaultBranch, ports.DefaultBranch, ports.DefaultBranch))
	}
	if err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	identity, found := onMain[scaffold.IdentityPath]
	if !found {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, factoryv1beta1.ReasonIdentityMismatch,
			fmt.Sprintf("Repository %s has no %s on %s; an adopted repository names its project and Unit there",
				repo.WebURL, scaffold.IdentityPath, ports.DefaultBranch))
	}
	id, err := scaffold.ParseIdentity(identity.Data)
	if err != nil {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, factoryv1beta1.ReasonIdentityMismatch,
			fmt.Sprintf("Repository %s: %v", repo.WebURL, err))
	}
	if id.Project != unit.Namespace || id.Unit != unit.Name {
		return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, factoryv1beta1.ReasonIdentityMismatch,
			fmt.Sprintf("Repository %s: %s names project %q and unit %q, not %s/%s",
				repo.WebURL, scaffold.IdentityPath, id.Project, id.Unit, unit.Namespace, unit.Name))
	}
	// The Standard renders with the license the identity records, as a later
	// Standard update renders it (docs/plans/done/license.md, decision 5).
	var license scaffold.License
	if id.License != "" {
		if license, err = r.resolveLicense(ctx, unit); err != nil {
			return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
		}
		license.ID = id.License
	}
	// #42: the Standard renders its agent guides with the system's Domains,
	// so the check tries the Domains the repository was scaffolded with,
	// then the system's, then none, and the first that renders main's files
	// is recorded as the ones it holds.
	domainSets, err := r.adoptionDomains(ctx, unit.Namespace, id.ScaffoldedFrom, res.Domains)
	if err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	checks := res.Checks(unit)
	renders := make([]scaffold.Tree, len(domainSets))
	paths := map[string]bool{}
	var standardRef string
	for i, domains := range domainSets {
		in := modelfacts.ScaffoldInput(view, ci, nil, domains, checks, r.ciImages(), specOperations(unit),
			repo, license)
		renders[i] = scaffold.Tree{}
		for _, layer := range layers {
			tree, err := scaffold.RenderLayer(in, layer)
			if err != nil {
				return r.fail(ctx, unit, status, factoryv1beta1.ConditionScaffolded, factoryv1beta1.ReasonFailed, err.Error())
			}
			renders[i], standardRef = tree, layer.Ref
		}
		for _, p := range renders[i].Paths() {
			paths[p] = true
		}
	}
	onMain, _, err = provider.ReadFiles(gitCtx, repo, ports.DefaultBranch, slices.Sorted(maps.Keys(paths)))
	if err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	differ := make([]int, len(renders))
	adopted := -1
	for i, rendered := range renders {
		differ[i] = len(scaffold.ChangedPaths(rendered, onMain))
		if differ[i] == 0 {
			adopted = i
			break
		}
	}
	if adopted < 0 {
		// #97: a Standard is something an adopted repository grows into. The
		// Unit is Ready on its identity, with the Domains of the render
		// main is closest to; nothing is written or protected here, and the
		// Standard isn't recorded. The Ready Unit's next pass opens the
		// pull request with the files that differ (adoptStandard).
		domains := domainSets[model.ClosestRender(differ)]
		log.Info("Adopted repository without its Standard's files", "url", repo.WebURL,
			"standard", res.Choices.Standard, "ref", standardRef, "domains", domains)
		return r.ready(ctx, unit, status, repo, "", "", nil, domains, nil, checks, r.ciImages(),
			modelfacts.FrameworkEntry(res.Entries).ReadsOperations, fmt.Sprintf(
				"Adopted repository %s; the files of its Standard %s arrive as a pull request", repo.WebURL,
				res.Choices.Standard))
	}
	domains := domainSets[adopted]

	if err := protectRepository(gitCtx, r.Client, provider, repo, view); err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	log.Info("Adopted repository", "url", repo.WebURL, "standard", res.Choices.Standard, "ref", standardRef,
		"domains", domains)
	return r.ready(ctx, unit, status, repo, res.Choices.Standard, standardRef, nil, domains, nil, checks, r.ciImages(),
		modelfacts.FrameworkEntry(res.Entries).ReadsOperations, fmt.Sprintf("Adopted repository %s", repo.WebURL))
}

// adoptionDomains are the sets of Domains an adoption tries the Standard
// with (model.AdoptionDomains): a name in the identity's scaffoldedFrom is a
// Domain when the project's catalog has a Domain by that name.
func (r *UnitReconciler) adoptionDomains(ctx context.Context, ns string, scaffoldedFrom,
	systemDomains []string) ([][]string, error) {
	domains := map[string]bool{}
	for _, pinned := range scaffoldedFrom {
		name, _, _ := strings.Cut(pinned, "@")
		if _, seen := domains[name]; seen {
			continue
		}
		found, err := r.lookup(ctx, ns, name, &factoryv1beta1.Domain{})
		if err != nil {
			return nil, err
		}
		domains[name] = found
	}
	return model.AdoptionDomains(scaffoldedFrom, func(name string) bool { return domains[name] }, systemDomains), nil
}

// ready records a finished scaffold in repo, which counts as the project's
// from here on (madeIn). From here on the factory only reports.
// standardRef is the ref the Standard's files on main are at: the one the
// scaffold pinned, or the one an adopted repository was checked against; empty
// records no Standard. checks is when CI runs the full check as the scaffold
// rendered the Standard's files; empty reads as EveryChange. images are the
// CI images the Standard's files were rendered with (#284): the operator's
// for a scaffold or an adopted repository checked against them, and, for a
// recovered scaffold, the ones its commit names (#287). readsOperations says the Framework
// rendered spec.operations into the repository (#1209): only then is the
// block recorded, so a Framework that doesn't read it never reports it
// applied.
func (r *UnitReconciler) ready(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus, repo ports.Repository, standard, standardRef string, from, domains []string,
	connectors []string, checks string, images model.CIImages, readsOperations bool,
	message string) (ctrl.Result, error) {
	if err := r.leaveOldPlace(ctx, unit, status); err != nil {
		return r.retry(ctx, unit, status, factoryv1beta1.ConditionScaffolded, err)
	}
	status.Phase = factoryv1beta1.UnitReady
	status.RepositoryURL = repo.WebURL
	status.ScaffoldedPlace = &factoryv1beta1.UnitPlace{Repository: unit.Repository(), Path: unit.Path()}
	status.ScaffoldedFrom = from
	status.ScaffoldedDomains = domains
	if standard != "" && standardRef != "" {
		status.Standard = &factoryv1beta1.UnitStandardStatus{Name: standard, Ref: standardRef,
			Checks: factoryv1beta1.ChecksMode(checks), CIImages: ciImagesRecord(images)}
	}
	status.AppliedConnectors = slices.Clone(connectors)
	// The scaffold that just applied them says so at once, not at the next
	// reconcile.
	reportConnectorsApplied(unit, status)
	// The commit an earlier attempt pushed doesn't say its operations, so a
	// recovered scaffold records the block as it is now.
	status.Operations = nil
	if readsOperations {
		status.Operations = operationsStatus(specOperations(unit))
	}
	// A scaffold renders no callers: they come by the first operations update.
	status.Callers = nil
	r.reportOperationsApplied(unit, status, "")
	r.condition(unit, status, factoryv1beta1.ConditionScaffolded, metav1.ConditionTrue,
		factoryv1beta1.ReasonScaffolded, message)
	// With Ready, so no reader sees one without the other (#806); the Bundle
	// may name the Deployment, and is in the status being written.
	r.reportImageBuildable(ctx, withBundle(unit, status.Bundle), status)
	// The scaffold's push starts CI; read its result like every later reconcile
	// does. A status write alone doesn't reconcile the Unit again.
	return ctrl.Result{RequeueAfter: hostRecheck(ctx, r.checksRecheck())}, r.writeStatus(ctx, unit, status)
}

// showScaffolding writes the Scaffolding phase, unless the status already
// shows it.
func (r *UnitReconciler) showScaffolding(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) error {
	if status.Phase == factoryv1beta1.UnitScaffolding {
		return nil
	}
	status.Phase = factoryv1beta1.UnitScaffolding
	r.condition(unit, status, factoryv1beta1.ConditionScaffolded, metav1.ConditionFalse,
		factoryv1beta1.ReasonScaffolding, "Creating the repository and rendering the templates")
	return r.writeStatus(ctx, unit, status)
}

// fail stops the Unit with a reason a person has to act on.
func (r *UnitReconciler) fail(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus, condType, reason, message string) (ctrl.Result, error) {
	logf.FromContext(ctx).Info("Could not scaffold Unit", "reason", reason, "message", message)
	status.Phase = factoryv1beta1.UnitFailed
	r.condition(unit, status, condType, metav1.ConditionFalse, reason, message)
	return ctrl.Result{}, r.writeStatus(ctx, unit, status)
}

// retry records a Git error that may pass, and returns it so the attempt is
// repeated with backoff.
func (r *UnitReconciler) retry(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus, condType string, cause error) (ctrl.Result, error) {
	r.condition(unit, status, condType, metav1.ConditionFalse, factoryv1beta1.ReasonGitError,
		cause.Error()+"; retrying")
	if err := r.writeStatus(ctx, unit, status); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, cause
}

func (r *UnitReconciler) condition(unit *factoryv1beta1.Unit, status *factoryv1beta1.UnitStatus,
	condType string, s metav1.ConditionStatus, reason, message string) {
	setCondition(&status.Conditions, unit.Generation, condType, s, reason, message)
}

// ciImages are the toolchain images the operator renders a scaffold, an
// adoption and the files a Standard update brings with: its own, each one it
// was given none of the release's (#284).
func (r *UnitReconciler) ciImages() model.CIImages {
	return r.CIImages.OrDefault()
}

// scaffoldedCIImages are the toolchain images the repository's Standard files
// were last rendered with, as status.standard.ciImages records them; none
// recorded, or no Standard, reads as model.LegacyCIImages (#284).
func scaffoldedCIImages(status *factoryv1beta1.UnitStatus) model.CIImages {
	if status.Standard == nil {
		return model.LegacyCIImages()
	}
	return recordedCIImages(status.Standard.CIImages)
}

// recordedCIImages are the images a status record names, each it leaves
// empty model.LegacyCIImages' (#284).
func recordedCIImages(images *factoryv1beta1.CIImages) model.CIImages {
	var c model.CIImages
	if images != nil {
		c = model.CIImages{Go: images.Go, Base: images.Base}
	}
	return c.OrLegacy()
}

// ciImagesRecord is images as a status records them.
func ciImagesRecord(images model.CIImages) *factoryv1beta1.CIImages {
	return &factoryv1beta1.CIImages{Go: images.Go, Base: images.Base}
}

// resolveLicense is the license the Unit's repository carries: its own
// spec.license, else its Project's, the Project read by its namespace's name
// (#1788). A Project that is missing leaves only the Unit's, with the
// namespace as the holder; the namespace is the Project's name.
func (r *UnitReconciler) resolveLicense(ctx context.Context,
	unit *factoryv1beta1.Unit) (scaffold.License, error) {
	var project factoryv1beta1.Project
	found, err := r.lookup(ctx, unit.Namespace, unit.Namespace, &project)
	if err != nil {
		return scaffold.License{}, fmt.Errorf("reading Project %s: %w", unit.Namespace, err)
	}
	var holder *factoryv1beta1.Project
	if found {
		holder = &project
	}
	return modelfacts.License(unit, holder, time.Now()), nil
}

// scaffoldedLicense is the license the Unit's repository carries: the
// id its .thopus.yaml on main records, with the holder and the year as a
// scaffold resolves them. An update renders with it, never with spec.license
// as it stands: changing the setting after the scaffold rewrites nothing
// (docs/plans/done/license.md, decision 5), so a layer writing LICENSE collides
// only while the repository holds the operator's. A repository recording no
// id, or none from before the identity file, carries none.
func (r *UnitReconciler) scaffoldedLicense(ctx, gitCtx context.Context, git *gitAccess,
	unit *factoryv1beta1.Unit) (scaffold.License, error) {
	files, _, err := git.provider.ReadFiles(gitCtx, git.provider.Repository(unit.Repository()), ports.DefaultBranch,
		[]string{scaffold.IdentityPath})
	if err != nil {
		return scaffold.License{}, err
	}
	f, ok := files[scaffold.IdentityPath]
	if !ok {
		return scaffold.License{}, nil
	}
	identity, err := scaffold.ParseIdentity(f.Data)
	if err != nil {
		return scaffold.License{}, fmt.Errorf("reading %s: %w", scaffold.IdentityPath, err)
	}
	if identity.License == "" {
		return scaffold.License{}, nil
	}
	license, err := r.resolveLicense(ctx, unit)
	if err != nil {
		return scaffold.License{}, err
	}
	license.ID = identity.License
	return license, nil
}

// withBundle is a copy of the Unit carrying bundle as its status.bundle,
// for reading its choices before the status that records them is written.
func withBundle(unit *factoryv1beta1.Unit, bundle *factoryv1beta1.UnitBundleStatus) *factoryv1beta1.Unit {
	view := unit.DeepCopy()
	view.Status.Bundle = bundle.DeepCopy()
	return view
}

// movedSince reports whether a move changed the Unit's place since status
// records its scaffold.
func movedSince(unit *factoryv1beta1.Unit, status *factoryv1beta1.UnitStatus) bool {
	p := status.ScaffoldedPlace
	return p != nil && (p.Repository != unit.Repository() || p.Path != unit.Path())
}

// reshapeRound is the round of the reshape the Unit names, 0 for none.
func reshapeRound(unit *factoryv1beta1.Unit) int32 {
	if unit.Spec.Reshape == nil {
		return 0
	}
	return unit.Spec.Reshape.Round
}
