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
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/adapters/gitlab/gitlabtest"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// answering answers a request itself, or passes it on with nil.
type answering func(*http.Request) *http.Response

func (f answering) RoundTrip(r *http.Request) (*http.Response, error) {
	if resp := f(r); resp != nil {
		return resp, nil
	}
	return http.DefaultTransport.RoundTrip(r)
}

func answerWith(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

// #369: a real GitLab answers 422, not 409, for a protected tag already
// there, the status of every rule it can't hold. ProtectTags takes it as
// done only when GitLab shows that very rule, the maintainers' alone.
func TestProtectTagsAgain369(t *testing.T) {
	t.Parallel()
	const (
		pattern = "v*"
		loose   = "others than the maintainers"
	)
	// rule is a rule for pattern that lets level create its tags, and each
	// of extra beside it.
	rule := func(level int, extra ...map[string]any) map[string]any {
		return map[string]any{keyName: pattern, "create_access_level": level, "allowed_to_create": extra}
	}
	// beside is the right rule with one more who may.
	beside := func(who string, id int) map[string]any {
		return rule(accessMaintainer, map[string]any{keyAccessLevel: accessMaintainer, who: id})
	}
	// on answers the calls of method itself.
	on := func(method string, status int, body string) answering {
		return func(r *http.Request) *http.Response {
			if r.Method != method {
				return nil
			}
			return answerWith(status, body)
		}
	}
	right := rule(accessMaintainer)
	for name, tc := range map[string]struct {
		pattern string
		there   map[string]any // the rule there before, nil for none
		answer  answering
		want    string // in the error, "" for a success
	}{
		"no rule yet":          {pattern, nil, nil, ""},
		"the same rule":        {pattern, right, nil, ""},
		"a developer's":        {pattern, rule(accessDeveloper), nil, loose},
		"nobody's":             {pattern, rule(accessNoOne), nil, loose},
		"a developer beside":   {pattern, rule(accessMaintainer, map[string]any{keyAccessLevel: accessDeveloper}), nil, loose},
		"a user beside":        {pattern, beside("user_id", 7), nil, loose},
		"a group beside":       {pattern, beside("group_id", 7), nil, loose},
		"a deploy key beside":  {pattern, beside("deploy_key_id", 7), nil, loose},
		"422 for another word": {"", right, nil, "Name can't be blank"},
		"422 and no rule": {pattern, nil,
			on(http.MethodPost, http.StatusUnprocessableEntity, `{"message":["Name has already been taken"]}`),
			"already been taken"},
		"422 and a failed read": {pattern, right,
			on(http.MethodGet, http.StatusInternalServerError, `{"message":"500"}`), "HTTP 500"},
		"422 and a rule of nobody": {pattern, right,
			on(http.MethodGet, http.StatusOK, `{"name":"v*","create_access_levels":[]}`), loose},
		"422 and another pattern's rule": {pattern, right,
			on(http.MethodGet, http.StatusOK, `{"name":"*","create_access_levels":[{"access_level":40}]}`), loose},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			h := clusterHost(t, gitlabtest.NewHost(t, hostLogin, hostToken))
			repo, err := h.EnsureRepository(ctx, "tags", "")
			if err != nil {
				t.Fatal(err)
			}
			if tc.there != nil {
				if _, err := h.call(ctx, "making the rule", http.MethodPost, projectPath(repo)+"/protected_tags", tc.there,
					nil, http.StatusCreated); err != nil {
					t.Fatal(err)
				}
			}
			if tc.answer != nil {
				h.http = &http.Client{Transport: tc.answer}
			}
			err = h.ProtectTags(ctx, repo, tc.pattern)
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("ProtectTags() = %v", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Errorf("ProtectTags() = %v; want an error with %q", err, tc.want)
			}
		})
	}
}

