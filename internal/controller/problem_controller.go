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
	"sync"
	"time"

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// ProblemReconciler turns a Problem's idea and prompts into the model, a round at
// a time (docs/plans/done/problem.md): it keeps the Problem's repository, the planner's
// workspace, up to date, starts a Plan Task per round, checks its plan,
// applies it, makes the new Units' Crews and files their first issues.
type ProblemReconciler struct {
	client.Client
	Scheme *runtime.Scheme
	// GitEvents is the receiver of the Git host's deliveries; nil when it is
	// off, and the reconciler polls alone.
	GitEvents *GitEventsReceiver
	// APIReader reads Secrets without caching them, a Task the cache lacks, and
	// the Problem itself while the cache is behind (newest).
	APIReader client.Reader
	Git       GitClient
	// SharedList reads a list of shared templates from its https address, before a
	// round has a template drafted (#816); nil reads none.
	SharedList func(ctx context.Context, address string) ([]byte, error)
	// Recorder emits the Problem's Events: Planned, NeedsInput, PlanRefused,
	// ApplyFailed, BotNotDeleted, BotLeft, Tended, NeedsYou and Requests; nil
	// emits none.
	Recorder events.EventRecorder
	// GitTimeout bounds the Git calls of one reconcile; 0 means two minutes.
	GitTimeout time.Duration
	// PlanCheckTimeout is how long a Plan Task may report a plan the problem
	// repository doesn't show before the Problem refuses it; 0 means ten minutes.
	PlanCheckTimeout time.Duration
	// NeedsInputRecheck is how often a Problem waiting for the person, or for a
	// Unit to be Ready, looks again, as Secrets aren't watched; 0 means a
	// minute.
	NeedsInputRecheck time.Duration
	// SuggestionsRecheck is how often a Problem that made a Unit reads its
	// repositories again for reviewers' suggestions, besides when one of their
	// Tasks ends; 0 means ten minutes.
	SuggestionsRecheck time.Duration
	// BotDeleteTimeout is how long a deleted Problem tries to delete its bot on a
	// Git host that fails it before it goes without; 0 means ten minutes.
	BotDeleteTimeout time.Duration
	// SharedSecrets name the token Secrets the model proxy reads in
	// SourceNamespace, the operator's own, for every opted-in project: a
	// missing Agent token of one of these names says it is given there. They
	// are never copied (#1137).
	SharedSecrets   []string
	SourceNamespace string
	// ModelProxyURL, when set, is the model proxy's URL: an Agent on a shared
	// Secret then needs it in SourceNamespace only, never in the project's.
	ModelProxyURL string
	// ClusterPeople is how many people at the same moment the cluster is good
	// for, which a plan's routes follow; 0 means model.DefaultClusterPeople.
	ClusterPeople int
	// Issues builds the tracker of each source a Problem takes requests from,
	// by the tracker's name: a releases entry's is model.TrackerGitHub.
	// cmd/main.go gives it the adapters.
	Issues ports.IssueTrackers
	// requestsReads are what each Problem last read of each repository's issues.
	requestsMu    sync.Mutex
	requestsReads map[string]*requestsRead
	// requestsSaid are the comments the Problem knows it posted on requests,
	// so it looks for its marker once per request, not on every read.
	requestsSaid map[string]bool
	// requestsShip is when the Problem last looked whether each planned
	// request shipped.
	requestsShip map[string]shipCheck
	// requestsHeld are the requests whose close the tracker's workflow
	// refused (ports.ReasonCannotClose), with when and why: tried again a
	// recheck later, not on every reconcile.
	requestsHeld map[string]heldClose
	// requestsPublished is the newest release of each Unit's Crew the
	// Problem saw published.
	requestsPublished map[string]model.Shipped
	// Now tells the time of the Problem's heal windows and tending rounds; nil
	// means time.Now.
	Now func() time.Time
	// newest tells a cache that is behind the reconciler's own last write of a
	// Problem, whose status it is compared with (#969).
	newest newestSeen
}

func (r *ProblemReconciler) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

const (
	defaultProblemGitTimeout        = 2 * time.Minute
	defaultProblemNeedsInputRecheck = time.Minute
	// removalRecheck is how soon a Problem looks again whether an object
	// that is being removed is gone: mostly within seconds.
	removalRecheck            = 5 * time.Second
	defaultPlanCheckTimeout   = 10 * time.Minute
	defaultBotDeleteTimeout   = 10 * time.Minute
	defaultSuggestionsRecheck = 10 * time.Minute
)

