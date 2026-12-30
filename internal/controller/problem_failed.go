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
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/taskfacts"
)

// A Problem's failed issues (plans/problem-failed-issues.md): the issues of the
// Units it made that were handed back to a person, each with why, for
// the person to answer in a prompt.

const (
	// eventIssueFailed says an issue of the Problem's Units was handed back.
	eventIssueFailed = "IssueFailed"
	// reasonIssuesWaiting is IssuesFailed's reason while failed issues wait.
	reasonIssuesWaiting = "IssuesWaiting"
)

// failedIssue is an open issue of Unit name that was handed back to a
// person, with why, decided from the Unit's Tasks.
func failedIssue(name string, number int, title, url string, labels []string, body string,
	tasks []model.IssueTask) model.FailedIssue {
	kind, reason, tries := model.FailedReason(number, labels, body, tasks)
	return model.FailedIssue{Unit: name, Number: number, Title: title, URL: url, Body: body, Kind: kind,
		Reason: reason, Tries: tries}
}

// failedRelease is failed issue's milestone as it is now when the issue is a
// release step (labelled kind/release, in a milestone) of a release not yet
// tagged, else nil: the
// milestone's closed issues a Task merged, and when the step's last try
// stopped, from the Unit's tasks.
func failedRelease(ctx context.Context, provider interface {
	ports.GitHost
	ports.Issues
}, repo ports.Repository,
	issue ports.Issue, tasks []model.IssueTask) (*model.FailedRelease, error) {
	if !slices.Contains(issue.Labels, model.LabelRelease) || issue.Milestone == 0 {
		return nil, nil
	}
	// A release that went out (a person tagged it) has nothing left to
	// prepare, so closing its step is right whatever merged.
	if tag, err := provider.GetTag(ctx, repo, issue.MilestoneTitle); err != nil || tag != "" {
		return nil, err
	}
	issues, err := provider.MilestoneIssues(ctx, repo, issue.Milestone)
	if err != nil {
		return nil, fmt.Errorf("issues of milestone %s: %w", issue.MilestoneTitle, err)
	}
	titles := map[int]string{}
	var prepared []int
	for _, i := range issues {
		if slices.Contains(i.Labels, model.LabelRelease) {
			prepared = append(prepared, i.Number)
		}
		if i.State != stateOpen {
			titles[i.Number] = i.Title
		}
	}
	return model.NewFailedRelease(issue.MilestoneTitle, issue.Number, titles, prepared, tasks), nil
}

// issueTasks are the namespace's Tasks on an issue, by Unit, as
// model.FailedReason sees them. A Task is Merged by the rule the metrics and
// the report use, model.MergedChange (#220): one that ended with nothing to do
// merged nothing, so "already merged it" is no answer to its issue.
func issueTasks(tasks []factoryv1beta1.Task) map[string][]model.IssueTask {
	out := map[string][]model.IssueTask{}
	for _, t := range tasks {
		if t.Spec.Issue == 0 || t.Spec.UnitRef.Name == "" || t.Spec.Kind == factoryv1beta1.TaskTriage ||
			isSpec(&t) && t.Status.Phase == factoryv1beta1.TaskMerged {
			// A merged spec leaves its issue to be built: it merged no issue.
			continue
		}
		it := model.IssueTask{Name: t.Name, Issue: int(t.Spec.Issue), Merged: model.MergedChange(taskfacts.Metric(&t)),
			Failed: t.Status.Phase == factoryv1beta1.TaskFailed, NoCI: failedNoCI(&t.Status),
			Unseen: failedUnseen(&t.Status), Created: t.CreationTimestamp.Time}
		if t.Status.CompletedAt != nil {
			it.Completed = t.Status.CompletedAt.Time
		}
		if cond := meta.FindStatusCondition(t.Status.Conditions, ConditionSucceeded); cond != nil {
			it.Message = cond.Message
			it.Blocked = it.Failed && cond.Reason == model.ReasonBlocked
		}
		out[t.Spec.UnitRef.Name] = append(out[t.Spec.UnitRef.Name], it)
	}
	return out
}

