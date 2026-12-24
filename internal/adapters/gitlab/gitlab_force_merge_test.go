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
	"net/http"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/adapters/gitlab/gitlabtest"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// #369: GitLab merges no merge request without a passed pipeline while the
// project's "Pipelines must succeed" is on, whoever asks, and no attribute
// of its merge overrides that. The scaffold of a second Unit in a shared
// repository is force-merged as it is opened, before any pipeline: the
// adapter lifts the setting for that merge and puts it back. A merge of a
// moved head, or of a branch that conflicts, stays refused.
func TestForceMergeBeforeAnyPipeline369(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	gl := gitlabtest.NewHost(t, hostLogin, hostToken)
	h := clusterHost(t, gl)
	repo, err := h.EnsureRepository(ctx, "shared", "")
	if err != nil {
		t.Fatal(err)
	}
	author := ports.Signature{Name: "a", Email: "a@example.com", When: time.Now()}
	base, err := h.PushInitialCommit(ctx, repo, scaffold.Tree{"a.txt": {Data: []byte("a\n")}}, "Scaffold", author)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.ProtectBranch(ctx, repo, ports.DefaultBranch, ports.BranchRule{StatusContexts: []string{"check*"}}); err != nil {
		t.Fatal(err)
	}
	head, err := h.PushBranch(ctx, repo, base, "scaffold/b", scaffold.Tree{"b.txt": {Data: []byte("b\n")}}, nil, "B", author)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := h.OpenPullRequest(ctx, repo, "scaffold/b", ports.DefaultBranch, "B", "")
	if err != nil {
		t.Fatal(err)
	}
	mustSucceed := func() bool {
		t.Helper()
		var p struct {
			On bool `json:"only_allow_merge_if_pipeline_succeeds"`
		}
		if _, err := h.call(ctx, "reading the project", http.MethodGet, projectPath(repo), nil, &p, http.StatusOK); err != nil {
			t.Fatal(err)
		}
		return p.On
	}
	if err := h.MergePullRequest(ctx, repo, pr.Number, head, "B", ""); err == nil {
		t.Fatal("a merge without its check went through")
	}
	if err := h.ForceMergePullRequest(ctx, repo, pr.Number, base, "B", ""); err == nil {
		t.Fatal("a forced merge on a stale head went through")
	}
	if !mustSucceed() {
		t.Error("a forced merge that was refused left Pipelines must succeed off")
	}
	conflict, err := h.PushBranch(ctx, repo, base, "scaffold/c", scaffold.Tree{"b.txt": {Data: []byte("c\n")}}, nil, "C", author)
	if err != nil {
		t.Fatal(err)
	}
	other, err := h.OpenPullRequest(ctx, repo, "scaffold/c", ports.DefaultBranch, "C", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.ForceMergePullRequest(ctx, repo, pr.Number, head, "B", ""); err != nil {
		t.Fatalf("ForceMergePullRequest() before any pipeline = %v", err)
	}
	if !mustSucceed() {
		t.Error("a forced merge left Pipelines must succeed off")
	}
	if err := h.ForceMergePullRequest(ctx, repo, other.Number, conflict, "C", ""); err == nil {
		t.Error("a forced merge of a branch that conflicts went through")
	}
	if !mustSucceed() {
		t.Error("a forced merge that was refused with the setting lifted left it off")
	}
	if merged, err := h.GetPullRequest(ctx, repo, pr.Number); err != nil || !merged.Merged {
		t.Errorf("GetPullRequest() after a forced merge = %+v, %v; want merged", merged, err)
	}
}
