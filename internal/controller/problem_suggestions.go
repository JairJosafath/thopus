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
	"path"
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The reviewers' suggestions for a Problem's apps (#375): the Problem lists the
// ones waiting in its Units' repositories, a prompt answers them, and the
// operator takes or closes each as the plan says. Labels and milestones stay
// the operator's.

// recordSuggestions sets the Problem's waiting suggestions to the ones found,
// by Unit and number; the status holds the first model.MaxSuggestions.
// When a repository couldn't be read (partial), found has only the ones the
// status listed for it, so the count doesn't go down.
func recordSuggestions(ctx context.Context, problem *factoryv1beta1.Problem, found []model.Suggestion, partial bool) {
	found = slices.Clone(found)
	slices.SortFunc(found, func(a, b model.Suggestion) int {
		if c := strings.Compare(a.Unit, b.Unit); c != 0 {
			return c
		}
		return a.Number - b.Number
	})
	listed := make([]factoryv1beta1.ProblemSuggestion, 0, min(len(found), model.MaxSuggestions))
	for _, s := range found[:min(len(found), model.MaxSuggestions)] {
		listed = append(listed, factoryv1beta1.ProblemSuggestion{Unit: s.Unit, Number: int32(s.Number),
			Title: model.Clip(s.Title, 255), URL: s.URL, Criteria: s.Criteria})
	}
	status := &problem.Status
	count := int32(len(found))
	if partial {
		count = max(count, status.SuggestionsWaiting)
	}
	if status.SuggestionsWaiting != count {
		logf.FromContext(ctx).Info("Reviewers' suggestions wait for the person", "count", count)
	}
	status.SuggestionsWaiting = count
	status.Suggestions = nil
	if len(listed) > 0 {
		status.Suggestions = listed
	}
}

// waitingSuggestions are the Problem's waiting suggestions, as its status lists them.
func waitingSuggestions(problem *factoryv1beta1.Problem) []model.Suggestion {
	out := make([]model.Suggestion, 0, len(problem.Status.Suggestions))
	for _, s := range problem.Status.Suggestions {
		out = append(out, model.Suggestion{Unit: s.Unit, Number: int(s.Number), Title: s.Title, URL: s.URL,
			Criteria: s.Criteria})
	}
	return out
}

// waitingSuggestion is open issue i of Unit c, a reviewer's suggestion
// that waits for an answer.
func waitingSuggestion(c *factoryv1beta1.Unit, i ports.Issue) model.Suggestion {
	return model.Suggestion{Unit: c.Name, Repository: repositoryName(c), Number: i.Number, Title: i.Title,
		URL: i.URL, Criteria: model.MissingAcceptanceCriteria(i.Body) == ""}
}

// repositoryName is the name of Unit c's repository on the Git host, the
// last part of its address.
func repositoryName(c *factoryv1beta1.Unit) string {
	if name := path.Base(strings.TrimSuffix(c.Status.RepositoryURL, "/")); name != "." && name != "/" {
		return name
	}
	return c.Name
}

// suggestionsToCheck are the suggestions a plan's answers are checked
// against: the ones the Problem's status lists, and, for an answer to one it
// doesn't list, that number as the Git host has it in each Unit the
// Problem made, when it waits there, so an answer is never refused for the
// list's length (#1019) and a refusal can say where the number does wait.
// Past model.MaxSuggestionAnswers answers it reads nothing: the check refuses
// the plan.
func (r *ProblemReconciler) suggestionsToCheck(ctx context.Context, problem *factoryv1beta1.Problem,
	answers []model.SuggestionAnswer) ([]model.Suggestion, error) {
	out := waitingSuggestions(problem)
	listed := func(unit string, number int) bool {
		return slices.ContainsFunc(out, func(s model.Suggestion) bool {
			return s.Unit == unit && s.Number == number
		})
	}
	var numbers []int
	for _, a := range answers {
		if !listed(a.Unit, a.Issue) && !slices.Contains(numbers, a.Issue) {
			numbers = append(numbers, a.Issue)
		}
	}
	if len(numbers) == 0 || len(answers) > model.MaxSuggestionAnswers {
		return out, nil
	}
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(problem.Namespace),
		client.MatchingLabels{factoryv1beta1.LabelProblem: problem.Name}); err != nil {
		return nil, fmt.Errorf("listing Units: %w", err)
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	for _, c := range units.Items {
		if madeIn(&c) == "" || !slices.ContainsFunc(numbers, func(n int) bool { return !listed(c.Name, n) }) {
			continue
		}
		provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, c.Namespace, c.Spec.GitProviderRef.Name)
		if err != nil {
			return nil, err
		}
		provider = forUnit(provider, &c)
		repo := provider.Repository(madeIn(&c))
		for _, n := range numbers {
			if listed(c.Name, n) {
				continue
			}
			issue, err := provider.GetIssue(gitCtx, repo, n)
			if errors.Is(err, ports.ErrIssueNotFound) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("reading %s#%d: %w", c.Name, n, err)
			}
			if issue.State == stateOpen && model.IsSuggestion(issue.Labels, issue.Body) {
				out = append(out, waitingSuggestion(&c, issue))
			}
		}
	}
	return out, nil
}

