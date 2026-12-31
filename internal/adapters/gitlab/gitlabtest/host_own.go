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

package gitlabtest

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// The projects of the token's own account:
//
//	GET /projects?membership=true    those it is a member of; min_access_level, archived, page, per_page
//
// Only an explicit member is one here: the developer's role that level gives
// every other account is no membership.

// DeleteProject takes project full away, with all that is in it, as a person
// deletes it.
func (h *Host) DeleteProject(full string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.projects, full)
}

// SetArchived archives the project at full path, as its owner does.
func (h *Host) SetArchived(full string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.projects[full].archived = true
}

// projectsAPI serves the projects as a whole: the token's own, and a new one.
func (h *Host) projectsAPI(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.listOwnProjects(w, r)
	case http.MethodPost:
		h.createProject(w, r)
	default:
		h.notServed(w, r)
	}
}

func (h *Host) listOwnProjects(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("membership") != valueTrue {
		h.notServed(w, r)
		return
	}
	least, _ := strconv.Atoi(q.Get("min_access_level"))
	type listed struct {
		ID       int64  `json:"id"`
		Path     string `json:"path"`
		FullPath string `json:"path_with_namespace"`
	}
	out := []listed{}
	for full, p := range h.projects {
		level, member := p.members[h.acting]
		if !member && p.namespace != h.acting || member && level < least {
			continue
		}
		if archived := q.Get("archived"); archived != "" && archived != strconv.FormatBool(p.archived) {
			continue
		}
		out = append(out, listed{p.id, p.name, full})
	}
	slices.SortFunc(out, func(a, b listed) int { return strings.Compare(a.FullPath, b.FullPath) })
	page(w, r, out)
}
