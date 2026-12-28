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
	"maps"
	"slices"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ontology"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// maxContextChangeAnswers is status.contextChanges' limit in the CRD: twice
// what the spec lists, so that a client that drops an answered change can
// still read its answer.
const maxContextChangeAnswers = 40

// contextChangeHistory is how far back in main's history a change that may be
// made already is looked for. Only an answer that wasn't written after the push
// leaves one, because the operator stopped or the Problem had changed since it
// was read, so it is near the head.
const contextChangeHistory = 100

// takeContextChanges makes the changes people sent to the open context
// (docs/design.md, "Changing it"), oldest first, each in a commit of its own,
// and answers each in the status. They wait while a round is being planned, so
// that they can't spoil a paid run. They change context/ and the slices only:
// no round, Unit or issue comes of one.
func (r *ProblemReconciler) takeContextChanges(ctx context.Context, problem *factoryv1beta1.Problem) error {
	status := &problem.Status
	if !roundOver(status) {
		return nil
	}
	for _, change := range problem.Spec.ContextChanges {
		if slices.ContainsFunc(status.ContextChanges, func(a factoryv1beta1.ProblemContextChangeStatus) bool {
			return a.ID == change.ID
		}) {
			continue
		}
		answer, err := r.changeContext(ctx, problem, change)
		if err != nil {
			return err
		}
		answer.ID, answer.Message, answer.Time = change.ID, model.Clip(answer.Message, 4096), metav1.NewTime(r.now())
		status.ContextChanges = keptAnswers(append(status.ContextChanges, answer), problem.Spec.ContextChanges)
		logf.FromContext(ctx).Info("Answered a change to the context", "change", change.ID, "state", answer.State)
	}
	return nil
}

// keptAnswers drops the oldest answers over the limit, and none the spec
// still lists: its change would be made again.
func keptAnswers(answers []factoryv1beta1.ProblemContextChangeStatus,
	listed []factoryv1beta1.ProblemContextChange) []factoryv1beta1.ProblemContextChangeStatus {
	over := len(answers) - maxContextChangeAnswers
	return slices.DeleteFunc(answers, func(a factoryv1beta1.ProblemContextChangeStatus) bool {
		if over <= 0 || slices.ContainsFunc(listed, func(c factoryv1beta1.ProblemContextChange) bool { return c.ID == a.ID }) {
			return false
		}
		over--
		return true
	})
}

