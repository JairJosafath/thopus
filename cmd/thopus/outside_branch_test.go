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

package main

import (
	"context"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/outside"
	"github.com/JairJosafath/thopus/internal/ports"
)

// #985: a Task that goes on from an earlier try's branch has none of its own;
// its offer names that branch, and the client claims, clones and answers on
// it.
func TestOutsideOfferOnAnEarlierBranch985(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	issue := w.g.AddIssue(owner, "orders-api", "Ship orders", "Ship them.", []string{model.LabelInProgress})
	first, task := model.IssueTaskName("orders-api", issue, 0), model.IssueTaskName("orders-api", issue, 2)
	base, err := w.host.BranchCommit(ctx, w.repo, ports.DefaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.host.CreateBranch(ctx, w.repo, model.TaskBranch(first), base); err != nil {
		t.Fatal(err)
	}
	line, err := model.OutsideOfferMarker(task, 1, model.RoleImplementer, "jane-laptop", outsideAccount,
		30*time.Minute, 2*time.Minute)
	if err == nil {
		line, err = model.OnBranch(line, task, model.TaskBranch(first))
	}
	if err != nil {
		t.Fatal(err)
	}
	w.g.CommentAs(owner, "orders-api", issue, outsideOperator, line)

	var c outside.ClaimResult
	w.json(t, &c, "claim", "-task", task, "-session", "laptop-1")
	if !c.Held || c.Branch != model.TaskBranch(first) {
		t.Fatalf("claim = %+v, want it held on %s", c, model.TaskBranch(first))
	}
	w.g.PushBranchHead(owner, "orders-api", model.TaskBranch(first), "abcdef1234567890")
	w.json(t, &c, "done", "-task", task, "-session", "laptop-1", "-commit", "abcdef1234567890", "-summary", "Shipped.")
	if c.Step != "Done" || c.Branch != model.TaskBranch(first) {
		t.Errorf("done = %+v, want it posted for the head of %s", c, model.TaskBranch(first))
	}
}
