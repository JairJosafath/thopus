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

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// problemWorkspaceMessage is the message of every commit the operator makes on a
// Problem repository's main.
const problemWorkspaceMessage = "Update the problem, the model and the catalog for the planner\n"

// problemIssuesTimeout bounds reading one Unit's open issues, so a few
// unreachable hosts don't stall the Problem.
const problemIssuesTimeout = 30 * time.Second

// problemGitSecret names the Secret holding the Git credentials of Problem problem's bot.
func problemGitSecret(problem string) string { return model.ProblemRepository(problem) + "-git" }

// errNeedsInput says what the person has to make before the Problem can go on,
// in one sentence for the NeedsInput condition.
type errNeedsInput struct{ sentence string }

func (e errNeedsInput) Error() string { return e.sentence }

// errWaitsForRemoval says what has to go before the Problem can go on, when it
// goes by itself: nobody has to do anything (#922).
type errWaitsForRemoval struct{ sentence string }

func (e errWaitsForRemoval) Error() string { return e.sentence }

// inTheWay returns the error for obj, named what, that has a name the Problem
// needs: errWaitsForRemoval while it is being removed, and errNeedsInput with
// fix, what a person does about it, when nothing removes it. One still there
// after model.RemovalTimeout is a person's to clear too.
func (r *ProblemReconciler) inTheWay(problem *factoryv1beta1.Problem, obj client.Object, what, fix string) error {
	since, going := removedSince(problem, obj)
	switch {
	case !going:
		return errNeedsInput{fix}
	case r.now().Sub(since) >= model.RemovalTimeout:
		return errNeedsInput{fmt.Sprintf("%s in namespace %s has a name the Problem needs, and should have been removed "+
			"more than %d minutes ago: delete it, or take off the finalizer that holds it, so the Problem can go on",
			what, problem.Namespace, int(model.RemovalTimeout.Minutes()))}
	}
	return errWaitsForRemoval{fmt.Sprintf("%s has a name the Problem needs and is being removed: "+
		"the Problem goes on by itself once it is gone", what)}
}

// removedSince returns since when obj is being removed, and false when nothing
// removes it. The children of a deleted Problem have no deletionTimestamp until
// the garbage collector comes to them, and a Problem made again under that name
// meets them: they were due to go before it was made.
func removedSince(problem *factoryv1beta1.Problem, obj client.Object) (time.Time, bool) {
	if at := obj.GetDeletionTimestamp(); !at.IsZero() {
		return at.Time, true
	}
	owner := metav1.GetControllerOf(obj)
	if owner == nil || owner.Kind != "Problem" || owner.Name != problem.Name || owner.UID == problem.UID {
		return time.Time{}, false
	}
	gv, err := schema.ParseGroupVersion(owner.APIVersion)
	return problem.CreationTimestamp.Time, err == nil && gv.Group == factoryv1beta1.GroupVersion.Group
}

// problemGit reads the Problem's GitProvider and its credentials. A missing one is
// errNeedsInput, naming it.
func (r *ProblemReconciler) problemGit(ctx context.Context, problem *factoryv1beta1.Problem) (interface {
	ports.GitHost
	ports.AgentAccess
}, error) {
	name := problem.Spec.GitProviderRef.Name
	var provider factoryv1beta1.GitProvider
	err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: name}, &provider)
	if apierrors.IsNotFound(err) {
		return nil, errNeedsInput{fmt.Sprintf("GitProvider %s is missing: make it in namespace %s, "+
			"or name another in spec.gitProviderRef, so the Problem has a repository to plan in", name, problem.Namespace)}
	}
	if err != nil {
		return nil, err
	}
	creds, secret, found, err := readProviderSecret(ctx, r.APIReader, &provider)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errNeedsInput{fmt.Sprintf("Secret %s of GitProvider %s is missing: make it with the Git host's "+
			"username and token, so the Problem has a repository to plan in", provider.Spec.CredentialsSecretRef.Name, name)}
	}
	cfg := modelfacts.Config(&provider, creds)
	cfg.Secret = secret
	return r.Git.Provider(cfg)
}

