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
	"io"
	"slices"
	"strings"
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

// Units that share a repository (docs/plans/done/ontology.md, step 2; #270).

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
// "" when it can. waitFor names a Unit that took the repository first and is
// not scaffolded yet (model.WaitsFor), which the scaffold waits for.
func (r *UnitReconciler) placeConflict(ctx context.Context, unit, view *factoryv1beta1.Unit) (reason, message,
	waitFor string, err error) {
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(unit.Namespace)); err != nil {
		return "", "", "", err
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
	self := placedUnit(unit, view)
	reason, message = model.PlaceConflict(self, others)
	switch reason {
	case model.PlaceOverlaps:
		reason = factoryv1beta1.ReasonPlaceOverlaps
	case model.StackDiffers:
		reason = factoryv1beta1.ReasonStackDiffers
	}
	if unit.Path() != "" {
		waitFor = model.WaitsFor(self, others)
	}
	return reason, message, waitFor, nil
}

// placeWait is how long a later Unit of a shared repository waits for the
// one that took it first before it looks again.
const placeWait = 5 * time.Second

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
			// #659: the root says whether the folder has the Standard's files.
			root, err := scaffold.ParseIdentity(onMain[scaffold.IdentityPath].Data)
			self.OwnStandard = true
			status.StandardInFolder = err == nil && slices.Contains(root.Units, self)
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
	if err := r.recordScaffoldedCalls(ctx, unit, status, render, modelfacts.FrameworkEntry(res.Entries)); err != nil {
		return ctrl.Result{}, err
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
	status.StandardInFolder = res.Choices.Standard != ""
	log.Info("Scaffolded Unit into its folder", "url", repo.WebURL, "path", unit.Path(), "files", len(files),
		"first", first)
	return r.ready(ctx, unit, status, repo, res.Choices.Standard,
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
	return r.ready(ctx, unit, status, repo, standard, model.ScaffoldedRef(id.ScaffoldedFrom, standard), id.ScaffoldedFrom,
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

// standardFiles is which of its Standard's files the Unit's updates keep,
// keeper being the Unit that keeps its repository's root (#659).
func standardFiles(unit *factoryv1beta1.Unit, status *factoryv1beta1.UnitStatus, keeper string) scaffold.StandardFiles {
	switch {
	case unit.Path() == "" || !status.StandardInFolder:
		return scaffold.StandardAsRendered
	case keeper == unit.Name:
		return scaffold.StandardRootAndFolder
	}
	return scaffold.StandardFolder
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

// unitView is a Git host as a Unit in a folder of a shared repository sees
// it (#270). Each issue the Unit files carries the label unit/<name>, and a
// list of issues holds only those that do, so its Crew, Tasks and planner
// never take, count or close another Unit's. Its milestones and tags are
// its folder's: titled and named <path>/<name> on the host, and seen as
// <name>, so a release v1.2.0 is the milestone and the tag
// <path>/v1.2.0, beside another Unit's v1.2.0, and the release rules read
// versions as they do for a Unit at its repository's root.
type unitView struct {
	ports.Provider
	unit, prefix string
}

// forUnit is p as the Unit sees its repository: unitView for a Unit in a
// folder, p itself for one at its repository's root.
func forUnit(p ports.Provider, unit *factoryv1beta1.Unit) ports.Provider {
	if unit.Path() == "" {
		return p
	}
	if u, ok := p.(unitView); ok {
		p = u.Provider
	}
	return unitView{Provider: p, unit: unit.Name, prefix: model.UnitTagPrefix(unit.Path())}
}

// Repository is the host's, with the Unit's folder, where its images are:
// <repository>/<path>:v1.2.0, from the release <path>/v1.2.0 (#753).
func (u unitView) Repository(name string) ports.Repository {
	repo := u.Provider.Repository(name)
	repo.Folder = strings.TrimSuffix(u.prefix, "/")
	return repo
}

// CheckAgentAccess is the host's own (ports.AgentAccessChecker), which the
// embedded Provider hides: a host without one always mints (#685).
func (u unitView) CheckAgentAccess() error {
	if checker, ok := u.Provider.(ports.AgentAccessChecker); ok {
		return checker.CheckAgentAccess()
	}
	return nil
}

// OperatorOpensPullRequests is the host's own
// (ports.OperatorOpensPullRequests), which the embedded Provider hides: on
// a host that doesn't say, agents open them (#369).
func (u unitView) OperatorOpensPullRequests() bool { return operatorOpensPullRequests(u.Provider) }

// operatorOpensPullRequests reports whether host's agents can't open a
// pull request, so the operator's account does.
func operatorOpensPullRequests(host any) bool {
	h, ok := host.(ports.OperatorOpensPullRequests)
	return ok && h.OperatorOpensPullRequests()
}

// readAccess is host's ports.ReadAccess, and whether it has one, seen
// through a folder Unit's view of it, which hides it (#685).
func readAccess(host any) (ports.ReadAccess, bool) {
	if u, ok := host.(unitView); ok {
		host = u.Provider
	}
	reader, ok := host.(ports.ReadAccess)
	return reader, ok
}

// agentAccounts is host's ports.AgentAccounts, and whether it has one, seen
// through a folder Unit's view of it, which hides it.
func agentAccounts(host any) (ports.AgentAccounts, bool) {
	if u, ok := host.(unitView); ok {
		host = u.Provider
	}
	accounts, ok := host.(ports.AgentAccounts)
	return accounts, ok
}

// own is the host's name of the Unit's milestone or tag name.
func (u unitView) own(name string) string { return u.prefix + name }

// seen is how the Unit sees the host's milestone or tag name, and whether
// it is the Unit's at all.
func (u unitView) seen(name string) (string, bool) {
	rest, ok := strings.CutPrefix(name, u.prefix)
	return rest, ok && rest != "" && !strings.Contains(rest, "/")
}

// ownIssue says the issue is the Unit's, and shows its milestone as the
// Unit sees it.
func (u unitView) ownIssue(i *ports.Issue) bool {
	if title, ok := u.seen(i.MilestoneTitle); ok {
		i.MilestoneTitle = title
	} else if i.MilestoneTitle != "" {
		i.Milestone, i.MilestoneTitle, i.MilestoneDue = 0, "", time.Time{}
	}
	return slices.Contains(i.Labels, model.UnitLabel(u.unit))
}

func (u unitView) CreateIssue(ctx context.Context, repo ports.Repository, title, body string, labels []string,
	milestone int64) (ports.Issue, error) {
	l := model.UnitIssueLabel(u.unit)
	if err := u.EnsureLabels(ctx, repo, []ports.Label{{Name: l.Name, Color: l.Color,
		Description: l.Description}}); err != nil {
		return ports.Issue{}, err
	}
	if !slices.Contains(labels, l.Name) {
		labels = append(slices.Clone(labels), l.Name)
	}
	issue, err := u.Provider.CreateIssue(ctx, repo, title, body, labels, milestone)
	u.ownIssue(&issue)
	return issue, err
}

func (u unitView) ListIssues(ctx context.Context, repo ports.Repository, label string) ([]ports.Issue, error) {
	issues, err := u.Provider.ListIssues(ctx, repo, label)
	return slices.DeleteFunc(issues, func(i ports.Issue) bool { return !u.ownIssue(&i) }), err
}

func (u unitView) ListClosedIssues(ctx context.Context, repo ports.Repository, limit int) ([]ports.Issue, error) {
	issues, err := u.Provider.ListClosedIssues(ctx, repo, limit)
	return slices.DeleteFunc(issues, func(i ports.Issue) bool { return !u.ownIssue(&i) }), err
}

func (u unitView) GetIssue(ctx context.Context, repo ports.Repository, number int) (ports.Issue, error) {
	issue, err := u.Provider.GetIssue(ctx, repo, number)
	u.ownIssue(&issue)
	return issue, err
}

func (u unitView) MilestoneIssues(ctx context.Context, repo ports.Repository, id int64) ([]ports.Issue, error) {
	issues, err := u.Provider.MilestoneIssues(ctx, repo, id)
	for i := range issues {
		u.ownIssue(&issues[i])
	}
	return issues, err
}

func (u unitView) EnsureMilestone(ctx context.Context, repo ports.Repository, title, description string) (int64,
	error) {
	return u.Provider.EnsureMilestone(ctx, repo, u.own(title), description)
}

func (u unitView) CreateMilestone(ctx context.Context, repo ports.Repository, title, description string,
	due time.Time) (ports.Milestone, error) {
	m, err := u.Provider.CreateMilestone(ctx, repo, u.own(title), description, due)
	m.Title, _ = u.seen(m.Title)
	return m, err
}

func (u unitView) ListMilestones(ctx context.Context, repo ports.Repository) ([]ports.Milestone, error) {
	ms, err := u.Provider.ListMilestones(ctx, repo)
	return u.ownMilestones(ms), err
}

func (u unitView) ListAllMilestones(ctx context.Context, repo ports.Repository) ([]ports.Milestone, error) {
	ms, err := u.Provider.ListAllMilestones(ctx, repo)
	return u.ownMilestones(ms), err
}

// ownMilestones keeps the Unit's milestones of ms, titled as it sees them.
func (u unitView) ownMilestones(ms []ports.Milestone) []ports.Milestone {
	out := ms[:0:0]
	for _, m := range ms {
		if title, ok := u.seen(m.Title); ok {
			m.Title = title
			out = append(out, m)
		}
	}
	return out
}

func (u unitView) GetTag(ctx context.Context, repo ports.Repository, tag string) (string, error) {
	return u.Provider.GetTag(ctx, repo, u.own(tag))
}

func (u unitView) CreateTag(ctx context.Context, repo ports.Repository, tag, commit, message string) error {
	return u.Provider.CreateTag(ctx, repo, u.own(tag), commit, message)
}

// TagRuns are the runs the push of the Unit's tag started: a Crew's last
// release names v1.2.0 as the Unit sees it, and CI ran on <path>/v1.2.0
// (#538: the Crew of a Unit in a folder found no run of its release).
func (u unitView) TagRuns(ctx context.Context, repo ports.Repository, tag, commit string) ([]ports.WorkflowRun, error) {
	return u.Provider.TagRuns(ctx, repo, u.own(tag), commit)
}

func (u unitView) GetRelease(ctx context.Context, repo ports.Repository, tag string) (*ports.Release, error) {
	release, err := u.Provider.GetRelease(ctx, repo, u.own(tag))
	if release != nil {
		release.Tag, _ = u.seen(release.Tag)
	}
	return release, err
}

func (u unitView) ReadSource(ctx context.Context, repo ports.Repository, tag string,
	fn func(ports.SourceFile, io.Reader) error) error {
	return u.Provider.ReadSource(ctx, repo, u.own(tag), fn)
}
