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
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// When a request ships (docs/plans/done/problem-requests.md, decision 9's released
// stage): once every issue a planned request became is closed and a
// published release holds each, or it was done in a Unit that
// publishes nowhere, the Problem says where on the issue, once, and closes it
// as completed.

// shipCheck is when the Problem last looked whether a planned request
// shipped, and the releases of its Units' Crews it saw then. It lives in
// memory: a restart looks again.
type shipCheck struct {
	at       time.Time
	releases string
}

// shipUnit is what the Problem knows of a Unit a request's issues are
// in: its repository and its Crew's releases. A Unit deleted since has
// none: its issues count as done.
type shipUnit struct {
	gone      bool
	provider  ports.Issues
	repo      ports.Repository
	publishes bool
	last      *factoryv1beta1.CrewRelease
	// published is the newest release of the Crew the Problem saw published.
	published model.Shipped
}

// shipRequests marks each planned request of a repository or source the
// Problem reads as Released once its issues shipped, with where. It looks at a request's
// issues at most every suggestions recheck, and at once when a release of one
// of their Units changes. A request whose planned comment isn't said yet
// waits for it, so the two come in order. A Git host that fails is logged and
// looked at again later; nothing here fails the reconcile.
func (r *ProblemReconciler) shipRequests(ctx context.Context, problem *factoryv1beta1.Problem) {
	units := map[string]*shipUnit{}
	now := r.now()
	for i := range problem.Status.Requests {
		s := &problem.Status.Requests[i]
		req := model.Request{Repository: s.Repository, Source: s.Source, Key: s.Key, Number: int(s.Number),
			Stage: s.Stage, Round: int(s.Round)}
		if s.Stage != model.RequestPlanned || len(s.Issues) == 0 || !readsOrigin(problem, req) {
			continue
		}
		// Its Units' Crews are read even while it waits for its planned
		// comment, so a release published meanwhile is remembered.
		for _, name := range s.Issues {
			unit, _, _ := strings.Cut(name, "#")
			_, _ = r.shipUnit(ctx, problem, unit, units)
		}
		if r.owesPlanned(problem, req) {
			continue
		}
		shipped, err := r.requestShipped(ctx, problem, s, units, now)
		if err != nil {
			logf.FromContext(ctx).Info("Could not tell whether a request shipped", "request", req.Name(),
				"error", err.Error())
			continue
		}
		if shipped == nil {
			continue
		}
		s.Stage, s.Shipped = model.RequestReleased, nil
		for _, sh := range shipped {
			s.Shipped = append(s.Shipped, factoryv1beta1.ProblemRequestShipped{Tag: sh.Tag, URL: model.Clip(sh.URL, 300)})
		}
		logf.FromContext(ctx).Info("A request shipped", "request", req.Name(), "releases", len(shipped))
	}
}

// requestShipped is where a planned request shipped, nil while one of its
// issues is still to go or when it isn't time to look again.
func (r *ProblemReconciler) requestShipped(ctx context.Context, problem *factoryv1beta1.Problem, s *factoryv1beta1.ProblemRequest,
	units map[string]*shipUnit, now time.Time) ([]model.Shipped, error) {
	var releases []string
	for _, name := range s.Issues {
		unit, _, _ := strings.Cut(name, "#")
		c, err := r.shipUnit(ctx, problem, unit, units)
		if err != nil {
			return nil, err
		}
		if c.last != nil {
			state := ""
			if c.last.Publish != nil {
				state = c.last.Publish.State
			}
			releases = append(releases, unit+" "+c.last.Tag+" "+state)
		}
	}
	key := requestsKey(problem, originID(s.Repository, s.Source)) + fmt.Sprintf("#%d %d", s.Number, s.Round)
	seen := strings.Join(releases, ",")
	r.requestsMu.Lock()
	last, checked := r.requestsShip[key]
	r.requestsMu.Unlock()
	if checked && last.releases == seen && now.Sub(last.at) < r.suggestionsRecheck() {
		return nil, nil
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	facts := make([]model.ShipIssue, 0, len(s.Issues))
	for _, name := range s.Issues {
		unit, number, _ := strings.Cut(name, "#")
		n, err := strconv.Atoi(number)
		if err != nil {
			return nil, fmt.Errorf("issue %s: %w", name, err)
		}
		c := units[unit]
		var issue ports.Issue
		if !c.gone {
			issue, err = c.provider.GetIssue(gitCtx, c.repo, n)
		}
		switch {
		case c.gone || errors.Is(err, ports.ErrIssueNotFound):
			// Deleted with its Unit, or on its own: nothing more comes of it.
			facts = append(facts, model.ShipIssue{URL: filedURL(problem, name), Closed: true})
			continue
		case err != nil:
			return nil, fmt.Errorf("issue %s: %w", name, err)
		}
		facts = append(facts, model.ShipIssue{URL: issue.URL, Closed: issue.State == stateClosed,
			Milestone: issue.MilestoneTitle, Publishes: c.publishes, LastTag: c.published.Tag,
			LastPublished: c.published.Tag != "", LastURL: c.published.URL})
	}
	r.requestsMu.Lock()
	if r.requestsShip == nil {
		r.requestsShip = map[string]shipCheck{}
	}
	r.requestsShip[key] = shipCheck{at: now, releases: seen}
	r.requestsMu.Unlock()
	shipped, _ := model.RequestShipped(facts)
	return shipped, nil
}

// shipUnit reads a Unit's repository and Crew once per look.
func (r *ProblemReconciler) shipUnit(ctx context.Context, problem *factoryv1beta1.Problem, name string,
	units map[string]*shipUnit) (*shipUnit, error) {
	if c, ok := units[name]; ok {
		return c, nil
	}
	var unit factoryv1beta1.Unit
	err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: name}, &unit)
	if apierrors.IsNotFound(err) {
		units[name] = &shipUnit{gone: true}
		return units[name], nil
	}
	if err != nil {
		return nil, err
	}
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, unit.Namespace,
		unit.Spec.GitProviderRef.Name)
	if err != nil {
		return nil, err
	}
	provider = forUnit(provider, &unit)
	repo, err := unitRepository(provider, &unit)
	if err != nil {
		return nil, err
	}
	c := &shipUnit{provider: provider, repo: repo}
	var crew factoryv1beta1.Crew
	err = r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: name}, &crew)
	switch {
	case apierrors.IsNotFound(err):
	case err != nil:
		return nil, err
	default:
		c.publishes, c.last = crew.Spec.PublishReleases != nil, crew.Status.LastRelease
	}
	c.published = r.notePublished(problem, name, c.last)
	units[name] = c
	return c, nil
}