func (r *ProblemReconciler) suggestionsRecheck() time.Duration {
	if r.SuggestionsRecheck > 0 {
		return r.SuggestionsRecheck
	}
	return defaultSuggestionsRecheck
}

func (r *ProblemReconciler) botDeleteTimeout() time.Duration {
	if r.BotDeleteTimeout > 0 {
		return r.BotDeleteTimeout
	}
	return defaultBotDeleteTimeout
}

func (r *ProblemReconciler) gitTimeout() time.Duration {
	if r.GitTimeout > 0 {
		return r.GitTimeout
	}
	return defaultProblemGitTimeout
}

func (r *ProblemReconciler) planCheckTimeout() time.Duration {
	if r.PlanCheckTimeout > 0 {
		return r.PlanCheckTimeout
	}
	return defaultPlanCheckTimeout
}

func (r *ProblemReconciler) needsInputRecheck() time.Duration {
	if r.NeedsInputRecheck > 0 {
		return r.NeedsInputRecheck
	}
	return defaultProblemNeedsInputRecheck
}

// +kubebuilder:rbac:groups=factory.thopus.io,resources=problems,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=factory.thopus.io,resources=problems/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=problems/finalizers,verbs=update
// +kubebuilder:rbac:groups=factory.thopus.io,resources=gitproviders;agents,verbs=get;list;watch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=projects;units,verbs=get;list;watch;create;update;patch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=units/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=crews;tasks,verbs=get;list;watch;create;update;patch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=tasks,verbs=delete
// +kubebuilder:rbac:groups=factory.thopus.io,resources=frameworks;standards;computes;deployments;connectors;bundles,verbs=get;list;watch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=frameworks;standards,verbs=create
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;create;patch
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get
// +kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch

// Reconcile brings the Problem's repository up to date and takes the next step
// of its rounds, and deletes its bot when the Problem goes (B16). A missing GitProvider, credentials Secret, Agent or catalog
// entry sets NeedsInput, naming it, and nothing is applied while it lasts.
func (r *ProblemReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	ctx = withProblemEvents(ctx)
	var problem factoryv1beta1.Problem
	if err := getNewest(ctx, &r.newest, r.Client, r.APIReader, req.NamespacedName, &problem); err != nil {
		if apierrors.IsNotFound(err) {
			problem.Namespace, problem.Name = req.Namespace, req.Name
			r.forgetReads(&problem, nil)
		}
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	defer r.newest.saw(&problem)
	if !problem.DeletionTimestamp.IsZero() {
		if again, err := r.releaseOutside(ctx, &problem); again > 0 || err != nil {
			return ctrl.Result{RequeueAfter: again}, err
		}
		return r.deleteBot(ctx, &problem)
	}
	orig := problem.DeepCopy()
	problem.Status.ObservedGeneration = problem.Generation
	nextDay, err := r.syncDailyBudget(ctx, &problem)
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("reading what the app's runs cost today: %w", err)
	}
	if !planned(&problem) {
		// A Problem written by hand has no planner, no repository and no
		// bot: it is its Units' home and owner, and keeps their daily budget.
		// One with spec.adopt gets its Unit and Crew from the operator.
		problem.Status.Phase = factoryv1beta1.ProblemHandWritten
		adoptAgain, adoptErr := r.adoptRepository(ctx, &problem)
		r.listNeedsYou(ctx, &problem, model.WithNeedsYou(model.Attention{}, dailyBudgetNeedsYou(&problem)))
		// What was made is written before an error is returned.
		result, err := r.finishHandWritten(ctx, &problem, orig, sooner(nextDay, adoptAgain))
		return result, errors.Join(err, adoptErr)
	}
	problem.Status.Autopilot = model.AutopilotMode(problem.Spec.Autopilot)

	result, err := r.reconcileProblem(ctx, &problem, orig)
	result, err = r.finishReconcile(ctx, &problem, orig, result, err)
	return sooner(result, nextDay), err
}