// recordFailed sets the Problem's failed issues to the ones found, by Unit
// and number; the status holds the first model.MaxFailedIssues. When a
// repository couldn't be read (partial), found has only the ones the status
// listed for it, so the count doesn't go down. Each listed issue the status
// didn't list before gets an IssueFailed Event once that status is written, and IssuesFailed says the
// first and how many more wait.
func (r *ProblemReconciler) recordFailed(ctx context.Context, problem *factoryv1beta1.Problem, found []model.FailedIssue,
	partial bool) {
	found = slices.Clone(found)
	slices.SortFunc(found, func(a, b model.FailedIssue) int {
		if c := strings.Compare(a.Unit, b.Unit); c != 0 {
			return c
		}
		return a.Number - b.Number
	})
	count := int32(len(found))
	found = found[:min(len(found), model.MaxFailedIssues)]
	status := &problem.Status
	listed := make([]factoryv1beta1.ProblemFailedIssue, 0, len(found))
	for _, f := range found {
		listed = append(listed, factoryv1beta1.ProblemFailedIssue{Unit: f.Unit, Number: int32(f.Number),
			Title: model.Clip(f.Title, 255), URL: f.URL, Kind: f.Kind, Reason: model.Clip(f.Reason, 1000),
			Tries: int32(f.Tries)})
		if !slices.ContainsFunc(status.Failed, func(s factoryv1beta1.ProblemFailedIssue) bool {
			return s.Unit == f.Unit && int(s.Number) == f.Number
		}) {
			logf.FromContext(ctx).Info("An issue was handed back to the person", "unit", f.Unit,
				"number", f.Number, "kind", f.Kind)
			r.eventAfterStatusWrite(ctx, problem, corev1.EventTypeWarning, eventIssueFailed, "ListFailedIssue",
				model.FailedMessage([]model.FailedIssue{f}, 1))
		}
	}
	if partial {
		count = max(count, status.FailedWaiting)
	}
	if status.FailedWaiting != count {
		logf.FromContext(ctx).Info("Failed issues wait for the person", "count", count)
	}
	status.FailedWaiting = count
	status.Failed = nil
	if len(listed) > 0 {
		status.Failed = listed
	}
	switch {
	case count > 0:
		setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionIssuesFailed, metav1.ConditionTrue,
			reasonIssuesWaiting, model.FailedMessage(found, int(count)))
	case meta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionIssuesFailed) != nil:
		setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionIssuesFailed, metav1.ConditionFalse,
			factoryv1beta1.ReasonResolved, "No failed issue waits for the person")
	}
}

// lastFailed are the failed issues the Problem last saw in Unit name,
// without their bodies, which the status doesn't keep.
func lastFailed(problem *factoryv1beta1.Problem, name string) []model.FailedIssue {
	var out []model.FailedIssue
	for _, f := range problem.Status.Failed {
		if f.Unit == name {
			out = append(out, model.FailedIssue{Unit: f.Unit, Number: int(f.Number), Title: f.Title,
				URL: f.URL, Kind: f.Kind, Reason: f.Reason, Tries: int(f.Tries)})
		}
	}
	return out
}

// failedToCheck are the Problem's waiting failed issues, as its status lists
// them, for model.CheckFailedAnswers. The status keeps no bodies, so an
// unclear one the answers retry, or recommend retrying, is read from the Git
// host: its clarification must make the whole body pass the Crew's check. So
// is a release step the answers close, or recommend closing, with its
// milestone as it is now: work merged since its last try stopped keeps it
// open. A Standard change the answers retry, or recommend retrying, is
// checked for its proposal branch: a retry of one whose branch is gone has
// nothing to merge. One that is gone is checked without its body.
func (r *ProblemReconciler) failedToCheck(ctx context.Context, problem *factoryv1beta1.Problem,
	answers []model.FailedAnswer) ([]model.FailedIssue, error) {
	out := make([]model.FailedIssue, 0, len(problem.Status.Failed))
	for _, f := range problem.Status.Failed {
		out = append(out, model.FailedIssue{Unit: f.Unit, Number: int(f.Number), Title: f.Title, URL: f.URL,
			Kind: f.Kind, Reason: f.Reason, Tries: int(f.Tries)})
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	var tasks map[string][]model.IssueTask
	for i, f := range out {
		answered := func(match func(model.FailedAnswer) bool) bool {
			return slices.ContainsFunc(answers, func(a model.FailedAnswer) bool {
				return a.Unit == f.Unit && a.Issue == f.Number && match(a)
			})
		}
		retries := answered(model.FailedAnswer.Retries)
		closes := answered(model.FailedAnswer.Closes)
		if !retries && !closes {
			continue
		}
		var c factoryv1beta1.Unit
		err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: f.Unit}, &c)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("reading Unit %s: %w", f.Unit, err)
		}
		if madeIn(&c) == "" {
			continue
		}
		provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, c.Namespace, c.Spec.GitProviderRef.Name)
		if err != nil {
			return nil, err
		}
		provider = forUnit(provider, &c)
		repo := provider.Repository(madeIn(&c))
		issue, err := provider.GetIssue(gitCtx, repo, f.Number)
		if errors.Is(err, ports.ErrIssueNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("reading %s#%d: %w", f.Unit, f.Number, err)
		}
		out[i].Body = issue.Body
		if retries {
			if out[i].ProposalGone, err = goneProposal(gitCtx, provider, repo, issue); err != nil {
				return nil, fmt.Errorf("reading %s#%d's proposal branch: %w", f.Unit, f.Number, err)
			}
		}
		if !closes {
			continue
		}
		if tasks == nil {
			var list factoryv1beta1.TaskList
			if err := r.List(ctx, &list, client.InNamespace(problem.Namespace)); err != nil {
				return nil, fmt.Errorf("listing Tasks: %w", err)
			}
			tasks = issueTasks(list.Items)
		}
		if out[i].Release, err = failedRelease(gitCtx, provider, repo, issue, tasks[f.Unit]); err != nil {
			return nil, fmt.Errorf("reading %s#%d's release: %w", f.Unit, f.Number, err)
		}
	}
	return out, nil
}

