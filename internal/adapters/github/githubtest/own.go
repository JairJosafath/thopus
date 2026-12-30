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

package githubtest

import (
	"net/http"
	"slices"
	"strings"
)

// The repositories of the token's own account:
//
//	GET /user/repos    those it owns, collaborates on or has through an organization, with its permissions
//	                   and whether they are archived; page, per_page
//
// As on GitHub, an invitation not accepted is not there. AddUser's accounts
// have every repository.

const ownReposPath = "/api/v3/user/repos"

// SetArchived archives owner/name, as its administrator does.
func (s *Server) SetArchived(owner, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.archived == nil {
		s.archived = map[string]bool{}
	}
	s.archived[owner+"/"+name] = true
}

// SetToken gives login, an account AddAccount made, a token of its own, and
// nothing more to write.
func (s *Server) SetToken(login, token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ownTokens == nil {
		s.ownTokens = map[string]bool{}
	}
	s.tokens[token], s.ownTokens[login] = login, true
}

func (s *Server) listOwnRepos(w http.ResponseWriter, r *http.Request) {
	type account struct {
		Login string `json:"login"`
	}
	type permissions struct {
		Admin bool `json:"admin"`
		Push  bool `json:"push"`
		Pull  bool `json:"pull"`
	}
	type listed struct {
		Name        string      `json:"name"`
		FullName    string      `json:"full_name"`
		Owner       account     `json:"owner"`
		Archived    bool        `json:"archived"`
		Permissions permissions `json:"permissions"`
	}
	repos := []listed{}
	for _, kept := range s.repos {
		role := s.role(kept, s.acting)
		if role == roleNone {
			continue
		}
		full := kept.owner + "/" + kept.name
		base := baseRole(role)
		repos = append(repos, listed{kept.name, full, account{kept.owner}, s.archived[full],
			permissions{base == roleAdmin, base == roleAdmin || base == levelWrite, true}})
	}
	slices.SortFunc(repos, func(a, b listed) int { return strings.Compare(a.FullName, b.FullName) })
	reply(w, http.StatusOK, page(r.URL.Query(), repos))
}
