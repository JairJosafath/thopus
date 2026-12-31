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
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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

// The Problem's Events (docs/plans/done/problem.md, step 5).
const (
	eventPlanned     = "Planned"
	eventNeedsInput  = "NeedsInput"
	eventPlanRefused = "PlanRefused"
	eventApplyFailed = "ApplyFailed"
)

// planPushRecheck is how often a Problem looks again for a plan its Task says
// was pushed and the problem repository doesn't show yet.
const planPushRecheck = 5 * time.Second

// errStaleProblem says the Problem changed since this reconcile read it: its
// copy, status included, must not be written.
var errStaleProblem = errors.New("the Problem changed since it was read")

// staleProblemRetry is how soon a reconcile that found its Problem stale runs again.
const staleProblemRetry = time.Second

// planTaskName names the Plan Task of a Problem's round.
func planTaskName(problem string, round int32) string {
	return fmt.Sprintf("%s-plan-%d", problem, round)
}

// roundOver reports whether the Problem's round is in its history: it applied,
// failed or asked for input.
func roundOver(status *factoryv1beta1.ProblemStatus) bool {
	n := len(status.History)
	return n > 0 && status.History[n-1].Round == status.Round
}

// operatorWaits reports whether the operator's own NeedsInput holds: it waits
// for the person to make an Agent, the GitProvider, its Secret or a catalog entry.
func operatorWaits(status *factoryv1beta1.ProblemStatus) bool {
	cond := meta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionNeedsInput)
	return cond != nil && cond.Status == metav1.ConditionTrue && cond.Reason == factoryv1beta1.ReasonNotFound
}

// roundFacts gathers what the Problem's next round and its phase depend on.
func roundFacts(problem *factoryv1beta1.Problem, task *factoryv1beta1.Task) model.ProblemRoundFacts {
	status := &problem.Status
	facts := model.ProblemRoundFacts{
		Prompts:            len(problemPrompts(problem)),
		Round:              int(status.Round),
		RoundPrompts:       int(status.RoundPrompts),
		NewRequests:        model.NewRequests(modelRequests(status.Requests), heldRequests(status)),
		RoundOver:          roundOver(status),
		OperatorNeedsInput: operatorWaits(status),
		Paused:             problem.Spec.Paused,
		TemplateAdded:      templateAdded(status),
	}
	if cond := meta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionPlanned); cond != nil {
		facts.Outcome = cond.Reason
	}
	if task != nil {
		facts.TaskPhase = string(task.Status.Phase)
	}
	return facts
}

// reconcileRound takes the next step of the Problem's rounds: start one, check
// its plan, apply it, or record how it ended.
func (r *ProblemReconciler) reconcileRound(ctx context.Context, problem, orig *factoryv1beta1.Problem) (ctrl.Result, error) {
	task, err := r.roundTask(ctx, problem)
	if err != nil {
		return ctrl.Result{}, err
	}
	dropProposal(&problem.Status, task)
	facts := roundFacts(problem, task)
	if model.StartsRound(facts) {
		return ctrl.Result{}, r.startPlanning(ctx, problem, orig)
	}
	if facts.RoundOver {
		return ctrl.Result{}, nil
	}
	if task == nil {
		if problem.Spec.Paused {
			// A paused Problem starts no planner; its round's Task waits for
			// the resume, the first round's included.
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, r.ensureRoundTask(ctx, problem, orig)
	}
	if replaced, err := r.replacePlanner(ctx, problem, orig, task); err != nil || replaced {
		return ctrl.Result{}, err
	}
	if waitsForPlanner(task) {
		if err := r.needAgents(ctx, problem, "planner"); err != nil {
			return ctrl.Result{}, err
		}
	}
	if task.Status.Phase == factoryv1beta1.TaskChecking {
		return r.checkPlan(ctx, problem, task)
	}
	if going, err := r.draftRound(ctx, problem, orig, task); err != nil || going {
		return ctrl.Result{}, err
	}
	if task, err = r.roundTask(ctx, problem); err != nil || task == nil {
		// The drafting may just have ended.
		return ctrl.Result{}, err
	}
	if going, err := r.passRound(ctx, problem, orig, task); err != nil || going {
		return ctrl.Result{}, err
	}
	// The passes may just have ended: the round goes on from its own Task.
	if task, err = r.roundTask(ctx, problem); err != nil || task == nil {
		return ctrl.Result{}, err
	}
	var result ctrl.Result
	switch task.Status.Phase {
	case factoryv1beta1.TaskAwaitingApproval:
		// Read again while it waits: what would keep building from starting, or
		// the plan's branch, can change with no event.
		return ctrl.Result{RequeueAfter: r.needsInputRecheck()}, r.showProposal(ctx, problem, task)
	case factoryv1beta1.TaskMerged:
		if problem.Spec.Paused && tending(&problem.Status) {
			// A paused Problem tends no failed issue: its tending round's
			// answers wait for the resume.
			return ctrl.Result{}, nil
		}
		if result, err = r.applyRound(ctx, problem, orig, task); err != nil || roundStep(&problem.Status) != "" {
			return result, err // and a drafting began, whose Task the round waits for
		}
	case factoryv1beta1.TaskFailed:
		r.failRound(ctx, problem, task)
	}
	if !roundOver(&problem.Status) {
		return result, nil
	}
	dropProposal(&problem.Status, task)
	// The round just ended: the workspace shows it before anyone reads it, and
	// a prompt appended during the round starts the next one.
	if _, err := r.prepareWorkspace(ctx, problem); err != nil {
		return ctrl.Result{}, err
	}
	if model.StartsRound(roundFacts(problem, task)) {
		return ctrl.Result{}, r.startPlanning(ctx, problem, orig)
	}
	return result, nil
}

// waitsForPlanner reports whether the Plan Task can need its Agent, so the Problem
// says what is missing of it: one that hasn't started, such as the token Secret
// made after the round began, and one whose planner outside the cluster may be
// stopped or deleted while it works (#962).
func waitsForPlanner(task *factoryv1beta1.Task) bool {
	switch task.Status.Phase {
	case "", factoryv1beta1.TaskPending:
		return true
	case factoryv1beta1.TaskImplementing:
		return task.Spec.Issue != 0
	}
	return false
}

// roundTask returns the Plan Task of the Problem's round, that of the pass which
// runs while one does, or nil when the round
// has none (yet). A Task of that name the Problem doesn't own is in the way.
func (r *ProblemReconciler) roundTask(ctx context.Context, problem *factoryv1beta1.Problem) (*factoryv1beta1.Task, error) {
	if problem.Status.Round == 0 {
		return nil, nil
	}
	name := planTaskName(problem.Name, problem.Status.Round)
	if step := roundStep(&problem.Status); step != "" {
		name = passTaskName(name, step)
	}
	var task factoryv1beta1.Task
	err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: name}, &task)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := r.planTaskInTheWay(problem, &task); err != nil {
		return nil, err
	}
	return &task, nil
}