// prepareWorkspace makes the Problem's repository and its bot the first time,
// and brings main's problem.md, model/ and PLANNER.md up to date. It writes
// nothing when main already holds them as they are. It returns the
// repository's web address.
func (r *ProblemReconciler) prepareWorkspace(ctx context.Context, problem *factoryv1beta1.Problem) (string, error) {
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return "", err
	}
	ws, err := r.gatherWorkspace(ctx, problem)
	if err != nil {
		return "", err
	}
	recordSuggestions(ctx, problem, ws.Suggestions, slices.ContainsFunc(ws.Units,
		func(c model.WorkspaceUnit) bool { return c.IssuesUnread }))
	r.recordFailed(ctx, problem, ws.Failed, slices.ContainsFunc(ws.Units,
		func(c model.WorkspaceUnit) bool { return c.IssuesUnread }))
	rendered, err := model.ProblemWorkspaceFiles(ws)
	if err != nil {
		return "", err
	}
	files := scaffold.Tree{}
	for p, data := range rendered {
		files[p] = scaffold.File{Data: []byte(data)}
	}

	repoName := model.ProblemRepository(problem.Name)
	var clash factoryv1beta1.Unit
	if err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: repoName}, &clash); err == nil {
		return "", r.inTheWay(problem, &clash, "Unit "+repoName, fmt.Sprintf("Unit %s has the repository the Problem "+
			"needs: rename the Problem, so its repository %s is its own", repoName, repoName))
	} else if !apierrors.IsNotFound(err) {
		return "", err
	}

	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	repo, err := ensureProblemRepository(gitCtx, provider, problem)
	if _, taken := needsInputSentence(err); taken {
		if err := r.leaveRepository(ctx, gitCtx, provider, problem, ports.Repository{}); err != nil {
			return "", err
		}
		problem.Status.RepositoryURL = ""
	}
	if err != nil {
		return "", err
	}
	if err := r.leaveRepository(ctx, gitCtx, provider, problem, repo); err != nil {
		return "", err
	}
	if err := writeWorkspace(gitCtx, provider, repo, files); err != nil {
		return "", err
	}
	if problem.Status.RepositoryURL != repo.WebURL {
		// Only the operator writes main; the bot pushes plan branches. Protected
		// before the bot exists, so it never could, and again when the
		// repository moved to another GitProvider.
		if err := provider.ProtectBranch(gitCtx, repo, ports.DefaultBranch,
			ports.BranchRule{OperatorPushes: true}); err != nil {
			return "", fmt.Errorf("protecting %s: %w", ports.DefaultBranch, err)
		}
		// It holds plans, which nothing runs. A planner inside goes on without it;
		// nobody outside gets access before it is done (givePlannerAccess).
		if err := provider.DisableCI(gitCtx, repo); err != nil {
			logf.FromContext(ctx).Info("Could not turn the planning repository's CI off", "url", repo.WebURL, "error", err.Error())
		}
	}
	if err := r.holdForBot(ctx, problem); err != nil {
		return "", err
	}
	user, stale, err := claimAgentAccount(gitCtx, r.APIReader, provider, repo, problem.Namespace,
		model.ProblemRepository(problem.Name), problemGitSecret(problem.Name))
	if err == nil {
		_, err = ensureAgentSecret(ctx, r.Client, r.APIReader, problem, problemGitSecret(problem.Name),
			map[string]string{factoryv1beta1.LabelProject: problem.Namespace, factoryv1beta1.LabelProblem: problem.Name},
			map[string]string{"repository": repo.CloneURL}, r.now(), stale,
			func() (ports.Credentials, error) { return provider.EnsureAgentAccess(gitCtx, repo, user) })
	}
	if refused, ok := errors.AsType[*ports.AgentAccessUnavailable](err); ok {
		return "", errNeedsInput{refused.Message}
	}
	if err != nil {
		return "", err
	}
	return repo.WebURL, nil
}

