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

package gitlab

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ports"
)

// ownAccount is a GitLab as the account of its credential sees it.
type ownAccount struct{ h *host }

// Account returns the GitLab at cfg.URL as the account of cfg.Credentials sees
// it; cfg.Owner is not used.
func (c Client) Account(cfg ports.Config) (ports.OwnAccount, error) {
	if cfg.Credentials.Token == "" {
		return nil, errors.New("gitlab: token is required")
	}
	// Host wants an owner; each project listed brings its own.
	cfg.Owner = "-"
	h, err := c.Host(cfg)
	if err != nil {
		return nil, err
	}
	return ownAccount{h.(*host)}, nil
}

// ownProjects asks for the account's projects that aren't archived, from
// access level 30 on: a developer's, GitLab's lowest role that pushes.
const ownProjects = "membership=true&min_access_level=30&archived=false&simple=true&order_by=id&sort=asc"

// WritableRepositories lists the projects the account is a member of, itself or
// through a group, as a developer or more. An administrator writes others
// too, which GitLab lists apart.
func (a ownAccount) WritableRepositories(ctx context.Context) ([]ports.Repository, error) {
	const doing = "listing the account's projects"
	query, err := url.ParseQuery(ownProjects)
	if err != nil {
		return nil, err
	}
	items, err := a.h.list(ctx, doing, "/projects", query)
	if err != nil {
		return nil, err
	}
	projects, err := decode[struct {
		Path string `json:"path_with_namespace"`
	}](items, doing)
	if err != nil {
		return nil, err
	}
	out := make([]ports.Repository, 0, len(projects))
	for _, p := range projects {
		slash := strings.LastIndex(p.Path, "/")
		if slash < 1 {
			return nil, fmt.Errorf("gitlab: %s: a project without a namespace", doing)
		}
		of := *a.h
		of.owner = p.Path[:slash]
		out = append(out, of.Repository(p.Path[slash+1:]))
	}
	slices.SortFunc(out, func(a, b ports.Repository) int {
		return cmp.Or(strings.Compare(a.Owner, b.Owner), strings.Compare(a.Name, b.Name))
	})
	return slices.CompactFunc(out, func(a, b ports.Repository) bool { return a.Owner == b.Owner && a.Name == b.Name }), nil
}