// lastSuggestions are the suggestions the Problem last saw in Unit name.
func lastSuggestions(problem *factoryv1beta1.Problem, name string) []model.Suggestion {
	return slices.DeleteFunc(waitingSuggestions(problem), func(s model.Suggestion) bool { return s.Unit != name })
}

// answerSuggestions does what the plan's answers say: a suggestion to take
// leaves the Later milestone, when its Unit is released, for the patch
// release right after the release in progress when its answer says fix: true,
// else for the round's release milestone (F6), and else for none, and is
// labelled ready, for the Crew; one to skip is closed. Each gets a comment
// with the planner's why and the round's prompts. One answered missing is
// left as it is, and what the operator found of it goes to run.unanswered. A
// suggestion that no longer waits (answered by an earlier try or
// by a person on the Git host, or gone with its issue or Unit) is left
// as it is. It returns how many it took and skipped now.
func (r *ProblemReconciler) answerSuggestions(ctx context.Context, run *roundApply,
	answers []model.SuggestionAnswer) (took, skipped int, err error) {
	if len(answers) == 0 {
		return 0, 0, nil
	}
	problem := run.problem
	status := &problem.Status
	prompts := takenPrompts(problem)
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	run.unanswered = nil
	for _, a := range answers {
		if a.Answer == model.AnswerMissing {
			found, err := r.foundMissing(gitCtx, problem, a)
			if err != nil {
				return took, skipped, err
			}
			run.unanswered = append(run.unanswered, model.UnansweredLine(a, found))
			continue
		}
		listed := forgetSuggestion(problem, a.Unit, a.Issue)
		var c factoryv1beta1.Unit
		err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: a.Unit}, &c)
		if apierrors.IsNotFound(err) {
			continue // gone, and its suggestions with it
		}
		if err != nil {
			return took, skipped, fmt.Errorf("reading Unit %s: %w", a.Unit, err)
		}
		if madeIn(&c) == "" {
			continue // nothing waits where it was never made
		}
		provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, c.Namespace, c.Spec.GitProviderRef.Name)
		if err != nil {
			return took, skipped, err
		}
		provider = forUnit(provider, &c)
		repo := provider.Repository(madeIn(&c))
		issue, err := provider.GetIssue(gitCtx, repo, a.Issue)
		if errors.Is(err, ports.ErrIssueNotFound) {
			continue // deleted on the Git host: nothing waits
		}
		if err != nil {
			return took, skipped, fmt.Errorf("reading %s#%d: %w", a.Unit, a.Issue, err)
		}
		if issue.State != stateOpen || !model.IsSuggestion(issue.Labels, issue.Body) {
			continue // answered by an earlier try, or by a person on the Git host
		}
		var milestone int64
		if a.Answer == model.AnswerTake && run.released[a.Unit] {
			if milestone, err = releaseMilestone(gitCtx, provider, repo, problem.Name, int(status.Round),
				a.Fix, problemModelCadence(problem)); err != nil {
				return took, skipped, fmt.Errorf("making the release milestone of %s: %w", a.Unit, err)
			}
		}
		var labels []string
		if a.Answer == model.AnswerTake && run.released[a.Unit] {
			labels = cadenceLabels(problemModelCadence(problem), tending(status), a.Now, a.Fix, issue.Labels)
		}
		if err := answerSuggestion(gitCtx, provider, repo, issue, a, milestone, labels,
			model.SuggestionComment(a, problem.Name, int(status.Round), prompts)); err != nil {
			return took, skipped, fmt.Errorf("answering %s#%d: %w", a.Unit, a.Issue, err)
		}
		logf.FromContext(ctx).Info("Answered a reviewer's suggestion", "unit", a.Unit, "number", a.Issue,
			"answer", a.Answer)
		if !listed && status.SuggestionsWaiting > 0 {
			status.SuggestionsWaiting-- // past the status's list, counted all the same
		}
		if a.Answer == model.AnswerTake {
			took++
		} else {
			skipped++
		}
	}
	return took, skipped, nil
}

