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

package ports

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// gitea is the word the host-neutral guard counts, case-insensitively, so it
// matches `Gitea`, `GITEA_` and `.gitea/` alike.
const gitea = "gitea"

// giteaAllowlist holds the Go files outside internal/adapters/gitea that name
// Gitea today, each with its count (#1172). It may only shrink: a change that
// removes hits lowers its entry, and one that drops a file to none removes it.
var giteaAllowlist = map[string]int{
	"api/v1beta1/problem_types.go":                      1,
	"api/v1beta1/deploytarget_types.go":                 1,
	"api/v1beta1/framework_types.go":                    1,
	"api/v1beta1/gitprovider_types.go":                  19, // #81: the runner pool by its member, moved out of the controllers; #418: GitProviderDefault and RunnerPoolCI, for the controllers' tests
	"api/v1beta1/standard_types.go":                     1,
	"api/v1beta1/zz_generated.deepcopy.go":              10,
	"cmd/main.go":                                       3,
	"cmd/thopus/main.go":                                1,
	"cmd/thopus-session/usage.go":                       1, // #617: the chart's namespace in --baseline-namespaces' default
	"hack/render/main.go":                               2,
	"hack/runner-fence/main.go":                         31,
	"hack/runner-fence/main_test.go":                    63,
	"hack/template-go-kubebuilder/main.go":              1,
	"internal/adapters/argocd/deployer_remote_test.go":  4,
	"internal/adapters/argocd/deployer_test.go":         1,
	"internal/adapters/cloudformation/deployer_test.go": 3,
	"internal/adapters/git/git_update_test.go":          1,
	"internal/agentrunner/agentrunner_test.go":          15,
	"internal/agentrunner/netrc_test.go":                16,
	"internal/agentrunner/npmrc_test.go":                8,
	"internal/agentrunner/pause_test.go":                1,
	"internal/agentrunner/plan_test.go":                 3,
	"internal/agentrunner/retry.go":                     1,
	"internal/agentrunner/retry_test.go":                11,
	"internal/agentrunner/run.go":                       1,
	"internal/agentrunner/score_test.go":                2,
	"internal/agentrunner/spec_test.go":                 1,
	"internal/agentrunner/triage_test.go":               1,
	"internal/agentrunner/verify_test.go":               2,
	"internal/model/autopilot_test.go":                  5,
	"internal/model/aws_data_store_test.go":             1,
	"internal/model/aws_ec2_test.go":                    2,
	"internal/model/aws_event_test.go":                  2,
	"internal/model/aws_queue_test.go":                  2,
	"internal/model/aws_schedule_test.go":               2,
	"internal/model/aws_service_test.go":                26,
	"internal/model/aws_static_site_test.go":            2,
	"internal/model/browser_extension_test.go":          1, // #929: the release Deployment, by its constant
	"internal/model/problem_behind_test.go":             2,
	"internal/model/problem_checks_test.go":             1,
	"internal/model/problem_parallel_test.go":           1,
	"internal/model/problem_request_round_test.go":      3,
	"internal/model/problem_request_test.go":            14,
	"internal/model/problem_standin.go":                 1,
	"internal/model/problem_standin_test.go":            17,
	"internal/model/problem_test.go":                    11,
	"internal/model/problem_workspace.go":               3,
	"internal/model/problem_workspace_test.go":          13,
	"internal/model/bump_test.go":                       2,
	"internal/model/bundle_test.go":                     2,
	"internal/model/byhand_test.go":                     3,
	"internal/model/cdk_test.go":                        1,
	"internal/model/ci.go":                              18, // #81: the giteaActions runner image, moved out of the controllers
	"internal/model/ci_test.go":                         19,
	"internal/model/context_test.go":                    3,
	"internal/model/deploy.go":                          3,
	"internal/model/deploy_argocd_remote.go":            1,
	"internal/model/deploy_argocd_remote_test.go":       13,
	"internal/model/deploy_github_test.go":              5,
	"internal/model/deploy_test.go":                     4,
	"internal/model/failed_test.go":                     3,
	"internal/model/fence_test.go":                      7,
	"internal/model/full_check_test.go":                 8,
	"internal/model/function_type_test.go":              4,
	"internal/model/image.go":                           8, // #418: DeploymentHostRelease, for the controllers' tests
	"internal/model/image_test.go":                      12,
	"internal/model/model.go":                           12,
	"internal/model/model_test.go":                      9,
	"internal/model/operationsupdate_test.go":           4,
	"internal/model/planner_guide_test.go":              1,
	"internal/model/planner_operator_test.go":           3,
	"internal/model/publish.go":                         9,
	"internal/model/publish_check_test.go":              2,
	"internal/model/publish_source_test.go":             12,
	"internal/model/publish_test.go":                    20,
	"internal/model/python_job_test.go":                 2,
	"internal/model/spec_test.go":                       3,
	"internal/model/standard_test.go":                   19,
	"internal/model/standardupdate_test.go":             2,
	"internal/model/suggestion_test.go":                 11,
	"internal/model/task.go":                            14,
	"internal/model/task_test.go":                       26,
	"internal/ports/agentaccess.go":                     1,
	"internal/ports/fake/ci.go":                         1,
	"internal/ports/fake/git.go":                        4,
	"internal/ports/fake/git_test.go":                   2,
	"internal/ports/fake/githost_test.go":               2,
	"internal/ports/fake/issues.go":                     5,
	"internal/ports/fake/issues_test.go":                1,
	"internal/ports/fake/pulls.go":                      1,
	"internal/ports/fake/registry.go":                   3,
	"internal/ports/fake/releases.go":                   2,
	"internal/ports/fake/runners.go":                    1,
	"internal/ports/fake/runners_test.go":               3,
	"internal/ports/githost.go":                         3,
	"internal/ports/githost_test.go":                    9,
	"internal/scaffold/aws_standard_test.go":            1,
	"internal/scaffold/check_skip_test.go":              2,
	"internal/scaffold/ci_catalog_test.go":              21,
	"internal/scaffold/ci_gitlab_test.go":               3, // #296: the release Deployment's catalog name
	"internal/scaffold/checks_test.go":                  3,
	"internal/scaffold/ci_test.go":                      29,
	"internal/scaffold/scaffold.go":                     1,
	"internal/scaffold/templates_test.go":               106,
	"internal/scaffold/update_test.go":                  8,
	"test/chart/catalog_test.go":                        18,
	"test/chart/chat_test.go":                           1,
	"test/chart/git_events_test.go":                     39,
	"test/chart/gitea_address_test.go":                  92,  // #121: the chart's Gitea at an address outside the cluster
	"test/chart/gitea_oidc_test.go":                     122, // #613: the chart's Gitea's single sign-on
	"test/chart/dedicated_test.go":                      41,  // #611: the dedicated profile's Gitea Ingress, volume and required values; #613: its sign-in
	"test/chart/install_needs_test.go":                  31,  // #612: the Secrets and namespace of the chart's Gitea the install needs first
	"test/chart/gitprovider_pool_test.go":               15,
	"test/chart/gitproviders_test.go":                   3,
	"test/chart/go_cache_test.go":                       6, // #120: the chart's go runner and its claim
	"test/chart/keep_secrets_test.go":                   40,
	"test/chart/node_loss_test.go":                      78, // #124: what one node's loss costs, the chart's Gitea database
	"test/chart/packages_test.go":                       10,
	"test/chart/project_catalog_779_test.go":            20, // #779: the catalog without the chart's Gitea, compared with the one on it
	"test/chart/sample_releases_test.go":                6,
	"test/chart/starter_test.go":                        89, // #944: a new project's organization on the chart's Gitea
	"test/chart/sample_webshop_test.go":                 1,
	"test/chart/verify_release_guide_test.go":           7,
	"test/chart/verify_release_problem_477_test.go":     20, // #477: the chart's GitProvider gitea, its runner images and the Gitea jobs' logs
	"test/gitea/agent_account_integration_test.go":      30, // whose account an agent works as, on a real Gitea with a sign-in
	"test/gitea/outside_account_integration_test.go":    16, // #962: a person's AI's account, on a real Gitea
	"test/gitea/oidc_integration_test.go":               48, // #613: a sign-in to a real Gitea through a fake issuer
	"test/e2e/agents_test.go":                           8,
	"test/e2e/problem_test.go":                          4,
	"test/e2e/e2e_suite_test.go":                        10,
	"test/e2e/helpers_test.go":                          14,
	"test/e2e/standin/standin_test.go":                  1,
}

