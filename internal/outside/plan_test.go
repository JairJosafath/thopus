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

package outside_test

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/outside"
	"github.com/JairJosafath/thopus/internal/ports/fake"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

const (
	owner    = "webshop"
	planning = "problem-shop"
	planTask = "shop-plan-2"
	session  = "laptop-1"
	notes    = "notes.md"
)

func file(text string) scaffold.File { return scaffold.File{Data: []byte(text)} }

// round is a planning repository on the fake host with a round open on it, which
// one connection reaches.
type round struct {
	g      *fake.Git
	env    outside.Env
	from   outside.Connections
	issue  int
	pauses []time.Duration
	clones []outside.Work
}

func newRound(t *testing.T) *round {
	t.Helper()
	r := &round{g: fake.New()}
	c := newConnection(t, "")
	c.Token = rand.Text()
	r.g.AddAccount(account)
	r.g.SetLogin(c.Token, account)
	r.from = outside.Connections{c}
	r.env = outside.Env{Hosts: fakeHosts{Git: r.g}, Now: time.Now,
		Pause: func(_ context.Context, d time.Duration) error { r.pauses = append(r.pauses, d); return nil },
		Clone: func(_ context.Context, w outside.Work) error { r.clones = append(r.clones, w); return nil }}
	r.g.SeedRepoFiles(owner, planning, "Start", scaffold.Tree{notes: file("one"), "plan/summary.md": file("Round 1.")})
	r.g.SetAccess(owner, planning, account, "write")
	r.issue = r.g.AddIssue(owner, planning, "Plan round 2", "", []string{model.LabelInProgress})
	r.g.PushPlan(owner, planning, 2, scaffold.Tree{"plan/summary.md": file("Round 2.")})
	return r
}

// offer posts a planner's offer of planTask on issue of repo, by by and to to.
func (r *round) offer(t *testing.T, repo string, issue int, by, to string) {
	t.Helper()
	line, err := model.OutsideOfferMarker(planTask, 1, model.RolePlanner, "my-ai", to, time.Hour, 2*time.Minute)
	if err == nil {
		line, err = model.OnBranch(line, planTask, model.PlanBranch(2))
	}
	if err != nil {
		t.Fatal(err)
	}
	r.g.CommentAs(owner, repo, issue, by, line+"\n\nPlan it.")
}

