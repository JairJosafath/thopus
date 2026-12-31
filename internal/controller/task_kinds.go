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
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/engine"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The Plan, Triage and Score Tasks' reconciles on the engine's Task tick
// (docs/plans/done/lead-runtime.md, step 12, slice 9; #336). Each is one run of
// one role (the planner's, the triager's, the judge's) on the same
// Workers as a build's turns (sandboxWorkers), readied and built its own
// way (prepareKind, buildKind): a plan run on the Problem's repository with
// its bot, a triage and a judge run on the Unit's, pushing nothing.
// The engine decides with model.NextTaskStep on the kind's facts (kindFacts)
// and carries out every step: the run's offer, end and restart, a run kept
// in place, a plan pushed and accepted, a triager's decision applied to the
// issue through the Task's host, a judge's verdicts, a failure. What only
// the operator keeps of a run (the decision, the verdicts) goes into the
// status through TaskInput.Outcome (outcome), and what a failure says
// through TaskInput.Ending (kindEnding); what each step says in the status
// is the reconciler's, after the tick (tickKind).

// isKind reports whether the turn is a Plan, Triage or Score Task's.
func (t *taskTurn) isKind() bool {
	switch t.task.Spec.Kind {
	case factoryv1beta1.TaskPlan, factoryv1beta1.TaskTriage, factoryv1beta1.TaskScore:
		return true
	}
	return false
}

// tickKind runs a Plan, Triage or Score Task's reconcile on the engine's
// Task tick, says what the step did, and writes the status.
func (r *TaskReconciler) tickKind(ctx context.Context, t *taskTurn) (ctrl.Result, error) {
	in, err := t.kindInput(ctx)
	if err != nil {
		return ctrl.Result{}, err
	}
	res, err := engine.TaskTick(ctx, t, nil, in)
	if err != nil {
		return t.result, err
	}
	t.waited(ctx, res.Step)
	t.started(ctx, res.Step)
	t.ended(ctx, res.Step)
	t.keptInPlace(res.Step)
	t.kindCarried(ctx, res.Step)
	t.noteFence(res.Step)
	if t.task.Spec.Kind == factoryv1beta1.TaskPlan {
		syncNeedsYou(t.task, t.status)
	}
	r.setPaused(t.task, t.status, t.step, t.facts.Pause)
	r.queueForSlot(t.status, t.step, &t.result)
	if t.outside != nil {
		clearOutsideNeedsYou(t.status)
		t.syncOutsideNeedsYou()
	}
	return t.result, r.writeStatus(ctx, t.task, t.status)
}

// kindInput is the tick's input for a Plan, Triage or Score Task: its one
// Agent plays every role; a Plan Task's turns work on the Problem round's
// branch, a Triage Task names the project's test environments, which a
// ready decision may label, and a Score Task names the change it judges
// and the criteria. The host is resolved when a step needs it, which only
// a triager's decision does.
func (t *taskTurn) kindInput(ctx context.Context) (engine.TaskInput, error) {
	task, agent := t.task, t.agents.implementer
	in := engine.TaskInput{Task: task.Name, Issue: int(task.Spec.Issue), Goal: task.Spec.Goal,
		Implementer: agent.Name, Reviewer: agent.Name, MaxRounds: int(agent.Spec.MaxRounds), Now: t.r.now(),
		Log: logf.FromContext(ctx), Facts: t.readFacts, Decided: t.decided, Ending: t.ending,
		Outcome: t.outcome, HostTimeout: t.r.gitTimeout()}
	if t.unit != nil {
		in.Unit, in.Host = t.unit.Name, t.host
	}
	switch task.Spec.Kind {
	case factoryv1beta1.TaskPlan:
		in.Plan, in.Branch = true, planTaskBranch(task, t.problemRound)
		in.MaxRounds = int(planTries(task, agent))
	case factoryv1beta1.TaskTriage:
		in.Triage = true
		envs, err := projectEnvironments(ctx, t.r.Client, task.Namespace)
		if err != nil {
			return in, err
		}
		for _, e := range envs {
			in.Environments = append(in.Environments, e.Name)
		}
	case factoryv1beta1.TaskScore:
		in.Score = true
		if s := task.Spec.Score; s != nil {
			in.Judged, in.ScoreCriteria = s.TaskRef.Name, s.Criteria
		}
	}
	return in, nil
}