// #369: a real GitLab refuses a merge request of a branch pushed a moment
// ago, whose push it has yet to work off, though the branch is there.
// OpenPullRequest asks again; a branch that isn't there stays refused, at
// once.
func TestOpenPullRequestRightAfterThePush369(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	h := clusterHost(t, gl)
	repo, base := seededRepository(t, h, "late")
	head, err := h.PushBranch(ctx, repo, base, "b", scaffold.Tree{"b.txt": {Data: []byte("b\n")}}, nil, "B", realAuthor())
	if err != nil {
		t.Fatal(err)
	}
	gl.BranchesLate(2)
	pr, err := h.OpenPullRequest(ctx, repo, "b", ports.DefaultBranch, "B", "")
	if err != nil || pr.HeadSHA != head {
		t.Errorf("OpenPullRequest() right after the push = %+v, %v; want one of %s", pr, err, head)
	}
	began := time.Now()
	if _, err := h.OpenPullRequest(ctx, repo, "nope", ports.DefaultBranch, "N", ""); err == nil ||
		!strings.Contains(err.Error(), "source_branch does not exist") {
		t.Errorf("OpenPullRequest() of no branch = %v; want GitLab's refusal", err)
	}
	if took := time.Since(began); took >= settleWait*settleTries {
		t.Errorf("OpenPullRequest() of no branch took %s; want no wait", took)
	}
}

// #369: a real GitLab prepares a merge request after it answered, and lists
// no files of it until then. PullRequestFiles waits for them, so the rule of
// a protected branch never takes a merge request for one that changes
// nothing.
func TestFilesOfAMergeRequestInPreparation369(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	h := clusterHost(t, gl)
	repo, base := seededRepository(t, h, "slow")
	if err := h.ProtectBranch(ctx, repo, ports.DefaultBranch,
		ports.BranchRule{ProtectedPaths: []string{"docs/"}}); err != nil {
		t.Fatal(err)
	}
	head, err := h.PushBranch(ctx, repo, base, "b", scaffold.Tree{"docs/b.md": {Data: []byte("b\n")}}, nil, "B",
		realAuthor())
	if err != nil {
		t.Fatal(err)
	}
	// Open's own read is the first.
	gl.SlowMergeRequests(3)
	pr, err := h.OpenPullRequest(ctx, repo, "b", ports.DefaultBranch, "B", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.MergePullRequest(ctx, repo, pr.Number, head, "B", ""); err == nil ||
		!strings.Contains(err.Error(), "docs/b.md") {
		t.Errorf("MergePullRequest() of a protected path, in preparation = %v; want it refused for docs/b.md", err)
	}
	files, err := h.PullRequestFiles(ctx, repo, pr.Number)
	if err != nil || !slices.Equal(files, []string{"docs/b.md"}) {
		t.Errorf("PullRequestFiles() = %q, %v; want docs/b.md", files, err)
	}
}

// #369: the paths of a merge request come back whole or not at all, whatever
// GitLab says: a rule that reads them must never pass one it wasn't shown.
func TestFilesFailClosed369(t *testing.T) {
	t.Parallel()
	const (
		one  = `[{"old_path":"a","new_path":"a"}]`
		refs = `,"diff_refs":{"base_sha":"1","head_sha":"2"}`
		same = `{"diffs":[],"compare_timeout":false}`
	)
	for name, tc := range map[string]struct {
		mr, diffs, compare string
		tooMany            bool
	}{
		"in preparation":                 {mr: `{"prepared_at":null}`, diffs: `[]`},
		"in preparation, a file already": {mr: `{"prepared_at":null,"changes_count":"1"}`, diffs: one},
		"no count and no refs":           {mr: `{"prepared_at":"x"}`, diffs: `[]`, compare: same},
		"no count, an older GitLab":      {mr: `{}`, diffs: `[]`, compare: same},
		"no count, Git differs":          {mr: `{"prepared_at":"x"` + refs + `}`, diffs: `[]`, compare: `{"diffs":` + one + `}`},
		"no count, the comparison timed out": {mr: `{"prepared_at":"x"` + refs + `}`, diffs: `[]`,
			compare: `{"diffs":[],"compare_timeout":true}`},
		"no count, no comparison":     {mr: `{"prepared_at":"x"` + refs + `}`, diffs: `[]`, compare: `{}`},
		"no count, a file":            {mr: `{"prepared_at":"x"` + refs + `}`, diffs: one, compare: same},
		"a page missing":              {mr: `{"prepared_at":"x","changes_count":"2"}`, diffs: one},
		"counted, none listed":        {mr: `{"prepared_at":"x","changes_count":"1"` + refs + `}`, diffs: `[]`, compare: same},
		"a file with no path":         {mr: `{"prepared_at":"x","changes_count":"1"}`, diffs: `[{"new_path":"a"}]`},
		"more than GitLab lists":      {mr: `{"prepared_at":"x","changes_count":"1000+"}`, diffs: one, tooMany: true},
		"more, as many as are listed": {mr: `{"prepared_at":"x","changes_count":"1+"}`, diffs: one, tooMany: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := clusterHost(t, gitlabtest.NewHost(t, hostLogin, hostToken))
			h.http = &http.Client{Transport: answering(func(r *http.Request) *http.Response {
				switch {
				case strings.HasSuffix(r.URL.Path, "/diffs"):
					return answerWith(http.StatusOK, tc.diffs)
				case strings.HasSuffix(r.URL.Path, "/compare"):
					return answerWith(http.StatusOK, tc.compare)
				}
				return answerWith(http.StatusOK, tc.mr)
			})}
			ctx, cancel := context.WithTimeout(context.Background(), settleWait/2)
			defer cancel()
			files, err := h.PullRequestFiles(ctx, ports.Repository{Owner: "o", Name: "r"}, 1)
			if err == nil || files != nil || errors.Is(err, ports.ErrTooManyFiles) != tc.tooMany {
				t.Errorf("PullRequestFiles() = %q, %v; want no files and an error, ErrTooManyFiles: %t", files, err, tc.tooMany)
			}
		})
	}
}