// TestHostNeutral is the host-neutral guard (docs/architecture.md, "Ports"):
// outside the Gitea adapter, no Go file names Gitea more often than its
// allowlist entry, and no entry is above its file's count (#1172).
func TestHostNeutral(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	counts, err := countGitea(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, msg := range checkGitea(counts, giteaAllowlist) {
		t.Error(msg)
	}
}

// countGitea counts the gitea hits in each Go file under root, by its
// slash-separated path from root, skipping the Gitea adapter, this test, and
// directories no Go build reads: hidden ones, bin, testbin, vendor and
// node_modules.
func countGitea(root string) (map[string]int, error) {
	counts := map[string]int{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			name := d.Name()
			if rel != "." && (strings.HasPrefix(name, ".") || name == "bin" || name == "testbin" ||
				name == "vendor" || name == "node_modules" || rel == "internal/adapters/gitea") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || rel == "internal/ports/hostneutral_test.go" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if n := strings.Count(strings.ToLower(string(b)), gitea); n > 0 {
			counts[rel] = n
		}
		return nil
	})
	return counts, err
}

// checkGitea compares the counts with the allowlist and returns one message
// per file that breaks it, sorted by path.
func checkGitea(counts, allow map[string]int) []string {
	const fix = "; reach Gitea through a port in internal/ports and its adapter in internal/adapters/gitea"
	var msgs []string
	for file, n := range counts {
		want, ok := allow[file]
		switch {
		case !ok:
			msgs = append(msgs, fmt.Sprintf("%s: names gitea %d times and is not in giteaAllowlist%s", file, n, fix))
		case n > want:
			msgs = append(msgs, fmt.Sprintf("%s: names gitea %d times, giteaAllowlist allows %d%s", file, n, want, fix))
		}
	}
	for file, want := range allow {
		if n := counts[file]; n < want {
			msgs = append(msgs, fmt.Sprintf("%s: names gitea %d times, below its giteaAllowlist entry of %d; "+
				"lower the entry to %d, or remove it at 0: the list only shrinks", file, n, want, n))
		}
	}
	slices.Sort(msgs)
	return msgs
}

func TestCheckGitea(t *testing.T) {
	t.Parallel()
	allow := map[string]int{"a.go": 2, "b.go": 1}
	tests := []struct {
		name   string
		counts map[string]int
		want   []string
	}{
		{"at the allowlist", map[string]int{"a.go": 2, "b.go": 1}, nil},
		{"a new file", map[string]int{"a.go": 2, "b.go": 1, "c.go": 1},
			[]string{"c.go: names gitea 1 times and is not in giteaAllowlist"}},
		{"one more in a listed file", map[string]int{"a.go": 3, "b.go": 1},
			[]string{"a.go: names gitea 3 times, giteaAllowlist allows 2"}},
		{"fewer than listed", map[string]int{"a.go": 1},
			[]string{"a.go: names gitea 1 times, below its giteaAllowlist entry of 2", "b.go: names gitea 0 times"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := checkGitea(tt.counts, allow)
			if len(got) != len(tt.want) {
				t.Fatalf("checkGitea = %q, want %d messages", got, len(tt.want))
			}
			for i, prefix := range tt.want {
				if !strings.HasPrefix(got[i], prefix) {
					t.Errorf("message %d = %q, want it to start %q", i, got[i], prefix)
				}
			}
		})
	}
}
