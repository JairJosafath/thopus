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

// Package outside is the client of an agent outside the cluster: a
// person's own Claude Code, or any agent, filling a Crew's spot through an
// external Agent (#310; docs/guides/external-agents.md;
// docs/plans/done/external-agents.md, decision 14). The operator schedules; the
// client only answers. With the operator's login in OperatorVar, Next lists
// the operator's offers that name the credential's account, and Claim,
// Heartbeat, Release and Done answer them. Nothing here runs a tick,
// creates a branch or reads a status/ready issue: those are the Crew's.
//
// It reads the Crews, Units and GitProviders from what kubectl get -o yaml
// printed (ReadObjects), reaches the Git host with the account's own
// credential (CredentialHost, Credential), and links no Kubernetes client.
package outside

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
)

// OperatorVar is the operator's login on the Git host, which the
// GitProvider's status carries. Offers count only from it.
const OperatorVar = "THOPUS_OPERATOR"

// WorkDir is where a claimed Task's clone goes, under the client's folder,
// which git ignores.
const WorkDir = "work"

// Hosts builds the GitHost a GitProvider's config reaches. cmd/thopus builds
// it from the host adapters; tests use the ports' fake.
type Hosts interface {
	GitHost(cfg ports.Config) (ports.GitHost, error)
}

// IssueHost is what the client reaches on a Unit's host: its repository,
// issues and their stamped comments.
type IssueHost interface {
	ports.GitHost
	ports.Issues
	ports.IssueComments
}

// Env is what the commands run on.
type Env struct {
	Hosts Hosts
	// Bound is the one place the credential is for (CredentialHost).
	Bound Bound
	// Credential reads the credential for a GitProvider's url where b, the
	// credential's place, lets it go (Credential).
	Credential func(ctx context.Context, b Bound, hostURL string) (ports.Credentials, error)
	// Now is the client's clock, which an offer's lease is read against.
	Now func() time.Time
	// Clone clones repo's branch into dir, under the client's folder, for a
	// claimed Task's work; nil clones nothing.
	Clone func(ctx context.Context, repo ports.Repository, branch, dir string) error
	// Operator is the operator's login on the Git host (OperatorVar).
	Operator string
}

// Offer is an operator's open offer to the credential's account.
type Offer struct {
	Task  string `json:"task"`
	Unit  string `json:"unit"`
	Issue int    `json:"issue"`
	Round int    `json:"round"`
	Role  string `json:"role"`
	// Agent is the external Agent the offer names.
	Agent string `json:"agent"`
	// WorkOrder is the offer's text, word for word: the issue in it is
	// fenced as data.
	WorkOrder string `json:"workOrder"`
}

// NextResult is what next found: the operator's offers open to the account.
type NextResult struct {
	Offers []Offer `json:"offers"`
}

// ClaimResult is what a session's claim, heartbeat, release or done did.
type ClaimResult struct {
	Task string `json:"task"`
	// Step is the claim's step (model.ClaimStep), or Released or Done.
	Step string `json:"step"`
	// Held means the session holds the work, Until when its claim runs out.
	Held  bool      `json:"held"`
	Until time.Time `json:"until,omitzero"`
	// Branch is the Task's branch, and Clone the folder its work goes in.
	Branch string `json:"branch,omitempty"`
	Clone  string `json:"clone,omitempty"`
	Says   string `json:"says"`
}

// The steps besides a claim's.
const (
	stepReleased = "Released"
	stepDone     = "Done"
)

// target is where a session's markers on a Task go, and how they count.
type target struct {
	host  IssueHost
	repo  ports.Repository
	unit  string
	issue int
	// login is the credential's account, which posts the markers.
	login string
	// role is the role the operator's offer names, and branch the branch its
	// work goes on, once rulesOf read it.
	role, branch string
}

func (t target) comments(ctx context.Context) ([]model.HostComment, error) {
	found, err := t.host.ListIssueComments(ctx, t.repo, t.issue)
	out := make([]model.HostComment, 0, len(found))
	for _, c := range found {
		out = append(out, model.HostComment{ID: c.ID, Author: c.Author, Created: c.Created, Body: c.Body})
	}
	return out, err
}