// kindFacts reads a Plan, Triage or Score Task's facts as its reconciler
// always has, with the run the tick read through the Workers.
func (t *taskTurn) kindFacts(ctx context.Context, run model.RunState) (model.TaskFacts, error) {
	r, task, status := t.r, t.task, t.status
	switch task.Spec.Kind {
	case factoryv1beta1.TaskPlan:
		facts, err := r.planFacts(ctx, task, status, t.agents.implementer, run)
		facts.Pause = problemPause(t.problem)
		return facts, err
	case factoryv1beta1.TaskTriage:
		return r.triageFacts(ctx, task, status, run)
	}
	return r.scoreFacts(ctx, task, status, run)
}

// prepareKind readies a Plan, Triage or Score Task's run before its Sandbox,
// for an offer and a resume alike: a plan run needs the Agent's credentials
// and the Problem bot's Secret, which the Problem makes with its repository; a
// triage or judge run the Agent's credentials and the Unit's agent Git
// access, the Standard on main and the issue open (runInputs), and a
// triager the project's test environments, which it may name. Not ready,
// the status says why and result when to look again.
func (t *taskTurn) prepareKind(ctx context.Context, role string, offer bool) (bool, error) {
	r, task, status := t.r, t.task, t.status
	if task.Spec.Kind == factoryv1beta1.TaskPlan {
		if found, err := r.agentCredentials(ctx, task, status, t.agents.implementer); err != nil || !found {
			if err == nil {
				t.result = ctrl.Result{RequeueAfter: r.secretRecheck()}
			}
			return false, err
		}
		gitSecret := problemGitSecret(t.problem.Name)
		var secret corev1.Secret
		err := r.APIReader.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: gitSecret}, &secret)
		if apierrors.IsNotFound(err) {
			r.progress(task, status, metav1.ConditionFalse, "CredentialsNotFound",
				fmt.Sprintf("Secret %s of Problem %s not found; the Problem makes it with its repository", gitSecret,
					t.problem.Name))
			t.result = ctrl.Result{RequeueAfter: r.secretRecheck()}
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if offer {
			status.Branch = planTaskBranch(task, t.problemRound)
		}
		t.planReady = true
		return true, nil
	}
	in, result, err := r.runInputs(ctx, task, status, t.unit, t.agents, role)
	if in == nil {
		t.result = result
		return false, err
	}
	var envs []runEnvironment
	if task.Spec.Kind == factoryv1beta1.TaskTriage {
		// The triager reads the project's test environments, which it may
		// name for the issue (docs/plans/done/test-environments.md, T13).
		if envs, err = listedEnvironments(ctx, r.Client, task.Namespace); err != nil {
			return false, err
		}
		// And the repository's other issues, which a duplicate names one of
		// (#556).
		if in.others, err = r.otherIssues(ctx, in, int(task.Spec.Issue)); err != nil {
			return false, err
		}
	}
	t.in, t.envs = in, envs
	return true, nil
}

// otherIssues reads the repository's open and recently closed issues, as
// the triager of issue sees them (model.TriageOthers).
func (r *TaskReconciler) otherIssues(ctx context.Context, in *runInput, issue int) ([]model.TriageOther, error) {
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	open, err := in.provider.ListIssues(gitCtx, in.repo, "")
	if err != nil {
		return nil, err
	}
	closed, err := in.provider.ListClosedIssues(gitCtx, in.repo, model.MaxTriageOthers)
	if err != nil {
		return nil, err
	}
	return model.TriageOthers(issue, triageOthersOf(open), triageOthersOf(closed)), nil
}