// #369: a merge request that changes nothing has no count on a real GitLab.
// Git's comparison says that its empty list is the whole one.
func TestFilesOfAMergeRequestThatChangesNothing369(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := clusterHost(t, gitlabtest.NewHost(t, hostLogin, hostToken))
	repo, base := seededRepository(t, h, "nothing")
	if err := h.CreateBranch(ctx, repo, "same", base); err != nil {
		t.Fatal(err)
	}
	pr, err := h.OpenPullRequest(ctx, repo, "same", ports.DefaultBranch, "Nothing", "")
	if err != nil {
		t.Fatal(err)
	}
	if files, err := h.PullRequestFiles(ctx, repo, pr.Number); err != nil || len(files) != 0 {
		t.Errorf("PullRequestFiles() of no change = %q, %v; want none", files, err)
	}
}

// #369: a real GitLab protects a new project's default branch by itself, in
// the background, and refuses the factory's rule when its own is there first.
// ProtectBranch replaces it: only the factory's own rule is success, and
// giving up leaves the branch with the rule in the way, never with none.
func TestProtectBranchBesideGitLabsOwn369(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	rule := ports.BranchRule{StatusContexts: []string{"check*"}}

	t.Run("replaces it", func(t *testing.T) {
		t.Parallel()
		gl := gitlabtest.NewHost(t, hostLogin, hostToken)
		h := clusterHost(t, gl)
		repo, base := seededRepository(t, h, "own")
		gl.ProtectsItself(2)
		if err := h.ProtectBranch(ctx, repo, ports.DefaultBranch, rule); err != nil {
			t.Fatalf("ProtectBranch() beside GitLab's own rule = %v", err)
		}
		// GitLab's own lets maintainers push; the factory's nobody.
		if _, err := h.PushDefaultBranch(ctx, repo, base, scaffold.Tree{"b.txt": {Data: []byte("b\n")}}, nil, "B",
			realAuthor()); err == nil {
			t.Error("a push to main went through: GitLab's own rule stands, not the factory's")
		}
	})
	for name, tc := range map[string]struct {
		status int
		body   string
		again  bool
	}{
		"409":                    {http.StatusConflict, `{"message":"Protected branch 'main' already exists"}`, true},
		"422, taken":             {http.StatusUnprocessableEntity, `{"message":["Name has already been taken"]}`, true},
		"422 for another reason": {http.StatusUnprocessableEntity, `{"message":["Name is too long"]}`, false},
		"403":                    {http.StatusForbidden, `{"message":"403 Forbidden"}`, false},
	} {
		t.Run("gives up on "+name, func(t *testing.T) {
			t.Parallel()
			gl := gitlabtest.NewHost(t, hostLogin, hostToken)
			h := clusterHost(t, gl)
			repo, _ := seededRepository(t, h, "refused")
			var calls []string
			h.http = &http.Client{Transport: answering(func(r *http.Request) *http.Response {
				if !strings.Contains(r.URL.Path, "/protected_branches") {
					return nil
				}
				calls = append(calls, r.Method)
				if r.Method == http.MethodPost {
					return answerWith(tc.status, tc.body)
				}
				return nil
			})}
			short, cancel := context.WithTimeout(ctx, settleWait*3/2)
			defer cancel()
			if err := h.ProtectBranch(short, repo, ports.DefaultBranch, rule); err == nil {
				t.Error("ProtectBranch() that GitLab refused = nil; want its refusal")
			}
			if last := calls[len(calls)-1]; last != http.MethodPost || (len(calls) > 2) != tc.again {
				t.Errorf("the calls were %q; want a POST last, and again: %t", calls, tc.again)
			}
		})
	}
	t.Run("ends with a POST when the caller gives up", func(t *testing.T) {
		t.Parallel()
		gl := gitlabtest.NewHost(t, hostLogin, hostToken)
		h := clusterHost(t, gl)
		repo, _ := seededRepository(t, h, "gone")
		gone, cancel := context.WithCancel(ctx)
		defer cancel()
		var calls []string
		h.http = &http.Client{Transport: cancelAfterDelete{answering(func(r *http.Request) *http.Response {
			if strings.Contains(r.URL.Path, "/protected_branches") {
				calls = append(calls, r.Method)
			}
			return nil
		}), cancel}}
		_ = h.ProtectBranch(gone, repo, ports.DefaultBranch, rule)
		if !slices.Equal(calls, []string{http.MethodDelete, http.MethodPost}) ||
			!slices.Equal(gl.ProtectedBranches(repo.Owner+"/"+repo.Name), []string{ports.DefaultBranch}) {
			t.Errorf("the calls were %q; want main protected again after the DELETE", calls)
		}
	})
}