// problemBotFinalizer keeps a Problem until the operator deleted its bot on the
// Git host.
const problemBotFinalizer = "factory.thopus.io/problem-bot"

// holdForBot puts problemBotFinalizer on the Problem before it has a bot, so its
// deletion waits for deleteBot.
func (r *ProblemReconciler) holdForBot(ctx context.Context, problem *factoryv1beta1.Problem) error {
	return r.setFinalizer(ctx, problem, problemBotFinalizer, true)
}

// setFinalizer puts finalizer on the Problem, or takes it off.
func (r *ProblemReconciler) setFinalizer(ctx context.Context, problem *factoryv1beta1.Problem, finalizer string, on bool) error {
	if controllerutil.ContainsFinalizer(problem, finalizer) == on {
		return nil
	}
	// Patching only the metadata of a copy keeps problem's status for its own
	// patch. The patch is locked: the status patch takes its version (#199).
	held := problem.DeepCopy()
	if on {
		controllerutil.AddFinalizer(held, finalizer)
	} else {
		controllerutil.RemoveFinalizer(held, finalizer)
	}
	if err := r.Patch(ctx, held, client.MergeFromWithOptions(problem, client.MergeFromWithOptimisticLock{})); err != nil {
		if apierrors.IsConflict(err) {
			return fmt.Errorf("%w: %w", errStaleProblem, err)
		}
		return err
	}
	problem.Finalizers, problem.ResourceVersion = held.Finalizers, held.ResourceVersion
	return nil
}

// botDeleteRetry is how often a deleted Problem tries again to delete its bot
// on a Git host that refused or didn't answer.
const botDeleteRetry = 30 * time.Second

// Reasons of the Events about a Problem's bot.
const (
	eventBotNotDeleted = "BotNotDeleted"
	eventBotLeft       = "BotLeft"
)

// deleteBot deletes the bot of a Problem being deleted from its Git host, then
// lets the Problem go. Its repository and the model it made stay (B16). With
// its GitProvider or credentials gone there is no host to reach, and the bot
// is left. A host that fails the delete is tried again until the namespace is
// terminating or BotDeleteTimeout has passed since the deletion; then the bot
// is left too.
func (r *ProblemReconciler) deleteBot(ctx context.Context, problem *factoryv1beta1.Problem) (ctrl.Result, error) {
	if !controllerutil.ContainsFinalizer(problem, problemBotFinalizer) {
		return ctrl.Result{}, nil
	}
	log := logf.FromContext(ctx)
	user := model.AgentUsername(problem.Namespace, model.ProblemRepository(problem.Name))
	provider, err := r.problemGit(ctx, problem)
	if sentence, unreachable := needsInputSentence(err); unreachable {
		r.leaveBot(ctx, problem, user, sentence)
	} else if err != nil {
		return ctrl.Result{}, err
	} else {
		gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
		repo := provider.Repository(problemRepository(problem))
		// Only the Problem's own: another holder may have the first name.
		own, err := findAgentAccount(gitCtx, provider, repo, problem.Namespace, model.ProblemRepository(problem.Name))
		if err == nil && own != "" {
			user = own
			err = provider.RemoveAgentAccess(gitCtx, repo, own)
		}
		cancel()
		if refused, ok := errors.AsType[*ports.AgentAccessUnavailable](err); ok {
			// Not an account the operator made: nobody is told to delete it.
			log.Info("Left an account that isn't the operator's on the Git host", "user", user, "reason", refused.Message)
			r.event(problem, corev1.EventTypeWarning, eventBotLeft, "LeaveBot", fmt.Sprintf(
				"Left account %s on the Git host as it is: %s.", user, refused.Message))
		} else if err == nil {
			log.Info("Ended the access of the Problem's bot", "user", user)
		} else if why := r.giveUpOnBot(ctx, problem); why != "" {
			r.leaveBot(ctx, problem, user, fmt.Sprintf("deleting it failed (%v), and %s", err, why))
		} else {
			deadline := problem.DeletionTimestamp.Add(r.botDeleteTimeout())
			log.Info("Could not delete the Problem's bot; trying again", "user", user, "error", err.Error(),
				"until", deadline.UTC().Format(time.RFC3339))
			r.event(problem, corev1.EventTypeWarning, eventBotNotDeleted, "DeleteBot", fmt.Sprintf(
				"Could not delete bot %s on the Git host: %v. Trying again until %s, then the bot is left there.",
				user, err, deadline.UTC().Format(time.RFC3339)))
			return ctrl.Result{RequeueAfter: min(botDeleteRetry, max(time.Until(deadline), time.Second))}, nil
		}
	}
	orig := problem.DeepCopy()
	controllerutil.RemoveFinalizer(problem, problemBotFinalizer)
	return ctrl.Result{}, client.IgnoreNotFound(r.Patch(ctx, problem, client.MergeFrom(orig)))
}

