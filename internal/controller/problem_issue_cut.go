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
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// The issues that were cut from a Problem's context (docs/design.md, "Small
// tasks", #813): when main's context changes, by a round or by a person, each
// issue that rests on what is different is marked, open or done, with a label
// and the changes in its text. The mark starts nothing and stops nothing.

// cutRecords are the Problem's issues that were cut, with their places in its
// status.
func cutRecords(problem *factoryv1beta1.Problem) (records []model.CutRecord, at []int) {
	for i, issue := range problem.Status.Issues {
		if c := issue.Cut; c != nil {
			records = append(records, model.CutRecord{Unit: c.Unit, About: c.About, Round: int(issue.Round),
				Context: c.Context, Changed: c.Changed})
			at = append(at, i)
		}
	}
	return records, at
}

// changedIssues are the issues the next round's planner has to look at again,
// by Unit.
func changedIssues(problem *factoryv1beta1.Problem) map[string][]model.WorkspaceIssueChange {
	records, at := cutRecords(problem)
	out := map[string][]model.WorkspaceIssueChange{}
	for _, i := range model.UnplannedChanges(records) {
		issue := problem.Status.Issues[at[i]]
		out[issue.Cut.Unit] = append(out[issue.Cut.Unit], model.WorkspaceIssueChange{
			WorkspaceIssue: model.WorkspaceIssue{Number: int(issue.Number), Title: issue.Title}, Says: issue.Cut.Changed})
	}
	return out
}

// markIssues holds each issue against main's context as the status has it, from
// the commit it was last held against, and marks those a change touches. The
// caller writes the status. An issue that couldn't be marked is held against
// the same commit again next time, and one that was isn't: a mark that is
// there already changes nothing.
func (r *ProblemReconciler) markIssues(ctx context.Context, problem *factoryv1beta1.Problem) error {
	status := &problem.Status
	now := status.ContextCommit
	behind := map[string][]int{}
	for i, issue := range status.Issues {
		if c := issue.Cut; c != nil && now != "" && c.Compared != now {
			behind[c.Compared] = append(behind[c.Compared], i)
		}
	}
	if len(behind) == 0 {
		return nil
	}
	is, err := r.contextAt(ctx, problem, now)
	if err != nil {
		return err
	}
	var failed error
	for from, issues := range behind {
		was, err := r.contextAt(ctx, problem, from)
		if errors.Is(err, ports.ErrCommitNotFound) {
			// Main was replaced by hand: there is nothing to compare with.
			logf.FromContext(ctx).Info("Could not compare issues with the context they were cut from", "commit", from,
				"issues", len(issues))
			for _, i := range issues {
				status.Issues[i].Cut.Compared = now
			}
			continue
		}
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		records := make([]model.CutRecord, len(issues))
		for j, i := range issues {
			records[j] = model.CutRecord{Unit: status.Issues[i].Cut.Unit, About: status.Issues[i].Cut.About,
				Changed: status.Issues[i].Cut.Changed}
		}
		touched, records := is.TouchedIssues(was, records)
		says := map[int][]string{}
		for _, t := range touched {
			says[t.At] = t.Says
		}
		for j, i := range issues {
			issue := &status.Issues[i]
			if len(says[j]) > 0 {
				if err := r.markIssue(ctx, problem, issue, says[j]); err != nil {
					failed = errors.Join(failed, err)
					continue
				}
			}
			issue.Cut.About, issue.Cut.Changed, issue.Cut.Compared = records[j].About, records[j].Changed, now
		}
	}
	return failed
}

// contextAt reads main's context as it was at a commit.
func (r *ProblemReconciler) contextAt(ctx context.Context, problem *factoryv1beta1.Problem, commit string) (
	model.ContextReading, error) {
	var none model.ContextReading
	units, err := r.contextUnits(ctx, problem)
	if err != nil {
		return none, err
	}
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return none, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	tree, err := provider.ReadMainAt(gitCtx, provider.Repository(model.ProblemRepository(problem.Name)), commit,
		[]string{model.ContextDir + "/"})
	if err != nil {
		return none, err
	}
	return model.ReadContext(model.ReadContextDir(planFiles(tree), model.ContextDir), units), nil
}

// markIssue labels an issue and writes the changes in its text. An issue or a
// Unit that is gone needs no mark.
func (r *ProblemReconciler) markIssue(ctx context.Context, problem *factoryv1beta1.Problem,
	issue *factoryv1beta1.ProblemIssue, says []string) error {
	var unit factoryv1beta1.Unit
	err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: issue.Cut.Unit}, &unit)
	if apierrors.IsNotFound(err) {
		return nil
	} else if err != nil {
		return err
	}
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, unit.Namespace, unit.Spec.GitProviderRef.Name)
	if err != nil {
		return err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	owner, name, _ := strings.Cut(issue.Repository, "/")
	repo := ports.Repository{Owner: owner, Name: name}
	filed, err := provider.GetIssue(gitCtx, repo, int(issue.Number))
	if errors.Is(err, ports.ErrIssueNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if body := model.ChangedIssueBody(filed.Body, says); body != filed.Body {
		if err := provider.EditIssueBody(gitCtx, repo, filed.Number, body); err != nil {
			return err
		}
	}
	if slices.Contains(filed.Labels, model.LabelOntologyChanged) {
		return nil
	}
	if err := provider.EnsureLabels(gitCtx, repo, []ports.Label{{Name: model.LabelOntologyChanged,
		Color: "#d4a72c", Description: model.OntologyChangedDescription}}); err != nil {
		return err
	}
	if err := provider.AddIssueLabel(gitCtx, repo, filed.Number, model.LabelOntologyChanged); err != nil {
		return err
	}
	logf.FromContext(ctx).Info("Marked an issue the context changed for", "unit", unit.Name, "number", filed.Number,
		"changes", len(says))
	return nil
}
