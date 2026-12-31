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
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/engine"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ontology"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// What was seen working (docs/design.md, "What was seen is kept apart", #819).
// The operator reads the CI runs of the commits on each Unit's main, and writes
// seen/ on the Problem repository's main itself: of a plan's branch it reads
// plan/ only, so nothing an agent writes there gets in.

// States of status.contextChecks.
const (
	seenPassing   = "Passing"
	seenFailing   = "Failing"
	seenRerunning = "Rerunning"
)

const (
	// seenRunWait is how long a commit no run says anything of may still get one.
	seenRunWait = time.Hour
	// seenRerunWait is how long a run again may take to show, before the first
	// failure counts.
	seenRerunWait = 2 * time.Hour
	// maxCounted is how many of a Unit's merged issues, the newest, a look
	// remembers that it counted.
	maxCounted = 100
)

// seenOnMain is what main's seen/ holds. What can't be read there counts as
// not seen, and the next look writes the file anew.
func seenOnMain(ctx context.Context, main scaffold.Tree) []ontology.Sighting {
	seen, err := model.ReadSeen(planFiles(main))
	if err != nil {
		logf.FromContext(ctx).Info("Left out what was seen: a file of it can't be read", "error", err.Error())
	}
	return seen
}

// carrySeen is a changed context with what was seen of it, and what that
// writes and removes of main's seen/, for the commit that changes the context.
func carrySeen(ctx context.Context, after model.ContextReading, main scaffold.Tree, units []ontology.Unit,
	round []model.ContextFile, changes []ontology.Proposal) (model.ContextReading, scaffold.Tree, []string, error) {
	was := model.ReadContextDir(planFiles(main), model.ContextDir)
	seen := model.CarrySeen(seenOnMain(ctx, main), was, units, round, changes)
	writes, removes, err := seenWrites(seen, main)
	return after.WithSeen(seen), writes, removes, err
}

// seenWrites are what makes main's seen/ hold what was seen.
func seenWrites(seen []ontology.Sighting, main scaffold.Tree) (scaffold.Tree, []string, error) {
	files, err := model.SeenFiles(seen)
	if err != nil {
		return nil, nil, err
	}
	writes := scaffold.Tree{}
	for p, text := range files {
		if string(main[p].Data) != text {
			writes[p] = scaffold.File{Data: []byte(text)}
		}
	}
	var removes []string
	for p := range main {
		if _, kept := files[p]; !kept && path.Dir(p) == model.SeenDir {
			removes = append(removes, p)
		}
	}
	return writes, removes, nil
}

// recordSeen puts what was seen in the Problem's status.
func recordSeen(status *factoryv1beta1.ProblemStatus, reading model.ContextReading) {
	list, all := reading.SeenStatus()
	status.ContextSeen, status.ContextSeenTotal = nil, int32(all)
	for _, s := range list {
		status.ContextSeen = append(status.ContextSeen, factoryv1beta1.ProblemContextSighting{About: s.About, Seen: s.Seen,
			Where: s.Where, At: s.At, Commit: s.Commit, Run: s.Run, ID: s.ID, Say: s.Say, Near: s.Near})
	}
}

