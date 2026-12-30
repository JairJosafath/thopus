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

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// A label rule goes on holding a change once its label was seen
// (docs/design.md, "Approval rules"). The Task reads its issue's labels on
// every pass, an issue event's included, and keeps those that ask for a
// person in its LabelsAskForPerson condition. Before it acts on what the
// rules ask, it reads the host's record of the issue's labels too: one that
// came and went between two passes counts, and one a person with write access
// took off no longer does.

const (
	// conditionLabelsAsk is True on a Task whose issue has, or had, labels
	// its Crew's approval rules ask for a person for; its message names them
	// (model.PersonLabelsMessage).
	conditionLabelsAsk = "LabelsAskForPerson"
	// reasonLabelSeen is its reason.
	reasonLabelSeen = "LabelSeen"
)

// heldLabels are the labels that ask for a person of the Task's change
// (model.HeldLabels), which it keeps in the Task's status. A Task before its
// first round starts from those the issue's earlier Tasks kept. While its
// agents work, a host that doesn't answer leaves what was seen; where the
// rules' answer counts, it is an error.
func (r *TaskReconciler) heldLabels(ctx context.Context, task *factoryv1beta1.Task, status *factoryv1beta1.TaskStatus,
	unit *factoryv1beta1.Unit, rules []model.ApprovalRule, facts *model.TaskFacts) ([]string, error) {
	asking := model.PersonLabels(rules)
	if len(asking) == 0 || task.Spec.Issue == 0 {
		apimeta.RemoveStatusCondition(&status.Conditions, conditionLabelsAsk)
		return nil, nil
	}
	seen := labelsAsking(status)
	if status.Round == 0 {
		earlier, err := r.earlierLabels(ctx, task)
		if err != nil {
			return nil, err
		}
		seen = append(seen, earlier...)
	}
	held, err := r.readHeldLabels(ctx, task, unit, asking, seen, rulesDecide(status, facts))
	if err != nil {
		if rulesDecide(status, facts) {
			return nil, err
		}
		logf.FromContext(ctx).Info("Could not read the issue's labels; those seen before stand", "error", err.Error())
		held = model.HeldLabels(asking, seen, nil, nil, nil)
	}
	if len(held) == 0 {
		apimeta.RemoveStatusCondition(&status.Conditions, conditionLabelsAsk)
		return nil, nil
	}
	setCondition(&status.Conditions, task.Generation, conditionLabelsAsk, metav1.ConditionTrue, reasonLabelSeen,
		model.PersonLabelsMessage(held))
	return held, nil
}

// rulesDecide reports whether the Task's next step rests on what the rules
// ask: its checks passed, the run that judges it ended, or it waits for a
// person.
func rulesDecide(status *factoryv1beta1.TaskStatus, facts *model.TaskFacts) bool {
	switch status.Phase {
	case factoryv1beta1.TaskChecking:
		return facts.Checks == ports.CheckSuccess
	case factoryv1beta1.TaskReviewing, factoryv1beta1.TaskVerifying:
		return facts.Run.Done
	}
	return status.Phase == factoryv1beta1.TaskAwaitingApproval
}

// labelledSince reports whether an accepted change, whose branch took in main
// and whose checks passed again, has a label that asks for a person that the
// rules were not asked with. One a person approved stays approved.
func labelledSince(status *factoryv1beta1.TaskStatus, facts *model.TaskFacts, held []string) bool {
	if status.Phase != factoryv1beta1.TaskChecking || !status.MergeWhenChecksPass ||
		facts.Checks != ports.CheckSuccess || len(held) == 0 {
		return false
	}
	a := status.Approval
	return a == nil || a.ApprovedBy == "" && !strings.HasSuffix(a.Rules, model.HeldLabelsKey(held))
}

// labelsAsking are the labels the status says ask for a person.
func labelsAsking(status *factoryv1beta1.TaskStatus) []string {
	if cond := apimeta.FindStatusCondition(status.Conditions, conditionLabelsAsk); cond != nil {
		return model.PersonLabelsSeen(cond.Message)
	}
	return nil
}

// earlierLabels are the labels the other Tasks of the Task's issue kept.
func (r *TaskReconciler) earlierLabels(ctx context.Context, task *factoryv1beta1.Task) ([]string, error) {
	var list factoryv1beta1.TaskList
	if err := r.List(ctx, &list, client.InNamespace(task.Namespace),
		client.MatchingFields{indexTaskUnit: task.Spec.UnitRef.Name}); err != nil {
		return nil, err
	}
	var out []string
	for i := range list.Items {
		if t := &list.Items[i]; t.Name != task.Name && t.Spec.Issue == task.Spec.Issue {
			out = append(out, labelsAsking(&t.Status)...)
		}
	}
	return out, nil
}