// triageOthersOf is issues by number and title.
func triageOthersOf(issues []ports.Issue) []model.TriageOther {
	out := make([]model.TriageOther, 0, len(issues))
	for _, i := range issues {
		out = append(out, model.TriageOther{Number: i.Number, Title: i.Title})
	}
	return out
}

// buildKind is the Sandbox of a Plan, Triage or Score Task's offered or
// resumed run, from the inputs prepareKind read: a planner's on the problem
// repository with the Problem's bot, its branch the Problem round's; a triager's
// or a judge's on the Unit's repository.
func (t *taskTurn) buildKind(ctx context.Context, role, name string) (sandboxRun, error) {
	r, task, status, agent := t.r, t.task, t.status, t.agents.implementer
	if task.Spec.Kind != factoryv1beta1.TaskPlan {
		if t.in == nil {
			return sandboxRun{}, fmt.Errorf("the turn of sandbox %s was offered before it was readied", name)
		}
		return r.sandboxRunOf(ctx, task, status, t.unit, t.agents, role, name, t.in, t.envs)
	}
	if !t.planReady {
		return sandboxRun{}, fmt.Errorf("the turn of sandbox %s was offered before it was readied", name)
	}
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, task.Namespace, t.problem.Spec.GitProviderRef.Name)
	if err != nil {
		return sandboxRun{}, err
	}
	if t.problem.Status.RepositoryURL == "" {
		return sandboxRun{}, fmt.Errorf("problem %s has no repository to plan in", t.problem.Name)
	}
	repo := provider.Repository(problemRepository(t.problem))
	run := status.DeepCopy()
	run.Branch = planTaskBranch(task, t.problemRound)
	ci, err := r.draftCI(ctx, task, t.problem.Spec.GitProviderRef.Name)
	if err != nil {
		return sandboxRun{}, err
	}
	return sandboxRun{
		ci:   ci,
		task: task, status: run, agent: agent, name: name, role: model.RolePlanner,
		repoURL: repo.CloneURL, gitSecret: problemGitSecret(t.problem.Name), goal: task.Spec.Goal,
		maxRounds: planTries(task, agent), problem: t.problem.Name, problemRound: t.problemRound,
		workspaceMemory: r.WorkspaceMemory, checkpointClass: r.CheckpointClass, placement: r.SandboxPlacement,
		pullSecrets: r.SharedPullSecrets, modelProxyURL: r.sandboxModelProxy(agent),
	}, nil
}

// draftCI is the CI system a drafted template has to work on, that of the
// GitProvider named, or "" for a Task that neither drafts nor proves one.
func (r *TaskReconciler) draftCI(ctx context.Context, task *factoryv1beta1.Task, provider string) (string, error) {
	if step := model.PassStep(task.Labels[factoryv1beta1.LabelProblemStep]); !step.Drafts() && !step.Proves() {
		return "", nil
	}
	ci, err := providerCI(ctx, r.Client, client.ObjectKey{Namespace: task.Namespace, Name: provider})
	return ci.Name, err
}

// kindEnding is a Plan, Triage or Score Task's half of a failure the engine
// carries out (engine.TaskInput.Ending), before the run ends: the feedback
// the status keeps, which its Problem reads; a judge run's criteria all
// Unclear, with why; and the triage's failure on the issue, which stays
// status/proposed, counting the issue's failed Triage Tasks, this one with
// them. None has a pull request to say anything on, and no issue goes back
// to a person: a Crew triages its issue again, and a Problem or a Scorer reads
// the failure from the Task. A person's request for changes to a plan is kept too.
func (t *taskTurn) kindEnding(ctx context.Context, step model.TaskStep) error {
	if step.Action == model.ActionRetry && step.TriesAgain {
		// A person's request for changes, of the round that still counts here.
		t.status.ChangesAsked = &factoryv1beta1.TaskChangesAsked{Round: t.status.Round, Commit: t.status.Commit,
			By: t.facts.WaitingPull.People.ChangesBy}
	}
	if step.Action != model.ActionFail {
		return nil
	}
	r, task, status := t.r, t.task, t.status
	why := cmp.Or(step.Feedback, step.Message)
	switch task.Spec.Kind {
	case factoryv1beta1.TaskScore:
		criteria := scoreCriteria(task)
		status.Score = scoreStatus(criteria, model.UnclearScore(criteria, "The judge run failed: "+why))
	case factoryv1beta1.TaskTriage:
		tries, err := r.failedTriages(ctx, task)
		if err != nil {
			return err
		}
		provider, repo, err := r.gitRepo(ctx, t.unit)
		if err == nil {
			gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
			err = provider.CommentIssue(gitCtx, repo, int(task.Spec.Issue), model.TriageFailedComment(task.Name, why, tries))
			cancel()
		}
		if err != nil {
			logf.FromContext(ctx).Info("Could not comment on the issue", "issue", task.Spec.Issue, "error", err.Error())
		}
	}
	status.Feedback = step.Feedback
	return nil
}

