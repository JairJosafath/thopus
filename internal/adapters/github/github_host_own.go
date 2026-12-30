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

package github

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ports"
)

// ownAccount is a GitHub as the account of its credential sees it.
type ownAccount struct {
	c   Client
	cfg ports.Config
}

// Account returns the GitHub at cfg.URL as the account of cfg.Credentials sees
// it; cfg.Owner is not used.
func (c Client) Account(cfg ports.Config) (ports.OwnAccount, error) {
	if cfg.Credentials.Token == "" {
		return nil, errors.New("github: token is required")
	}
	if _, err := githubURL(cfg.URL, GitHubWebURL); err != nil {
		return nil, err
	}
	return ownAccount{c, cfg}, nil
}

// of is the host of owner's repositories.
func (a ownAccount) of(owner string) (*host, error) {
	cfg := a.cfg
	cfg.Owner = owner
	h, err := a.c.Host(cfg)
	if err != nil {
		return nil, err
	}
	return h.(*host), nil
}

// ownPageSize is how many repositories a page holds, GitHub's most, and
// maxOwnPages bounds the pages read.
const (
	ownPageSize = 100
	maxOwnPages = 100
)

// WritableRepositories lists /user/repos: what the account owns, collaborates
// on or has through an organization. A fine-grained token lists only what it
// was made for.
func (a ownAccount) WritableRepositories(ctx context.Context) ([]ports.Repository, error) {
	// The listing is of no owner: any does to reach the API.
	reader, err := a.of("-")
	if err != nil {
		return nil, err
	}
	const doing = "listing the account's repositories"
	hosts := map[string]*host{}
	var out []ports.Repository
	for page := 1; page <= maxOwnPages; page++ {
		status, data, err := reader.do(ctx, http.MethodGet,
			fmt.Sprintf("/user/repos?per_page=%d&page=%d&sort=full_name", ownPageSize, page), nil)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, failed(doing, status, data)
		}
		var repos []struct {
			Name  string `json:"name"`
			Owner struct {
				Login string `json:"login"`
			} `json:"owner"`
			Archived    bool `json:"archived"`
			Permissions struct {
				Push bool `json:"push"`
			} `json:"permissions"`
		}
		if err := json.Unmarshal(data, &repos); err != nil {
			return nil, fmt.Errorf("github: %s: %w", doing, err)
		}
		if len(repos) == 0 {
			slices.SortFunc(out, func(a, b ports.Repository) int {
				return cmp.Or(strings.Compare(a.Owner, b.Owner), strings.Compare(a.Name, b.Name))
			})
			return slices.CompactFunc(out, func(a, b ports.Repository) bool {
				return a.Owner == b.Owner && a.Name == b.Name
			}), nil
		}
		for _, r := range repos {
			if r.Archived || !r.Permissions.Push {
				continue
			}
			h := hosts[r.Owner.Login]
			if h == nil {
				if h, err = a.of(r.Owner.Login); err != nil {
					return nil, err
				}
				hosts[r.Owner.Login] = h
			}
			out = append(out, h.Repository(r.Name))
		}
	}
	return nil, fmt.Errorf("github: the account has more than %d repositories", maxOwnPages*ownPageSize)
}
