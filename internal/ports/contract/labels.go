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

package contract

import (
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

// IssueLabelHistory states what an approval rule by label relies on of an
// IssueLabelHistory (docs/design.md, "Approval rules"): a label put on an
// issue and one taken off it are changes that name the label and the account
// that did it, oldest first, past a page; and an issue the repository lacks
// is ErrIssueNotFound. It takes IssueComments' env.
func IssueLabelHistory(t *testing.T, env IssueCommentsEnv) {
	t.Helper()
	ctx, cancel := suiteContext()
	defer cancel()
	runSubtests(t, labelHistorySuite{ctx: ctx, env: env}, env.Cannot, labelHistoryTests)
}

var labelHistoryTests = []subtest[labelHistorySuite]{
	{"lists who put a label on and who took it off", labelHistorySuite.changes},
	{"lists the labels an issue was filed with", labelHistorySuite.filed},
	{"lists every change, past a page", labelHistorySuite.pages},
}

type labelHistorySuite struct {
	ctx context.Context
	env IssueCommentsEnv
}

// The labels the suite puts on and takes off.
const (
	labelRisk  = "risk/high"
	labelOther = "area/orders"
)

// issue is a fresh issue on a fresh repository with the suite's labels, the
// host's label history and the credential's login.
func (s labelHistorySuite) issue(t *testing.T) (ports.IssueLabelHistory, ports.Issues, ports.Repository, int, string) {
	t.Helper()
	h, issues := s.env.New(t)
	history, ok := issues.(ports.IssueLabelHistory)
	if !ok {
		t.Fatalf("%T is no ports.IssueLabelHistory", issues)
	}
	repo := must(h.EnsureRepository(s.ctx, "contract-labels", "the IssueLabelHistory contract suite"))(t)
	if err := issues.EnsureLabels(s.ctx, repo, []ports.Label{{Name: labelRisk, Color: "#e99695"},
		{Name: labelOther, Color: "#bfd4f2"}}); err != nil {
		t.Fatal(err)
	}
	issue := must(issues.CreateIssue(s.ctx, repo, "Labels", "The labels' issue.", nil, 0))(t)
	return history, issues, repo, issue.Number, must(h.Login(s.ctx))(t)
}

// toggle puts label on issue n, or takes it off.
func (s labelHistorySuite) toggle(t *testing.T, issues ports.Issues, repo ports.Repository, n int, label string,
	off bool) {
	t.Helper()
	call := issues.AddIssueLabel
	if off {
		call = issues.RemoveIssueLabel
	}
	if err := call(s.ctx, repo, n, label); err != nil {
		t.Fatal(err)
	}
}

func (s labelHistorySuite) changes(t *testing.T) {
	history, issues, repo, n, login := s.issue(t)
	if got := must(history.IssueLabelChanges(s.ctx, repo, n))(t); len(got) != 0 {
		t.Errorf("the label changes of an issue without one = %+v, want none", got)
	}
	want := []ports.LabelChange{{Label: labelRisk}, {Label: labelOther}, {Label: labelRisk, Removed: true}}
	for _, w := range want {
		s.toggle(t, issues, repo, n, w.Label, w.Removed)
	}
	got := must(history.IssueLabelChanges(s.ctx, repo, n))(t)
	if len(got) != len(want) {
		t.Fatalf("listed %d label changes, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Label != w.Label || got[i].Removed != w.Removed || got[i].By != login || got[i].At.IsZero() {
			t.Errorf("label change %d = %+v, want %+v by %s, stamped", i, got[i], w, login)
		}
	}
	if _, err := history.IssueLabelChanges(s.ctx, repo, n+1000); !errors.Is(err, ports.ErrIssueNotFound) {
		t.Errorf("the label changes of an issue the repository lacks: %v, want ErrIssueNotFound", err)
	}
}

func (s labelHistorySuite) filed(t *testing.T) {
	history, issues, repo, _, login := s.issue(t)
	n := must(issues.CreateIssue(s.ctx, repo, "Filed", "Filed with labels.", []string{labelRisk, labelOther}, 0))(t).Number
	got := map[string]string{}
	for _, c := range must(history.IssueLabelChanges(s.ctx, repo, n))(t) {
		if c.Removed {
			t.Errorf("the record of an issue filed with labels says %+v was taken off", c)
		}
		got[c.Label] = c.By
	}
	if want := map[string]string{labelRisk: login, labelOther: login}; !maps.Equal(got, want) {
		t.Errorf("labels put on as the issue was filed, and by whom = %v, want %v", got, want)
	}
}

func (s labelHistorySuite) pages(t *testing.T) {
	history, issues, repo, n, _ := s.issue(t)
	for i := range pageComments {
		s.toggle(t, issues, repo, n, labelRisk, i%2 == 1)
	}
	got := must(history.IssueLabelChanges(s.ctx, repo, n))(t)
	if len(got) != pageComments {
		t.Fatalf("listed %d label changes, want all %d", len(got), pageComments)
	}
	for i, c := range got {
		if c.Removed != (i%2 == 1) {
			t.Fatalf("label change %d = %+v, want them oldest first", i, c)
		}
	}
}