// giveUpOnBot says why a deleted Problem stops trying to delete its bot: its
// namespace is terminating, or BotDeleteTimeout has passed. It is empty while
// the Problem should try again.
func (r *ProblemReconciler) giveUpOnBot(ctx context.Context, problem *factoryv1beta1.Problem) string {
	// An operator with only namespaced RBAC can't read the Namespace; the
	// timeout still bounds its wait.
	var ns corev1.Namespace
	if err := r.APIReader.Get(ctx, client.ObjectKey{Name: problem.Namespace}, &ns); err == nil &&
		(!ns.DeletionTimestamp.IsZero() || ns.Status.Phase == corev1.NamespaceTerminating) {
		return fmt.Sprintf("namespace %s is terminating", problem.Namespace)
	}
	if time.Since(problem.DeletionTimestamp.Time) >= r.botDeleteTimeout() {
		return fmt.Sprintf("the Problem has waited %s for it", r.botDeleteTimeout())
	}
	return ""
}

// leaveBot logs and records that the deleted Problem goes without deleting its
// bot on the Git host, and why.
func (r *ProblemReconciler) leaveBot(ctx context.Context, problem *factoryv1beta1.Problem, user, reason string) {
	logf.FromContext(ctx).Info("Left the Problem's bot on the Git host", "user", user, "reason", reason)
	r.event(problem, corev1.EventTypeWarning, eventBotLeft, "LeaveBot", fmt.Sprintf(
		"Left bot %s on the Git host: %s. Delete the user there by hand.", user, reason))
}

// writeWorkspace puts files on main: as its first commit in an empty
// repository, else as one more commit when any of them differs.
func writeWorkspace(ctx context.Context, provider ports.GitHost, repo ports.Repository,
	files scaffold.Tree) error {
	author := ports.Signature{Name: scaffold.AuthorName, Email: scaffold.AuthorEmail, When: time.Now()}
	commits, err := provider.History(ctx, repo, 1)
	if err != nil {
		return err
	}
	if len(commits) == 0 {
		_, err := provider.PushInitialCommit(ctx, repo, files, problemWorkspaceMessage, author)
		return err
	}
	current, head, err := provider.ReadFiles(ctx, repo, ports.DefaultBranch, model.WorkspaceFiles)
	if err != nil {
		return err
	}
	if maps.EqualFunc(current, files, func(a, b scaffold.File) bool { return string(a.Data) == string(b.Data) }) {
		return nil
	}
	_, err = provider.PushDefaultBranch(ctx, repo, head, files, nil, problemWorkspaceMessage, author)
	if errors.Is(err, ports.ErrEmptyChange) {
		return nil
	}
	return err
}

// problemPersonPaths are the paths the Problem's Git host takes from no agent
// (model.CI's PersonPaths, #756); none while its GitProvider is missing,
// which problemGit reports.
func (r *ProblemReconciler) problemPersonPaths(ctx context.Context, problem *factoryv1beta1.Problem) ([]string, error) {
	var provider factoryv1beta1.GitProvider
	key := client.ObjectKey{Namespace: problem.Namespace, Name: problem.Spec.GitProviderRef.Name}
	if err := r.Get(ctx, key, &provider); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	ci, err := modelfacts.CI(&provider)
	return ci.PersonPaths, err
}

