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
	"strconv"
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
	ci := mustCI(CIGitHubActions)
	protected := AgentProtectedPaths(ci, []string{"Makefile", "orders/Makefile"})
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
	if why := GatedMergeRefusal(ci, "success", map[string]string{"check": "success"},
		VerdictApprove, []string{"orders/Makefile", "orders/AGENTS.md"}, []string{"orders/Makefile", "orders/AGENTS.md"},
		protected); !strings.Contains(why, "orders/AGENTS.md") {
		t.Errorf("GatedMergeRefusal() = %q, want orders/AGENTS.md refused", why)
	}
}

// #756: the ranges an install closes besides the four: IPv4 blocks no public
// site is in, written from their first address. The chart's
// thopus.closedRanges takes the same (its shell test mirrors
// this table).
func TestClosedRanges756(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ entry, err string }{
		{entry: "100.64.0.0/10"},
		{entry: "100.96.0.0/11"},
		{entry: "198.18.0.0/15"},
		{entry: "240.0.0.0/4"},
		{entry: "192.0.0.0/24"},
		{entry: "100.64.0.10/32"},
		{entry: "10.1.0.0/16"}, // closed already
		{entry: "", err: "not an IPv4 address block"},
		{entry: "100.64.0.0", err: "not an IPv4 address block"},
		{entry: "100.64.0/10", err: "not an IPv4 address block"},
		{entry: "100.064.0.0/10", err: "not an IPv4 address block"},
		{entry: "100.64.0.0/33", err: "not an IPv4 address block"},
		{entry: "100.64.0.0/010", err: "not an IPv4 address block"},
		{entry: "fd00::/8", err: "not an IPv4 address block"},
		{entry: "::ffff:100.64.0.0/106", err: "not an IPv4 address block"},
		{entry: "100.64.1.0/10", err: "the block starts at another address; write 100.64.0.0/10"},
		{entry: "8.8.8.0/24", err: "reaches public addresses"},
		{entry: "100.0.0.0/8", err: "reaches public addresses"},
		{entry: "0.0.0.0/0", err: "reaches public addresses"},
		{entry: "10.0.0.0/7", err: "reaches public addresses"},
	} {
		got, err := ClosedRanges([]string{tt.entry})
		if tt.err == "" {
			if err != nil || !slices.Equal(got, []string{tt.entry}) {
				t.Errorf("ClosedRanges(%q) = %v, %v; want it taken", tt.entry, got, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tt.err) || !strings.Contains(err.Error(), strconv.Quote(tt.entry)) {
			t.Errorf("ClosedRanges(%q) error %v, want one that names it and says %q", tt.entry, err, tt.err)
		}
	}
	if got, err := ClosedRanges(nil); err != nil || len(got) != 0 {
		t.Errorf("ClosedRanges(nil) = %v, %v; want none", got, err)
	}
	if _, err := ClosedRanges([]string{"100.64.0.0/10", "1.1.1.1/32"}); err == nil {
		t.Error("ClosedRanges takes a public address after a good entry")
	}
}

// #756: an install's ranges only ever add: whatever they are, the four stay.
func TestPrivateRangesOnlyGrow756(t *testing.T) {
	t.Parallel()
	four := []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16"}
	for _, more := range [][]string{nil, {}, {"100.64.0.0/10"}, {"10.0.0.0/8"}, {"100.64.0.0/10", "100.64.0.0/10", "240.0.0.0/4"}} {
		got := PrivateRanges(more...)
		if len(got) < 4 || !slices.Equal(got[:4], four) {
			t.Errorf("PrivateRanges(%v) = %v, want the four first", more, got)
		}
		for _, r := range more {
			if n := len(slices.DeleteFunc(slices.Clone(got), func(g string) bool { return g != r })); n != 1 {
				t.Errorf("PrivateRanges(%v) = %v, with %s %d times, want once", more, got, r, n)
			}
		}
	}
}

// #756: only GitHub refuses an agent's push that changes a workflow; the other
// hosts stay as they are. What it refuses is protected there anyway.
func TestPersonPathsAreGitHubsWorkflows756(t *testing.T) {
	t.Parallel()
	for _, host := range Hosts() {
		ci, err := HostCI(host)
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		if host == ProviderGitHub {
			want = []string{".github/workflows/"}
		}
		if !slices.Equal(ci.PersonPaths, want) || !slices.Equal(ci.ForAdopted(nil).PersonPaths, want) {
			t.Errorf("%s: PersonPaths = %v, want %v", host, ci.PersonPaths, want)
		}
		for _, p := range ci.PersonPaths {
			if !coveredByAny(PlatformProtectedPaths(ci), p) {
				t.Errorf("%s: %s is not protected", host, p)
			}
		}
	}
}

// #756: the note names every file and what to do, and keeps the agent's why
// within a blocked note's length.
func TestPersonPathsNote756(t *testing.T) {
	t.Parallel()
	person := []string{".github/workflows/"}
	touched := PersonPathsTouched([]string{"main.go", ".github/workflows/check.yaml", ".github/CODEOWNERS",
		".github/workflows/nightly.yaml"}, person)
	if want := []string{".github/workflows/check.yaml", ".github/workflows/nightly.yaml"}; !slices.Equal(touched, want) {
		t.Fatalf("PersonPathsTouched() = %v, want %v", touched, want)
	}
	note := PersonPathsNote(touched, "the tests need\na nightly run. "+strings.Repeat("And more. ", 200))
	for _, want := range []string{"a person must change `.github/workflows/check.yaml` and `.github/workflows/nightly.yaml`",
		"the tests need a nightly run."} {
		if !strings.Contains(note, want) {
			t.Errorf("note lacks %q:\n%s", want, note)
		}
	}
	if len(note) > MaxBlockedNote {
		t.Errorf("note is %d bytes, want at most %d", len(note), MaxBlockedNote)
	}
	if note := PersonPathsNote(touched, ""); strings.Contains(note, "Why") {
		t.Errorf("a note with no reason gives one:\n%s", note)
	}
	if IssueUnseen(note) {
		t.Errorf("the note reads as an issue the agent couldn't see:\n%s", note)
	}
	if PersonPathsTouched([]string{".github/workflows/check.yaml"}, nil) != nil {
		t.Error("a host with no such paths has some touched")
	}
	step := NextTaskStep(TaskFacts{Phase: TaskImplementing, Round: 1, MaxRounds: 3, Run: RunState{Started: true, Done: true,
		Result: &RunResult{Blocked: note}}})
	if step.Action != ActionFail || step.Reason != ReasonBlocked || !strings.Contains(step.Message, ".github/workflows/check.yaml") {
		t.Errorf("round 1 of 3 goes on with %+v, want the Task ended, naming the file", step)
	}
}