// planTaskInTheWay returns the error for a Task that has the name of the
// round's Plan Task and isn't the Problem's, and nil for the Problem's own.
func (r *ProblemReconciler) planTaskInTheWay(problem *factoryv1beta1.Problem, task *factoryv1beta1.Task) error {
	if metav1.IsControlledBy(task, problem) {
		return nil
	}
	return r.inTheWay(problem, task, "Task "+task.Name, fmt.Sprintf("Task %s has the name of the Problem's Plan "+
		"Task: delete or rename it, so the Problem can plan round %d", task.Name, problem.Status.Round))
}

// needAgents returns errNeedsInput naming the first of the roles' Agents that
// is missing, or whose credentials Secret is: the person makes that Secret
// (the Agents' token), and an Agent without it can't start.
func (r *ProblemReconciler) needAgents(ctx context.Context, problem *factoryv1beta1.Problem, roles ...string) error {
	agents := map[string]factoryv1beta1.LocalRef{
		"planner": problem.Spec.Agents.Planner, "implementer": problem.Spec.Agents.Implementer,
		"reviewer": problem.Spec.Agents.Reviewer,
	}
	for _, role := range roles {
		name := agents[role].Name
		var agent factoryv1beta1.Agent
		err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: name}, &agent)
		if apierrors.IsNotFound(err) {
			return errNeedsInput{fmt.Sprintf("Agent %s is missing: make it in namespace %s, or name another in "+
				"spec.agents.%s, so the Problem has its %s", name, problem.Namespace, role, role)}
		}
		if err != nil {
			return err
		}
		if role == "planner" {
			if why := plannerRefused(&agent); why != "" {
				return errNeedsInput{why + ": connect it again, or name another Agent in spec.agents.planner, so the " +
					"Problem has its planner"}
			}
		}
		if agent.Spec.CredentialsSecretRef == nil {
			continue
		}
		secret := agent.Spec.CredentialsSecretRef.Name
		if onSharedToken(&agent, r.SharedSecrets, r.ModelProxyURL) {
			// The model proxy reads it in the operator's namespace; the
			// project's needs only the label that lets its sandboxes in.
			if err := r.missingAgentSecret(ctx, problem.Namespace, secret, name, role); err != nil {
				return err
			}
			continue
		}
		err = r.APIReader.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: secret}, &corev1.Secret{})
		if apierrors.IsNotFound(err) {
			return r.missingAgentSecret(ctx, problem.Namespace, secret, name, role)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// missingAgentSecret returns errNeedsInput saying where to give Agent name's
// token Secret: in the project namespace, or, for an Agent on the shared token,
// once in the operator's own namespace, where the model proxy reads it for
// every project, naming the label the project namespace needs when it hasn't
// opted in. It returns nil when both are there: the sandbox holds no token, and
// the label lets it reach the proxy. The token is never copied (#1137), so no
// message says that a copy comes (#922).
func (r *ProblemReconciler) missingAgentSecret(ctx context.Context, namespace, secret, name, role string) error {
	if r.ModelProxyURL == "" || r.SourceNamespace == "" || !slices.Contains(r.SharedSecrets, secret) {
		return errNeedsInput{fmt.Sprintf("Secret %s of Agent %s is missing: make it in namespace %s with the "+
			"Agents' token, so the Problem's %s can start", secret, name, namespace, role)}
	}
	var ns corev1.Namespace
	if err := r.APIReader.Get(ctx, client.ObjectKey{Name: namespace}, &ns); err != nil {
		return err
	}
	if ns.Labels[factoryv1beta1.LabelSharedSecrets] != sharedSecretsOptIn {
		return errNeedsInput{fmt.Sprintf("Agent %s is on the factory's shared Secret %s: label namespace %s "+
			"%s=%s, so its agents reach the factory's model proxy", name, secret, namespace,
			factoryv1beta1.LabelSharedSecrets, sharedSecretsOptIn)}
	}
	err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: r.SourceNamespace, Name: secret}, &corev1.Secret{})
	if apierrors.IsNotFound(err) {
		return errNeedsInput{fmt.Sprintf("Secret %s of Agent %s is missing: make it in namespace %s with the "+
			"Agents' token, which the factory's model proxy uses for every project", secret, name, r.SourceNamespace)}
	}
	return err
}