// finishHandWritten writes the status of a Problem written by hand, and
// returns next, when its next day starts.
func (r *ProblemReconciler) finishHandWritten(ctx context.Context, problem, orig *factoryv1beta1.Problem,
	next ctrl.Result) (ctrl.Result, error) {
	if err := r.writeStatus(ctx, problem, orig); err != nil {
		dropHeldEvents(ctx)
		if errors.Is(err, errStaleProblem) {
			return ctrl.Result{RequeueAfter: staleProblemRetry}, nil
		}
		return ctrl.Result{}, err
	}
	r.emitHeldEvents(ctx, problem)
	return next, nil
}

// planned reports whether the Problem has an idea, and so a planner.
func planned(problem *factoryv1beta1.Problem) bool { return problem.Spec.Idea != "" }

// finishReconcile records the outcome of a reconcile in the Problem's status:
// the operator's NeedsInput or its wait for an object to go, and the phase. A
// Problem found stale is left as it is, for the next reconcile to read again.
func (r *ProblemReconciler) finishReconcile(ctx context.Context, problem, orig *factoryv1beta1.Problem,
	result ctrl.Result, err error) (ctrl.Result, error) {
	if errors.Is(err, errStaleProblem) {
		dropHeldEvents(ctx)
		logf.FromContext(ctx).V(1).Info("Problem changed since it was read; reading it again")
		return ctrl.Result{RequeueAfter: staleProblemRetry}, nil
	}
	if sentence, needsInput := needsInputSentence(err); needsInput {
		operatorNeedsInput(problem, sentence)
		result, err = ctrl.Result{RequeueAfter: r.needsInputRecheck()}, nil
	} else if wait, ok := errors.AsType[errWaitsForRemoval](err); ok {
		waitForRemoval(problem, wait.sentence)
		result, err = ctrl.Result{RequeueAfter: min(removalRecheck, r.needsInputRecheck())}, nil
	} else if err == nil {
		clearOperatorNeedsInput(problem)
	}
	r.setPhase(ctx, problem)
	if patchErr := r.writeStatus(ctx, problem, orig); patchErr != nil {
		// The status that records the held Events wasn't written: the
		// next reconcile decides them again from what it reads.
		dropHeldEvents(ctx)
		if errors.Is(patchErr, errStaleProblem) {
			logf.FromContext(ctx).V(1).Info("Problem changed since it was read; reading it again")
			return ctrl.Result{RequeueAfter: staleProblemRetry}, nil
		}
		return ctrl.Result{}, patchErr
	}
	r.emitHeldEvents(ctx, problem)
	return result, err
}