// gatherWorkspace reads what the planner needs: the Problem, the namespace's
// story, its catalog and its Units' open issues.
func (r *ProblemReconciler) gatherWorkspace(ctx context.Context, problem *factoryv1beta1.Problem) (model.ProblemWorkspace, error) {
	status := &problem.Status
	roundRuns := status.Round > 0 && !roundOver(status)
	ws := model.ProblemWorkspace{
		Problem:             problem.Name,
		Idea:                problem.Spec.Idea,
		Prompts:             model.WorkspacePrompts(problemPrompts(problem), int(status.RoundPrompts), roundRuns),
		PromptsPlanned:      int(status.PromptsPlanned),
		IdeaPlanned:         ideaPlanned(status),
		WholeAsked:          model.WholeAskedBefore(roundsAsked(status)),
		Namespace:           problem.Namespace,
		GitProvider:         problem.Spec.GitProviderRef.Name,
		Tended:              modelTended(status.Tended),
		Tending:             roundRuns && tending(status),
		SpecParallel:        problem.Spec.Parallel,
		Cadence:             problemModelCadence(problem),
		PromptParallel:      status.Parallel,
		PromptParallelRound: status.ParallelRound,
		Autopilot:           model.AutopilotMode(problem.Spec.Autopilot),
		Reshapes:            modelReshapes(status),
	}
	if !ws.Tending {
		ws.Requests = model.WorkspaceRequests(modelRequests(status.Requests), status.RoundRequests, roundRuns)
	}
	for _, entry := range problem.Spec.Releases {
		ws.Releases = append(ws.Releases, model.WorkspaceRelease{Unit: entry.Unit,
			Repository: entry.GitHub.Repository, TagPrefix: entry.TagPrefix})
	}
	var err error
	if ws.TemplateDrafts, err = r.draftsTemplates(ctx, problem.Namespace); err != nil {
		return ws, err
	}
	if ws.PersonPaths, err = r.problemPersonPaths(ctx, problem); err != nil {
		return ws, err
	}
	if ws.Objects, _, err = problemUnits(ctx, r.Client, problem); err != nil {
		return ws, err
	}
	if ws.Catalog, err = installedCatalog(ctx, r.Client, problem.Namespace); err != nil {
		return ws, err
	}
	if ws.Bundles, err = installedBundles(ctx, r.Client, problem.Namespace); err != nil {
		return ws, err
	}
	if ws.Environments, err = projectEnvironments(ctx, r.Client, problem.Namespace); err != nil {
		return ws, err
	}
	ws.ClusterPeople = r.ClusterPeople
	if ws.AWSAccount, err = r.shipsToAWS(ctx, problem.Namespace); err != nil {
		return ws, err
	}
	if ws.Preferences, err = r.problemPreferences(ctx, problem); err != nil {
		return ws, err
	}
	ws.Units, ws.Suggestions, ws.Failed, err = r.unitIssues(ctx, problem)
	return ws, err
}