// startPlanning starts a round that plans, whose planner reads what the
// context lacks as it is now.
func (r *ProblemReconciler) startPlanning(ctx context.Context, problem, orig *factoryv1beta1.Problem) error {
	if err := r.refreshContext(ctx, problem); err != nil {
		return err
	}
	return r.startRound(ctx, problem, orig, false)
}

// startRound starts the Problem's next round, which takes every prompt it has
// now, or a tending round, which has none: it records the round, then makes
// its Plan Task. The record is written first, guarded by the Problem's
// resourceVersion, so a reconcile on a stale copy can't start the same round
// twice.
func (r *ProblemReconciler) startRound(ctx context.Context, problem, orig *factoryv1beta1.Problem, tend bool) error {
	if err := r.needAgents(ctx, problem, "planner"); err != nil {
		return err
	}
	catalog, err := installedCatalog(ctx, r.Client, problem.Namespace)
	if err != nil {
		return err
	}
	if !model.HasFramework(catalog) {
		return errNeedsInput{fmt.Sprintf("No Framework is installed in namespace %s: install the catalog, "+
			"so the planner has something to build Units with", problem.Namespace)}
	}
	status := &problem.Status
	taken := model.RoundPrompts(problemPrompts(problem), int(status.PromptsPlanned))
	status.Round++
	status.RoundPrompts = int32(len(problemPrompts(problem)))
	status.RoundRequests = nil
	if tend {
		status.TendRound, status.LastTendTime = status.Round, &metav1.Time{Time: r.now()}
	} else {
		status.RoundRequests = takeRequests(status)
	}
	// A new round answers the planner's question, if it had one.
	setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionNeedsInput,
		metav1.ConditionFalse, factoryv1beta1.ReasonResolved, "The Problem has what it needs")
	// In the same write: a round that has begun isn't Planned, and the reconcile's
	// last write may be refused (#956).
	r.setPhase(ctx, problem)
	if err := r.patchStatusLocked(ctx, problem, orig); err != nil {
		return err
	}
	*orig = *problem.DeepCopy()
	logf.FromContext(ctx).Info("Started Problem round", "round", status.Round, "newPrompts", len(taken),
		"requests", len(status.RoundRequests), "tending", tend)
	if tend || len(status.Requests) > 0 {
		// The workspace this reconcile wrote was the one between rounds: a
		// tending round's planner must read that it tends (#871), and the
		// workspace may list other requests than the round took, let through
		// or closed since: the planner reads the round's.
		if _, err := r.prepareWorkspace(ctx, problem); err != nil {
			return err
		}
	}
	return r.ensureRoundTask(ctx, problem, orig)
}