// rulesOf are the rules task's markers count by, the operator's offer's on
// the issue, and why nothing is offered to this client when "" is not: the
// offer must name the credential's account and task, or nothing is posted.
func (t *target) rulesOf(env Env, task string, comments []model.HostComment) (model.ClaimRules, string) {
	o := model.ReadOutsideOffer(comments, env.Operator, t.login)
	if !o.Named || o.Task() != task {
		return o.Rules, fmt.Sprintf("%s offers %s nothing on this Task now: an offer counts only from the "+
			"operator, and only one that names this account; call thopus_next", env.Operator, t.login)
	}
	t.role, t.branch = o.Role(), o.Branch()
	return o.Rules, ""
}

// checkEnv refuses to run with no operator to count offers from.
func checkEnv(env Env) error {
	if env.Operator == "" {
		return fmt.Errorf("%s is unset: set it to the operator's login on the Git host, which the "+
			"GitProvider's status.operatorLogin holds; thopus counts an offer only from it", OperatorVar)
	}
	return nil
}

// targetOf is where task's markers go: the Unit's of a Crew objs names.
func targetOf(ctx context.Context, env Env, objs Objects, task string) (target, error) {
	if err := checkEnv(env); err != nil {
		return target{}, err
	}
	rs, err := repos(ctx, env, objs)
	if err != nil {
		return target{}, err
	}
	for _, r := range rs {
		rest, ok := strings.CutPrefix(task, r.unit+"-")
		if !ok {
			continue
		}
		if issue, ok := taskIssue(rest); ok {
			r.issue = issue
			return r, nil
		}
	}
	return target{}, fmt.Errorf("%s is no Task of a Unit a Crew works", task)
}

// taskIssue is the issue of a Task name's rest after its Unit: the
// number before any further '-'.
func taskIssue(rest string) (int, bool) {
	issue, _, _ := strings.Cut(rest, "-")
	n, err := strconv.Atoi(issue)
	return n, err == nil && n > 0
}

// repos are the repositories of the Units the Crews of objs work, sorted
// by name and each once, on their hosts, with the credential's account.
// Before any request, and before git credential fill is asked for any, a
// GitProvider the credential may not go to fails the command (CheckHosts).
func repos(ctx context.Context, env Env, objs Objects) ([]target, error) {
	if err := CheckHosts(env.Bound, objs.GitProviders); err != nil {
		return nil, err
	}
	var out []target
	for _, crew := range objs.Crews {
		name := crew.Spec.UnitRef.Name
		if slices.ContainsFunc(out, func(t target) bool { return t.unit == name }) {
			continue
		}
		unit := modelfacts.Find(objs.Units, name)
		if unit == nil {
			return nil, fmt.Errorf("the Crew %s: no Unit %s among the objects", crew.Name, name)
		}
		t, err := repo(ctx, env, objs, &crew, unit)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b target) int { return strings.Compare(a.unit, b.unit) })
	return out, nil
}

func repo(ctx context.Context, env Env, objs Objects, crew *factoryv1beta1.Crew, unit *factoryv1beta1.Unit) (
	target, error) {
	gp := modelfacts.Find(objs.GitProviders, unit.Spec.GitProviderRef.Name)
	if gp == nil {
		return target{}, fmt.Errorf("the Unit %s: no GitProvider %s among the objects", unit.Name,
			unit.Spec.GitProviderRef.Name)
	}
	creds, err := env.Credential(ctx, env.Bound, modelfacts.URL(gp))
	if err != nil {
		return target{}, fmt.Errorf("GitProvider %s: %w", gp.Name, err)
	}
	gitHost, err := env.Hosts.GitHost(modelfacts.Config(gp, creds))
	if err != nil {
		return target{}, fmt.Errorf("the Unit %s: GitProvider %s: %w", unit.Name, gp.Name, err)
	}
	host, ok := gitHost.(IssueHost)
	if !ok {
		return target{}, fmt.Errorf("the Crew %s: the host of %s lists no issue comments, which the operator's "+
			"offers are", crew.Name, unit.Name)
	}
	login, err := host.Login(ctx)
	if err != nil {
		return target{}, fmt.Errorf("the Crew %s: the credential names no account: %w", crew.Name, err)
	}
	if login == "" {
		return target{}, fmt.Errorf("the Crew %s: the credential names no account", crew.Name)
	}
	return target{host: host, repo: host.Repository(unit.Repository()), unit: unit.Name, login: login}, nil
}