// lookAtUnits records what the checks on each Unit's main saw of the context.
// A Problem with free notes only costs nothing: no call to a Git host, and no
// file. The caller writes the status.
func (r *ProblemReconciler) lookAtUnits(ctx context.Context, problem *factoryv1beta1.Problem) error {
	status := &problem.Status
	if !roundOver(status) || !slices.ContainsFunc(status.Context, func(i factoryv1beta1.ProblemContextItem) bool { return i.Core != "" }) {
		return nil
	}
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(problem.Namespace)); err != nil {
		return err
	}
	var tasks factoryv1beta1.TaskList
	if err := r.List(ctx, &tasks, client.InNamespace(problem.Namespace)); err != nil {
		return err
	}
	var crews factoryv1beta1.CrewList
	if err := r.List(ctx, &crews, client.InNamespace(problem.Namespace)); err != nil {
		return err
	}
	var failed error
	var checks []factoryv1beta1.ProblemContextCheck
	var news []model.SeenNews
	for i := range units.Items {
		unit := &units.Items[i]
		if unit.Spec.ProblemRef.Name != problem.Name {
			continue
		}
		look := unitLook{unit: unit, now: r.now(), done: mergedOn(tasks.Items, unit.Name),
			others: status.ContextChecks}
		if at := slices.IndexFunc(status.ContextChecks, func(c factoryv1beta1.ProblemContextCheck) bool { return c.Unit == unit.Name }); at >= 0 {
			look.known, look.check = true, status.ContextChecks[at]
		}
		look.check.Unit = unit.Name
		// Before the Unit's first merged issue nothing is held as read, so that
		// one is looked for whenever its merge shows.
		if len(look.done) > 0 {
			var err error
			if checksBeforeRelease(unit) {
				err = r.lookAtFullCheck(ctx, problem, &look, crews.Items)
			} else {
				err = r.lookAtMain(ctx, problem, &look)
			}
			if err != nil {
				failed = errors.Join(failed, fmt.Errorf("unit %s: %w", unit.Name, err))
			} else if look.news.Passed.Commit != "" || look.news.Fails.Commit != "" {
				look.news.Unit = unit.Name
				news = append(news, look.news)
			}
		}
		checks = append(checks, look.check)
	}
	if len(news) > 0 {
		if err := r.writeSeen(ctx, problem, news); err != nil {
			// Nothing of these looks is recorded, so the next one tells it again.
			return errors.Join(failed, err)
		}
	}
	status.ContextChecks = checks
	return failed
}

// mergedOn are the Tasks that built an issue on a Unit's main, oldest first.
func mergedOn(tasks []factoryv1beta1.Task, unit string) []*factoryv1beta1.Task {
	var out []*factoryv1beta1.Task
	for i := range tasks {
		t := &tasks[i]
		if t.Spec.UnitRef.Name == unit && (t.Spec.Kind == "" || t.Spec.Kind == factoryv1beta1.TaskImplement) &&
			t.Spec.Issue > 0 && t.Status.Phase == factoryv1beta1.TaskMerged && t.Status.MergeCommit != "" {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b *factoryv1beta1.Task) int { return mergedAt(a).Compare(mergedAt(b)) })
	return out
}

func mergedAt(t *factoryv1beta1.Task) time.Time {
	if t.Status.CompletedAt == nil {
		return t.CreationTimestamp.Time
	}
	return t.Status.CompletedAt.Time
}

// unitLook is one look at a Unit's main.
type unitLook struct {
	unit *factoryv1beta1.Unit
	done []*factoryv1beta1.Task
	now  time.Time
	// check is the record of the last look, known when there was one, and what
	// this look leaves.
	check factoryv1beta1.ProblemContextCheck
	known bool
	// others are the last looks at the Problem's Units.
	others []factoryv1beta1.ProblemContextCheck
	news   model.SeenNews
}

// found records the newest result.
func (l *unitLook) found(look model.CommitLook, state string) {
	if l.check.State != state || state == seenRerunning {
		at := metav1.NewTime(l.now)
		l.check.Since = &at
	}
	l.check.Commit, l.check.State, l.check.Run = look.Commit, state, look.Run
}