// ensureRoundTask makes the Plan Task of the Problem's round, or of the pass over
// its plan that runs, owned by the Problem
// so it goes with it.
func (r *ProblemReconciler) ensureRoundTask(ctx context.Context, problem, orig *factoryv1beta1.Problem) error {
	round := problem.Status.Round
	task := &factoryv1beta1.Task{
		ObjectMeta: metav1.ObjectMeta{Namespace: problem.Namespace, Name: planTaskName(problem.Name, round),
			Labels: map[string]string{
				factoryv1beta1.LabelProject:      problem.Namespace,
				factoryv1beta1.LabelProblem:      problem.Name,
				factoryv1beta1.LabelProblemRound: strconv.Itoa(int(round)),
			}},
		Spec: factoryv1beta1.TaskSpec{
			Kind:       factoryv1beta1.TaskPlan,
			ProblemRef: &factoryv1beta1.LocalRef{Name: problem.Name},
			AgentRef:   problem.Spec.Agents.Planner,
		},
	}
	if tending(&problem.Status) {
		task.Labels[factoryv1beta1.LabelProblemRoundKind] = factoryv1beta1.ProblemRoundKindTend
	}
	if passes := roundPasses(&problem.Status); passes != nil && passes.Running != "" {
		task.Name = passTaskName(task.Name, passes.Running)
		task.Labels[factoryv1beta1.LabelProblemStep] = passes.Running
		task.Annotations = map[string]string{factoryv1beta1.AnnotationPlanFrom: passes.Branch}
		if passes.Running == string(model.StepCorrect) {
			tries := cmp.Or(int(problem.Spec.CorrectionTries), model.DefaultCorrectionTries)
			task.Annotations[factoryv1beta1.AnnotationPlanTries] = strconv.Itoa(tries)
		}
	}
	if draft := roundDraft(&problem.Status); draft != nil && draft.Running != "" {
		task.Name = passTaskName(task.Name, draft.Running)
		task.Labels[factoryv1beta1.LabelProblemStep] = draft.Running
		task.Annotations = map[string]string{factoryv1beta1.AnnotationPlanFrom: draft.Branch}
		task.Spec.Goal = draftFeedback(draft)
	}
	if there, err := r.readyRoundTask(ctx, problem, orig, task); there || err != nil {
		return err
	}
	if err := controllerutil.SetControllerReference(problem, task, r.Scheme); err != nil {
		return err
	}
	err := r.Create(ctx, task)
	if apierrors.IsAlreadyExists(err) {
		// The cache didn't have it yet. It is the Problem's own, or one in the
		// way: only the API server says which now, and nothing else would wake
		// the Problem to look again (#922).
		var there factoryv1beta1.Task
		if err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(task), &there); err != nil {
			return fmt.Errorf("reading Task %s, which is there already: %w", task.Name, err)
		}
		return r.planTaskInTheWay(problem, &there)
	}
	if err != nil {
		return err
	}
	logf.FromContext(ctx).Info("Created Plan Task", "task", task.Name, "round", round, "agent", task.Spec.AgentRef.Name,
		"issue", task.Spec.Issue)
	return nil
}

// readPlan reads plan/ of a branch of the round. ok is false while the branch is
// not at commit yet.
func (r *ProblemReconciler) readPlan(ctx context.Context, problem *factoryv1beta1.Problem, branch, commit string) (
	tree scaffold.Tree, ok bool, err error) {
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return nil, false, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	repo := provider.Repository(problemRepository(problem))
	tree, sha, err := provider.ReadFiles(gitCtx, repo, branch, []string{model.PlanDir + "/"})
	if err != nil {
		return nil, false, err
	}
	return tree, sha == commit, nil
}

// planFiles are a plan's files by path, as ParsePlan reads them.
func planFiles(tree scaffold.Tree) map[string]string {
	files := make(map[string]string, len(tree))
	for p, f := range tree {
		files[p] = string(f.Data)
	}
	return files
}

// currentModel is what the Problem's plans are checked against.
func (r *ProblemReconciler) currentModel(ctx context.Context, problem *factoryv1beta1.Problem) (model.CurrentModel, error) {
	current := model.CurrentModel{Namespace: problem.Namespace, Problem: problem.Name,
		GitProvider: problem.Spec.GitProviderRef.Name, NewPrompt: newPrompt(&problem.Status),
		SpecParallel: problem.Spec.Parallel, Domains: modelfacts.DomainNames(problem),
		Autopilot: model.AutopilotMode(problem.Spec.Autopilot), Round: int(problem.Status.Round),
		Reshapes: modelReshapes(&problem.Status)}
	for _, s := range problem.Status.ContextSeen {
		if s.ID != "" {
			current.Unplanned = append(current.Unplanned, s.ID)
		}
	}
	var err error
	if current.PersonPaths, err = r.problemPersonPaths(ctx, problem); err != nil {
		return current, err
	}
	if current.Objects, current.OtherUnits, err = problemUnits(ctx, r.Client, problem); err != nil {
		return current, err
	}
	if current.Catalog, err = installedCatalog(ctx, r.Client, problem.Namespace); err != nil {
		return current, err
	}
	if current.Bundles, err = installedBundles(ctx, r.Client, problem.Namespace); err != nil {
		return current, err
	}
	var crews factoryv1beta1.CrewList
	if err := r.List(ctx, &crews, client.InNamespace(problem.Namespace)); err != nil {
		return current, err
	}
	for _, crew := range crews.Items {
		if crew.Status.LastRelease != nil && !slices.Contains(current.Released, crew.Spec.UnitRef.Name) {
			current.Released = append(current.Released, crew.Spec.UnitRef.Name)
		}
	}
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(problem.Namespace),
		client.MatchingLabels{factoryv1beta1.LabelProblem: problem.Name}); err != nil {
		return current, err
	}
	for _, c := range units.Items {
		current.ProblemUnits = append(current.ProblemUnits, c.Name)
	}
	if current.Preferences, err = r.problemPreferences(ctx, problem); err != nil {
		return current, err
	}
	current.Layout = current.Preferences.Layout
	current.Said = append([]string{problem.Spec.Idea}, problemPrompts(problem)...)
	current.ClusterPeople = r.ClusterPeople
	current.AWSAccount, err = r.shipsToAWS(ctx, problem.Namespace)
	return current, err
}