// reconcileProblem prepares the Problem's repository, then takes the next step of
// its rounds.
func (r *ProblemReconciler) reconcileProblem(ctx context.Context, problem, orig *factoryv1beta1.Problem) (ctrl.Result, error) {
	// Before anything that can stop the reconcile, so that nothing holds up
	// taking an account's access away.
	if _, err := r.outsidePlanner(ctx, problem, orig); err != nil {
		return ctrl.Result{}, err
	}
	url, err := r.prepareWorkspace(ctx, problem)
	if err != nil {
		return ctrl.Result{}, err
	}
	if problem.Status.RepositoryURL != url {
		logf.FromContext(ctx).Info("Prepared the Problem's repository", "url", url)
		problem.Status.RepositoryURL = url
	}
	// A Crew that can't take its releases, parallel or pause doesn't stop
	// the rounds; the reconcile tries it again after them.
	syncErr := r.syncReleases(ctx, problem)
	if syncErr != nil {
		logf.FromContext(ctx).Info("Could not bring a Crew's releases up to date", "error", syncErr.Error())
	}
	if parallelErr := r.syncParallel(ctx, problem); parallelErr != nil {
		logf.FromContext(ctx).Info("Could not bring a Crew's parallel up to date", "error", parallelErr.Error())
		syncErr = errors.Join(syncErr, parallelErr)
	}
	if pausedErr := r.syncPaused(ctx, problem); pausedErr != nil {
		logf.FromContext(ctx).Info("Could not bring a Crew's pause up to date", "error", pausedErr.Error())
		syncErr = errors.Join(syncErr, pausedErr)
	}
	// Requests are read before the round's step, so a request waiting in Ask
	// is in needsYou when the Problem is tended.
	takesRequests := r.syncRequests(ctx, problem)
	owed := r.owesRequests(problem)
	// A person's change to the context goes in between two rounds: one that
	// can't be made now stops no round, and is tried again after it.
	if changeErr := r.takeContextChanges(ctx, problem); changeErr != nil {
		logf.FromContext(ctx).Info("Could not make a change to the context", "error", changeErr.Error())
		syncErr = errors.Join(syncErr, changeErr)
	}
	// So does a person's answer to a drafted template, which its round waits for.
	if answerErr := r.takeTemplateAnswer(ctx, problem); answerErr != nil {
		logf.FromContext(ctx).Info("Could not install the accepted template", "error", answerErr.Error())
		syncErr = errors.Join(syncErr, answerErr)
	}
	result, err := r.takeRoundStep(ctx, problem, orig)
	if err == nil {
		// Those that waited for a round that just ended.
		if changeErr := r.takeContextChanges(ctx, problem); changeErr != nil {
			logf.FromContext(ctx).Info("Could not make a change to the context", "error", changeErr.Error())
			syncErr = errors.Join(syncErr, changeErr)
		}
	}
	if err == nil {
		// The context may have changed, by a round or by a person.
		if markErr := r.markIssues(ctx, problem); markErr != nil {
			logf.FromContext(ctx).Info("Could not mark the issues a change to the context touches", "error", markErr.Error())
			syncErr = errors.Join(syncErr, markErr)
		}
	}
	if err == nil {
		// An issue may have landed, or a Unit's main have a new result.
		if seenErr := r.lookAtUnits(ctx, problem); errors.Is(seenErr, errStaleProblem) {
			return ctrl.Result{}, seenErr
		} else if seenErr != nil {
			logf.FromContext(ctx).Info("Could not record what the Units' checks saw", "error", seenErr.Error())
			syncErr = errors.Join(syncErr, seenErr)
		}
	}
	if err == nil && !owed && r.owesRequests(problem) {
		// The round just answered requests: say so on GitHub now, not at
		// the next read.
		r.syncRequests(ctx, problem)
	}
	if err == nil {
		// What the Problem made is tended once the round's step is taken, so a
		// round that just ended starts the tending round that follows it.
		var tendResult ctrl.Result
		if tendResult, err = r.tendRound(ctx, problem, orig); err == nil {
			result = sooner(result, tendResult)
		}
	}
	if err == nil {
		// A reshape whose issues are closed is done, a merge's Unit deleted.
		if reshapeErr := r.finishReshapes(ctx, problem); reshapeErr != nil {
			logf.FromContext(ctx).Info("Could not finish a reshape", "error", reshapeErr.Error())
			syncErr = errors.Join(syncErr, reshapeErr)
		}
	}
	if apps, appsErr := r.listApps(ctx, problem); appsErr == nil {
		problem.Status.Apps = apps
	} else if err == nil {
		return ctrl.Result{}, fmt.Errorf("reading the apps' Crews: %w", appsErr)
	}
	if err == nil && (madeUnits(problem) || takesRequests) {
		// A person may answer a suggestion on the Git host, a Task of the
		// Problem's Units may start waiting, and a request may be opened
		// on GitHub: look again now and then.
		result = sooner(result, ctrl.Result{RequeueAfter: r.suggestionsRecheck()})
	}
	if err == nil && syncErr != nil {
		return ctrl.Result{}, syncErr
	}
	return result, err
}

// takeRoundStep takes the round's next step, and then what an outside planner's
// access needs of it: the step may have begun a round outside, or ended one.
func (r *ProblemReconciler) takeRoundStep(ctx context.Context, problem, orig *factoryv1beta1.Problem) (ctrl.Result, error) {
	result, err := r.reconcileRound(ctx, problem, orig)
	if err != nil {
		return result, err
	}
	outside, err := r.outsidePlanner(ctx, problem, orig)
	return sooner(result, outside), err
}

// sooner is the result that looks again first.
func sooner(a, b ctrl.Result) ctrl.Result {
	if a.RequeueAfter == 0 || (b.RequeueAfter > 0 && b.RequeueAfter < a.RequeueAfter) {
		return b
	}
	return a
}

// madeUnits reports whether the Problem made a Unit, whose repository
// may get reviewers' suggestions.
func madeUnits(problem *factoryv1beta1.Problem) bool {
	return slices.ContainsFunc(problem.Status.Created, func(o factoryv1beta1.ProblemObject) bool {
		return o.Kind == model.KindUnit
	})
}

