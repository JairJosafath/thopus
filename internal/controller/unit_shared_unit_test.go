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
	"slices"
	"testing"
	"time"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	portsfake "github.com/JairJosafath/thopus/internal/ports/fake"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// #270: a Unit in a folder of a shared repository sees its own issues,
// milestones and tags only, and files them under its label and folder, so
// two Units' v1.0.0 stand side by side as orders/v1.0.0 and catalog/v1.0.0.
func TestUnitViewOfASharedRepository270(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const owner = "shop"
	host := portsfake.New()
	p := host.For(ports.Config{URL: "http://forge.test", Owner: owner})
	repo, err := p.EnsureRepository(ctx, "shop", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.PushInitialCommit(ctx, repo, scaffold.Tree{"README.md": {Data: []byte("shop")}}, "first",
		ports.Signature{}); err != nil {
		t.Fatal(err)
	}
	unitIn := func(name, path string) *factoryv1beta1.Unit {
		return &factoryv1beta1.Unit{ObjectMeta: objectMeta(owner, name), Spec: factoryv1beta1.UnitSpec{
			Place: &factoryv1beta1.UnitPlace{Repository: "shop", Path: path}}}
	}
	orders, catalog := forUnit(p, unitIn("orders-api", "orders")), forUnit(p, unitIn("catalog-api", "catalog"))
	if root := forUnit(p, &factoryv1beta1.Unit{ObjectMeta: objectMeta(owner, "solo")}); root != p {
		t.Error("a Unit at its repository's root sees the host as it is")
	}
	if again := forUnit(orders, unitIn("orders-api", "orders")); again != orders {
		t.Error("a view of a view is the same view")
	}

	if err := p.EnsureLabels(ctx, repo, modelIssueLabels()); err != nil {
		t.Fatal(err)
	}
	mine, err := orders.CreateIssue(ctx, repo, "Add orders", "", []string{model.LabelReady}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(mine.Labels, model.UnitLabel("orders-api")) {
		t.Errorf("the issue orders-api filed has labels %v", mine.Labels)
	}
	if _, err := catalog.CreateIssue(ctx, repo, "Add products", "", []string{model.LabelReady}, 0); err != nil {
		t.Fatal(err)
	}
	host.AddIssue(owner, "shop", "Nobody's", "", []string{model.LabelReady})
	listed, err := orders.ListIssues(ctx, repo, model.LabelReady)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].Number != mine.Number {
		t.Errorf("orders-api lists %+v, want only #%d", listed, mine.Number)
	}

	due := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	m, err := orders.CreateMilestone(ctx, repo, "v1.0.0", "", due)
	if err != nil || m.Title != "v1.0.0" {
		t.Fatalf("CreateMilestone = %+v, %v; want the title as the Unit sees it", m, err)
	}
	if _, err := catalog.CreateMilestone(ctx, repo, "v1.0.0", "", due); err != nil {
		t.Fatalf("a second Unit's v1.0.0: %v", err)
	}
	all, err := p.ListAllMilestones(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	titles := make([]string, 0, len(all))
	for _, m := range all {
		titles = append(titles, m.Title)
	}
	slices.Sort(titles)
	if want := []string{"catalog/v1.0.0", "orders/v1.0.0"}; !slices.Equal(titles, want) {
		t.Errorf("the host's milestones are %v, want %v", titles, want)
	}
	own, err := orders.ListAllMilestones(ctx, repo)
	if err != nil || len(own) != 1 || own[0].Title != "v1.0.0" || own[0].ID != m.ID {
		t.Errorf("orders-api's milestones = %+v, %v; want its v1.0.0 alone", own, err)
	}
	if err := orders.SetIssueMilestone(ctx, repo, mine.Number, m.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := orders.GetIssue(ctx, repo, mine.Number); err != nil || got.MilestoneTitle != "v1.0.0" {
		t.Errorf("GetIssue = %+v, %v; want milestone v1.0.0", got, err)
	}

	head := host.MainHead(owner, "shop").Hash
	if err := orders.CreateTag(ctx, repo, "v1.0.0", head, "Release v1.0.0"); err != nil {
		t.Fatal(err)
	}
	if got, _ := p.GetTag(ctx, repo, "orders/v1.0.0"); got != head {
		t.Errorf("the host's tag orders/v1.0.0 = %q, want %s", got, head)
	}
	if got, _ := catalog.GetTag(ctx, repo, "v1.0.0"); got != "" {
		t.Errorf("catalog-api sees orders-api's tag as its own: %q", got)
	}
	if got, _ := orders.GetTag(ctx, repo, "v1.0.0"); got != head {
		t.Errorf("orders-api's own v1.0.0 = %q", got)
	}
}

// #538: a Crew of a Unit in a folder reads its release's runs by the tag as
// it sees it, v0.1.0, and finds those the push of stand-in-demo/v0.1.0
// started. Without the view's TagRuns it asked for refs/tags/v0.1.0, found
// none, and status.lastRelease.run never ended, as Verify Release's Problem
// without a token would have.
func TestUnitViewReadsTheRunsOfItsTag538(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const owner = "webshop"
	host := portsfake.New()
	p := host.For(ports.Config{URL: "http://forge.test", Owner: owner})
	repo := p.Repository("stand-in-demo")
	run := ports.WorkflowRun{ID: 7, Workflow: "release.yaml", Status: "completed", Conclusion: "success"}
	host.SetRuns(owner, "stand-in-demo", "stand-in-demo/v0.1.0", "abc", run)
	host.SetRuns(owner, "stand-in-demo", "v0.1.0", "abc", ports.WorkflowRun{ID: 8, Workflow: "someone-else.yaml"})
	unit := &factoryv1beta1.Unit{ObjectMeta: objectMeta(owner, "stand-in-demo"), Spec: factoryv1beta1.UnitSpec{
		Place: &factoryv1beta1.UnitPlace{Repository: "stand-in-demo", Path: "stand-in-demo"}}}
	got, err := forUnit(p, unit).TagRuns(ctx, repo, "v0.1.0", "abc")
	if err != nil || len(got) != 1 || got[0].ID != run.ID {
		t.Errorf("TagRuns(v0.1.0) = %+v, %v; want the run of stand-in-demo/v0.1.0", got, err)
	}
	root := &factoryv1beta1.Unit{ObjectMeta: objectMeta(owner, "solo")}
	if got, _ := forUnit(p, root).TagRuns(ctx, repo, "v0.1.0", "abc"); len(got) != 1 || got[0].ID != 8 {
		t.Errorf("a Unit at the root reads v0.1.0's runs: %+v", got)
	}
}

// modelIssueLabels are the factory's issue labels.
func modelIssueLabels() []ports.Label { return issueLabels() }