// shipsToAWS reports whether the namespace has a DeployTarget in an AWS account.
func (r *ProblemReconciler) shipsToAWS(ctx context.Context, namespace string) (bool, error) {
	var targets factoryv1beta1.DeployTargetList
	if err := r.List(ctx, &targets, client.InNamespace(namespace)); err != nil {
		return false, err
	}
	return slices.ContainsFunc(targets.Items, func(t factoryv1beta1.DeployTarget) bool { return t.Spec.CloudFormation != nil }), nil
}

// newPrompt reports whether the round takes a new prompt, or the idea no
// round planned yet; a tending round takes neither.
func newPrompt(status *factoryv1beta1.ProblemStatus) bool {
	if tending(status) {
		return false
	}
	return status.RoundPrompts > status.PromptsPlanned || !ideaPlanned(status)
}

// ideaPlanned reports whether an earlier round planned the idea.
func ideaPlanned(status *factoryv1beta1.ProblemStatus) bool {
	outcomes := make([]string, 0, len(status.History))
	for _, h := range status.History {
		outcomes = append(outcomes, h.Outcome)
	}
	return model.IdeaPlanned(outcomes, int(status.PromptsPlanned))
}

// roundsAsked is what each round in the history asked the person, "" for none.
func roundsAsked(status *factoryv1beta1.ProblemStatus) []string {
	out := make([]string, 0, len(status.History))
	for _, h := range status.History {
		out = append(out, h.NeedsInput)
	}
	return out
}

// checkPlan checks the plan the round's Task pushed and writes the verdict on
// the Task: a plan that doesn't parse or that CheckPlan refuses is refused
// with the reasons; one that asks for input is accepted unchecked.
func (r *ProblemReconciler) checkPlan(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task) (
	ctrl.Result, error) {
	commit := task.Status.Commit
	if commit == "" || task.Annotations[factoryv1beta1.AnnotationPlanChecked] == commit {
		return ctrl.Result{}, nil
	}
	tree, ok, err := r.readPlan(ctx, problem, planTaskBranch(task, int(problem.Status.Round)), commit)
	if _, needsInput := needsInputSentence(err); needsInput {
		return ctrl.Result{}, err
	}
	if err != nil || !ok {
		return r.awaitPlan(ctx, problem, task, err)
	}
	if plannedOutside(task) {
		return r.checkOutsidePlan(ctx, problem, task, tree)
	}
	var refusals string
	if tending(&problem.Status) {
		refusals, err = r.checkTendPlan(ctx, problem, tree)
		if err != nil {
			return ctrl.Result{}, err
		}
		return r.verdict(ctx, problem, task, commit, refusals)
	}
	step := model.PassStep(task.Labels[factoryv1beta1.LabelProblemStep])
	if step.Drafts() || step.Proves() {
		if refusals, err = r.refuseDraft(ctx, problem, step, tree); err != nil {
			return ctrl.Result{}, err
		}
		return r.verdict(ctx, problem, task, commit, refusals)
	}
	confirmed, err := r.confirmedFacts(ctx, problem, step, tree)
	if err != nil {
		return ctrl.Result{}, err
	}
	if refusals, err = r.refusePlan(ctx, problem, tree, confirmed); err != nil {
		return ctrl.Result{}, err
	}
	if step != "" && refusals == "" {
		if refusals, err = r.refusePass(ctx, problem, step, tree); err != nil {
			return ctrl.Result{}, err
		}
	}
	return r.verdict(ctx, problem, task, commit, refusals)
}

// refusePlan says why a planning round's plan can't be applied, "" when it can.
// confirmed are its files that may say checked.
func (r *ProblemReconciler) refusePlan(ctx context.Context, problem *factoryv1beta1.Problem, tree scaffold.Tree,
	confirmed []model.ContextFile) (string, error) {
	plan, err := model.ParsePlan(planFiles(tree))
	switch {
	case err != nil:
		return err.Error(), nil
	case plan.NeedsInput == "":
		current, err := r.currentModel(ctx, problem)
		if err != nil {
			return "", err
		}
		if current.Context, _, err = r.mainContext(ctx, problem, tree); err != nil {
			return "", err
		}
		current.Confirmed, current.InPasses = confirmed, roundPasses(&problem.Status) != nil
		answers, err := r.refuseAnswers(ctx, problem, plan)
		if err != nil {
			return "", err
		}
		return model.RefusalText(append(model.CheckPlan(plan, current), answers...)), nil
	case plan.NeedsTemplate != nil:
		return r.refuseNeed(ctx, problem, plan)
	}
	return "", nil
}

