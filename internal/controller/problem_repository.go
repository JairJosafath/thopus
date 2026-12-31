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
	"math"
	"path"
	"slices"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// A Problem's repository is one the operator made for that Problem
// (docs/design.md, "A Problem's repository"): its description on the Git host,
// which no agent writes, says so. status.repositoryURL names it from then on,
// and everything that works in it reads the name there.

// problemRepository is the name of the repository the Problem works in, by its
// status; before it has one, the first name it may get.
func problemRepository(problem *factoryv1beta1.Problem) string {
	if url := strings.TrimSuffix(problem.Status.RepositoryURL, "/"); url != "" {
		return path.Base(url)
	}
	return model.ProblemRepository(problem.Name)
}

// ensureProblemRepository returns the repository the operator made for the Problem,
// making it the first time. One that exists and wasn't made for this Problem is
// left as it is, whosever it is, and the Problem gets one under a name of its
// own. With that name taken too, a person has to choose.
func ensureProblemRepository(ctx context.Context, provider ports.GitHost, problem *factoryv1beta1.Problem) (ports.Repository, error) {
	names := []string{model.ProblemRepository(problem.Name),
		model.ProblemRepositoryApart(problem.Namespace, problem.Name)}
	if problemRepository(problem) == names[1] {
		slices.Reverse(names) // it stays where it is
	}
	free := ""
	for _, name := range names {
		repo := provider.Repository(name)
		made, err := madeForProblem(ctx, provider, repo, problem)
		switch {
		case errors.Is(err, ports.ErrRepositoryNotFound):
			if free == "" {
				free = name
			}
		case err != nil:
			return ports.Repository{}, err
		case made:
			return repo, nil
		}
	}
	if free == "" {
		slices.Sort(names)
		return ports.Repository{}, errNeedsInput{fmt.Sprintf("Repositories %s and %s exist and weren't made for this "+
			"Problem, so nothing touches them: rename or remove one of them on the Git host, or make the Problem "+
			"under another name", names[0], names[1])}
	}
	repo, err := provider.EnsureRepository(ctx, free,
		model.ProblemRepositoryDescription(problem.Namespace, problem.Name))
	if err != nil {
		return ports.Repository{}, err
	}
	// Somebody may have made one of the name since the look above.
	if made, err := madeForProblem(ctx, provider, repo, problem); err != nil || !made {
		return ports.Repository{}, errors.Join(err, fmt.Errorf("repository %s was not made for the Problem", repo.WebURL))
	}
	return repo, nil
}

// madeForProblem reports whether the operator made repo for the Problem: the
// description it was made with says so. A person may have written another one
// since; then the repository the Problem has worked in is its own while the
// first commit of main is the operator's.
func madeForProblem(ctx context.Context, provider ports.GitHost, repo ports.Repository,
	problem *factoryv1beta1.Problem) (bool, error) {
	description, err := provider.RepositoryDescription(ctx, repo)
	if err != nil {
		return false, err
	}
	description = strings.TrimSpace(description)
	if description == model.ProblemRepositoryDescription(problem.Namespace, problem.Name) {
		return true, nil
	}
	if model.DescribesProblemRepository(description) || problem.Status.RepositoryURL != repo.WebURL {
		return false, nil
	}
	commits, err := provider.History(ctx, repo, math.MaxInt32)
	if err != nil {
		return false, err
	}
	return len(commits) > 0 && strings.TrimSpace(commits[len(commits)-1].Message) ==
		strings.TrimSpace(problemWorkspaceMessage), nil
}

// leaveRepository takes the Problem out of the repository its status names,
// when that is another than repo on the same Git host: its bot's access goes,
// and its Units' slices, which name the old one, until the next round writes
// them again.
func (r *ProblemReconciler) leaveRepository(ctx, gitCtx context.Context, provider interface {
	ports.GitHost
	ports.AgentAccess
}, problem *factoryv1beta1.Problem, repo ports.Repository) error {
	old := provider.Repository(problemRepository(problem))
	if problem.Status.RepositoryURL != "" && problem.Status.RepositoryURL != repo.WebURL {
		if err := r.leaveOutside(ctx, gitCtx, provider, problem, old); err != nil {
			return err
		}
	}
	if problem.Status.RepositoryURL == "" || old.WebURL != problem.Status.RepositoryURL || old.WebURL == repo.WebURL {
		return nil
	}
	// Only the Problem's own account, as deleteBot has it.
	user, err := findAgentAccount(gitCtx, provider, old, problem.Namespace, model.ProblemRepository(problem.Name))
	if err == nil && user != "" {
		err = provider.RemoveAgentAccess(gitCtx, old, user)
	}
	if _, refused := errors.AsType[*ports.AgentAccessUnavailable](err); err != nil && !refused {
		return fmt.Errorf("taking the bot's access to %s away: %w", old.WebURL, err)
	}
	var units factoryv1beta1.UnitList
	if err := r.List(ctx, &units, client.InNamespace(problem.Namespace)); err != nil {
		return err
	}
	for i := range units.Items {
		unit := &units.Items[i]
		if unit.Spec.ProblemRef.Name != problem.Name || unit.Status.Context == nil ||
			unit.Status.Context.Repository != old.Name {
			continue
		}
		orig := unit.DeepCopy()
		unit.Status.Context = nil
		if err := r.Status().Patch(ctx, unit, client.MergeFrom(orig)); err != nil {
			return err
		}
	}
	problem.Status.ContextCommit = "" // a commit of the old one
	logf.FromContext(ctx).Info("The Problem has a repository of its own now", "old", old.WebURL, "url", repo.WebURL)
	return nil
}