func (r *round) next(t *testing.T, wait time.Duration) outside.NextResult {
	t.Helper()
	res, err := outside.Next(t.Context(), r.env, r.from, wait)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// #962: next finds a plan in a repository that no file named, and counts the
// operator's offers to the account alone.
func TestNextFindsAPlan962(t *testing.T) {
	t.Parallel()
	r := newRound(t)
	r.offer(t, planning, r.issue, "mallory", account)
	if res := r.next(t, 0); len(res.Offers) != 0 {
		t.Errorf("#962 a stranger's offer counts: %+v", res.Offers)
	}
	if res, err := outside.Claim(t.Context(), r.env, r.from, planTask, session); err != nil || res.Held ||
		len(r.g.Issue(owner, planning, r.issue).Comments) != 1 {
		t.Errorf("#962 a claim of a stranger's offer: %+v, %v", res, err)
	}
	r.offer(t, planning, r.issue, operator, "another-ai")
	if res := r.next(t, 0); len(res.Offers) != 0 {
		t.Errorf("#962 an offer to another account counts: %+v", res.Offers)
	}
	r.offer(t, planning, r.issue, operator, account)
	res := r.next(t, time.Minute)
	if len(res.Offers) != 1 || len(r.pauses) != 0 {
		t.Fatalf("#962 next finds %+v after %v", res.Offers, r.pauses)
	}
	if o := res.Offers[0]; o.Task != planTask || o.Repository != owner+"/"+planning || o.Role != model.RolePlanner ||
		o.Issue != r.issue || o.WorkOrder != "Plan it." {
		t.Errorf("#962 next finds %+v", o)
	}
	claim, err := outside.Claim(t.Context(), r.env, r.from, planTask, session)
	if err != nil || !claim.Held || claim.Branch != "plan/2" || claim.Clone != "work/"+planTask {
		t.Fatalf("#962 claim: %+v, %v", claim, err)
	}
	if w := r.clones; len(w) != 1 || w[0].Connection == nil || w[0].Connection.Account != account || w[0].Branch != "plan/2" {
		t.Errorf("#962 cloned %+v", w)
	}
	// Access that was taken away ends what the client finds.
	r.g.SetAccess(owner, planning, account, "read")
	if res := r.next(t, 0); len(res.Offers) != 0 || len(res.Unreached) != 0 {
		t.Errorf("#962 without write access next finds %+v", res)
	}
}

// #962: next waits as long as it is told and 50 seconds at most, and comes back
// at once with an offer.
func TestNextWaits962(t *testing.T) {
	t.Parallel()
	r := newRound(t)
	r.next(t, time.Hour)
	var all time.Duration
	for _, d := range r.pauses {
		all += d
	}
	if all != outside.MaxWait || len(r.pauses) != 5 {
		t.Errorf("#962 waited %v in %v", all, r.pauses)
	}
	r.pauses = nil
	r.env.Pause = func(_ context.Context, d time.Duration) error {
		if r.pauses = append(r.pauses, d); len(r.pauses) == 2 {
			r.offer(t, planning, r.issue, operator, account)
		}
		return nil
	}
	if res := r.next(t, time.Hour); len(res.Offers) != 1 || len(r.pauses) != 2 {
		t.Errorf("#962 found %d offers after %v", len(res.Offers), r.pauses)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r.g.SetAccess(owner, planning, account, "read")
	r.env.Pause = nil
	if _, err := outside.Next(ctx, r.env, r.from, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("#962 a client that left still waits: %v", err)
	}
}

// #962: one repository or connection that can't be read is said, and holds up
// no other; when none can, that is an error.
func TestUnreached962(t *testing.T) {
	t.Parallel()
	r := newRound(t)
	r.offer(t, planning, r.issue, operator, account)
	r.g.SeedRepoFiles(owner, "broken", "Start", scaffold.Tree{notes: file("one")})
	r.g.SetAccess(owner, "broken", account, "write")
	r.g.FailListIssues(owner, "broken", errors.New("the host is tired"))
	stopped := newConnection(t, "")
	stopped.Account, stopped.Token = "stopped-ai", rand.Text()
	working := r.from
	r.from = append(slices.Clone(working), stopped)
	res := r.next(t, 0)
	said := strings.Join(res.Unreached, "\n")
	if len(res.Offers) != 1 || len(res.Unreached) != 2 || !strings.Contains(said, "the host is tired") ||
		!strings.Contains(said, "stopped-ai") || strings.Contains(said, stopped.Token) {
		t.Errorf("#962 next is %+v", res)
	}
	claim, err := outside.Claim(t.Context(), r.env, r.from, "shop-plan-9", session)
	if err != nil || claim.Held || !strings.Contains(claim.Says, "the host is tired") {
		t.Errorf("#962 a claim that may have missed it: %+v, %v", claim, err)
	}
	if _, err := outside.Next(t.Context(), r.env, outside.Connections{stopped}, 0); err == nil ||
		strings.Contains(err.Error(), stopped.Token) {
		t.Errorf("#962 with nothing to read: %v", err)
	}
	// The same Task in two projects of one name: the client doesn't guess.
	r.g.SeedRepoFiles(owner, "problem-shop-2", "Start", scaffold.Tree{notes: file("one")})
	r.g.SetAccess(owner, "problem-shop-2", account, "write")
	other := r.g.AddIssue(owner, "problem-shop-2", "Plan round 2", "", []string{model.LabelInProgress})
	r.offer(t, "problem-shop-2", other, operator, account)
	if _, err := outside.Claim(t.Context(), r.env, working, planTask, session); err == nil || !strings.Contains(err.Error(), "-account") {
		t.Errorf("#962 a Task offered twice: %v", err)
	}
}

// #962: done of a plan names the branch's head, and only when the branch changes
// plan/ and nothing beside it. That main moved on doesn't matter.
func TestDoneOfAPlan962(t *testing.T) {
	t.Parallel()
	const summary = "plan/summary.md"
	planned := file("Round 2.")
	for _, tc := range []struct {
		name   string
		branch scaffold.Tree
		moved  bool
		commit string
		want   string
	}{
		{name: "a plan", branch: scaffold.Tree{summary: planned}},
		{name: "main moved on", branch: scaffold.Tree{summary: planned, notes: file("one")}, moved: true},
		{name: "a file beside plan/", branch: scaffold.Tree{summary: planned, "app/main.go": file("x")}, want: "app/main.go"},
		{name: "one that looks like it", branch: scaffold.Tree{summary: planned, "plan.md": file("x")}, want: "plan.md"},
		{name: "a changed file", branch: scaffold.Tree{summary: planned, notes: file("mine")}, want: notes},
		{name: "a changed file, and main moved on", branch: scaffold.Tree{summary: planned, notes: file("mine")}, moved: true, want: notes},
		{name: "a file made a program", branch: scaffold.Tree{summary: planned, notes: {Data: []byte("one"), Executable: true}}, want: notes},
		{name: "no plan", branch: scaffold.Tree{}, want: "has no plan"},
		{name: "another commit", branch: scaffold.Tree{summary: planned}, commit: strings.Repeat("a", 40), want: "is not the head"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRound(t)
			head := r.g.PushPlan(owner, planning, 2, tc.branch)
			if tc.moved {
				r.g.CommitToMain(owner, planning, scaffold.Tree{notes: file("two")})
			}
			r.offer(t, planning, r.issue, operator, account)
			if c, err := outside.Claim(t.Context(), r.env, r.from, planTask, session); err != nil || !c.Held {
				t.Fatalf("#962 claim: %+v, %v", c, err)
			}
			before := len(r.g.Issue(owner, planning, r.issue).Comments)
			_, err := outside.Done(t.Context(), r.env, r.from, planTask, session, tc.commit, "Planned.")
			posted := r.g.Issue(owner, planning, r.issue).Comments[before:]
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) || len(posted) != 0 {
					t.Errorf("#962 done: %v, and posted %q; want %q", err, posted, tc.want)
				}
				return
			}
			if err != nil || len(posted) != 1 || !strings.Contains(posted[0], head) {
				t.Errorf("#962 done: %v, and posted %q; want %s", err, posted, head)
			}
		})
	}
}