// refuseAnswers says what is wrong with a planning round's plan's answers: to the
// reviewers' suggestions, the failed issues and the round's requests.
func (r *ProblemReconciler) refuseAnswers(ctx context.Context, problem *factoryv1beta1.Problem, plan model.Plan) (
	[]model.Refusal, error) {
	failed, err := r.failedToCheck(ctx, problem, plan.FailedAnswers)
	if err != nil {
		return nil, err
	}
	suggestions, err := r.suggestionsToCheck(ctx, problem, plan.Answers)
	if err != nil {
		return nil, err
	}
	took, open := roundRequests(&problem.Status)
	return slices.Concat(model.CheckAnswers(plan.Answers, suggestions),
		model.CheckFailedAnswers(plan.FailedAnswers, failed),
		model.CheckRequestAnswers(plan.Requests, took, open, plan.Issues)), nil
}

// checkTendPlan checks a tending round's plan: only answers to the failed
// issues and new issues, which CheckFailedAnswers and CheckTendPlan check.
func (r *ProblemReconciler) checkTendPlan(ctx context.Context, problem *factoryv1beta1.Problem, tree scaffold.Tree) (
	string, error) {
	plan, err := model.ParseTendPlan(planFiles(tree))
	if err != nil {
		return err.Error(), nil
	}
	current, err := r.currentModel(ctx, problem)
	if err != nil {
		return "", err
	}
	if current.Context, err = r.tendContext(ctx, problem, plan, tree); err != nil {
		return "", err
	}
	failed, err := r.failedToCheck(ctx, problem, plan.FailedAnswers)
	if err != nil {
		return "", err
	}
	return model.RefusalText(append(model.CheckTendPlan(plan, current),
		model.CheckFailedAnswers(plan.FailedAnswers, failed)...)), nil
}

// verdict writes the Problem's verdict on the plan at commit on its Task, and
// says a refusal in an Event.
func (r *ProblemReconciler) verdict(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task, commit,
	refusals string) (ctrl.Result, error) {
	if err := r.writeVerdict(ctx, task, commit, refusals, false); err != nil {
		return ctrl.Result{}, err
	}
	log := logf.FromContext(ctx)
	if refusals != "" {
		log.Info("Refused Problem plan", "round", problem.Status.Round, "commit", commit, "reasons", firstLine(refusals))
		r.event(problem, corev1.EventTypeWarning, eventPlanRefused, "CheckPlan",
			fmt.Sprintf("Refused the plan of round %d (try %d):\n%s", problem.Status.Round, task.Status.Round, refusals))
		return ctrl.Result{}, nil
	}
	log.Info("Accepted Problem plan", "round", problem.Status.Round, "commit", commit)
	return ctrl.Result{}, nil
}

// awaitPlan waits for the plan the Task reports to show on plan/<round>, as
// a read of the branch can lag its push. A plan that isn't there once the Task
// has been Checking for PlanCheckTimeout is refused, so the planner pushes it
// again, or the Task fails after its tries, instead of waiting forever. A Git
// host down that long costs the planner a try.
func (r *ProblemReconciler) awaitPlan(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task,
	readErr error) (ctrl.Result, error) {
	log := logf.FromContext(ctx)
	commit, branch := task.Status.Commit, planTaskBranch(task, int(problem.Status.Round))
	var waited time.Duration
	if task.Status.PhaseChangedAt != nil {
		waited = time.Since(task.Status.PhaseChangedAt.Time)
	}
	if left := r.planCheckTimeout() - waited; left > 0 {
		if readErr != nil {
			log.Info("Could not read the plan", "branch", branch, "error", readErr.Error())
		} else {
			log.V(1).Info("Waiting for the plan on the problem repository", "branch", branch, "commit", commit)
		}
		return ctrl.Result{RequeueAfter: min(planPushRecheck, left+time.Second)}, nil
	}
	refusal := fmt.Sprintf("The plan isn't on %s at %s; push it again", branch, commit)
	if err := r.writeVerdict(ctx, task, commit, refusal, false); err != nil {
		return ctrl.Result{}, err
	}
	log.Info("Refused Problem plan", "round", problem.Status.Round, "commit", commit, "reasons", refusal)
	r.event(problem, corev1.EventTypeWarning, eventPlanRefused, "CheckPlan",
		fmt.Sprintf("Refused the plan of round %d (try %d): %s", problem.Status.Round, task.Status.Round, refusal))
	return ctrl.Result{}, nil
}