// answerFailed does what the plan's answers to failed issues say: one to
// retry gets its clarification appended to its body and is labelled ready
// again, for the Crew; one to close is closed. Each gets a comment with the
// planner's why and the round's prompts. An issue no longer handed back
// (answered by an earlier try or by a person on the Git host, or gone with
// its Unit) is left as it is. A close of an issue that waits on an open
// one waits for the round's other closes, so a round closes an issue and the
// Standard change it waits on in either order (#976); one still waiting
// after them is refused: it gets a comment saying why and stays handed back,
// and the rest of the round goes on. It returns how many it retried and
// closed now, and the refused closes as "unit#3 (waits on #4)".
func (r *ProblemReconciler) answerFailed(ctx context.Context, problem *factoryv1beta1.Problem,
	answers []model.FailedAnswer) (retried, closed int, refused []string, err error) {
	if len(answers) == 0 {
		return 0, 0, nil, nil
	}
	status := &problem.Status
	round := int(status.Round)
	prompts := takenPrompts(problem)
	var filed []string
	for _, i := range status.Issues {
		if i.Round == status.Round {
			filed = append(filed, strings.TrimSpace(fmt.Sprintf("%s#%d %s %s", i.Repository, i.Number, i.Title, i.URL)))
		}
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	// answer answers one issue; a close that waits on an open issue is left
	// for later, with what it waits on.
	answer := func(c answering) ([]string, error) {
		if c.answer.Answer != model.AnswerRetry {
			blockers, err := c.provider.OpenBlockers(gitCtx, c.repo, c.issue.Number)
			if err != nil {
				return nil, fmt.Errorf("reading %s#%d's dependencies: %w", c.answer.Unit, c.issue.Number, err)
			}
			if len(blockers) > 0 {
				return blockers, nil
			}
		}
		err := answerFailedIssue(gitCtx, c.provider, c.repo, c.issue, c.answer, round,
			model.FailedComment(c.answer, problem.Name, round, tending(status), prompts, filed))
		if errors.Is(err, ports.ErrOpenDependencies) {
			return []string{"an open issue"}, nil // one opened since it was read
		}
		if err != nil {
			return nil, fmt.Errorf("answering %s#%d: %w", c.answer.Unit, c.issue.Number, err)
		}
		logf.FromContext(ctx).Info("Answered a failed issue", "unit", c.answer.Unit,
			"number", c.issue.Number, "answer", c.answer.Answer)
		if c.answer.Answer == model.AnswerRetry {
			retried++
		} else {
			closed++
		}
		return nil, nil
	}
	var waiting []answering
	for _, a := range answers {
		if !a.Applies() {
			continue // a wait or an ask leaves it handed back
		}
		forgetFailed(problem, a.Unit, a.Issue)
		c, ok, err := r.openFailed(ctx, gitCtx, problem, a)
		if err != nil {
			return retried, closed, nil, err
		}
		if !ok {
			continue
		}
		if c.blockers, err = answer(c); err != nil {
			return retried, closed, nil, err
		}
		if len(c.blockers) > 0 {
			waiting = append(waiting, c)
		}
	}
	// Each pass closes the waiting issues whose blockers the round closed.
	for progress := true; progress && len(waiting) > 0; {
		progress = false
		var still []answering
		for _, c := range waiting {
			if c.blockers, err = answer(c); err != nil {
				return retried, closed, nil, err
			}
			if len(c.blockers) > 0 {
				still = append(still, c)
			} else {
				progress = true
			}
		}
		waiting = still
	}
	for _, c := range waiting {
		if err := c.provider.CommentIssue(gitCtx, c.repo, c.issue.Number,
			model.CloseRefusedComment(c.answer, problem.Name, round, tending(status), c.blockers)); err != nil {
			return retried, closed, nil, fmt.Errorf("commenting on %s#%d: %w", c.answer.Unit, c.issue.Number, err)
		}
		logf.FromContext(ctx).Info("Could not close a failed issue: it waits on open issues",
			"unit", c.answer.Unit, "number", c.issue.Number, "blockers", c.blockers)
		refused = append(refused, fmt.Sprintf("%s#%d (waits on %s)", c.answer.Unit, c.issue.Number,
			strings.Join(c.blockers, ", ")))
	}
	return retried, closed, refused, nil
}

// answering is a failed issue a round answers, on its Git host, and while
// its close waits, the open issues it waits on.
type answering struct {
	answer   model.FailedAnswer
	provider interface {
		ports.GitHost
		ports.Issues
	}
	repo     ports.Repository
	issue    ports.Issue
	blockers []string
}

// openFailed reads the failed issue an answer is to. It is not ok when the
// issue or its Unit is gone, or it is no longer handed back.
func (r *ProblemReconciler) openFailed(ctx, gitCtx context.Context, problem *factoryv1beta1.Problem,
	a model.FailedAnswer) (answering, bool, error) {
	var c factoryv1beta1.Unit
	err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: a.Unit}, &c)
	if apierrors.IsNotFound(err) {
		return answering{}, false, nil // gone, and its issues with it
	}
	if err != nil {
		return answering{}, false, fmt.Errorf("reading Unit %s: %w", a.Unit, err)
	}
	if madeIn(&c) == "" {
		return answering{}, false, nil
	}
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, c.Namespace, c.Spec.GitProviderRef.Name)
	if err != nil {
		return answering{}, false, err
	}
	provider = forUnit(provider, &c)
	repo := provider.Repository(madeIn(&c))
	issue, err := provider.GetIssue(gitCtx, repo, a.Issue)
	if errors.Is(err, ports.ErrIssueNotFound) {
		return answering{}, false, nil // deleted on the Git host: nothing waits
	}
	if err != nil {
		return answering{}, false, fmt.Errorf("reading %s#%d: %w", a.Unit, a.Issue, err)
	}
	if issue.State != stateOpen || !model.IsFailedIssue(issue.Labels) {
		return answering{}, false, nil // answered by an earlier try, or by a person on the Git host
	}
	return answering{answer: a, provider: provider, repo: repo, issue: issue}, true, nil
}

