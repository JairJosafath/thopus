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

package outside

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// Source is where the client looks for offers: the repositories of the Crews an
// objects file names (Objects), or every one that a connected account may write
// (Connections).
type Source interface {
	// places are the repositories, and those that couldn't be read, in words. It
	// fails when it can't tell any.
	places(ctx context.Context, env Env) (places, error)
	// of is where task's markers go, or why it is nowhere.
	of(ctx context.Context, env Env, task string) (t target, why string, err error)
}

var (
	_ Source = Objects{}
	_ Source = Connections{}
)

type places struct {
	targets   []target
	unreached []string
	// partial goes on past a repository that can't be read, and says so. A
	// person's other work isn't held up by one; a Crew's repositories are few and
	// named, so there it is an error, as it always was.
	partial bool
}

func (o Objects) places(ctx context.Context, env Env) (places, error) {
	if err := checkEnv(env); err != nil {
		return places{}, err
	}
	rs, err := repos(ctx, env, o)
	return places{targets: rs}, err
}

func (o Objects) of(ctx context.Context, env Env, task string) (target, string, error) {
	t, err := targetOf(ctx, env, o, task)
	return t, "", err
}

// Connections are what the person connected, as a Source.
type Connections []Connection

func (cs Connections) places(ctx context.Context, env Env) (places, error) {
	out := places{partial: true}
	var errs []error
	for _, c := range cs {
		found, err := c.targets(ctx, env)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", c, err))
			out.unreached = append(out.unreached, errs[len(errs)-1].Error())
			continue
		}
		out.targets = append(out.targets, found...)
	}
	if len(errs) == len(cs) {
		return places{}, errors.Join(errs...)
	}
	return out, nil
}

// targets are the repositories the account may write.
func (c Connection) targets(ctx context.Context, env Env) ([]target, error) {
	if err := c.bound().Check(c.URL); err != nil {
		return nil, err
	}
	account, err := env.Hosts.Account(c.config(""))
	if err != nil {
		return nil, err
	}
	repos, err := account.WritableRepositories(ctx)
	if err != nil {
		return nil, err
	}
	hosts := map[string]IssueHost{}
	out := make([]target, 0, len(repos))
	for _, repo := range repos {
		host, ok := hosts[repo.Owner]
		if !ok {
			gitHost, err := env.Hosts.GitHost(c.config(repo.Owner))
			if err != nil {
				return nil, err
			}
			if host, ok = gitHost.(IssueHost); !ok {
				return nil, errors.New("the host lists no issue comments, which the operator's offers are")
			}
			hosts[repo.Owner] = host
		}
		out = append(out, target{host: host, repo: repo, login: c.Account, operator: c.Operator, connection: &c})
	}
	return out, nil
}

// of looks through the open offers, as a Task's name doesn't say its repository.
func (cs Connections) of(ctx context.Context, env Env, task string) (target, string, error) {
	all, err := cs.places(ctx, env)
	if err != nil {
		return target{}, "", err
	}
	var found []target
	unreached, err := all.each(ctx, func(t target, comments []model.HostComment) {
		if _, why := t.rulesOf(task, comments); why == "" {
			found = append(found, t)
		}
	})
	if err != nil {
		return target{}, "", err
	}
	switch {
	case len(found) == 1:
		return found[0], "", nil
	case len(found) > 1:
		return target{}, "", fmt.Errorf("%s is offered in %s and in %s: name the account of one with -account", task,
			found[0].place(), found[1].place())
	}
	why := "nothing offers this Task to a connected account now: an offer counts only from the operator, and only one " +
		"that names the account; call thopus_next"
	if len(unreached) > 0 {
		why += ". This couldn't be read: " + strings.Join(unreached, "; ")
	}
	return target{}, why, nil
}

func (t target) place() string { return t.repo.Owner + "/" + t.repo.Name + " (" + t.login + ")" }

// each calls do with the comments of each issue that may have an offer, by
// repository and number, and returns what couldn't be read.
func (p places) each(ctx context.Context, do func(target, []model.HostComment)) ([]string, error) {
	unreached := p.unreached
	failed := func(err error) error {
		if !p.partial || ctx.Err() != nil {
			return err
		}
		unreached = append(unreached, err.Error())
		return nil
	}
	for _, t := range p.targets {
		issues, err := offeredIssues(ctx, t)
		if errors.Is(err, ports.ErrRepositoryNotFound) {
			continue // not scaffolded yet: nothing is offered there
		}
		if err != nil {
			if err := failed(fmt.Errorf("the issues of %s: %w", t.named(), err)); err != nil {
				return nil, err
			}
			continue
		}
		slices.SortFunc(issues, func(a, b ports.Issue) int { return a.Number - b.Number })
		for _, issue := range issues {
			t.issue = issue.Number
			comments, err := t.comments(ctx)
			if err != nil {
				if err := failed(fmt.Errorf("the comments of %s#%d: %w", t.named(), issue.Number, err)); err != nil {
					return nil, err
				}
				continue
			}
			do(t, comments)
		}
	}
	return unreached, nil
}

// named is the Unit's name, or the repository's where no Unit is known.
func (t target) named() string {
	if t.unit != "" {
		return t.unit
	}
	return t.repo.Owner + "/" + t.repo.Name
}
