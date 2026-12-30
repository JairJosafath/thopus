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

package gitea

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ports"
)

// ownAccount is a Gitea as the account of its credential sees it.
type ownAccount struct{ g *gitea }

var (
	_ ports.OwnAccount   = ownAccount{}
	_ ports.CodeExchange = ownAccount{}
)

// Account returns the Gitea at cfg.URL as the account of cfg.Credentials sees
// it; cfg.Owner is not used.
func (c Client) Account(cfg ports.Config) (ports.OwnAccount, error) {
	if cfg.Credentials.Token == "" {
		return nil, errors.New("gitea: token is required")
	}
	return c.account(cfg)
}

// CodeExchange returns the Gitea at cfg.URL for somebody who has a code and no
// token yet; cfg's Owner and Credentials are not used.
func (c Client) CodeExchange(cfg ports.Config) (ports.CodeExchange, error) {
	cfg.Credentials = ports.Credentials{}
	return c.account(cfg)
}

func (c Client) account(cfg ports.Config) (ownAccount, error) {
	// newGitea wants an owner; each repository listed brings its own.
	cfg.Owner = "-"
	g, err := newGitea(cfg, c.httpClient())
	return ownAccount{g}, err
}

// maxOwnPages bounds the pages of a listing of the account's own.
const maxOwnPages = 200

// WritableRepositories lists /user/repos: what the account owns, collaborates
// on or has through a team. A public repository it was never given isn't there.
// A server may cap a page below what was asked, so only an empty page is the end.
func (a ownAccount) WritableRepositories(ctx context.Context) ([]ports.Repository, error) {
	type found struct {
		Name  string `json:"name"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
		Archived    bool `json:"archived"`
		Permissions struct {
			Push bool `json:"push"`
		} `json:"permissions"`
	}
	var out []ports.Repository
	for page := 1; page <= maxOwnPages; page++ {
		status, data, err := a.g.do(ctx, http.MethodGet, fmt.Sprintf("/api/v1/user/repos?limit=50&page=%d", page), nil)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("gitea: listing the account's repositories failed (HTTP %d): %s", status,
				apiMessage(data))
		}
		var repos []found
		if err := json.Unmarshal(data, &repos); err != nil {
			return nil, fmt.Errorf("gitea: listing the account's repositories: %w", err)
		}
		if len(repos) == 0 {
			return sortedRepositories(out), nil
		}
		for _, r := range repos {
			if r.Archived || !r.Permissions.Push {
				continue
			}
			of := *a.g
			of.owner = r.Owner.Login
			out = append(out, of.repository(r.Name))
		}
	}
	return nil, fmt.Errorf("gitea: the account has more than %d pages of repositories", maxOwnPages)
}

// sortedRepositories is repos by owner and name, each once: a repository made
// while the pages are read moves another onto the next page.
func sortedRepositories(repos []ports.Repository) []ports.Repository {
	slices.SortFunc(repos, func(a, b ports.Repository) int {
		return cmp.Or(strings.Compare(a.Owner, b.Owner), strings.Compare(a.Name, b.Name))
	})
	return slices.CompactFunc(repos, func(a, b ports.Repository) bool { return a.Owner == b.Owner && a.Name == b.Name })
}

// ConnectWithCode makes the token with the code as the account's password,
// which Gitea takes for this call. It doesn't look at the account first: a code
// is for one call. A token of that name that is there already is refused by Gitea, and
// so here: it is somebody's.
func (a ownAccount) ConnectWithCode(ctx context.Context, account, code string) (ports.Credentials, error) {
	as := *a.g
	as.basic = &ports.Credentials{Username: account, Token: code}
	body, _ := json.Marshal(map[string]any{"name": ports.ConnectTokenName,
		"scopes": strings.Split(ports.ConnectTokenScopes, ",")})
	status, data, err := as.do(ctx, http.MethodPost, tokensPath(account), body)
	if err != nil {
		return ports.Credentials{}, err
	}
	switch status {
	case http.StatusCreated:
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusBadRequest:
		return ports.Credentials{}, fmt.Errorf("account %s: %w", account, ports.ErrCodeRefused)
	default:
		return ports.Credentials{}, fmt.Errorf("gitea: making the token of %s failed (HTTP %d): %s", account, status,
			apiMessage(data))
	}
	var token struct {
		SHA1 string `json:"sha1"`
	}
	if json.Unmarshal(data, &token) != nil || token.SHA1 == "" {
		return ports.Credentials{}, fmt.Errorf("gitea: making the token of %s: no token in the answer", account)
	}
	return ports.Credentials{Username: account, Token: token.SHA1}, nil
}

func tokensPath(account string) string { return "/api/v1/users/" + url.PathEscape(account) + "/tokens" }