// Next lists the operator's open offers to the credential's account: on
// the issues labelled status/in-progress, which the operator labels the
// Tasks it started, and status/proposed, where a Triage Task's offer is
// (#311), the last offer counted from the operator names the account,
// nothing answered or ended it, and no live claim holds it. It runs no
// tick, so it starts no Task and makes no branch.
func Next(ctx context.Context, env Env, objs Objects) (NextResult, error) {
	if err := checkEnv(env); err != nil {
		return NextResult{}, err
	}
	rs, err := repos(ctx, env, objs)
	if err != nil {
		return NextResult{}, err
	}
	res := NextResult{Offers: []Offer{}}
	for _, r := range rs {
		issues, err := offeredIssues(ctx, r)
		if errors.Is(err, ports.ErrRepositoryNotFound) {
			continue // not scaffolded yet: nothing is offered there
		}
		if err != nil {
			return NextResult{}, fmt.Errorf("the issues of %s: %w", r.unit, err)
		}
		slices.SortFunc(issues, func(a, b ports.Issue) int { return a.Number - b.Number })
		for _, issue := range issues {
			r.issue = issue.Number
			comments, err := r.comments(ctx)
			if err != nil {
				return NextResult{}, fmt.Errorf("the comments of %s#%d: %w", r.unit, issue.Number, err)
			}
			o := model.ReadOutsideOffer(comments, env.Operator, r.login)
			if !o.Open(env.Now()) {
				continue
			}
			res.Offers = append(res.Offers, Offer{Task: o.Task(), Unit: r.unit, Issue: issue.Number,
				Round: o.Round(), Role: o.Role(), Agent: o.Agent(), WorkOrder: o.WorkOrder()})
		}
	}
	return res, nil
}

// offeredIssues are the issues of r's repository an operator's offer may be
// on: status/in-progress, an Implement or Spec Task's, and status/proposed,
// a Triage Task's, which stays proposed while it is triaged (#311). Never a
// status/ready issue, which is the Crew's to start.
func offeredIssues(ctx context.Context, r target) ([]ports.Issue, error) {
	var out []ports.Issue
	for _, label := range []string{model.LabelInProgress, model.LabelProposed} {
		issues, err := r.host.ListIssues(ctx, r.repo, label)
		if err != nil {
			return nil, err
		}
		for _, i := range issues {
			if !slices.ContainsFunc(out, func(o ports.Issue) bool { return o.Number == i.Number }) {
				out = append(out, i)
			}
		}
	}
	return out, nil
}

// workBranch is the branch a session's clone of task's work takes: the one
// its offer names, an earlier try's the Task continues (#985), else the
// Task's own, but main for a Triage Task, which has none and pushes nothing
// (#311).
func (t target) workBranch(task string) string {
	switch {
	case model.TaskNameKind(t.unit, task) == model.TaskNameTriage:
		return ports.DefaultBranch
	case t.branch != "":
		return t.branch
	}
	return model.TaskBranch(task)
}

// Claim claims task's offered work for session: it posts the claim, reads
// the issue back and holds the work only if the host's order names the
// session; then it clones the Task's branch into work/<task>.
func Claim(ctx context.Context, env Env, objs Objects, task, session string) (ClaimResult, error) {
	return heldStep(ctx, env, objs, task, session, true)
}

// Heartbeat renews session's claim of task when under half its lease is
// left, and says how long it holds.
func Heartbeat(ctx context.Context, env Env, objs Objects, task, session string) (ClaimResult, error) {
	return heldStep(ctx, env, objs, task, session, false)
}

