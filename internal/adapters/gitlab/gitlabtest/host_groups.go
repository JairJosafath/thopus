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
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// What make test-gitlab asks of a group beyond what the adapter does
// (#369), as docs.gitlab.com/api/groups documents it: it makes a subgroup
// for each subtest and removes it.
//
//	POST   /groups                  a subgroup of parent_id
//	GET    /groups/:id              one, by its ID or its full path
//	DELETE /groups/:id              marks it for deletion, which renames it; with permanently_remove and its
//	                                full_path as it is now, a second one removes it
//	GET    /groups/:id/subgroups    those of it, with marked_for_deletion_on
//	GET    /projects/:id/ci/lint    whether the pipeline's configuration is valid, and what it includes

// scheduled is what GitLab puts into the path of a group it will delete.
const scheduled = "-deletion_scheduled-"

// groupPath is the path of the group id names, its ID or its full path.
func (h *Host) groupPath(id string) string {
	if _, ok := h.groups[id]; ok {
		return id
	}
	for path, n := range h.groups {
		if strconv.FormatInt(n, 10) == id {
			return path
		}
	}
	return ""
}

func (h *Host) groupJSON(path string) map[string]any {
	var marked any
	if strings.Contains(path, scheduled) {
		marked = "2026-01-01"
	}
	return map[string]any{"id": h.groups[path], keyGroupPath: path, keyPath: path[strings.LastIndex(path, "/")+1:],
		"marked_for_deletion_on": marked}
}

// moveGroup renames group from to to, or removes it when to is "".
func (h *Host) moveGroup(from, to string) {
	if to != "" {
		h.groups[to] = h.groups[from]
	}
	delete(h.groups, from)
	for full, p := range h.projects {
		if p.namespace != from {
			continue
		}
		delete(h.projects, full)
		if to != "" {
			p.namespace = to
			h.projects[to+"/"+p.name] = p
		}
	}
}

func (h *Host) groupsAPI(w http.ResponseWriter, r *http.Request, rest []string) {
	if r.Method == http.MethodPost && len(rest) == 0 {
		var body struct {
			Path     string `json:"path"`
			ParentID int64  `json:"parent_id"`
		}
		if !decodeBody(r, &body) || !projectName.MatchString(body.Path) {
			reply(w, http.StatusBadRequest, msg("path is missing"))
			return
		}
		parent := h.namespaceOf(body.ParentID)
		if parent == "" {
			reply(w, http.StatusForbidden, msg("403 Forbidden"))
			return
		}
		path := parent + "/" + body.Path
		if _, ok := h.groups[path]; ok {
			reply(w, http.StatusBadRequest, msg("Failed to save group {:path=>[\"has already been taken\"]}"))
			return
		}
		h.nextID++
		h.groups[path] = h.nextID
		reply(w, http.StatusCreated, h.groupJSON(path))
		return
	}
	if len(rest) == 0 {
		h.notServed(w, r)
		return
	}
	path := h.groupPath(rest[0])
	switch {
	case path == "":
		reply(w, http.StatusNotFound, msg("404 Group Not Found"))
	case r.Method == http.MethodGet && len(rest) == 1:
		reply(w, http.StatusOK, h.groupJSON(path))
	case r.Method == http.MethodGet && len(rest) == 2 && rest[1] == "subgroups":
		out := []map[string]any{}
		for sub := range h.groups {
			if strings.HasPrefix(sub, path+"/") {
				out = append(out, h.groupJSON(sub))
			}
		}
		page(w, r, out)
	case r.Method == http.MethodDelete && len(rest) == 1:
		q := r.URL.Query()
		switch {
		case !strings.Contains(path, scheduled):
			h.moveGroup(path, fmt.Sprintf("%s%s%d", path, scheduled, h.groups[path]))
		case q.Get("permanently_remove") == valueTrue && q.Get(keyGroupPath) == path:
			h.moveGroup(path, "")
		default:
			reply(w, http.StatusBadRequest, msg("Group has already been marked for deletion"))
			return
		}
		reply(w, http.StatusAccepted, msg("202 Accepted"))
	default:
		h.notServed(w, r)
	}
}

// Push is a branch, a tag or a merge request whose head a call moved, which
// GitLab starts a pipeline for.
type Push struct {
	// Project is the project's full path.
	Project string
	// Branch or Tag is what moved.
	Branch, Tag string
	SHA         string
}

// TakePushes returns what was pushed since the last TakePushes, oldest
// first, to projects that are still there: the fake starts no pipeline of
// its own, so a test that plays GitLab CI reads here what for
// (StartPipeline, SetStatus, AddRelease).
func (h *Host) TakePushes() []Push {
	h.mu.Lock()
	defer h.mu.Unlock()
	taken := slices.DeleteFunc(h.pushes, func(p Push) bool { return h.projects[p.Project] == nil })
	h.pushes = nil
	return taken
}

// lint answers whether the project's pipeline configuration is there, with
// what it includes: the fake reads no YAML, so each file under
// .gitlab/workflows/ is one.
func (h *Host) lint(w http.ResponseWriter, p *hostProject) {
	out, err := h.gitIn(p, "ls-tree", "-r", "--name-only", "refs/heads/main")
	files := strings.Split(out, "\n")
	valid := err == nil && slices.Contains(files, ".gitlab-ci.yml")
	includes := []map[string]string{}
	for _, f := range files {
		if strings.HasPrefix(f, ".gitlab/workflows/") {
			includes = append(includes, map[string]string{keyType: "local", "location": f})
		}
	}
	reply(w, http.StatusOK, map[string]any{"valid": valid, "errors": []string{}, "includes": includes})
}

// LinkAsset adds a file named asset holding content to the release of tag,
// as a release job adds each after the first.
func (h *Host) LinkAsset(full, tag, asset, content string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.projects[full]
	for _, rel := range p.releases {
		if rel.tag == tag {
			key := strconv.FormatInt(h.nextID, 10)
			h.nextID++
			p.packages["release/"+key+"/"+asset] = []byte(content)
			rel.links = append(rel.links, hostLink{ID: h.nextID, Name: asset, URL: h.packageURL(p, "release", key, asset)})
			return nil
		}
	}
	return fmt.Errorf("%s has no release %s", full, tag)
}
