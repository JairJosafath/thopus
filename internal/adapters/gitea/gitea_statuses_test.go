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
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/JairJosafath/thopus/internal/ports"
)

// statusHost answers the status and commit calls of repository apps/orders and
// records the POSTs to statuses.
func statusHost(t *testing.T) (ports.GitHost, *[]map[string]string) {
	t.Helper()
	var posts []map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/repos/apps/orders/commits/abc/status":
			_, _ = io.WriteString(w, `{"state":"success","sha":"abc","total_count":1,"statuses":[{"status":"success",
"context":"check / check (pull_request)","target_url":"http://gitea/runs/1","description":"Successful"}]}`)
		case "GET /api/v1/repos/apps/orders/git/commits/def":
			// Gitea 1.27 names the commit itself as its tree (#477).
			_, _ = io.WriteString(w, `{"sha":"def","commit":{"tree":{"sha":"def"}}}`)
		case "GET /api/v1/repos/apps/orders/git/trees/def":
			// Gitea 1.27 names the commit as the tree's sha; its entries are
			// git ls-tree's of a commit whose tree is 6fb61c4 (#477).
			_, _ = io.WriteString(w, `{"sha":"def","truncated":false,"page":1,"total_count":5,"tree":[`+
				`{"path":"README.md","mode":"100644","type":"blob","sha":"ce013625030ba8dba906f756967f9e9ca394464a"},`+
				`{"path":"docs-b","mode":"100644","type":"blob","sha":"587be6b4c3f93f93c489c0111bba5596147a26cb"},`+
				`{"path":"docs","mode":"040000","type":"tree","sha":"1916a083dfa163cf6c9c0a417959bb15bfd9f0f3"},`+
				`{"path":"link","mode":"120000","type":"blob","sha":"42061c01a1c70097d1e4579f29a5adf40abdec95"},`+
				`{"path":"run.sh","mode":"100755","type":"blob","sha":"1a2485251c33a70432394c93fb89330ef214bfc9"}]}`)
		case "GET /api/v1/repos/apps/orders/git/trees/paged":
			// The same tree in pages of two, in no order.
			pages := map[string]string{
				"1": `{"path":"run.sh","mode":"100755","type":"blob","sha":"1a2485251c33a70432394c93fb89330ef214bfc9"},` +
					`{"path":"docs","mode":"040000","type":"tree","sha":"1916a083dfa163cf6c9c0a417959bb15bfd9f0f3"}`,
				"2": `{"path":"link","mode":"120000","type":"blob","sha":"42061c01a1c70097d1e4579f29a5adf40abdec95"},` +
					`{"path":"README.md","mode":"100644","type":"blob","sha":"ce013625030ba8dba906f756967f9e9ca394464a"}`,
				"3": `{"path":"docs-b","mode":"100644","type":"blob","sha":"587be6b4c3f93f93c489c0111bba5596147a26cb"}`,
			}
			_, _ = io.WriteString(w, `{"sha":"paged","truncated":true,"total_count":5,"tree":[`+
				pages[r.URL.Query().Get("page")]+`]}`)
		case "GET /api/v1/repos/apps/orders/git/trees/empty":
			_, _ = io.WriteString(w, `{"sha":"empty","truncated":false,"total_count":0,"tree":[]}`)
		case "GET /api/v1/repos/apps/orders/git/trees/bad":
			_, _ = io.WriteString(w, `{"sha":"bad","total_count":1,"tree":[{"path":"a","mode":"100644","type":"blob","sha":"bad"}]}`)
		case "POST /api/v1/repos/apps/orders/statuses/def":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			posts = append(posts, body)
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	p, err := Client{}.Provider(ports.Config{URL: srv.URL, Owner: "apps",
		Credentials: ports.Credentials{Username: "c4admin", Token: rand.Text()}})
	if err != nil {
		t.Fatal(err)
	}
	return p, &posts
}

// #2060: a merge commit carries the head's checks.
func TestCommitStatusesAndTree(t *testing.T) {
	t.Parallel()
	p, posts := statusHost(t)
	repo := p.Repository("orders")
	ctx := context.Background()

	got, err := p.CommitStatuses(ctx, repo, "abc")
	want := []ports.CommitStatus{{Context: "check / check (pull_request)", State: "success",
		TargetURL: "http://gitea/runs/1", Description: "Successful"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("CommitStatuses() = %v, %v, want %v", got, err, want)
	}
	// #477: the tree's id is Git's, not the commit's, which Gitea names as
	// its tree; a squash merge and its head then read as the same tree.
	for sha, want := range map[string]string{
		"def":   "6fb61c47c2f42fdcbd8ccd9cef00dd078d1ad3e0",
		"paged": "6fb61c47c2f42fdcbd8ccd9cef00dd078d1ad3e0",
		"empty": "4b825dc642cb6eb9a060e54bf8d69288fbee4904",
	} {
		if tree, err := p.CommitTree(ctx, repo, sha); err != nil || tree != want {
			t.Errorf("CommitTree(%s) = %q, %v; want %s", sha, tree, err, want)
		}
	}
	for _, sha := range []string{"missing", "bad"} {
		if tree, err := p.CommitTree(ctx, repo, sha); err == nil {
			t.Errorf("CommitTree(%s) = %q, want an error", sha, tree)
		}
	}
	if err := p.SetCommitStatus(ctx, repo, "def", want[0]); err != nil {
		t.Fatalf("SetCommitStatus() error = %v", err)
	}
	if len(*posts) != 1 || (*posts)[0]["context"] != "check / check (pull_request)" || (*posts)[0]["state"] != "success" ||
		(*posts)[0]["target_url"] != "http://gitea/runs/1" || (*posts)[0]["description"] != "Successful" {
		t.Errorf("posted = %v", *posts)
	}
	if err := p.SetCommitStatus(ctx, repo, "nope", want[0]); err == nil {
		t.Error("SetCommitStatus() on an unknown commit succeeded")
	}
}