// #962: what reads a clone gets the Task's folder and no other, whatever the
// name says and wherever a link leads.
func TestOpenWork962(t *testing.T) {
	t.Parallel()
	dir, elsewhere := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "work", planTask), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{"linked": elsewhere, "sibling": planTask} {
		if err := os.Symlink(to, filepath.Join(dir, "work", name)); err != nil {
			t.Fatal(err)
		}
	}
	clone, err := outside.OpenWork(dir, planTask)
	if err != nil {
		t.Fatal(err)
	}
	_ = clone.Close()
	for _, task := range []string{"", ".", "..", "../..", "../work/" + planTask, "/etc", "linked", "sibling", "not-there",
		planTask + "/..", "a\nb"} {
		if clone, err := outside.OpenWork(dir, task); err == nil {
			_ = clone.Close()
			t.Errorf("#962 opened %q", task)
		}
	}
	around := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "work"), filepath.Join(around, "work")); err != nil {
		t.Fatal(err)
	}
	if clone, err := outside.OpenWork(around, planTask); err == nil {
		_ = clone.Close()
		t.Error("#962 opened a Task through a linked work folder")
	}
}

// #962: thopus check needs a planning repository, and reads through no link.
func TestCheckPlan962(t *testing.T) {
	t.Parallel()
	files, err := model.ProblemWorkspaceFiles(model.ProblemWorkspace{Problem: "shop", Namespace: "shop", Idea: "A shop.",
		GitProvider: "forge"})
	if err != nil {
		t.Fatal(err)
	}
	dir, word := t.TempDir(), "hidden-word"
	files[".git/HEAD"] = "ref: refs/heads/plan/2\n"
	files["plan/model.yaml"] = "apiVersion: factory.thopus.io/v1beta1\nkind: Secret\nmetadata: {name: mine}\n"
	for name, text := range files {
		at := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	away := filepath.Join(t.TempDir(), "away.md")
	if err := os.WriteFile(away, []byte(word), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(away, filepath.Join(dir, "plan", "needs-input.md")); err != nil {
		t.Fatal(err)
	}
	clone, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = clone.Close() }()
	got, err := outside.CheckPlan(clone)
	said := strings.Join(got.Wrong, "\n") + got.Says
	if err != nil || !strings.Contains(said, "Secret/mine") || strings.Contains(said, word) {
		t.Errorf("#962 check says %q, %v", said, err)
	}
	empty, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = empty.Close() }()
	if _, err := outside.CheckPlan(empty); err == nil {
		t.Error("#962 checked a folder that is no planning repository")
	}
}
