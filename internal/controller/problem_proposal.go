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
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// A round whose plan an agent outside the cluster wrote (#962;
// docs/plans/done/plan-with-your-own-ai.md, "What stands in for the reviewer of a
// plan"): the Problem checks it as from a stranger, shows in status.proposal what
// it would do while it waits for a person, and applies it only with their
// recorded approval of exactly its commit. The rules are internal/model's.

// checkOutsidePlan is checkPlan for an outside agent's plan. One that only asks
// the person something is accepted as that: it builds nothing, so nobody has to
// approve it. The rest is checked with the files the operator adds to it, and
// refused too when a person couldn't be shown all it does.
func (r *ProblemReconciler) checkOutsidePlan(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task,
	tree scaffold.Tree) (ctrl.Result, error) {
	commit := task.Status.Commit
	step := model.PassStep(task.Labels[factoryv1beta1.LabelProblemStep])
	if why := model.PlanNotOffered(tending(&problem.Status), step); why != "" {
		return r.verdict(ctx, problem, task, commit, why)
	}
	files := planFiles(tree)
	plan, err := model.ParsePlan(files)
	if err != nil {
		return r.verdict(ctx, problem, task, commit, err.Error())
	}
	main, err := r.mainTree(ctx, problem)
	if err != nil {
		return ctrl.Result{}, err
	}
	current, err := r.outsideModel(ctx, problem, main)
	if err != nil {
		return ctrl.Result{}, err
	}
	if plan = outsidePlan(problem, plan, current); plan.NeedsInput != "" {
		if err := r.writeVerdict(ctx, task, commit, "", true); err != nil {
			return ctrl.Result{}, err
		}
		logf.FromContext(ctx).Info("Accepted Problem plan, which only asks", "round", problem.Status.Round, "commit", commit)
		return ctrl.Result{}, nil
	}
	whole, err := withOperatorsFiles(files, nil, plan, current)
	if err != nil {
		return r.verdict(ctx, problem, task, commit, err.Error())
	}
	refusals := model.CheckOutsidePlan(whole, current)
	answers, err := r.refuseAnswers(ctx, problem, plan)
	if err != nil {
		return ctrl.Result{}, err
	}
	if refusals = append(refusals, answers...); len(refusals) == 0 {
		_, refusals = model.ProposePlan(model.ProposalFacts{Round: int(problem.Status.Round), Task: task.Name, Commit: commit}, plan, current)
	}
	return r.verdict(ctx, problem, task, commit, model.RefusalText(refusals))
}

// withOperatorsFiles is the plan with the files the operator adds to it, as
// applying it writes them.
func withOperatorsFiles(files, main map[string]string, plan model.Plan, current model.CurrentModel) (model.Plan, error) {
	out, _ := model.OutsidePlanFiles(files, main, plan, current)
	return model.ParsePlan(out)
}

// outsidePlan is the plan as its round goes on with it (model.OutsidePlan).
func outsidePlan(problem *factoryv1beta1.Problem, plan model.Plan, current model.CurrentModel) model.Plan {
	return model.OutsidePlan(plan, current, ideaPlanned(&problem.Status), model.WholeAskedBefore(roundsAsked(&problem.Status)))
}

// outsideModel is what an outside plan is checked against and shown over.
func (r *ProblemReconciler) outsideModel(ctx context.Context, problem *factoryv1beta1.Problem, main scaffold.Tree) (
	model.CurrentModel, error) {
	current, err := r.currentModel(ctx, problem)
	current.Context = model.ReadContextDir(planFiles(main), model.ContextDir)
	return current, err
}

// showProposal says in status.proposal what the plan that waits for a person
// would do, worked out from the plan at its commit and the model as it is now.
// A plan that can't be read there any more keeps what was shown of it, with why
// its approval would come to nothing.
func (r *ProblemReconciler) showProposal(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task) error {
	if !plannedOutside(task) {
		return nil
	}
	status, commit := &problem.Status, task.Status.Commit
	branch := planTaskBranch(task, int(status.Round))
	tree, ok, err := r.readPlan(ctx, problem, branch, commit)
	if err != nil {
		return err
	}
	if !ok {
		if status.Proposal != nil {
			status.Proposal.Waits = model.Clip(planMoved(branch, commit), 500)
		}
		return nil
	}
	plan, err := model.ParsePlan(planFiles(tree))
	if err != nil {
		return fmt.Errorf("reading the checked plan: %w", err)
	}
	main, err := r.mainTree(ctx, problem)
	if err != nil {
		return err
	}
	return r.propose(ctx, problem, task, plan, main)
}