// outcome keeps what a Triage or Score Task's run decided in the status
// (engine.TaskInput.Outcome), before the run ends: the triager's decision
// and what was applied of it, or the judge's verdicts under the criteria's
// own texts.
func (t *taskTurn) outcome(_ context.Context, o engine.Outcome) error {
	status := t.status
	if d := o.Triage; d != nil {
		status.Triage = &factoryv1beta1.TriageDecision{Decision: d.Decision, Reason: d.Reason, Criteria: d.Criteria,
			Question: d.Question, Duplicate: int32(d.Duplicate), Applied: o.Applied, Environments: d.Environments,
			Risk: d.Risk}
		status.Summary = d.Reason
	}
	if o.Score != nil {
		status.Score = scoreStatus(scoreCriteria(t.task), o.Score)
	}
	return nil
}

// scoreCriteria are a Score Task's criteria.
func scoreCriteria(task *factoryv1beta1.Task) []string {
	if task.Spec.Score == nil {
		return nil
	}
	return task.Spec.Score.Criteria
}

// kindCarried says in the status and the log what a Plan, Triage or Score
// Task's own step did (step is the tick's result): a pushed plan waits for
// its Problem's check, a checked one of an outside agent for a person, an accepted plan, a decision applied and verdicts given
// ended the Task, and a failure failed it, as their reconcilers always said.
func (t *taskTurn) kindCarried(ctx context.Context, step model.TaskStep) {
	log, task, status := logf.FromContext(ctx), t.task, t.status
	switch {
	case step.Action == model.ActionAwaitPlanCheck:
		t.r.progress(task, status, metav1.ConditionTrue, "WaitingForProblem", step.Message)
		log.Info("Planner pushed a plan", "commit", status.Commit, "round", status.Round, "problemRound", t.problemRound)
	case step.Action == model.ActionAwaitApproval:
		t.r.progress(task, status, metav1.ConditionTrue, model.ReasonAwaitingApproval, planWaitMessage(task, status))
		log.Info("Put the plan up for a person's approval", "commit", status.Commit, "round", status.Round,
			"problemRound", t.problemRound)
	case step.Action == model.ActionPlanAccepted:
		log.Info("Problem accepted the plan of Task", "commit", status.Commit, "round", status.Round)
	case step.Action == model.ActionScored:
		pass, fail, unclear := 0, 0, 0
		for _, c := range status.Score.Criteria {
			switch c.Verdict {
			case factoryv1beta1.ScorePass:
				pass++
			case factoryv1beta1.ScoreFail:
				fail++
			default:
				unclear++
			}
		}
		log.Info("Scored Task", "judged", t.task.Spec.Score.TaskRef.Name, "pass", pass, "fail", fail, "unclear", unclear)
	case step.Action == model.ActionTriaged && status.Triage != nil:
		log.Info("Triaged issue", "issue", task.Spec.Issue, "decision", status.Triage.Decision,
			"applied", status.Triage.Applied)
	case step.Action == model.ActionFail && status.Phase == factoryv1beta1.TaskFailed:
		log.Info("Failed Task", "reason", cmp.Or(step.Reason, model.ReasonFailed), "message", step.Message)
	}
}