// writeVerdict records the Problem's verdict on commit as the Task's
// annotations; no refusals accepts it. asks says that an outside agent's plan
// only asks the person something.
func (r *ProblemReconciler) writeVerdict(ctx context.Context, task *factoryv1beta1.Task, commit, refusals string, asks bool) error {
	orig := task.DeepCopy()
	if task.Annotations == nil {
		task.Annotations = map[string]string{}
	}
	task.Annotations[factoryv1beta1.AnnotationPlanChecked] = commit
	if refusals == "" {
		delete(task.Annotations, factoryv1beta1.AnnotationPlanRefusals)
	} else {
		task.Annotations[factoryv1beta1.AnnotationPlanRefusals] = refusals
	}
	if asks {
		task.Annotations[factoryv1beta1.AnnotationPlanAsks] = commit
	} else {
		delete(task.Annotations, factoryv1beta1.AnnotationPlanAsks)
	}
	return r.Patch(ctx, task, client.MergeFrom(orig))
}

// failRound records a round whose Plan Task failed: the planner ran out of
// tries, or couldn't run.
func (r *ProblemReconciler) failRound(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task) {
	message := "the Plan Task failed"
	if cond := meta.FindStatusCondition(task.Status.Conditions, ConditionSucceeded); cond != nil && cond.Message != "" {
		message = cond.Message
	}
	r.endRoundFailed(ctx, problem, task, message)
}

// endRoundFailed records a round that failed, and why. A tending round that
// failed leaves the Planned condition, the last prompt round's, as it is and
// says why in a Warning Event; the next waits TendInterval.
func (r *ProblemReconciler) endRoundFailed(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task,
	message string) {
	status := &problem.Status
	if tending(status) {
		if !roundOver(status) {
			r.event(problem, corev1.EventTypeWarning, eventTended, "Tend",
				fmt.Sprintf("Tending round %d failed: %s", status.Round, message))
		}
		recordRound(status, task, factoryv1beta1.ProblemRound{Outcome: model.ReasonRoundFailed, Summary: task.Status.Summary})
		logf.FromContext(ctx).Info("Tending round failed", "round", status.Round, "message", firstLine(message))
		return
	}
	recordRound(status, task, factoryv1beta1.ProblemRound{Outcome: model.ReasonRoundFailed, Summary: task.Status.Summary})
	releaseRequests(status)
	setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionPlanned, metav1.ConditionFalse,
		model.ReasonRoundFailed, model.Clip(fmt.Sprintf("Round %d failed: %s", status.Round, message), 32768))
	logf.FromContext(ctx).Info("Problem round failed", "round", status.Round, "message", firstLine(message))
}

// plannerNeedsInput records a round whose planner asked the person for input.
func (r *ProblemReconciler) plannerNeedsInput(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task,
	plan model.Plan) {
	status := &problem.Status
	sentence := model.Clip(plan.NeedsInput, 1000)
	recordRound(status, task, factoryv1beta1.ProblemRound{Outcome: model.ReasonPlannerNeedsInput,
		Summary: model.RoundSummary(plan),
		Choices: plan.Choices, NeedsInput: sentence})
	releaseRequests(status)
	setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionNeedsInput, metav1.ConditionTrue,
		model.ReasonPlannerNeedsInput, sentence)
	setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionPlanned, metav1.ConditionFalse,
		model.ReasonPlannerNeedsInput, fmt.Sprintf("Round %d asks for input; add a prompt that answers it", status.Round))
	logf.FromContext(ctx).Info("Planner needs input for Problem", "round", status.Round, "reason", sentence)
}

// recordRound adds the running round to the history as entry says it ended,
// with what its Plan Task and its passes cost and used, once; the newest 20 are kept.
func recordRound(status *factoryv1beta1.ProblemStatus, task *factoryv1beta1.Task, entry factoryv1beta1.ProblemRound) {
	if roundOver(status) {
		return
	}
	entry.CostMilliUSD, entry.RunsWithoutCost = task.Status.CostMilliUSD, task.Status.RunsWithoutCost
	entry.Tokens = task.Status.Tokens.DeepCopy()
	if passes := roundPasses(status); passes != nil {
		addPasses(&entry, passes)
	}
	if draft := roundDraft(status); draft != nil {
		addDrafting(&entry, draft)
	}
	status.CostMilliUSD += entry.CostMilliUSD
	status.RunsWithoutCost += entry.RunsWithoutCost
	if entry.Tokens != nil {
		status.Tokens = addTokens(status.Tokens, model.TokenUsage(*entry.Tokens))
	}
	entry.Round = status.Round
	entry.Summary = model.ClipSentences(entry.Summary, 1000)
	entry.Choices = model.ClipList(entry.Choices, 50, 500)
	entry.Unanswered = model.ClipList(entry.Unanswered, model.MaxUnanswered, model.MaxAnswerWhy)
	status.History = model.KeepNewest(append(status.History, entry), 20)
}

// operatorNeedsInput sets the operator's own NeedsInput.
func operatorNeedsInput(problem *factoryv1beta1.Problem, sentence string) {
	setCondition(&problem.Status.Conditions, problem.Generation, factoryv1beta1.ConditionNeedsInput,
		metav1.ConditionTrue, factoryv1beta1.ReasonNotFound, sentence)
}