// planMoved says that a plan's branch holds another commit than the one that was
// checked and shown, so an approval of that one can't be carried out.
func planMoved(branch, commit string) string {
	return fmt.Sprintf("branch %s moved on after the plan at commit %s, so nothing of that plan can be made; ask for changes, and the "+
		"next plan is checked and shown anew", branch, model.Clip(commit, 7))
}

// propose sets status.proposal to what plan would do. When the model has changed
// so that it can't be shown any more, what was shown stays.
func (r *ProblemReconciler) propose(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task,
	plan model.Plan, main scaffold.Tree) error {
	current, err := r.outsideModel(ctx, problem, main)
	if err != nil {
		return err
	}
	facts, err := r.proposalFacts(ctx, problem, task)
	if err != nil {
		return err
	}
	proposal, refusals := model.ProposePlan(facts, plan, current)
	if len(refusals) > 0 {
		logf.FromContext(ctx).Info("Could not show the plan again", "round", problem.Status.Round, "reason",
			firstLine(model.RefusalText(refusals)))
		return nil
	}
	// The model's proposal has the same JSON, which its size is measured in.
	raw, err := json.Marshal(proposal)
	if err != nil {
		return err
	}
	out := &factoryv1beta1.ProblemProposal{}
	if err := json.Unmarshal(raw, out); err != nil {
		return err
	}
	problem.Status.Proposal = out
	return nil
}

// proposalFacts is what a proposal says that isn't in the plan.
func (r *ProblemReconciler) proposalFacts(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task) (
	model.ProposalFacts, error) {
	facts := model.ProposalFacts{Round: int(problem.Status.Round), Task: task.Name, Commit: task.Status.Commit,
		Agent: task.Spec.AgentRef.Name}
	for _, run := range slices.Backward(task.Status.Runs) {
		if run.Harness == model.HarnessExternal && run.Agent != "" {
			facts.Agent = run.Agent
			break
		}
	}
	if at := task.Status.PhaseChangedAt; at != nil {
		facts.Since = at.Time
	}
	var agent factoryv1beta1.Agent
	err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: facts.Agent}, &agent)
	if client.IgnoreNotFound(err) != nil {
		return facts, err
	}
	if agent.Spec.External != nil {
		facts.Account = agent.Spec.External.Account
	}
	var host factoryv1beta1.GitProvider
	if err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: problem.Spec.GitProviderRef.Name}, &host); err != nil {
		return facts, err
	}
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return facts, err
	}
	facts.URL = model.PlanURL(string(host.Spec.Provider), provider.Repository(problemRepository(problem)).WebURL, facts.Commit)
	facts.Waits, err = r.buildingWaits(ctx, problem)
	return facts, err
}

// buildingWaits says why building won't start after an approval, "" when it will:
// an Agent that builds or reviews is missing, or has no model yet.
func (r *ProblemReconciler) buildingWaits(ctx context.Context, problem *factoryv1beta1.Problem) (string, error) {
	err := r.needAgents(ctx, problem, "implementer", "reviewer")
	if sentence, needsInput := needsInputSentence(err); needsInput {
		return "Nothing is built yet: " + sentence, nil
	}
	if err != nil {
		return "", err
	}
	for _, ref := range []factoryv1beta1.LocalRef{problem.Spec.Agents.Reviewer, problem.Spec.Agents.Implementer} {
		var agent factoryv1beta1.Agent
		if err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: ref.Name}, &agent); err != nil {
			return "", err
		}
		if agent.Spec.CredentialsSecretRef == nil {
			continue
		}
		at := client.ObjectKey{Namespace: problem.Namespace, Name: agent.Spec.CredentialsSecretRef.Name}
		if onSharedToken(&agent, r.SharedSecrets, r.ModelProxyURL) {
			at.Namespace = r.SourceNamespace
		}
		var secret corev1.Secret
		if err := r.APIReader.Get(ctx, at, &secret); apierrors.IsNotFound(err) {
			continue // needAgents saw it a moment ago
		} else if err != nil {
			return "", err
		}
		if !holdsAny(secret.Data) {
			return fmt.Sprintf("Nothing is built yet: Agent %s has no model, as its Secret %s is empty", agent.Name, at.Name), nil
		}
	}
	return "", nil
}