// writeStatus patches the Problem's status when it changed, always under the
// optimistic lock: a reconcile writes only the Problem it read, and one that
// read a stale copy writes nothing and reads the Problem again. A merge patch
// of what changed against a stale copy writes half of the status the
// reconcile computed over a newer one: a reconcile that ends a round again
// would overwrite how an earlier one ended it, against a namespace that has
// changed since (#540), and one that clears status.requests would keep the
// request a newer status lists in needsYou (#199). The lock doesn't see a
// status that is not written because it equals the one read, so Reconcile
// reads a Problem no older than its own last write (getNewest, #969).
func (r *ProblemReconciler) writeStatus(ctx context.Context, problem, orig *factoryv1beta1.Problem) error {
	if equality.Semantic.DeepEqual(problem.Status, orig.Status) {
		return nil
	}
	return r.patchStatusLocked(ctx, problem, orig)
}

// patchStatusLocked patches the Problem's status from orig under the
// optimistic lock, as every status write of a reconcile is (writeStatus,
// startRound, recordIssue): one that read a stale copy writes nothing, and
// its conflict is errStaleProblem, for finishReconcile to read the Problem again.
// The lock holds the version this reconcile last read or wrote: putting the
// finalizer on (holdForBot) moves problem's on, not orig's.
func (r *ProblemReconciler) patchStatusLocked(ctx context.Context, problem, orig *factoryv1beta1.Problem) error {
	base := orig.DeepCopy()
	base.ResourceVersion = problem.ResourceVersion
	err := r.Status().Patch(ctx, problem, client.MergeFromWithOptions(base, client.MergeFromWithOptimisticLock{}))
	if apierrors.IsConflict(err) {
		return fmt.Errorf("%w: %w", errStaleProblem, err)
	}
	return err
}

// SetupWithManager sets up the controller with the Manager.
func (r *ProblemReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// A GitProvider or Agent appearing or going can end or start a Problem's
	// wait for it.
	allInNamespace := handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
		var problems factoryv1beta1.ProblemList
		if err := mgr.GetClient().List(ctx, &problems, client.InNamespace(obj.GetNamespace())); err != nil {
			return nil
		}
		reqs := make([]reconcile.Request, 0, len(problems.Items))
		for _, b := range problems.Items {
			reqs = append(reqs, requestFor(b.Namespace, b.Name))
		}
		return reqs
	})
	// A Unit a Problem made becoming Ready lets its round go on.
	fromProblemLabel := handler.EnqueueRequestsFromMapFunc(func(_ context.Context, obj client.Object) []reconcile.Request {
		if name := obj.GetLabels()[factoryv1beta1.LabelProblem]; name != "" {
			return []reconcile.Request{requestFor(obj.GetNamespace(), name)}
		}
		return nil
	})
	return ctrl.NewControllerManagedBy(mgr).
		For(&factoryv1beta1.Problem{}, problemSpecOrOperatorWait()).
		// A Task's phase moving on, or its runs stopping for a pause, changes
		// what the Paused condition counts.
		Owns(&factoryv1beta1.Task{}, taskPhaseOrPausedChanges()).
		// A Task on a Unit the Problem made may file reviewers' suggestions.
		Watches(&factoryv1beta1.Task{}, handler.EnqueueRequestsFromMapFunc(problemOfTaskUnit(mgr.GetClient())),
			taskPhaseOrPausedChanges()).
		// What a Task's runs cost counts against its app's daily budget.
		Watches(&factoryv1beta1.Task{}, handler.EnqueueRequestsFromMapFunc(budgetedProblemOfTask(mgr.GetClient())),
			taskSpendChanges()).
		Watches(&factoryv1beta1.GitProvider{}, allInNamespace, createOrDelete()).
		// An external Agent's roles, account and stop decide whether it plans (#962).
		Watches(&factoryv1beta1.Agent{}, allInNamespace, agentCreateDeleteOrExternal()).
		Watches(&factoryv1beta1.Unit{}, fromProblemLabel, unitPhaseOrBehindChanges()).
		// A Crew the Problem made changing its spec (its releases, or a hand
		// edit of its parallel) or its latest release changes the Problem's apps;
		// one it didn't make is read again with the suggestions.
		Watches(&factoryv1beta1.Crew{}, fromProblemLabel, crewReleaseChanges()).
		// A delivery of the Git host reconciles the Problem whose repository a delivery names at once
		// (docs/plans/done/git-events.md, decision 7).
		WatchesRawSource(r.GitEvents.Source(gitEventProblemRequest(mgr.GetClient()))).
		Named("problem").
		Complete(r)
}