// unitIssues lists each Unit that has a repository, with its open
// issues, whether a Crew of it tags releases, and the reviewers' suggestions
// and failed issues waiting in the ones the Problem made. Issues that can't be
// read are marked so, not an error: one broken repository doesn't stop the
// Problem, and its suggestions and failed issues are the ones the Problem last saw.
func (r *ProblemReconciler) unitIssues(ctx context.Context, problem *factoryv1beta1.Problem) (
	[]model.WorkspaceUnit, []model.Suggestion, []model.FailedIssue, error) {
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(problem.Namespace)); err != nil {
		return nil, nil, nil, err
	}
	var crews factoryv1beta1.CrewList
	if err := r.List(ctx, &crews, client.InNamespace(problem.Namespace)); err != nil {
		return nil, nil, nil, err
	}
	var taskList factoryv1beta1.TaskList
	if err := r.List(ctx, &taskList, client.InNamespace(problem.Namespace)); err != nil {
		return nil, nil, nil, err
	}
	tasks := issueTasks(taskList.Items)
	released := map[string]bool{}
	for _, crew := range crews.Items {
		if crew.Spec.TagReleases {
			released[crew.Spec.UnitRef.Name] = true
		}
	}
	providers := map[string]interface {
		ports.GitHost
		ports.Issues
	}{}
	var out []model.WorkspaceUnit
	var suggestions []model.Suggestion
	var failed []model.FailedIssue
	changed := changedIssues(problem)
	for _, c := range units.Items {
		if madeIn(&c) == "" {
			continue
		}
		mine := c.Labels[factoryv1beta1.LabelProblem] == problem.Name
		entry := model.WorkspaceUnit{Name: c.Name, Repository: c.Status.RepositoryURL,
			Released: released[c.Name], Checks: string(c.Spec.Checks), Changed: changed[c.Name]}
		issues, err := r.openIssues(ctx, providers, &c)
		if err != nil {
			logf.FromContext(ctx).Info("Could not read a Unit's issues", "unit", c.Name, "error", err.Error())
			entry.IssuesUnread = true
			if mine {
				for _, s := range lastSuggestions(problem, c.Name) {
					s.Repository = repositoryName(&c)
					suggestions = append(suggestions, s)
				}
				failed = append(failed, lastFailed(problem, c.Name)...)
			}
		}
		for _, i := range issues {
			entry.Issues = append(entry.Issues, model.WorkspaceIssue{Number: i.Number, Title: i.Title})
			if mine && model.IsSuggestion(i.Labels, i.Body) {
				suggestions = append(suggestions, waitingSuggestion(&c, i))
			}
			if mine && model.IsFailedIssue(i.Labels) {
				f := failedIssue(c.Name, i.Number, i.Title, i.URL, i.Labels, i.Body, tasks[c.Name])
				if f.Release, err = r.readFailedRelease(ctx, providers[c.Spec.GitProviderRef.Name], &c, i,
					tasks[c.Name]); err != nil {
					// The plan's check reads it again before it closes the step.
					logf.FromContext(ctx).Info("Could not read a release step's milestone", "unit", c.Name,
						"number", i.Number, "error", err.Error())
				}
				if f.ProposalGone, err = r.readGoneProposal(ctx, providers[c.Spec.GitProviderRef.Name], &c,
					i); err != nil {
					// The plan's check reads it again before it retries the change.
					logf.FromContext(ctx).Info("Could not read a Standard change's proposal branch",
						"unit", c.Name, "number", i.Number, "error", err.Error())
				}
				if f.ProposalGone != "" {
					f.Reason = model.ProposalGoneNote(f.ProposalGone) + " " + f.Reason
				}
				failed = append(failed, f)
			}
		}
		out = append(out, entry)
	}
	return out, suggestions, failed, nil
}

// readFailedRelease is failedRelease with the workspace's Git timeout.
func (r *ProblemReconciler) readFailedRelease(ctx context.Context, provider interface {
	ports.GitHost
	ports.Issues
},
	c *factoryv1beta1.Unit, issue ports.Issue, tasks []model.IssueTask) (*model.FailedRelease, error) {
	gitCtx, cancel := context.WithTimeout(ctx, problemIssuesTimeout)
	defer cancel()
	return failedRelease(gitCtx, provider, provider.Repository(madeIn(c)), issue, tasks)
}

// readGoneProposal is goneProposal with the workspace's Git timeout.
func (r *ProblemReconciler) readGoneProposal(ctx context.Context, provider ports.GitHost,
	c *factoryv1beta1.Unit, issue ports.Issue) (string, error) {
	gitCtx, cancel := context.WithTimeout(ctx, problemIssuesTimeout)
	defer cancel()
	return goneProposal(gitCtx, provider, provider.Repository(madeIn(c)), issue)
}