// answerFailedIssue retries or closes one failed issue. A retry's ready
// label in place of needs-human, what marks it answered, comes last, so a
// try that stops part way is done again, its comment maybe twice; the
// clarification is appended once a round. A close closes first, so a try
// that stops after it leaves the issue closed without its comment, or its
// proposal undeleted.
func answerFailedIssue(ctx context.Context, provider interface {
	ports.GitHost
	ports.Issues
}, repo ports.Repository,
	issue ports.Issue, a model.FailedAnswer, round int, comment string) error {
	if a.Answer == model.AnswerRetry {
		if body := model.ClarifiedBody(issue.Body, round, a.Clarify); body != issue.Body {
			if err := provider.EditIssueBody(ctx, repo, issue.Number, body); err != nil {
				return err
			}
		}
		if err := provider.EnsureLabels(ctx, repo, issueLabels()); err != nil {
			return err
		}
		if err := provider.CommentIssue(ctx, repo, issue.Number, comment); err != nil {
			return err
		}
		// status/ready is exclusive and takes needs-human's place; removing
		// needs-human too keeps a host without exclusive labels right.
		if err := provider.AddIssueLabel(ctx, repo, issue.Number, model.LabelReady); err != nil {
			return err
		}
		return provider.RemoveIssueLabel(ctx, repo, issue.Number, model.LabelNeedsHuman)
	}
	// The close comes first, so one the host refuses (a blocker opened since
	// they were read) leaves the issue as it was, its proposal kept (#994).
	if err := provider.CloseIssue(ctx, repo, issue.Number); err != nil {
		return err
	}
	if err := provider.CommentIssue(ctx, repo, issue.Number, comment); err != nil {
		return err
	}
	// A closed Standard change is never retried: nothing reads its proposal.
	return deleteChangeProposal(ctx, provider, repo, issue)
}

// forgetFailed takes an answered failed issue off the Problem's list.
func forgetFailed(problem *factoryv1beta1.Problem, unit string, number int) {
	status := &problem.Status
	before := len(status.Failed)
	status.Failed = slices.DeleteFunc(status.Failed, func(f factoryv1beta1.ProblemFailedIssue) bool {
		return f.Unit == unit && int(f.Number) == number
	})
	if len(status.Failed) < before && status.FailedWaiting > 0 {
		status.FailedWaiting--
	}
	if len(status.Failed) == 0 {
		status.Failed = nil
	}
}