// notePublished remembers the newest release of a Unit's Crew the Problem
// saw published, and returns it: a later release whose publishing failed
// doesn't hide one that went out. It lives in memory; after a restart only
// the Crew's latest release counts.
func (r *ProblemReconciler) notePublished(problem *factoryv1beta1.Problem, unit string,
	last *factoryv1beta1.CrewRelease) model.Shipped {
	key := problem.Namespace + "/" + problem.Name + " " + unit
	r.requestsMu.Lock()
	defer r.requestsMu.Unlock()
	seen := r.requestsPublished[key]
	if last == nil || last.Publish == nil || last.Publish.State != model.PublishPublished ||
		(seen.Tag != "" && !model.ReleaseHolds(last.Tag, seen.Tag)) {
		return seen
	}
	if r.requestsPublished == nil {
		r.requestsPublished = map[string]model.Shipped{}
	}
	seen = model.Shipped{Tag: last.Tag, URL: last.Publish.URL}
	r.requestsPublished[key] = seen
	return seen
}

// filedURL is the page of an issue the Problem filed, container#number, as its
// status recorded it; the name when it has none.
func filedURL(problem *factoryv1beta1.Problem, name string) string {
	unit, number, _ := strings.Cut(name, "#")
	for _, i := range problem.Status.Issues {
		if strings.HasSuffix(i.Repository, "/"+unit) && fmt.Sprint(i.Number) == number && i.URL != "" {
			return i.URL
		}
	}
	return name
}

// answerReleased says on each released request where it shipped and the
// merged pull request of each of its issues, once, and closes it as
// completed; it then leaves the list. It goes on past a request it fails,
// and returns the first failure.
func (r *ProblemReconciler) answerReleased(ctx context.Context, problem *factoryv1beta1.Problem,
	tracker ports.IssueTracker, requests []model.Request) ([]model.Request, error) {
	var first error
	var tasks []factoryv1beta1.Task
	listed := false
	out := requests[:0:0]
	now := r.now()
	for i, req := range requests {
		if req.Stage != model.RequestReleased {
			out = append(out, req)
			continue
		}
		if !listed {
			// The merged pull requests are the Tasks': without them, nothing
			// is said yet.
			var list factoryv1beta1.TaskList
			if err := r.List(ctx, &list, client.InNamespace(problem.Namespace)); err != nil {
				return append(out, requests[i:]...), err
			}
			tasks, listed = list.Items, true
		}
		err := r.heldClose(problem, req, now)
		if err == nil {
			err = sayReleased(ctx, tracker, problem.Name, req, mergedPulls(problem, req.Issues, tasks))
			r.holdClose(problem, req, err, now)
		}
		switch {
		case ports.IssuesReason(err) == ports.ReasonIssueNotFound:
			// Deleted or moved on the tracker: nothing to say.
		case err != nil:
			if first == nil {
				first = err
			}
			out = append(out, req)
			continue
		default:
			logf.FromContext(ctx).Info("Said on a request where it shipped", "request", req.Name())
		}
		r.forgetIssue(problem, req)
	}
	return out, first
}

// mergedPulls are the issues a request became, container#number, each by its
// page with the pull request of the Task that merged its work, as the Task
// recorded it: none where no Task merged one.
func mergedPulls(problem *factoryv1beta1.Problem, issues []string, tasks []factoryv1beta1.Task) []model.Merged {
	out := make([]model.Merged, 0, len(issues))
	for _, name := range issues {
		unit, number, _ := strings.Cut(name, "#")
		m := model.Merged{Issue: filedURL(problem, name)}
		for i := range tasks {
			t := &tasks[i]
			if t.Spec.UnitRef.Name == unit && fmt.Sprint(t.Spec.Issue) == number &&
				t.Status.PullRequestURL != "" && mergedItsIssue(t) {
				m.Pull = t.Status.PullRequestURL
				break
			}
		}
		out = append(out, m)
	}
	return out
}

// sayReleased comments where the request shipped unless the Problem did for
// the round that planned it, then closes it as completed.
func sayReleased(ctx context.Context, tracker ports.IssueTracker, problem string, req model.Request,
	merged []model.Merged) error {
	marker := model.RequestReleasedMarker(problem, req.Round)
	said, err := tracker.FindComment(ctx, req.Number, marker)
	if err != nil {
		return err
	}
	if said == nil {
		text := requestComment(req, model.ReleasedComment(problem, req.Shipped, merged)+marker+"\n")
		if _, err := tracker.Comment(ctx, req.Number, text); err != nil {
			return err
		}
	}
	return tracker.CloseIssue(ctx, req.Number, ports.CloseCompleted)
}