// waitForRemoval says the Problem waits for an object to go, which nobody has to
// do anything for: NeedsInput stays False, with a reason of its own (#922). The
// planner's question stays open meanwhile, as a person can answer it.
func waitForRemoval(problem *factoryv1beta1.Problem, sentence string) {
	clearOperatorNeedsInput(problem)
	if !meta.IsStatusConditionTrue(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput) {
		setCondition(&problem.Status.Conditions, problem.Generation, factoryv1beta1.ConditionNeedsInput,
			metav1.ConditionFalse, model.ReasonWaitsForRemoval, sentence)
	}
}

// clearOperatorNeedsInput ends the operator's own NeedsInput. The planner's
// question stays open, or comes back if the operator's wait showed over it,
// until a new round answers it.
func clearOperatorNeedsInput(problem *factoryv1beta1.Problem) {
	status := &problem.Status
	cond := meta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionNeedsInput)
	if cond != nil && cond.Reason == model.ReasonPlannerNeedsInput {
		return
	}
	if n := len(status.History); roundOver(status) && status.History[n-1].Outcome == model.ReasonPlannerNeedsInput {
		setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionNeedsInput,
			metav1.ConditionTrue, model.ReasonPlannerNeedsInput, status.History[n-1].NeedsInput)
		return
	}
	setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionNeedsInput,
		metav1.ConditionFalse, factoryv1beta1.ReasonResolved, "The Problem has what it needs")
}

// setPhase derives the Problem's phase from its round, and says when it starts
// waiting for the person.
func (r *ProblemReconciler) setPhase(ctx context.Context, problem *factoryv1beta1.Problem) {
	task, _ := r.roundTask(ctx, problem) // a Task in the way already set NeedsInput
	phase := factoryv1beta1.ProblemPhase(model.ProblemPhaseOf(roundFacts(problem, task)))
	if phase == problem.Status.Phase {
		return
	}
	problem.Status.Phase = phase
	logf.FromContext(ctx).Info("Changed Problem phase", "phase", phase, "round", problem.Status.Round)
	if phase == factoryv1beta1.ProblemNeedsInput {
		message := ""
		if cond := meta.FindStatusCondition(problem.Status.Conditions, factoryv1beta1.ConditionNeedsInput); cond != nil {
			message = cond.Message
		}
		r.event(problem, corev1.EventTypeWarning, eventNeedsInput, "WaitForInput", message)
	}
}

// event emits one of the Problem's Events; a reconciler without a recorder emits none.
func (r *ProblemReconciler) event(problem *factoryv1beta1.Problem, eventType, reason, action, note string) {
	if r.Recorder != nil {
		// An Event's note holds at most 1kB.
		r.Recorder.Eventf(problem, nil, eventType, reason, action, "%s", model.Clip(note, 1000))
	}
}

// problemEventsKey keys the Events a Reconcile decided on from the Problem it
// read, which finishReconcile emits once the status that records them is
// written.
type problemEventsKey struct{}

// problemEvent is one Event waiting for the Problem's status write.
type problemEvent struct{ eventType, reason, action, note string }

// withProblemEvents gives ctx a place for the Events eventAfterStatusWrite
// holds back.
func withProblemEvents(ctx context.Context) context.Context {
	return context.WithValue(ctx, problemEventsKey{}, &[]problemEvent{})
}

// eventAfterStatusWrite emits an Event decided from the status the reconcile
// read, once finishReconcile wrote the status that records it, or now
// outside a Reconcile. A reconcile that read a stale Problem writes nothing,
// so it sends nothing an earlier reconcile already sent (#532).
func (r *ProblemReconciler) eventAfterStatusWrite(ctx context.Context, problem *factoryv1beta1.Problem,
	eventType, reason, action, note string) {
	if pending, ok := ctx.Value(problemEventsKey{}).(*[]problemEvent); ok {
		*pending = append(*pending, problemEvent{eventType, reason, action, note})
		return
	}
	r.event(problem, eventType, reason, action, note)
}

// emitHeldEvents emits the Events held back since the last status write;
// dropHeldEvents forgets them, when the write was refused.
func (r *ProblemReconciler) emitHeldEvents(ctx context.Context, problem *factoryv1beta1.Problem) {
	for _, e := range takeHeldEvents(ctx) {
		r.event(problem, e.eventType, e.reason, e.action, e.note)
	}
}

func dropHeldEvents(ctx context.Context) { takeHeldEvents(ctx) }

func takeHeldEvents(ctx context.Context) []problemEvent {
	pending, ok := ctx.Value(problemEventsKey{}).(*[]problemEvent)
	if !ok {
		return nil
	}
	held := *pending
	*pending = nil
	return held
}

// problemAuthor signs the operator's commits on a problem repository.
func problemAuthor() ports.Signature {
	return ports.Signature{Name: scaffold.AuthorName, Email: scaffold.AuthorEmail, When: time.Now()}
}