// readHeldLabels reads the issue's labels, and with record, where one of
// asking is not on the issue, the host's record of who put them on and took
// them off, and says which of asking hold (model.HeldLabels).
func (r *TaskReconciler) readHeldLabels(ctx context.Context, task *factoryv1beta1.Task, unit *factoryv1beta1.Unit,
	asking, seen []string, record bool) ([]string, error) {
	git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, unit.Namespace, unit.Spec.GitProviderRef.Name)
	if err != nil {
		return nil, err
	}
	repo, err := unitRepository(git.provider, unit)
	if err != nil {
		return nil, err
	}
	n := int(task.Spec.Issue)
	var issue ports.Issue
	err = r.gitCall(ctx, func(ctx context.Context) (err error) {
		issue, err = git.provider.GetIssue(ctx, repo, n)
		return err
	})
	if errors.Is(err, ports.ErrIssueNotFound) {
		return model.HeldLabels(asking, seen, nil, nil, nil), nil
	}
	if err != nil {
		return nil, err
	}
	gone := slices.ContainsFunc(asking, func(l string) bool { return !slices.Contains(issue.Labels, l) })
	if !record || !gone {
		return model.HeldLabels(asking, seen, issue.Labels, nil, nil), nil
	}
	changes, err := r.labelChanges(ctx, git, repo, n)
	if err != nil {
		return nil, err
	}
	var failed error
	held := model.HeldLabels(asking, seen, issue.Labels, changes, func(by string) bool {
		may, err := r.mayLoosen(ctx, task, unit, git, repo, by)
		failed = errors.Join(failed, err)
		return may
	})
	return held, failed
}

// labelChanges is the host's record of the labels of issue n; none on a host
// that keeps none.
func (r *TaskReconciler) labelChanges(ctx context.Context, git gitAccess, repo ports.Repository, n int) (
	changes []model.LabelChange, err error) {
	host, ok := git.provider.(ports.IssueLabelHistory)
	if !ok {
		return nil, nil
	}
	err = r.gitCall(ctx, func(ctx context.Context) error {
		found, err := host.IssueLabelChanges(ctx, repo, n)
		for _, c := range found {
			changes = append(changes, model.LabelChange{Label: c.Label, Removed: c.Removed, By: c.By})
		}
		return err
	})
	return changes, err
}

// labelsNoPersonPut are the labels on the Task's issue that rules asking for
// less than a person name and no person put on, by who did
// (model.LabelsNoPersonPut).
func (r *TaskReconciler) labelsNoPersonPut(ctx context.Context, task *factoryv1beta1.Task, unit *factoryv1beta1.Unit,
	rules []model.ApprovalRule, onIssue []string) (map[string]string, error) {
	labels := model.SparingLabels(rules, onIssue)
	if len(labels) == 0 {
		return nil, nil
	}
	git, err := gitAccessFor(ctx, r.Client, r.APIReader, r.Git, unit.Namespace, unit.Spec.GitProviderRef.Name)
	if err != nil {
		return nil, err
	}
	repo, err := unitRepository(git.provider, unit)
	if err != nil {
		return nil, err
	}
	changes, err := r.labelChanges(ctx, git, repo, int(task.Spec.Issue))
	if err != nil {
		return nil, err
	}
	var failed error
	out := model.LabelsNoPersonPut(labels, changes, func(by string) bool {
		may, err := r.mayLoosen(ctx, task, unit, git, repo, by)
		failed = errors.Join(failed, err)
		return may
	}, func(by string) bool {
		return strings.EqualFold(by, git.creds.Username) || strings.EqualFold(by, git.gitProvider.Status.OperatorLogin)
	})
	return out, failed
}

// mayLoosen reports whether the Git host account by is a person who may take
// off a label that asks for a person, or put on one that asks for less: none of the factory's accounts, no
// outside Agent's, one that worked on the issue included, no other bot, no deleted account, and
// with write access to the repository.
func (r *TaskReconciler) mayLoosen(ctx context.Context, task *factoryv1beta1.Task, unit *factoryv1beta1.Unit,
	git gitAccess, repo ports.Repository, by string) (bool, error) {
	if model.DeletedAccount(by) || model.AppAccount(by) || git.factoryAccount(by, unit) {
		return false, nil
	}
	worked, err := r.workedOutside(ctx, task, git, repo)
	if err != nil || slices.Contains(worked, strings.ToLower(by)) {
		return false, err
	}
	var access ports.Access
	err = r.gitCall(ctx, func(ctx context.Context) (err error) {
		access, err = git.provider.AccountAccess(ctx, repo, by)
		return err
	})
	if errors.Is(err, ports.ErrNoSuchAccount) {
		return false, nil
	}
	return access == ports.AccessWrite || access == ports.AccessAdmin, err
}