// merged are the numbers of the newest issues merged on the Unit's main.
func (l *unitLook) merged() []int32 {
	newest := l.done[max(0, len(l.done)-maxCounted):]
	out := make([]int32, 0, len(newest))
	for _, t := range newest {
		out = append(out, t.Spec.Issue)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// late are the merged issues that no look counted yet. The Git host has a merge
// and its run before the operator records it, so a commit may have been looked
// at without its issue. A record from before looks counted says nothing of it.
func (l *unitLook) late() []int32 {
	if len(l.check.Counted) == 0 {
		return nil
	}
	return slices.DeleteFunc(l.merged(), func(n int32) bool { return slices.Contains(l.check.Counted, n) })
}

// lookAtMain reads the CI of the newest commits of a Unit's main, until one
// passed. A check that fails runs its failed jobs again once before it counts.
func (r *ProblemReconciler) lookAtMain(ctx context.Context, problem *factoryv1beta1.Problem, l *unitLook) error {
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, l.unit.Namespace, l.unit.Spec.GitProviderRef.Name)
	if err != nil {
		return err
	}
	ci, err := unitCI(ctx, r.Client, l.unit)
	if err != nil {
		return err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	repo, err := unitRepository(provider, l.unit)
	if err != nil {
		return err
	}
	head, err := provider.BranchCommit(gitCtx, repo, ports.DefaultBranch)
	if err != nil || head == "" || head == l.check.Head && len(l.late()) == 0 {
		return err
	}
	history, err := provider.History(gitCtx, repo, model.SeenHistory)
	if err != nil {
		return err
	}
	waits, concluded := false, false
	for i, c := range history[:min(len(history), model.SeenLooks)] {
		look, runs, err := l.lookAt(gitCtx, provider, repo, ci.CheckContexts, c.Hash)
		if err != nil {
			return err
		}
		switch {
		case look.Runs():
			waits = true
			continue
		case look.Fails() && !concluded:
			if waits {
				// What runs now may mend it.
				return nil
			}
			concluded = true
			if !l.fails(gitCtx, provider, repo, look, runs) {
				return nil
			}
			l.news.Fails = look
		case look.Passes():
			works, all, err := l.works(gitCtx, problem, provider, repo, history, i)
			if err != nil {
				return err
			}
			l.news.Passed, l.news.Done = look, works
			if all {
				l.check.Counted = l.merged()
			}
			waits = waits || !all
			if !concluded && !waits {
				l.found(look, seenPassing)
			}
			l.check.Passed = look.Commit
		case i == 0 && l.now.Sub(mergedAt(l.done[len(l.done)-1])) < seenRunWait:
			// Its run may still start.
			waits = true
		}
		if look.Passes() {
			break
		}
	}
	// A person may run a failed check again, so main that fails is read again.
	if !waits && !concluded {
		l.check.Head, l.check.Counted = head, l.merged()
	}
	return nil
}

// lookAt judges one commit. A merge that skipped main's push run has none of
// its own: the runs of its pull request's head count, when the Git host says
// that both have the same files.
func (l *unitLook) lookAt(ctx context.Context, provider ports.Provider, repo ports.Repository, required []string,
	commit string) (model.CommitLook, []model.WorkflowRun, error) {
	from := commit
	runs, err := checkRuns(ctx, provider, repo, commit)
	if err != nil {
		return model.CommitLook{}, nil, err
	}
	at := slices.IndexFunc(l.done, func(t *factoryv1beta1.Task) bool { return t.Status.MergeCommit == commit && t.Status.Commit != "" })
	if len(runs) == 0 && at >= 0 {
		branch := l.done[at].Status.Commit
		merged, err := provider.CommitTree(ctx, repo, commit)
		if err != nil {
			return model.CommitLook{}, nil, err
		}
		// A head the host no longer has says nothing.
		if tree, err := provider.CommitTree(ctx, repo, branch); err == nil && tree == merged {
			from = branch
			if runs, err = checkRuns(ctx, provider, repo, branch); err != nil {
				return model.CommitLook{}, nil, err
			}
		}
	}
	if len(runs) == 0 {
		return model.CommitLook{Commit: commit}, nil, nil
	}
	checks, err := provider.CombinedStatus(ctx, repo, from)
	if err != nil {
		return model.CommitLook{}, nil, err
	}
	return model.LookAt(commit, required, checks.State, checks.Contexts, runs), runs, nil
}

// checkRuns are a commit's runs, without those of a tag or a release's check.
func checkRuns(ctx context.Context, provider ports.CI, repo ports.Repository, commit string) ([]model.WorkflowRun, error) {
	runs, err := provider.CommitRuns(ctx, repo, commit)
	if err != nil {
		return nil, err
	}
	return engine.WorkflowRuns(slices.DeleteFunc(runs, func(run ports.WorkflowRun) bool {
		return strings.HasPrefix(run.Ref, "refs/tags/") || strings.HasPrefix(run.Ref, "refs/heads/"+model.FullCheckBranch(""))
	})), nil
}

// fails reports whether a failure counts: one flaky run asks nobody anything,
// so the failed jobs run again once first.
func (l *unitLook) fails(ctx context.Context, provider ports.CI, repo ports.Repository, look model.CommitLook,
	runs []model.WorkflowRun) bool {
	if at := slices.IndexFunc(l.others, func(c factoryv1beta1.ProblemContextCheck) bool { return c.Commit == look.Commit }); at >= 0 &&
		l.check.Commit != look.Commit {
		// Another Unit in the same repository ran it again already.
		l.check.State, l.check.Since = l.others[at].State, l.others[at].Since
		l.check.Commit = look.Commit
	}
	switch l.check.State {
	case seenFailing:
		// Nothing passed since, so another failure is no flaky run.
		l.found(look, seenFailing)
		return true
	case seenRerunning:
		if l.check.Commit == look.Commit {
			if since := l.check.Since; since != nil && !model.RerunEnded(runs, since.Time) && l.now.Sub(since.Time) < seenRerunWait {
				return false
			}
			l.found(look, seenFailing)
			return true
		}
	}
	for _, id := range look.Failed {
		if err := provider.RerunFailedJobs(ctx, repo, id); err != nil {
			// A host that doesn't run it again leaves the one result there is.
			logf.FromContext(ctx).Info("Could not run main's failed check again", "unit", l.unit.Name, "run", id, "error", err.Error())
			l.found(look, seenFailing)
			return true
		}
	}
	l.found(look, seenRerunning)
	logf.FromContext(ctx).Info("Ran main's failed check again before it counts", "unit", l.unit.Name, "commit", look.Commit)
	return false
}

// works are the merged issues that commit i of history has, and whether all of
// them could be told. What each covers is what a round cut it from. One whose
// part of the context changed since covers nothing.
func (l *unitLook) works(ctx context.Context, problem *factoryv1beta1.Problem, provider ports.Issues, repo ports.Repository,
	history []ports.Commit, i int) (works []model.SeenWork, all bool, err error) {
	place := func(commit string) int {
		at := slices.IndexFunc(history, func(c ports.Commit) bool { return c.Hash == commit })
		if at < 0 && len(history) == model.SeenHistory {
			// Older than what was read.
			return len(history)
		}
		return at
	}
	all = true
	late := l.late()
	for _, t := range l.done {
		at := place(t.Status.MergeCommit)
		if at < i {
			continue
		}
		filed := slices.IndexFunc(problem.Status.Issues, func(p factoryv1beta1.ProblemIssue) bool {
			return p.Number == t.Spec.Issue && path.Base(p.Repository) == madeIn(l.unit)
		})
		if filed >= 0 {
			issue := problem.Status.Issues[filed]
			switch cut := issue.Cut; {
			case cut == nil || cut.Unit != l.unit.Name || len(cut.About) == 0 || len(cut.Changed) > 0:
			case cut.Compared != problem.Status.ContextCommit:
				all = false
			default:
				works = append(works, model.SeenWork{Number: int(issue.Number), Title: issue.Title, About: cut.About})
			}
			continue
		}
		// Nobody planned it. What landed before the first look is no news, nor is
		// what a look counted, or what is older than the commits read here.
		before := place(l.check.Passed)
		told := l.check.Passed != "" && before >= 0 && at >= before
		if !l.known || told && (at == len(history) || !slices.Contains(late, t.Spec.Issue)) {
			continue
		}
		issue, err := provider.GetIssue(ctx, repo, int(t.Spec.Issue))
		if errors.Is(err, ports.ErrIssueNotFound) {
			continue
		} else if err != nil {
			return nil, false, err
		}
		// A fix makes true what is planned already.
		if !slices.Contains(issue.Labels, model.LabelBug) {
			works = append(works, model.SeenWork{Number: issue.Number, Title: issue.Title})
		}
	}
	return works, all, nil
}

// lookAtFullCheck reads what the full check of a Unit's release said, as its
// Crew read it from the CI's runs: main itself gets only a light one. The Crew
// runs it again and files the issue when it fails, so nobody is asked twice.
func (r *ProblemReconciler) lookAtFullCheck(ctx context.Context, problem *factoryv1beta1.Problem, l *unitLook,
	crews []factoryv1beta1.Crew) error {
	at := slices.IndexFunc(crews, func(c factoryv1beta1.Crew) bool {
		return c.Spec.UnitRef.Name == l.unit.Name && c.Status.FullCheck != nil
	})
	if at < 0 {
		return nil
	}
	full := crews[at].Status.FullCheck
	look := model.CommitLook{Commit: full.Commit, Run: full.RunURL, At: full.Time.Time}
	switch {
	case full.Run == model.RunSucceeded:
		if l.check.Commit == full.Commit && l.check.State == seenPassing && len(l.late()) == 0 {
			return nil
		}
	case full.Run == model.RunFailed && full.Issue != 0:
		if l.check.Commit != full.Commit || l.check.State != seenFailing {
			l.found(look, seenFailing)
			l.check.Issue, l.news.Fails = full.Issue, look
		}
		return nil
	default:
		return nil
	}
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, l.unit.Namespace, l.unit.Spec.GitProviderRef.Name)
	if err != nil {
		return err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	repo, err := unitRepository(provider, l.unit)
	if err != nil {
		return err
	}
	history, err := provider.History(gitCtx, repo, model.SeenHistory)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(history, func(c ports.Commit) bool { return c.Hash == full.Commit })
	if i < 0 {
		return nil
	}
	works, all, err := l.works(gitCtx, problem, provider, repo, history, i)
	if err != nil {
		return err
	}
	l.news.Passed, l.news.Done = look, works
	if all {
		l.found(look, seenPassing)
		l.check.Issue, l.check.Passed, l.check.Counted = 0, full.Commit, l.merged()
	}
	return nil
}

// writeSeen puts the news in seen/ on main, when it says anything new, and in
// the status. The context is as it was, so status.contextCommit stays.
func (r *ProblemReconciler) writeSeen(ctx context.Context, problem *factoryv1beta1.Problem, news []model.SeenNews) error {
	units, err := r.contextUnits(ctx, problem)
	if err != nil {
		return err
	}
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	repo := provider.Repository(problemRepository(problem))
	main, head, err := provider.ReadFiles(gitCtx, repo, ports.DefaultBranch,
		[]string{model.ContextDir + "/", model.SeenDir + "/", model.ContextGapsFile})
	if err != nil {
		return err
	}
	reading := model.ReadContext(model.ReadContextDir(planFiles(main), model.ContextDir), units)
	seen := seenOnMain(ctx, main)
	for _, n := range news {
		seen = reading.See(seen, n, r.now())
	}
	reading = reading.WithSeen(seen)
	writes, removes, err := seenWrites(seen, main)
	if err != nil {
		return err
	}
	if len(writes)+len(removes) > 0 {
		// The status of a stale copy would be dropped, and the newer one may
		// hold main as read already: Git would say what the status never does.
		if err := r.checkProblemCurrent(ctx, &roundApply{problem: problem}); err != nil {
			return err
		}
		gaps, gone := gapsChange(problem.Name, reading, main)
		maps.Copy(writes, gaps)
		removes = append(removes, gone...)
		slices.Sort(removes)
		if _, err := pushContext(gitCtx, provider, repo, head, writes, removes, "Say what the checks saw\n"); err != nil {
			return err
		}
		logf.FromContext(ctx).Info("Recorded what the Units' checks saw", "sightings", len(seen))
	}
	recordContextGraph(ctx, &problem.Status, reading)
	return nil
}

// seenFailing asks the person what to do about main that fails what worked
// before, one question a Unit. A Crew's issue or a Task that waits for main
// says it already.
func (r *ProblemReconciler) seenFailing(ctx context.Context, problem *factoryv1beta1.Problem) ([]model.NeedsYou, error) {
	var out []model.NeedsYou
	for _, c := range problem.Status.ContextChecks {
		if c.State != seenFailing || c.Issue != 0 {
			continue
		}
		var lost []string
		for _, s := range problem.Status.ContextSeen {
			if s.Seen == ontology.Missing && s.Where == model.SeenPlace(c.Unit) {
				lost = append(lost, s.About)
			}
		}
		if len(lost) == 0 {
			continue
		}
		asked, err := r.asksForMain(ctx, problem, c.Unit)
		if err != nil {
			return nil, err
		}
		if !asked {
			var since time.Time
			if c.Since != nil {
				since = c.Since.Time
			}
			out = append(out, model.MainFails(c.Unit, c.Commit, c.Run, lost, since))
		}
	}
	return out, nil
}

// asksForMain reports whether a Task of the Unit that waits for main asks the
// person already, which it does unless autopilot is Off.
func (r *ProblemReconciler) asksForMain(ctx context.Context, problem *factoryv1beta1.Problem, unit string) (bool, error) {
	if mode, err := r.tendMode(ctx, problem); err != nil || mode == model.AutopilotOff {
		return false, err
	}
	var tasks factoryv1beta1.TaskList
	if err := r.List(ctx, &tasks, client.InNamespace(problem.Namespace)); err != nil {
		return false, err
	}
	return slices.ContainsFunc(tasks.Items, func(t factoryv1beta1.Task) bool {
		return t.Spec.UnitRef.Name == unit && watchedTask(&t).Reason == model.ReasonBaseRed
	}), nil
}