// foundMissing says what the operator finds of the suggestion answer a names
// missing: a Unit the Problem has no more, or an issue its repository
// doesn't have, doesn't exist.
func (r *ProblemReconciler) foundMissing(ctx context.Context, problem *factoryv1beta1.Problem,
	a model.SuggestionAnswer) (string, error) {
	var c factoryv1beta1.Unit
	err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: a.Unit}, &c)
	if apierrors.IsNotFound(err) {
		return model.FoundGone, nil
	}
	if err != nil {
		return "", fmt.Errorf("reading Unit %s: %w", a.Unit, err)
	}
	if madeIn(&c) == "" {
		return model.FoundGone, nil
	}
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, c.Namespace, c.Spec.GitProviderRef.Name)
	if err != nil {
		return "", err
	}
	provider = forUnit(provider, &c)
	issue, err := provider.GetIssue(ctx, provider.Repository(madeIn(&c)), a.Issue)
	if errors.Is(err, ports.ErrIssueNotFound) {
		return model.FoundGone, nil
	}
	if err != nil {
		return "", fmt.Errorf("reading %s#%d: %w", a.Unit, a.Issue, err)
	}
	return model.FoundIssue(true, issue.State == stateOpen, issue.Labels, issue.Body), nil
}

// answerSuggestion takes one suggestion into milestone, 0 for none, with
// labels too, or closes it. A take's ready label, what marks it answered,
// comes last, so a try that stops part way is done again whole. A skip closes
// first, so a try that stops after it leaves the issue closed without its
// comment.
func answerSuggestion(ctx context.Context, provider ports.Issues, repo ports.Repository,
	issue ports.Issue, a model.SuggestionAnswer, milestone int64, labels []string, comment string) error {
	if a.Answer == model.AnswerTake {
		if issue.Milestone != milestone {
			if err := provider.SetIssueMilestone(ctx, repo, issue.Number, milestone); err != nil {
				return err
			}
		}
		if err := provider.EnsureLabels(ctx, repo, append(issueLabels(), cadenceIssueLabels()...)); err != nil {
			return err
		}
		for _, l := range labels {
			if err := provider.AddIssueLabel(ctx, repo, issue.Number, l); err != nil {
				return err
			}
		}
		if err := provider.CommentIssue(ctx, repo, issue.Number, comment); err != nil {
			return err
		}
		return provider.AddIssueLabel(ctx, repo, issue.Number, model.LabelReady)
	}
	// The close comes first, so one the host refuses (a dependency added on the
	// host) leaves the issue uncommented, and the next try comments it once.
	if err := provider.CloseIssue(ctx, repo, issue.Number); err != nil {
		return err
	}
	return provider.CommentIssue(ctx, repo, issue.Number, comment)
}

// forgetSuggestion takes an answered suggestion off the Problem's list, and
// reports whether the list had it.
func forgetSuggestion(problem *factoryv1beta1.Problem, unit string, number int) bool {
	status := &problem.Status
	before := len(status.Suggestions)
	status.Suggestions = slices.DeleteFunc(status.Suggestions, func(s factoryv1beta1.ProblemSuggestion) bool {
		return s.Unit == unit && int(s.Number) == number
	})
	if len(status.Suggestions) < before && status.SuggestionsWaiting > 0 {
		status.SuggestionsWaiting--
	}
	listed := len(status.Suggestions) < before
	if len(status.Suggestions) == 0 {
		status.Suggestions = nil
	}
	return listed
}

// problemOfTaskUnit maps a Unit's Task to the Problem that made the
// Unit: a Task's merge files reviewers' suggestions the Problem lists. A
// Plan Task is the Problem's own and left to Owns.
func problemOfTaskUnit(c client.Reader) func(context.Context, client.Object) []reconcile.Request {
	return func(ctx context.Context, obj client.Object) []reconcile.Request {
		task, ok := obj.(*factoryv1beta1.Task)
		if !ok || task.Spec.UnitRef.Name == "" {
			return nil
		}
		var unit factoryv1beta1.Unit
		if err := c.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: task.Spec.UnitRef.Name},
			&unit); err != nil {
			return nil
		}
		if name := unit.Labels[factoryv1beta1.LabelProblem]; name != "" {
			return []reconcile.Request{requestFor(task.Namespace, name)}
		}
		return nil
	}
}