// holdsAny reports whether any key of a Secret holds something.
func holdsAny(data map[string][]byte) bool {
	for _, value := range data {
		if strings.TrimSpace(string(value)) != "" {
			return true
		}
	}
	return false
}

// dropProposal takes status.proposal away once it isn't of the plan that waits
// for a person or is being applied: task is the round's.
func dropProposal(status *factoryv1beta1.ProblemStatus, task *factoryv1beta1.Task) {
	p := status.Proposal
	if p == nil {
		return
	}
	if task != nil && !roundOver(status) && p.Round == status.Round && p.Task == task.Name && p.Commit == task.Status.Commit &&
		(task.Status.Phase == factoryv1beta1.TaskAwaitingApproval || task.Status.Phase == factoryv1beta1.TaskMerged) {
		return
	}
	status.Proposal = nil
}

// approvedPlan is the plan/ of an outside round to apply, with the files the
// operator adds to it, or nil when the round ended instead: with the plan's
// question, or failed, as no person's approval of its commit is recorded or the
// branch holds another one by now. Once main holds the plan it is read from there,
// so that nothing the agent pushes later stops a round half applied.
func (r *ProblemReconciler) approvedPlan(ctx context.Context, problem *factoryv1beta1.Problem, task *factoryv1beta1.Task,
	branch, commit string) (scaffold.Tree, error) {
	fail := func(why string) (scaffold.Tree, error) {
		r.endRoundFailed(ctx, problem, task, why)
		return nil, nil
	}
	if why := model.PlanNotOffered(tending(&problem.Status), ""); why != "" {
		return fail(why)
	}
	approval := model.PlanApproval{}
	if a := task.Status.Approval; a != nil {
		approval = model.PlanApproval{Require: string(a.Require), Commit: a.Commit, ApprovedBy: a.ApprovedBy}
	}
	refused := model.PlanNotApproved(planHarnesses(&task.Status), commit, approval)
	if p := problem.Status.Proposal; p != nil && p.Commit == commit && p.MergedAs != "" && refused == "" {
		return r.planOnMain(ctx, problem, p.MergedAs)
	}
	tree, ok, err := r.readPlan(ctx, problem, branch, commit)
	if err != nil {
		return nil, err
	}
	if !ok {
		return fail(planMoved(branch, commit))
	}
	files := planFiles(tree)
	plan, err := model.ParsePlan(files)
	if err != nil {
		return fail("the plan can't be read: " + err.Error())
	}
	main, err := r.mainTree(ctx, problem)
	if err != nil {
		return nil, err
	}
	current, err := r.outsideModel(ctx, problem, main)
	if err != nil {
		return nil, err
	}
	if plan = outsidePlan(problem, plan, current); plan.NeedsInput != "" {
		r.plannerNeedsInput(ctx, problem, task, plan)
		return nil, nil
	}
	if refused != "" {
		return fail(refused)
	}
	if problem.Status.Proposal == nil {
		// A person was quicker than the Problem: applying keeps its place there.
		if err := r.propose(ctx, problem, task, plan, main); err != nil {
			return nil, err
		}
	}
	files, _ = model.OutsidePlanFiles(files, planFiles(main), plan, current)
	out := make(scaffold.Tree, len(files))
	for p, text := range files {
		out[p] = scaffold.File{Data: []byte(text)}
	}
	return out, nil
}

// planOnMain is the plan/ that main had at commit.
func (r *ProblemReconciler) planOnMain(ctx context.Context, problem *factoryv1beta1.Problem, commit string) (scaffold.Tree, error) {
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return nil, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	return provider.ReadMainAt(gitCtx, provider.Repository(problemRepository(problem)), commit, []string{model.PlanDir + "/"})
}