func (r *ProblemReconciler) openIssues(ctx context.Context, providers map[string]interface {
	ports.GitHost
	ports.Issues
},
	c *factoryv1beta1.Unit) ([]ports.Issue, error) {
	name := c.Spec.GitProviderRef.Name
	provider, ok := providers[name]
	if !ok {
		var err error
		if provider, err = providerFor(ctx, r.Client, r.APIReader, r.Git, c.Namespace, name); err != nil {
			return nil, err
		}
		providers[name] = provider
	}
	gitCtx, cancel := context.WithTimeout(ctx, problemIssuesTimeout)
	defer cancel()
	return provider.ListIssues(gitCtx, provider.Repository(madeIn(c)), "")
}

// problemUnits are the Problem's Units as a plan's objects, and the names of
// the namespace's Units of other Problems.
func problemUnits(ctx context.Context, c client.Reader, problem *factoryv1beta1.Problem) (
	[]model.PlanObject, []string, error) {
	var units factoryv1beta1.UnitList
	if err := c.List(ctx, &units, client.InNamespace(problem.Namespace)); err != nil {
		return nil, nil, err
	}
	var own []factoryv1beta1.Unit
	var others []string
	for _, u := range units.Items {
		if u.Spec.ProblemRef.Name == problem.Name {
			own = append(own, u)
		} else {
			others = append(others, u.Name)
		}
	}
	return modelfacts.StoryObjects(modelfacts.Story{Units: own}), others, nil
}

func refName(ref *factoryv1beta1.LocalRef) string {
	if ref == nil {
		return ""
	}
	return ref.Name
}

// installedCatalog reads every catalog entry of the namespace.
func installedCatalog(ctx context.Context, c client.Reader, ns string) ([]model.CatalogEntry, error) {
	in := client.InNamespace(ns)
	var frameworks factoryv1beta1.FrameworkList
	if err := c.List(ctx, &frameworks, in); err != nil {
		return nil, err
	}
	var standards factoryv1beta1.StandardList
	if err := c.List(ctx, &standards, in); err != nil {
		return nil, err
	}
	var computes factoryv1beta1.ComputeList
	if err := c.List(ctx, &computes, in); err != nil {
		return nil, err
	}
	var deployments factoryv1beta1.DeploymentList
	if err := c.List(ctx, &deployments, in); err != nil {
		return nil, err
	}
	var connectors factoryv1beta1.ConnectorList
	if err := c.List(ctx, &connectors, in); err != nil {
		return nil, err
	}
	var domains factoryv1beta1.DomainList
	if err := c.List(ctx, &domains, in); err != nil {
		return nil, err
	}
	return modelfacts.Catalog(modelfacts.Objects{Frameworks: frameworks.Items, Standards: standards.Items,
		Computes: computes.Items, Deployments: deployments.Items, Connectors: connectors.Items,
		Domains: domains.Items}), nil
}