func heldStep(ctx context.Context, env Env, objs Objects, task, session string, claim bool) (ClaimResult, error) {
	if err := model.CheckSessionName(session); err != nil {
		return ClaimResult{}, err
	}
	t, err := targetOf(ctx, env, objs, task)
	if err != nil {
		return ClaimResult{}, err
	}
	comments, err := t.comments(ctx)
	if err != nil {
		return ClaimResult{}, err
	}
	res := ClaimResult{Task: task, Step: string(model.ClaimNotOffered), Branch: t.workBranch(task)}
	rules, why := t.rulesOf(env, task, comments)
	if why != "" {
		res.Says = why
		return res, nil
	}
	res.Branch = t.workBranch(task)
	has, err := t.host.HasBranch(ctx, t.repo, res.Branch)
	if err != nil {
		return ClaimResult{}, err
	}
	d, err := model.NextClaim(model.ClaimFacts{Branch: has, Comments: comments, Now: env.Now()}, rules, t.login,
		session)
	if err != nil {
		return ClaimResult{}, err
	}
	res.Step = string(d.Step)
	switch {
	case d.Step == model.ClaimNotOffered:
		res.Says = "nothing is offered on this Task now; call thopus_next"
		return res, nil
	case d.Step == model.ClaimTaken:
		res.Says = "another session holds this work; take another offer"
		return res, nil
	case d.Step == model.ClaimPost && !claim:
		res.Says = "this session holds no claim of this Task; claim it first"
		return res, nil
	}
	if d.Post != "" {
		if _, err := t.host.PostIssueComment(ctx, t.repo, t.issue, d.Post); err != nil {
			return ClaimResult{}, err
		}
		if comments, err = t.comments(ctx); err != nil {
			return ClaimResult{}, err
		}
	}
	c := model.ClaimOf(comments, rules)
	if !c.Names(t.login, session) {
		res.Says = "another session's claim came first; take another offer"
		return res, nil
	}
	res.Held, res.Until = true, c.Until
	res.Says = fmt.Sprintf("held until %s", c.Until.UTC().Format(time.RFC3339))
	if claim && env.Clone != nil {
		dir := path.Join(WorkDir, task)
		if err := env.Clone(ctx, t.repo, res.Branch, dir); err != nil {
			res.Says += fmt.Sprintf("; the clone in %s failed (%v): clone %s at branch %s yourself", dir, err,
				t.repo.CloneURL, res.Branch)
		} else {
			res.Clone = dir
		}
	}
	return res, nil
}

// Release gives session's claim of task up: the operator offers the run
// again.
func Release(ctx context.Context, env Env, objs Objects, task, session string) (ClaimResult, error) {
	return holderPost(ctx, env, objs, task, session, stepReleased, func(target) (string, error) {
		return model.SessionMarker(model.MarkerRelease, session)
	})
}

// Done says session's turn on task is done, with a summary. An
// implementer's done names the head of the Task's branch: the pushed
// commit when none is given, and a commit that is not the head is refused,
// as the operator would wait on it. A triager's summary ends with its
// decision.
func Done(ctx context.Context, env Env, objs Objects, task, session, commit, summary string) (ClaimResult, error) {
	return holderPost(ctx, env, objs, task, session, stepDone, func(t target) (string, error) {
		if t.role == model.RoleImplementer {
			branch := t.workBranch(task)
			head, err := t.host.BranchCommit(ctx, t.repo, branch)
			if err != nil {
				return "", fmt.Errorf("reading the head of %s: %w", branch, err)
			}
			if commit != "" && !model.NamesHead(commit, head) {
				return "", fmt.Errorf("commit %s is not the head of %s, %s: push it first, or name the head",
					commit, branch, head)
			}
			commit = head
		}
		return model.DoneMarker(session, commit, "", summary)
	})
}

// holderPost posts body as session's marker on task, when session holds it.
func holderPost(ctx context.Context, env Env, objs Objects, task, session, step string,
	body func(target) (string, error)) (ClaimResult, error) {
	if err := model.CheckSessionName(session); err != nil {
		return ClaimResult{}, err
	}
	t, err := targetOf(ctx, env, objs, task)
	if err != nil {
		return ClaimResult{}, err
	}
	comments, err := t.comments(ctx)
	if err != nil {
		return ClaimResult{}, err
	}
	res := ClaimResult{Task: task, Step: string(model.ClaimNotOffered), Branch: t.workBranch(task)}
	rules, why := t.rulesOf(env, task, comments)
	if why != "" {
		res.Says = why
		return res, nil
	}
	res.Branch = t.workBranch(task)
	if c := model.ClaimOf(comments, rules); !c.Names(t.login, session) || c.Closed {
		res.Says = "this session holds no claim of this Task"
		return res, nil
	}
	text, err := body(t)
	if err != nil {
		return ClaimResult{}, err
	}
	if _, err := t.host.PostIssueComment(ctx, t.repo, t.issue, text); err != nil {
		return ClaimResult{}, err
	}
	res.Step, res.Says = step, "posted; call thopus_next for what follows"
	return res, nil
}
