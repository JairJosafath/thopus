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
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
)

// The fake's side of a release run (#375): what the release and image
// workflows of templates/ call with the job's token. A release's upload_url
// is an address of its own, as on GitHub: uploads.github.com, or
// /api/uploads on an Enterprise Server, which the fake is.
//
//	POST   /repos/{o}/{r}/releases                                  make a tag's release; 422 for a tag that has one
//	POST   /api/uploads/repos/{o}/{r}/releases/{id}/assets?name=    attach a file: 201; 422 for a name that is there
//	DELETE /repos/{o}/{r}/releases/assets/{id}                      take a file away, 204
//
// https://docs.github.com/en/rest/releases/releases#create-a-release and
// /rest/releases/assets. And at containers.<host>, the token endpoint
// GitHub's container registry has:
//
//	GET    /token?scope=&service=                                   a bearer token for the Basic credential; 403 for
//	                                                                one the registry doesn't take

var (
	uploadPath  = regexp.MustCompile(`^/releases/(\d+)/assets$`)
	uploadsRoot = regexp.MustCompile(`^/api/uploads/repos/`)
)

// alreadyExists is GitHub's refusal of a release or a file that is there.
type alreadyExists struct {
	Message string            `json:"message"`
	Errors  []validationError `json:"errors"`
}

type validationError struct {
	Resource string `json:"resource"`
	Code     string `json:"code"`
	Field    string `json:"field"`
}

func exists(resource, field string) alreadyExists {
	return alreadyExists{"Validation Failed", []validationError{{resource, "already_exists", field}}}
}

// releaseWrites serves the calls of this file on a repository, and says
// whether r was one.
func (s *Server) releaseWrites(w http.ResponseWriter, r *http.Request, kept *repo, rest string) bool {
	upload := uploadsRoot.MatchString(r.URL.Path)
	switch {
	case upload && r.Method == http.MethodPost && uploadPath.MatchString(rest):
		s.uploadAsset(w, r, kept, uploadPath.FindStringSubmatch(rest)[1])
	case upload:
		s.notServed(w, r)
	case r.Method == http.MethodPost && rest == releasesRest:
		s.createRelease(w, r, kept)
	case r.Method == http.MethodDelete && assetPath.MatchString(rest):
		s.deleteAsset(w, kept, assetPath.FindStringSubmatch(rest)[1])
	default:
		return false
	}
	return true
}

func (s *Server) createRelease(w http.ResponseWriter, r *http.Request, kept *repo) {
	var asked struct {
		TagName string `json:"tag_name"`
		Target  string `json:"target_commitish"`
		Name    string `json:"name"`
		Body    string `json:"body"`
		Draft   bool   `json:"draft"`
	}
	if json.NewDecoder(r.Body).Decode(&asked) != nil || !validRef(asked.TagName) {
		reply(w, http.StatusUnprocessableEntity, message("Validation Failed"))
		return
	}
	if slices.ContainsFunc(kept.releases, func(rel *release) bool { return rel.tag == asked.TagName && !rel.draft }) {
		reply(w, http.StatusUnprocessableEntity, exists("Release", "tag_name"))
		return
	}
	if !asked.Draft {
		// A published release makes the tag it names when there is none.
		if _, _, ok := s.commit(kept.owner, kept.name, "refs/tags/"+asked.TagName); !ok {
			sha, found := s.resolve(kept, cmp.Or(asked.Target, "main"))
			if !found {
				reply(w, http.StatusUnprocessableEntity, message("Repository is empty."))
				return
			}
			if _, err := s.gitIn(kept.owner, kept.name, "update-ref", "refs/tags/"+asked.TagName, sha); err != nil {
				reply(w, http.StatusUnprocessableEntity, message("Validation Failed"))
				return
			}
		}
	}
	s.nextID++
	rel := &release{id: s.nextID, tag: asked.TagName, name: asked.Name, body: asked.Body, draft: asked.Draft}
	kept.releases = append(kept.releases, rel)
	made := s.releaseJSON(kept, rel)
	if !asked.Draft {
		s.emit(kept, s.acting, eventRelease, func() eventBody { return eventBody{Action: "published", Release: &made} })
	}
	reply(w, http.StatusCreated, made)
}

func (s *Server) uploadAsset(w http.ResponseWriter, r *http.Request, kept *repo, id string) {
	n, _ := strconv.ParseInt(id, 10, 64)
	i := slices.IndexFunc(kept.releases, func(rel *release) bool { return rel.id == n })
	name := r.URL.Query().Get("name")
	if i < 0 || name == "" {
		reply(w, http.StatusNotFound, message("Not Found"))
		return
	}
	rel := kept.releases[i]
	if slices.ContainsFunc(rel.assets, func(a *asset) bool { return a.name == name }) {
		reply(w, http.StatusUnprocessableEntity, exists("ReleaseAsset", "name"))
		return
	}
	content, err := io.ReadAll(r.Body)
	if err != nil {
		reply(w, http.StatusBadRequest, message("Bad Request"))
		return
	}
	s.nextID++
	made := &asset{id: s.nextID, name: name, content: content}
	rel.assets = append(rel.assets, made)
	reply(w, http.StatusCreated, made.json())
}

func (s *Server) deleteAsset(w http.ResponseWriter, kept *repo, id string) {
	n, _ := strconv.ParseInt(id, 10, 64)
	for _, rel := range kept.releases {
		if i := slices.IndexFunc(rel.assets, func(a *asset) bool { return a.id == n }); i >= 0 {
			rel.assets = slices.Delete(rel.assets, i, i+1)
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	reply(w, http.StatusNotFound, message("Not Found"))
}

// SetImages makes images the container registry, in place of the fake's own
// in memory: a registry a test runs, which the fake asks for a person's
// token before it hands a request on. Call it before the first request.
func (s *Server) SetImages(images http.Handler) { s.images = images }

// SetAddress is the address the instance has for its callers, in place of
// URL, as behind a proxy that ends TLS. Call it before the first request.
func (s *Server) SetAddress(address string) { s.address = address }
