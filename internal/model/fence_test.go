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

package model

import (
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestAgentProtectedPaths(t *testing.T) {
	t.Parallel()
	got := AgentProtectedPaths(giteaActions, []string{"Makefile", ".gitea/", "docs/style/"})
	want := []string{".devcontainer/", ".gitea/", ".thopus.yaml", "Makefile", "docs/style/"}
	if !slices.Equal(got, want) {
		t.Errorf("AgentProtectedPaths() = %v, want %v", got, want)
	}
	if got := AgentProtectedPaths(giteaActions, nil); !slices.Equal(got, PlatformProtectedPaths(giteaActions)) {
		t.Errorf("AgentProtectedPaths(nil) = %v, want the platform's", got)
	}
	other := CI{Name: "other", ProtectedPaths: []string{".other-ci.yml"}}
	want = []string{".devcontainer/", ".other-ci.yml", ".thopus.yaml", "Makefile"}
	if got := AgentProtectedPaths(other, []string{"Makefile"}); !slices.Equal(got, want) {
		t.Errorf("AgentProtectedPaths(other) = %v, want %v", got, want)
	}
}

// A cluster DNS address block (#1257) is one inside the private ranges the
// fences keep HTTPS from; a public resolver or anywhere is not.
func TestPrivateBlock(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		cidr string
		want bool
	}{
		{"169.254.20.10/32", true}, // NodeLocal DNSCache
		{"10.96.0.10/32", true},    // a kube-dns Service address
		{"172.20.0.0/16", true},
		{"10.0.0.0/8", true},
		{"8.8.8.8/32", false},
		{"0.0.0.0/0", false},
		{"10.0.0.0/7", false}, // wider than 10/8
		{"169.254.20.10", false},
		{"fd00::10/128", false},
		{"", false},
	} {
		if got := PrivateBlock(tt.cidr); got != tt.want {
			t.Errorf("PrivateBlock(%q) = %v, want %v", tt.cidr, got, tt.want)
		}
	}
}

