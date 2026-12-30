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
	"slices"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// The credential that reads a project's repositories (#418): on a host
// whose agent token reaches one repository, such as a GitHub App's
// installation token, a run and a CI job read the project's other
// repositories, a Go module or a related Unit's, with a second token
// that reads them all and writes none (ports.ReadAccess).

// readSecretKeyRepositories is the key of a read credential's Secret that
// names the repositories it reads, sorted and comma-separated: a Unit
// added since makes it minted again.
const readSecretKeyRepositories = "repositories"

// agentReadSecret is the name of the Secret with the credential that reads
// Unit's project's repositories for its runs.
func agentReadSecret(unit string) string {
	return unit + "-agent-read"
}

// projectRepositories are the repositories the namespace's Units on
// GitProvider provider have their code in, sorted, each once: the place a
// Unit was scaffolded in, which Units may share and which need not have the
// name of one (#685). A name that is no repository would cost the project
// its read credential: GitHub refuses a token that names one. A Unit
// counts once it was made there (madeIn).
func projectRepositories(ctx context.Context, c client.Reader, ns, provider string) ([]string, error) {
	var units factoryv1beta1.UnitList
	if err := c.List(ctx, &units, client.InNamespace(ns)); err != nil {
		return nil, err
	}
	var names []string
	for i := range units.Items {
		unit := &units.Items[i]
		if unit.Spec.GitProviderRef.Name != provider {
			continue
		}
		if name := madeIn(unit); name != "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// ensureReadGit returns the Secret with the credential that reads the
// repositories of the Unit's project on its GitProvider, its own among
// them and the one its status.context names, made the first time, again when a repository was added, and again
// near its end (model.TokenExpiring), as the agent's own is. A provider that
// is no ports.ReadAccess, or a project without a repository yet, has none:
// "".
func (r *TaskReconciler) ensureReadGit(ctx context.Context, unit *factoryv1beta1.Unit,
	provider ports.GitHost) (string, error) {
	reader, ok := readAccess(provider)
	if !ok {
		return "", nil
	}
	names, err := projectRepositories(ctx, r.Client, unit.Namespace, unit.Spec.GitProviderRef.Name)
	if err != nil {
		return "", err
	}
	// The repository of the Unit's slice of its Problem's context, which its
	// agents read as they read a related Unit's (#501).
	if c := unit.Status.Context; c != nil && !slices.Contains(names, c.Repository) {
		names = append(names, c.Repository)
		slices.Sort(names)
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	// The repository a reshape's code comes from, which a move may have
	// left with no Unit (docs/plans/done/reshape.md).
	if s := unit.Spec.Reshape; s != nil && !slices.Contains(names, s.From.Repository) {
		left, err := leftByUnit(gitCtx, provider, unit.Namespace, s.From)
		if err != nil {
			return "", err
		}
		if left {
			names = append(names, s.From.Repository)
			slices.Sort(names)
		}
	}
	if len(names) == 0 {
		return "", nil
	}
	repos := make([]ports.Repository, 0, len(names))
	for _, name := range names {
		repos = append(repos, provider.Repository(name))
	}
	return ensureAgentSecret(ctx, r.Client, r.APIReader, unit, agentReadSecret(unit.Name),
		map[string]string{factoryv1beta1.LabelProject: unit.Namespace, factoryv1beta1.LabelUnit: unit.Name},
		map[string]string{readSecretKeyRepositories: strings.Join(names, ",")}, r.now(), false,
		func() (ports.Credentials, error) {
			return reader.EnsureReadAccess(gitCtx, repos, model.AgentUsername(unit.Namespace, unit.Name))
		})
}

// leftByUnit says a Unit of project ns was made at from, where no Unit is any
// more: main still has its .thopus.yaml there, which names the project and
// the Unit, as an adoption asks (docs/design.md, "Adopting a repository").
func leftByUnit(ctx context.Context, provider ports.GitHost, ns string,
	from factoryv1beta1.UnitReshapeSource) (bool, error) {
	at := scaffold.UnitIdentityPath(from.Path)
	files, _, err := provider.ReadFiles(ctx, provider.Repository(from.Repository), ports.DefaultBranch, []string{at})
	if errors.Is(err, ports.ErrBranchNotFound) || errors.Is(err, ports.ErrRepositoryNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading %s of repository %s: %w", at, from.Repository, err)
	}
	f, ok := files[at]
	if !ok {
		return false, nil
	}
	id, err := scaffold.ParseIdentity(f.Data)
	return err == nil && id.Project == ns && id.Unit == from.Unit, nil
}
