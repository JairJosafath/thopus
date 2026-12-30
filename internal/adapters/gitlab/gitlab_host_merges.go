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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// Pull requests on GitLab are merge requests (#296), numbered by their iid,
// which GitLab counts apart from the issues' own. A merge squashes the
// branch into one commit and merges that into the base, the project's
// merge method being "merge" as EnsureRepository makes it, so a branch
// behind its base merges without a rebase; the base's new head is the merge
// commit.

// mergeRequestBody is a merge request as GitLab's API has it.
type mergeRequestBody struct {
	IID                 int     `json:"iid"`
	WebURL              string  `json:"web_url"`
	SourceBranch        string  `json:"source_branch"`
	SHA                 string  `json:"sha"`
	State               string  `json:"state"`
	MergeStatus         string  `json:"merge_status"`
	HasConflicts        bool    `json:"has_conflicts"`
	MergeCommitSHA      *string `json:"merge_commit_sha"`
	SquashCommitSHA     *string `json:"squash_commit_sha"`
	ChangesCount        string  `json:"changes_count"`
	DivergedCommitCount int     `json:"diverged_commits_count"`
	RebaseInProgress    bool    `json:"rebase_in_progress"`
	MergeError          string  `json:"merge_error"`
}

// GitLab's states of a merge request.
const (
	mrOpened = "opened"
	mrMerged = "merged"
)

func (m mergeRequestBody) pullRequest() ports.PullRequest {
	pr := ports.PullRequest{Number: m.IID, URL: m.WebURL, Head: m.SourceBranch, HeadSHA: m.SHA, State: stateClosed,
		Merged: m.State == mrMerged, Mergeable: m.MergeStatus == "can_be_merged" && !m.HasConflicts,
		Behind: m.DivergedCommitCount > 0}
	if m.State == mrOpened {
		pr.State = stateOpen
	}
	switch {
	case m.MergeCommitSHA != nil && *m.MergeCommitSHA != "":
		pr.MergeCommit = *m.MergeCommitSHA
	case m.SquashCommitSHA != nil && *m.SquashCommitSHA != "" && pr.Merged:
		pr.MergeCommit = *m.SquashCommitSHA
	}
	// GitLab says "1000+" past its limit; a count that is no 32-bit number
	// is none, as the status the controllers keep holds an int32.
	if n, err := strconv.ParseInt(strings.TrimSuffix(m.ChangesCount, "+"), 10, 32); err == nil {
		pr.ChangedFiles = int(n)
	}
	return pr
}

func mergeRequestPath(repo ports.Repository, number int) string {
	return projectPath(repo) + "/merge_requests/" + strconv.Itoa(number)
}

// OpenPullRequest opens a merge request of head into base, or returns the
// one open already. Its branch goes with its merge.
func (h *host) OpenPullRequest(ctx context.Context, repo ports.Repository, head, base, title, body string) (
	ports.PullRequest, error) {
	what := "listing the merge requests of " + head + " in " + repo.Owner + "/" + repo.Name
	items, err := h.list(ctx, what, projectPath(repo)+"/merge_requests",
		url.Values{keyState: {mrOpened}, "source_branch": {head}, "target_branch": {base}})
	if err != nil {
		return ports.PullRequest{}, err
	}
	open, err := decode[mergeRequestBody](items, what)
	if err != nil {
		return ports.PullRequest{}, err
	}
	if len(open) > 0 {
		return h.GetPullRequest(ctx, repo, open[0].IID)
	}
	for tries := 1; ; tries++ {
		var made mergeRequestBody
		a, err := h.call(ctx, "opening a merge request of "+head+" in "+repo.Owner+"/"+repo.Name, http.MethodPost,
			projectPath(repo)+"/merge_requests", map[string]any{"source_branch": head, "target_branch": base,
				keyTitle: title, keyDescription: body, "remove_source_branch": true, "squash": true}, &made,
			http.StatusCreated)
		if err == nil {
			return h.GetPullRequest(ctx, repo, made.IID)
		}
		if a.status != http.StatusBadRequest || tries == settleTries {
			return ports.PullRequest{}, err
		}
		if pushed, readErr := h.hasBranches(ctx, repo, head, base); readErr != nil || !pushed {
			return ports.PullRequest{}, errors.Join(err, readErr)
		}
		if waitErr := settle(ctx); waitErr != nil {
			return ports.PullRequest{}, errors.Join(err, waitErr)
		}
	}
}