// installedBundles reads the namespace's Bundles, each as the entry names it
// picks, the way the operator expands a Unit's bundleRef.
func installedBundles(ctx context.Context, c client.Reader, ns string) ([]model.Bundle, error) {
	var bundles factoryv1beta1.BundleList
	if err := c.List(ctx, &bundles, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	return modelfacts.Bundles(bundles.Items), nil
}

// agentTokenExpires is the key of an agent Git Secret that says when its
// token runs out (RFC 3339), for a host whose agent tokens expire, such as a
// GitHub App's installation tokens, which live an hour (#81). The Secret is
// minted again before then.
const agentTokenExpires = "expires"

// agentHolder is the holder of the account the agents of Unit name of a project
// work as, or of the planner's of a Problem, by its repository's name.
func agentHolder(namespace, name string) ports.AgentHolder {
	return ports.AgentHolder{Name: model.AgentHolder(namespace, name), Users: model.AgentUsernames(namespace, name)}
}

// claimAgentAccount returns the account of the Git host that the agents of
// name work as on repo, theirs alone, and whether Secret secret of its token is
// out of date: another account's, or a token the host doesn't take, such as
// once a person deleted the account. On a host whose agents have no account
// (ports.AgentAccounts) the name is AgentUsername's and the Secret isn't.
func claimAgentAccount(ctx context.Context, apiReader client.Reader, access ports.AgentAccess, repo ports.Repository,
	namespace, name, secret string) (user string, stale bool, err error) {
	accounts, ok := agentAccounts(access)
	if !ok {
		return model.AgentUsername(namespace, name), false, nil
	}
	var s corev1.Secret
	if err := apiReader.Get(ctx, client.ObjectKey{Namespace: namespace, Name: secret}, &s); client.IgnoreNotFound(err) != nil {
		return "", false, err
	}
	user, live, err := accounts.ClaimAgentAccount(ctx, repo, agentHolder(namespace, name), ports.Credentials{
		Username: string(s.Data[gitSecretUsernameKey]), Token: string(s.Data[gitSecretTokenKey])})
	return user, !live, err
}

// findAgentAccount is the account claimAgentAccount gave name on repo, "" for
// none.
func findAgentAccount(ctx context.Context, access ports.AgentAccess, repo ports.Repository,
	namespace, name string) (string, error) {
	accounts, ok := agentAccounts(access)
	if !ok {
		return model.AgentUsername(namespace, name), nil
	}
	return accounts.FindAgentAccount(ctx, repo, agentHolder(namespace, name))
}

// ensureAgentSecret returns Secret name holding a bot's Git credentials, owned
// by owner, making the bot with access and the Secret the first time, and
// again when the Secret's data lacks any of extra, such as the repository the
// bot was given. Made again, the Secret's annotationOldTokensBefore says the
// bot's older tokens may still be live, in sandboxes started before now. The
// Secret is read and written without the cache: the operator doesn't watch
// Secrets. A token that runs out (agentTokenExpires) is minted again once
// it is near its end (model.TokenExpiring), and a stale one
// (claimAgentAccount) at once.
func ensureAgentSecret(ctx context.Context, c client.Client, apiReader client.Reader, owner client.Object,
	name string, labels, extra map[string]string, now time.Time, stale bool,
	access func() (ports.Credentials, error)) (string, error) {
	var secret corev1.Secret
	err := apiReader.Get(ctx, client.ObjectKey{Namespace: owner.GetNamespace(), Name: name}, &secret)
	current := !stale && err == nil && len(secret.Data["token"]) > 0 && !model.TokenExpiring(string(secret.Data[agentTokenExpires]), now)
	for k, v := range extra {
		current = current && string(secret.Data[k]) == v
	}
	if current {
		return name, nil
	}
	if err != nil && !apierrors.IsNotFound(err) {
		return "", err
	}
	found := err == nil
	creds, err := access()
	if err != nil {
		return "", err
	}
	desired := corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: owner.GetNamespace(), Name: name, Labels: labels},
		Data:       map[string][]byte{gitSecretUsernameKey: []byte(creds.Username), gitSecretTokenKey: []byte(creds.Token)},
	}
	for k, v := range extra {
		desired.Data[k] = []byte(v)
	}
	if !creds.Expires.IsZero() {
		desired.Data[agentTokenExpires] = []byte(creds.Expires.UTC().Format(time.RFC3339))
	}
	if err := controllerutil.SetControllerReference(owner, &desired, c.Scheme()); err != nil {
		return "", err
	}
	if found {
		orig := secret.DeepCopy()
		secret.Labels, secret.Data, secret.OwnerReferences = desired.Labels, desired.Data, desired.OwnerReferences
		if len(orig.Data["token"]) > 0 {
			metav1.SetMetaDataAnnotation(&secret.ObjectMeta, annotationOldTokensBefore, now.UTC().Format(time.RFC3339))
		}
		err = c.Patch(ctx, &secret, client.MergeFrom(orig))
	} else {
		err = c.Create(ctx, &desired)
	}
	if err != nil {
		return "", err
	}
	logf.FromContext(ctx).Info("Created agent Git access", "user", creds.Username, "secret", name)
	return name, nil
}

// needsInputSentence returns the sentence of an errNeedsInput in err.
func needsInputSentence(err error) (string, bool) {
	if e, ok := errors.AsType[errNeedsInput](err); ok {
		return strings.TrimSpace(e.sentence), true
	}
	return "", false
}