func TestNeverPathNamed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ text, want string }{
		{"Add a note to AGENTS.md", "AGENTS.md"},
		{"Add a note to AGENTS.md.", "AGENTS.md"},
		{"- [ ] `AGENTS.md` says to run make check", "AGENTS.md"},
		{"Write ./AGENTS.md", "./AGENTS.md"},
		{"Update AGENTS.md...", "AGENTS.md"},
		{"(see AGENTS.md..)", "AGENTS.md"},
		{"- [ ] `docs/agents/reviewer.md` says so", "docs/agents/reviewer.md"},
		{"Change docs/agents/reviewer.md.", "docs/agents/reviewer.md"},
		{"A new guide in docs/agents", "docs/agents"},
		{"Set the check in .thopus.yaml", ".thopus.yaml"},
		{"First AGENTS.md, then .thopus.yaml", "AGENTS.md"},
		{"Then .thopus.yaml and AGENTS.md", ".thopus.yaml"},
		{"Write docs/project-notes.md", ""},
		{"Add pkg/AGENTS.md for the package", ""},
		{"Keep AGENTS.md.bak", ""},
		{"Keep MY_AGENTS.md", ""},
		{"Read mydocs/agents/x.md", ""},
		{"Read docs/agents-old/x.md", ""},
		{"Write a.thopus.yaml", ""},
		{"Agents read the notes", ""},
	} {
		if got := NeverPathNamed(tc.text); got != tc.want {
			t.Errorf("NeverPathNamed(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestWithoutNeverPaths(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ text, want string }{
		{"Add CI note to `./AGENTS.md`", "Add CI note to a protected file"},
		{"Edit docs/agents/x.md and `.thopus.yaml`.", "Edit a protected file and a protected file."},
		{"Write docs/project-notes.md", "Write docs/project-notes.md"},
	} {
		if got := withoutNeverPaths(tc.text); got != tc.want {
			t.Errorf("withoutNeverPaths(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

// TestFactorySelfProtectedPathsAreTheFence pins the chart catalog's factory-self
// Standard to the fence of docs/plans/done/self-hosting.md, decision 5: its
// protectedPaths are the table's rows, in the table's order (#1890).
func TestFactorySelfProtectedPathsAreTheFence(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(chartValues)
	if err != nil {
		t.Fatal(err)
	}
	var values struct {
		Catalog struct {
			Entries []struct {
				Kind string `yaml:"kind"`
				Name string `yaml:"name"`
				Spec struct {
					SupportedTypes      []string `yaml:"supportedTypes"`
					SupportedFrameworks []string `yaml:"supportedFrameworks"`
					ProtectedPaths      []string `yaml:"protectedPaths"`
				} `yaml:"spec"`
			} `yaml:"entries"`
		} `yaml:"catalog"`
	}
	if err := yaml.Unmarshal(data, &values); err != nil {
		t.Fatalf("%s: %v", chartValues, err)
	}
	want := []string{
		"internal/agentrunner/",
		"internal/modelproxy/",
		"internal/model/fence.go",
		"internal/controller/task_sandbox.go",
		"internal/controller/project_agent_network.go",
		"internal/controller/ci_runner_pod.go",
		"internal/controller/protection.go",
		"internal/adapters/gitea/gitea_agents.go",
		"internal/adapters/github/github_host_agents.go",
		"internal/adapters/github/github_host_rules.go",
		// #296: GitLab's branch rule, which refuses one it can't hold.
		"internal/adapters/gitlab/gitlab_host_rules.go",
		// #299: GitLab's agent tokens, a developer's project access token
		// of one project.
		"internal/adapters/gitlab/gitlab_host_agents.go",
		"dist/chart/",
		"Makefile",
		".golangci.yml",
		".custom-gcl.yml",
		".claude/",
		"CLAUDE.md",
		"GOVERNANCE.md",
		// Spelled apart: the test-packages test reads a string naming the scripts
		// directory in a Go test as a script the test runs (#1523); this one is
		// catalog data.
		"hack" + "/",
	}
	for _, e := range values.Catalog.Entries {
		if e.Kind != "Standard" || e.Name != "factory-self" {
			continue
		}
		if !slices.Equal(e.Spec.ProtectedPaths, want) {
			t.Errorf("factory-self protectedPaths = %v, want decision 5's table %v", e.Spec.ProtectedPaths, want)
		}
		if !slices.Equal(e.Spec.SupportedFrameworks, []string{"go-kubebuilder"}) {
			t.Errorf("factory-self supportedFrameworks = %v, want [go-kubebuilder]", e.Spec.SupportedFrameworks)
		}
		if !slices.Equal(e.Spec.SupportedTypes, []string{"operator"}) {
			t.Errorf("factory-self supportedTypes = %v, want [operator]", e.Spec.SupportedTypes)
		}
		return
	}
	t.Fatalf("%s has no Standard factory-self", chartValues)
}

// #292: the files a change touches that protected paths name.
func TestProtectedTouched292(t *testing.T) {
	t.Parallel()
	got := ProtectedTouched([]string{"a.go", "AGENTS.md", "docs/x.md", ".claude/agents/r.md"},
		[]string{"AGENTS.md", ".claude/", "*.lock"})
	if strings.Join(got, " ") != "AGENTS.md .claude/agents/r.md" {
		t.Errorf("touched %v", got)
	}
}

// #660: a Unit's guides in its folder are out of every agent's reach, as the
// root's are: no proposal carries a change to one, whatever a Standard change
// is allowed, and its gated merge is refused. An app's own file of the same
// name, in no protected path, stays the app's.
func TestGuidesInAFolderAreNeverChanged660(t *testing.T) {
	t.Parallel()
	protected := AgentProtectedPaths(giteaActions, []string{"Makefile", "orders/Makefile"})
	for _, p := range FolderProtectedPaths() {
		protected = append(protected, "orders/"+p)
	}
	guides := []string{"orders/AGENTS.md", "orders/docs/agents/reviewer.md", "orders/.thopus.yaml",
		"orders/.claude/settings.json", "orders/CLAUDE.md", "orders/.mcp.json"}
	for _, allowed := range [][]string{nil, {"orders/Makefile"}, guides, {"orders/"}} {
		if got := SplitChange(guides, protected, allowed, true); !slices.Equal(got.Refused, guides) {
			t.Errorf("SplitChange(allowed %v) = %+v, want them all refused", allowed, got)
		}
	}
	got := SplitChange([]string{"orders/docs/style/go.md", "orders/Makefile", "orders/pkg/AGENTS.md"}, protected, nil, true)
	if !slices.Equal(got.Proposal, []string{"orders/docs/style/go.md", "orders/Makefile"}) ||
		!slices.Equal(got.Task, []string{"orders/pkg/AGENTS.md"}) {
		t.Errorf("SplitChange() = %+v, want the style guide proposed and the app's own file the Task's", got)
	}
	if why := GatedMergeRefusal(giteaActions, "success", map[string]string{"check / check (pull_request)": "success"},
		VerdictApprove, []string{"orders/Makefile", "orders/AGENTS.md"}, []string{"orders/Makefile", "orders/AGENTS.md"},
		protected); !strings.Contains(why, "orders/AGENTS.md") {
		t.Errorf("GatedMergeRefusal() = %q, want orders/AGENTS.md refused", why)
	}
}