// GitLab answers a push or a new merge request before it has worked it off
// (#369). For a moment a merge request of a branch that is there is refused,
// HTTP 400, "source_branch does not exist"; a new one lists no files; and
// one that GitLab works on refuses a rebase, HTTP 409, "Resource lock". The
// adapter asks again, settleTries times in all and settleWait apart.
const (
	settleTries = 20
	settleWait  = 500 * time.Millisecond
)

// settle waits settleWait, or until ctx ends.
func settle(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(settleWait):
		return nil
	}
}

// OperatorOpensPullRequests says that an agent's token opens no merge
// request: GitLab has no scope for that short of api, which would let the
// agent change issues, comments and pipelines too (#369).
func (h *host) OperatorOpensPullRequests() bool { return true }

// hasBranches reports whether repo has every one of branches.
func (h *host) hasBranches(ctx context.Context, repo ports.Repository, branches ...string) (bool, error) {
	for _, b := range branches {
		if ok, err := h.HasBranch(ctx, repo, b); err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// GetPullRequest reads merge request number; ErrPullRequestNotFound when
// there is none. GitLab tests its mergeability in the background: until it
// has, the merge request is not Mergeable.
func (h *host) GetPullRequest(ctx context.Context, repo ports.Repository, number int) (ports.PullRequest, error) {
	var m mergeRequestBody
	a, err := h.call(ctx, "reading merge request !"+strconv.Itoa(number)+" of "+repo.Owner+"/"+repo.Name,
		http.MethodGet, mergeRequestPath(repo, number)+"?include_diverged_commits_count=true", nil, &m,
		http.StatusOK, http.StatusNotFound)
	if err != nil {
		return ports.PullRequest{}, err
	}
	if a.status == http.StatusNotFound {
		return ports.PullRequest{}, ports.ErrPullRequestNotFound
	}
	return m.pullRequest(), nil
}

// CommentPullRequest adds a comment to merge request number.
func (h *host) CommentPullRequest(ctx context.Context, repo ports.Repository, number int, body string) error {
	_, err := h.call(ctx, "commenting on merge request !"+strconv.Itoa(number), http.MethodPost,
		mergeRequestPath(repo, number)+"/notes", map[string]string{"body": body}, nil, http.StatusCreated)
	return err
}

// merge squashes and merges merge request number at headSHA: GitLab
// refuses it when the branch moved past headSHA, as it does a merge its
// project's settings forbid.
func (h *host) merge(ctx context.Context, repo ports.Repository, number int, headSHA, title, message string) error {
	_, err := h.tryMerge(ctx, repo, number, headSHA, title, message)
	return err
}

// tryMerge is merge, with GitLab's answer.
func (h *host) tryMerge(ctx context.Context, repo ports.Repository, number int, headSHA, title, message string) (
	answer, error) {
	text := title
	if message != "" {
		text += "\n\n" + message
	}
	return h.call(ctx, "merging merge request !"+strconv.Itoa(number)+" of "+repo.Owner+"/"+repo.Name,
		http.MethodPut, mergeRequestPath(repo, number)+"/merge", map[string]any{keySHA: headSHA, "squash": true,
			"squash_commit_message": text, "merge_commit_message": text, "should_remove_source_branch": true}, nil,
		http.StatusOK)
}

// MergePullRequest squashes and merges merge request number at headSHA,
// once the target's kept rule passes (refusal): no file under a protected
// path, and every check it names passed on the head. GitLab holds who may
// merge.
func (h *host) MergePullRequest(ctx context.Context, repo ports.Repository, number int, headSHA, title,
	message string) error {
	pr, target, err := h.mergeRequestTarget(ctx, repo, number)
	if err != nil {
		return err
	}
	if pr.Merged {
		return h.merge(ctx, repo, number, headSHA, title, message)
	}
	why, err := h.refusal(ctx, repo, target, number, headSHA)
	if err != nil {
		return err
	}
	if why != "" {
		return fmt.Errorf("gitlab: merging merge request !%d of %s/%s is refused by the rule of %s: %s", number,
			repo.Owner, repo.Name, target, why)
	}
	return h.merge(ctx, repo, number, headSHA, title, message)
}

// mergeRequestTarget reads merge request number and the branch it merges
// into.
func (h *host) mergeRequestTarget(ctx context.Context, repo ports.Repository, number int) (ports.PullRequest,
	string, error) {
	var m struct {
		mergeRequestBody
		TargetBranch string `json:"target_branch"`
	}
	a, err := h.call(ctx, "reading merge request !"+strconv.Itoa(number)+" of "+repo.Owner+"/"+repo.Name,
		http.MethodGet, mergeRequestPath(repo, number), nil, &m, http.StatusOK, http.StatusNotFound)
	if err != nil {
		return ports.PullRequest{}, "", err
	}
	if a.status == http.StatusNotFound {
		return ports.PullRequest{}, "", ports.ErrPullRequestNotFound
	}
	return m.pullRequest(), m.TargetBranch, nil
}

// ForceMergePullRequest merges past the kept rule: the operator's own
// Standard, operations and release merges, whose files it read itself.
// GitLab's protected branch still holds who merges.
//
// "Pipelines must succeed", which ProtectBranch turns on, holds every merge
// of the project, a maintainer's and one without a pipeline too, and the
// merge has no attribute that overrides it (#369). Only a later Unit's
// scaffold needs one, which lands before any check: when GitLab refuses that
// merge (405), it is tried again with the setting lifted, which goes back on
// whatever became of the merge. An operator killed in between leaves it off
// until the Unit's next attempt, which protects the branch again before the
// Unit is Ready. Meanwhile only a maintainer could merge past a pipeline, by
// hand: an agent's token is a developer's, and MergePullRequest reads the
// checks itself. The other forced merges wait for their checks, so one that
// GitLab holds is held by another job, and stays held for a person.
func (h *host) ForceMergePullRequest(ctx context.Context, repo ports.Repository, number int, headSHA, title,
	message string) (err error) {
	a, err := h.tryMerge(ctx, repo, number, headSHA, title, message)
	if err == nil || a.status != http.StatusMethodNotAllowed {
		return err
	}
	pr, readErr := h.GetPullRequest(ctx, repo, number)
	if readErr != nil || pr.State != stateOpen || !strings.HasPrefix(pr.Head, scaffold.ScaffoldBranch("")) {
		return err
	}
	var project struct {
		PipelineMustSucceed bool `json:"only_allow_merge_if_pipeline_succeeds"`
	}
	if _, readErr := h.call(ctx, "reading project "+repo.Owner+"/"+repo.Name, http.MethodGet, projectPath(repo), nil,
		&project, http.StatusOK); readErr != nil || !project.PipelineMustSucceed {
		return errors.Join(err, readErr)
	}
	if err := h.pipelineMustSucceed(ctx, repo, false); err != nil {
		return err
	}
	defer func() {
		// The setting goes back on when the caller gave up too.
		back, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreTimeout)
		defer cancel()
		err = errors.Join(err, h.pipelineMustSucceed(back, repo, true))
	}()
	return h.merge(ctx, repo, number, headSHA, title, message)
}

// restoreTimeout bounds the call that turns "Pipelines must succeed" on
// again after a forced merge.
const restoreTimeout = 30 * time.Second

// pipelineMustSucceed says whether repo's project merges only a merge
// request whose pipeline passed.
func (h *host) pipelineMustSucceed(ctx context.Context, repo ports.Repository, on bool) error {
	_, err := h.call(ctx, "setting whether a pipeline must succeed in "+repo.Owner+"/"+repo.Name, http.MethodPut,
		projectPath(repo), map[string]any{"only_allow_merge_if_pipeline_succeeds": on}, nil, http.StatusOK)
	return err
}

// UpdatePullRequest rebases merge request number's branch on its base;
// ErrConflict when they conflict. GitLab rebases in the background, so it
// waits for the end of that, as far as settleTries goes.
func (h *host) UpdatePullRequest(ctx context.Context, repo ports.Repository, number int) error {
	var m mergeRequestBody
	if _, err := h.call(ctx, "reading merge request !"+strconv.Itoa(number), http.MethodGet,
		mergeRequestPath(repo, number), nil, &m, http.StatusOK); err != nil {
		return err
	}
	if m.HasConflicts {
		return ports.ErrConflict
	}
	for tries := 1; ; tries++ {
		a, err := h.call(ctx, "rebasing merge request !"+strconv.Itoa(number), http.MethodPut,
			mergeRequestPath(repo, number)+"/rebase", nil, nil, http.StatusAccepted)
		if err == nil {
			return h.awaitRebase(ctx, repo, number, m.SHA)
		}
		if a.status != http.StatusConflict || tries == settleTries {
			return err
		}
		if waitErr := settle(ctx); waitErr != nil {
			return errors.Join(err, waitErr)
		}
	}
}

// rebaseConflict is how GitLab's merge_error of a rebase that met a conflict
// starts. has_conflicts says it only once GitLab has looked at the merge
// request again after its base moved (#369).
const rebaseConflict = "Rebase failed: Rebase locally, resolve all conflicts"

// awaitRebase follows the rebase of merge request number, whose head was
// sha, to its end. A head that stays behind its base is a rebase that
// failed, for the reason in merge_error; one GitLab still works on after
// settleTries is left to it.
func (h *host) awaitRebase(ctx context.Context, repo ports.Repository, number int, sha string) error {
	for range settleTries {
		var m mergeRequestBody
		if _, err := h.call(ctx, "following the rebase of merge request !"+strconv.Itoa(number), http.MethodGet,
			mergeRequestPath(repo, number)+"?include_rebase_in_progress=true&include_diverged_commits_count=true", nil, &m,
			http.StatusOK); err != nil {
			return err
		}
		switch {
		case m.RebaseInProgress:
		case m.SHA != sha || m.DivergedCommitCount == 0:
			return nil
		case m.HasConflicts || strings.HasPrefix(m.MergeError, rebaseConflict):
			return ports.ErrConflict
		case m.MergeError != "":
			return fmt.Errorf("gitlab: rebasing merge request !%d of %s/%s: %s", number, repo.Owner, repo.Name,
				model.HostErrorText(m.MergeError))
		}
		if err := settle(ctx); err != nil {
			return err
		}
	}
	return nil
}

// PullRequestFiles lists the paths merge request number changes, the old
// path of a renamed or deleted file too. The rule of a protected branch and
// the operator's own merges read them, so it answers only with a list it
// knows is whole (#369), as many files as GitLab counts, and else fails:
// ErrTooManyFiles when GitLab says it doesn't list them all.
func (h *host) PullRequestFiles(ctx context.Context, repo ports.Repository, number int) ([]string, error) {
	for tries := 1; ; tries++ {
		files, err := h.filesNow(ctx, repo, number)
		if !errors.Is(err, errFilesNotReady) || tries == settleTries {
			return files, err
		}
		if waitErr := settle(ctx); waitErr != nil {
			return nil, errors.Join(err, waitErr)
		}
	}
}

// errFilesNotReady is a list of files that GitLab may still be making:
// PullRequestFiles asks again.
var errFilesNotReady = errors.New("GitLab has no whole list of its files yet")

// changedFile is a file of a diff.
type changedFile struct {
	OldPath string `json:"old_path"`
	NewPath string `json:"new_path"`
}

// filesNow is PullRequestFiles as GitLab has it now. GitLab lists the files
// of a merge request it still prepares as none, and counts none for one that
// changes nothing, so an empty list is taken only from Git's own comparison
// of its two commits.
func (h *host) filesNow(ctx context.Context, repo ports.Repository, number int) ([]string, error) {
	name := "merge request !" + strconv.Itoa(number)
	var m struct {
		// PreparedAt is null until GitLab has prepared it, and absent from a
		// GitLab too old to say.
		PreparedAt   json.RawMessage `json:"prepared_at"`
		ChangesCount string          `json:"changes_count"`
		DiffRefs     struct {
			BaseSHA string `json:"base_sha"`
			HeadSHA string `json:"head_sha"`
		} `json:"diff_refs"`
	}
	if _, err := h.call(ctx, "reading "+name, http.MethodGet, mergeRequestPath(repo, number), nil, &m,
		http.StatusOK); err != nil {
		return nil, err
	}
	notReady := fmt.Errorf("gitlab: %s of %s/%s: %w", name, repo.Owner, repo.Name, errFilesNotReady)
	if string(m.PreparedAt) == "null" {
		return nil, notReady
	}
	if strings.HasSuffix(m.ChangesCount, "+") {
		return nil, fmt.Errorf("gitlab: %s changes %s files: %w", name, m.ChangesCount, ports.ErrTooManyFiles)
	}
	items, err := h.list(ctx, "listing the files of "+name, mergeRequestPath(repo, number)+"/diffs", nil)
	if err != nil {
		return nil, err
	}
	files, err := decode[changedFile](items, "listing the files of "+name)
	if err != nil {
		return nil, err
	}
	if m.ChangesCount != strconv.Itoa(len(files)) {
		if m.ChangesCount != "" || len(files) > 0 || m.DiffRefs.BaseSHA == "" || m.DiffRefs.HeadSHA == "" {
			return nil, notReady
		}
		same, err := h.sameFiles(ctx, repo, m.DiffRefs.BaseSHA, m.DiffRefs.HeadSHA)
		if err != nil {
			return nil, err
		}
		if !same {
			return nil, notReady
		}
	}
	var out []string
	for _, f := range files {
		if f.NewPath == "" || f.OldPath == "" {
			return nil, fmt.Errorf("gitlab: listing the files of %s: a file has no path", name)
		}
		for _, p := range []string{f.NewPath, f.OldPath} {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out, nil
}

// sameFiles reports whether Git finds no difference between two commits.
func (h *host) sameFiles(ctx context.Context, repo ports.Repository, from, to string) (bool, error) {
	var c struct {
		Diffs   *[]changedFile `json:"diffs"`
		Timeout bool           `json:"compare_timeout"`
	}
	_, err := h.call(ctx, "comparing "+from+" with "+to, http.MethodGet, projectPath(repo)+"/repository/compare?"+
		url.Values{"from": {from}, "to": {to}, "straight": {"true"}}.Encode(), nil, &c, http.StatusOK)
	return err == nil && c.Diffs != nil && len(*c.Diffs) == 0 && !c.Timeout, err
}

// PullRequestCommits lists merge request number's commits.
func (h *host) PullRequestCommits(ctx context.Context, repo ports.Repository, number int) ([]ports.PullCommit, error) {
	what := "listing the commits of merge request !" + strconv.Itoa(number)
	items, err := h.list(ctx, what, mergeRequestPath(repo, number)+"/commits", nil)
	if err != nil {
		return nil, err
	}
	type commit struct {
		ID          string   `json:"id"`
		AuthorEmail string   `json:"author_email"`
		ParentIDs   []string `json:"parent_ids"`
	}
	commits, err := decode[commit](items, what)
	if err != nil {
		return nil, err
	}
	out := make([]ports.PullCommit, 0, len(commits))
	for _, c := range commits {
		out = append(out, ports.PullCommit{SHA: c.ID, AuthorEmail: c.AuthorEmail, Parents: len(c.ParentIDs)})
	}
	return out, nil
}

// ClosePullRequest closes merge request number unmerged.
func (h *host) ClosePullRequest(ctx context.Context, repo ports.Repository, number int) error {
	_, err := h.call(ctx, "closing merge request !"+strconv.Itoa(number), http.MethodPut,
		mergeRequestPath(repo, number), map[string]string{keyStateEvent: eventClose}, nil, http.StatusOK)
	return err
}

// ReviewPullRequest approves merge request number at commit, GitLab
// refusing an approval of another head; a review that asks for changes or
// comments is a comment, as GitLab has no such review on every tier. A body
// is a comment beside an approval.
func (h *host) ReviewPullRequest(ctx context.Context, repo ports.Repository, number int, commit, event,
	body string) error {
	if event == ports.ReviewApprove {
		if _, err := h.call(ctx, "approving merge request !"+strconv.Itoa(number), http.MethodPost,
			mergeRequestPath(repo, number)+"/approve", map[string]string{keySHA: commit}, nil,
			http.StatusOK, http.StatusCreated); err != nil {
			return err
		}
		if body == "" {
			return nil
		}
	}
	return h.CommentPullRequest(ctx, repo, number, body)
}

// PullRequestReviews lists the approvals of merge request number, each of
// its head: GitLab keeps an approval no older one.
func (h *host) PullRequestReviews(ctx context.Context, repo ports.Repository, number int) ([]ports.PullReview, error) {
	var approvals struct {
		ApprovedBy []struct {
			User struct {
				Username string `json:"username"`
			} `json:"user"`
		} `json:"approved_by"`
	}
	if _, err := h.call(ctx, "reading the approvals of merge request !"+strconv.Itoa(number), http.MethodGet,
		mergeRequestPath(repo, number)+"/approvals", nil, &approvals, http.StatusOK); err != nil {
		return nil, err
	}
	pr, err := h.GetPullRequest(ctx, repo, number)
	if err != nil {
		return nil, err
	}
	out := make([]ports.PullReview, 0, len(approvals.ApprovedBy))
	for _, a := range approvals.ApprovedBy {
		out = append(out, ports.PullReview{User: a.User.Username, State: ports.ReviewApprove, Commit: pr.HeadSHA})
	}
	return out, nil
}