// changeContext makes one change on main as it is now, with every Unit's
// slice, or says why it is refused. The error is one to try again after.
func (r *ProblemReconciler) changeContext(ctx context.Context, problem *factoryv1beta1.Problem,
	sent factoryv1beta1.ProblemContextChange) (factoryv1beta1.ProblemContextChangeStatus, error) {
	var none factoryv1beta1.ProblemContextChangeStatus
	refused := func(why string) (factoryv1beta1.ProblemContextChangeStatus, error) {
		return factoryv1beta1.ProblemContextChangeStatus{State: factoryv1beta1.ContextChangeRefused, Message: why}, nil
	}
	change := model.ContextChange{ID: sent.ID, Read: sent.Read, Text: sent.Text, By: sent.By}
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return none, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	repo := provider.Repository(model.ProblemRepository(problem.Name))
	dirs := []string{model.ContextDir + "/", model.SlicesDir + "/", model.SeenDir + "/", model.ContextGapsFile}
	tree, head, err := provider.ReadFiles(gitCtx, repo, ports.DefaultBranch, dirs)
	if err != nil {
		return none, err
	}
	units, err := r.contextUnits(ctx, problem)
	if err != nil {
		return none, err
	}
	main := model.ReadContextDir(planFiles(tree), model.ContextDir)
	commits, err := provider.History(gitCtx, repo, contextChangeHistory)
	if err != nil {
		return none, err
	}
	if i := slices.IndexFunc(commits, func(c ports.Commit) bool { return change.MadeBy(c.Message) }); i >= 0 {
		did, err := didBefore(gitCtx, provider, repo, commits[i+1:], units, change)
		if err != nil {
			return none, err
		}
		return factoryv1beta1.ProblemContextChangeStatus{State: factoryv1beta1.ContextChangeApplied,
			Message: did, Commit: commits[i].Hash}, r.recordContext(ctx, problem,
			model.ReadContext(main, units).WithSeen(seenOnMain(ctx, tree)), model.UnitSlices(problem.Name, main), head)
	}
	then, err := provider.ReadMainAt(gitCtx, repo, sent.Read, dirs[:1])
	if errors.Is(err, ports.ErrCommitNotFound) {
		return refused(sent.Read + " is no commit of the Problem's main; read the context again and send the change anew")
	} else if err != nil {
		return none, err
	}
	read := model.ReadContextDir(planFiles(then), model.ContextDir)
	after, whys, did, refusal := model.ChangeContext(read, main, units, sent.Text)
	if refusal != "" {
		return refused(refusal)
	}
	made := factoryv1beta1.ProblemContextChangeStatus{State: factoryv1beta1.ContextChangeApplied, Message: did}
	reading := model.ReadContext(after, units)
	changes, err := ontology.ParseProposals("change", sent.Text)
	if err != nil {
		return none, err
	}
	reading, seen, unseen, err := carrySeen(ctx, reading, tree, units, nil, changes)
	if err != nil {
		return none, err
	}
	writes, removes, unitSlices := contextWrites(problem.Name, after, tree)
	maps.Copy(writes, seen)
	removes = append(removes, unseen...)
	gaps, gone := gapsChange(problem.Name, reading, tree)
	maps.Copy(writes, gaps)
	removes = append(removes, gone...)
	slices.Sort(removes)
	commit, err := pushContext(gitCtx, provider, repo, head, writes, removes, change.Commit(problem.Name, whys))
	if err != nil {
		return none, err
	}
	if commit != head {
		made.Commit = commit
	}
	return made, r.recordContext(ctx, problem, reading, unitSlices, commit)
}

// didBefore says what a change did that is on main but was never answered:
// what its first answer said, made again from the context the change was made
// on, which the newest of the commits before it has. When that can't be told
// any more, it points to the commit.
func didBefore(ctx context.Context, provider ports.GitHost, repo ports.Repository, before []ports.Commit,
	units []ontology.Unit, change model.ContextChange) (string, error) {
	const unknown = "Made already; its commit says what and why."
	if len(before) == 0 {
		return unknown, nil
	}
	var contexts [2][]model.ContextFile
	for i, commit := range []string{change.Read, before[0].Hash} {
		tree, err := provider.ReadMainAt(ctx, repo, commit, []string{model.ContextDir + "/"})
		if errors.Is(err, ports.ErrCommitNotFound) {
			return unknown, nil
		} else if err != nil {
			return "", err
		}
		contexts[i] = model.ReadContextDir(planFiles(tree), model.ContextDir)
	}
	if _, _, did, refusal := model.ChangeContext(contexts[0], contexts[1], units, change.Text); refusal == "" {
		return did, nil
	}
	return unknown, nil
}

// pushContext commits to main on head, and gives main's commit: head when
// there was nothing to change.
func pushContext(ctx context.Context, provider ports.GitHost, repo ports.Repository, head string,
	writes scaffold.Tree, removes []string, message string) (string, error) {
	commit, err := provider.PushDefaultBranch(ctx, repo, head, writes, removes, message, problemAuthor())
	if errors.Is(err, ports.ErrEmptyChange) {
		return head, nil
	}
	return commit, err
}

// recordContext puts the context main has at a commit in the Problem's status,
// and each Unit's slice in the Unit's.
func (r *ProblemReconciler) recordContext(ctx context.Context, problem *factoryv1beta1.Problem,
	reading model.ContextReading, unitSlices map[string]string, commit string) error {
	recordContextGraph(ctx, &problem.Status, reading)
	recordQuestions(&problem.Status, reading, r.now())
	problem.Status.ContextCommit = commit
	return r.recordContexts(ctx, problem, unitSlices)
}