// cancelAfterDelete ends the caller's context while a DELETE is under way.
type cancelAfterDelete struct {
	http.RoundTripper
	cancel context.CancelFunc
}

func (c cancelAfterDelete) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodDelete {
		c.cancel()
	}
	return c.RoundTripper.RoundTrip(r)
}

// #369: a real GitLab refuses a rebase, HTTP 409, while it works on the
// merge request. UpdatePullRequest asks again.
func TestUpdatePullRequestWhileLocked369(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	h := clusterHost(t, gl)
	repo, base := seededRepository(t, h, "locked")
	head, err := h.PushBranch(ctx, repo, base, "b", scaffold.Tree{"b.txt": {Data: []byte("b\n")}}, nil, "B", realAuthor())
	if err != nil {
		t.Fatal(err)
	}
	pr, err := h.OpenPullRequest(ctx, repo, "b", ports.DefaultBranch, "B", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.PushDefaultBranch(ctx, repo, base, scaffold.Tree{"c.txt": {Data: []byte("c\n")}}, nil, "C",
		realAuthor()); err != nil {
		t.Fatal(err)
	}
	gl.LockRebases(2)
	if err := h.UpdatePullRequest(ctx, repo, pr.Number); err != nil {
		t.Fatalf("UpdatePullRequest() while GitLab works on it = %v", err)
	}
	if now, err := h.GetPullRequest(ctx, repo, pr.Number); err != nil || now.HeadSHA == head {
		t.Errorf("GetPullRequest() after the update = %+v, %v; want a new head", now, err)
	}
}

// #369: a real GitLab says that a merge request conflicts only once it looked
// at it again after its base moved: until then the failed rebase tells it. A
// rebase that failed for another reason is an error.
func TestUpdatePullRequestThatConflicts369(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	gl.LateConflicts()
	h := clusterHost(t, gl)
	repo, base := seededRepository(t, h, "conflict")
	if _, err := h.PushBranch(ctx, repo, base, "b", scaffold.Tree{"a.txt": {Data: []byte("b\n")}}, nil, "B",
		realAuthor()); err != nil {
		t.Fatal(err)
	}
	pr, err := h.OpenPullRequest(ctx, repo, "b", ports.DefaultBranch, "B", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.PushDefaultBranch(ctx, repo, base, scaffold.Tree{"a.txt": {Data: []byte("c\n")}}, nil, "C",
		realAuthor()); err != nil {
		t.Fatal(err)
	}
	if err := h.UpdatePullRequest(ctx, repo, pr.Number); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("UpdatePullRequest() of a conflict GitLab hasn't seen = %v; want ErrConflict", err)
	}

	h.http = &http.Client{Transport: answering(func(r *http.Request) *http.Response {
		if r.Method == http.MethodPut {
			return answerWith(http.StatusAccepted, "{}")
		}
		return answerWith(http.StatusOK, `{"sha":"1","diverged_commits_count":1,
			"merge_error":"The rebase pre-receive hook failed: no."}`)
	})}
	if err := h.UpdatePullRequest(ctx, repo, pr.Number); err == nil || errors.Is(err, ports.ErrConflict) ||
		!strings.Contains(err.Error(), "pre-receive hook failed") {
		t.Errorf("UpdatePullRequest() that a hook refused = %v; want the hook's words", err)
	}
}

func realAuthor() ports.Signature {
	return ports.Signature{Name: "a", Email: "a@example.com", When: time.Now()}
}

// seededRepository is a repository of h with one commit on main.
func seededRepository(t *testing.T, h *host, name string) (ports.Repository, string) {
	t.Helper()
	repo, err := h.EnsureRepository(context.Background(), name, "")
	if err != nil {
		t.Fatal(err)
	}
	base, err := h.PushInitialCommit(context.Background(), repo, scaffold.Tree{"a.txt": {Data: []byte("a\n")}},
		"Scaffold", realAuthor())
	if err != nil {
		t.Fatal(err)
	}
	return repo, base
}

// #369: a real GitLab forbids a status that comes while the rule of its
// branch is being made, and takes the next one. A refusal that stays is an
// error, and one of the token's scope isn't sent again.
func TestSetCommitStatusWhileTheRuleIsMade369(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name          string
		forbid, calls int
		refused       bool
	}{
		{"refused once", 1, 2, false},
		{"refused for good", 100, statusTries, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			gl := gitlabtest.NewHost(t, hostLogin, hostToken)
			h := clusterHost(t, gl)
			repo, head := seededRepository(t, h, "status")
			full := repo.Owner + "/" + repo.Name
			gl.ForbidStatuses(full, tc.forbid)
			err := h.SetCommitStatus(ctx, repo, head, ports.CommitStatus{Context: "check", State: ports.CheckSuccess})
			if tc.refused != (err != nil) || err != nil && !strings.Contains(err.Error(), "HTTP 403") {
				t.Fatalf("SetCommitStatus() = %v, want refused %v", err, tc.refused)
			}
			if got := gl.StatusCalls(full); got != tc.calls {
				t.Errorf("the status was sent %d times, want %d", got, tc.calls)
			}
			got, err := h.CommitStatuses(ctx, repo, head)
			if err != nil || (len(got) == 1) == tc.refused {
				t.Errorf("CommitStatuses() = %+v, %v; want one only when GitLab took it", got, err)
			}
		})
	}
	if statusForbidden(answer{status: http.StatusForbidden, data: []byte(`{"error":"insufficient_scope"}`)}) {
		t.Error("a token without the scope is taken for a rule in the making")
	}
}
