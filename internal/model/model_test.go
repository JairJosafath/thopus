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
	"errors"
	"slices"
	"testing"
	"time"
)

func entry(side, name string, types ...string) CatalogEntry {
	return CatalogEntry{Side: side, Name: name, SupportedTypes: types, TemplateRef: "v1.0.0"}
}

func TestCheckChoices(t *testing.T) {
	t.Parallel()
	fastapi := entry(SideFramework, "python-fastapi", TypeService)
	small := entry(SideCompute, "small", TypeService, TypeWorker, TypeJob)
	manifests := entry(SideDeployment, "k8s-manifests", TypeService, TypeWorker)
	postgres := entry(SideConnector, "postgres", TypeService, TypeWorker, TypeJob)

	tests := []struct {
		name    string
		typ     string
		entries []CatalogEntry
		want    string
	}{
		{"all support service", TypeService, []CatalogEntry{fastapi, small, manifests, postgres}, ""},
		{"framework rejects static-site", TypeStaticSite, []CatalogEntry{fastapi},
			"python-fastapi does not support static-site"},
		{"several reject", TypeStaticSite, []CatalogEntry{fastapi, small, manifests},
			"python-fastapi, small and k8s-manifests do not support static-site"},
		{"connector reached through a relationship rejects", TypeJob, []CatalogEntry{small, postgres, manifests},
			"k8s-manifests does not support job"},
		{"no entries", TypeWorker, nil, ""},
		{"a Domain supports no type and is skipped", TypeService,
			[]CatalogEntry{fastapi, small, manifests, postgres, entry(SideDomain, "webshop")}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := CheckChoices(tt.typ, tt.entries)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("CheckChoices() = %v, want nil", err)
				}
				return
			}
			if _, ok := errors.AsType[*ChoiceError](err); !ok {
				t.Fatalf("CheckChoices() = %v, want *ChoiceError", err)
			}
			if err.Error() != tt.want {
				t.Errorf("message = %q, want %q", err.Error(), tt.want)
			}
		})
	}
}

func TestConnectorsAddedAfterScaffold(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		scaffolded bool
		named      []string
		applied    []string
		want       []string
	}{
		{name: "not scaffolded yet", named: []string{"postgres"}},
		{name: "every one applied", scaffolded: true, named: []string{"postgres"}, applied: []string{"postgres"}},
		{name: "one added after, sorted and once", scaffolded: true, named: []string{"redis", "postgres", "kafka", "redis"},
			applied: []string{"postgres"}, want: []string{"kafka", "redis"}},
		{name: "one taken away since is no concern", scaffolded: true, applied: []string{"postgres"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ConnectorsAddedAfterScaffold(tt.scaffolded, tt.named, tt.applied); !slices.Equal(got, tt.want) {
				t.Errorf("ConnectorsAddedAfterScaffold() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSummary(t *testing.T) {
	t.Parallel()
	tests := []struct {
		ready, total, sessions int
		want                   string
	}{
		{3, 4, 2, "3 of 4 units Ready, 2 active sessions"},
		{1, 1, 1, "1 of 1 unit Ready, 1 active session"},
		{0, 0, 0, "0 of 0 units Ready, 0 active sessions"},
	}
	for _, tt := range tests {
		if got := Summary(tt.ready, tt.total, tt.sessions); got != tt.want {
			t.Errorf("Summary(%d, %d, %d) = %q, want %q", tt.ready, tt.total, tt.sessions, got, tt.want)
		}
	}
}

func TestSessionFreshness(t *testing.T) {
	t.Parallel()
	created := time.Date(2026, 9, 30, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name          string
		heartbeat     time.Time
		now           time.Time
		wantStale     bool
		wantRemaining time.Duration
	}{
		{"fresh heartbeat", created.Add(time.Minute), created.Add(90 * time.Second), false, 90 * time.Second},
		{"exactly at the window", created, created.Add(DefaultStaleAfter), true, 0},
		{"long gone", created, created.Add(time.Hour), true, 0},
		{"no heartbeat yet counts from creation", time.Time{}, created.Add(30 * time.Second), false, 90 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stale, remaining := SessionFreshness(tt.heartbeat, created, tt.now, DefaultStaleAfter)
			if stale != tt.wantStale || remaining != tt.wantRemaining {
				t.Errorf("SessionFreshness() = (%v, %v), want (%v, %v)", stale, remaining, tt.wantStale, tt.wantRemaining)
			}
		})
	}
}

func TestScaffoldHistory(t *testing.T) {
	t.Parallel()
	const unit = "shop/orders-api"
	tests := []struct {
		name       string
		commits    int
		initialFor string
		adopt      bool
		want       ExistingHistory
	}{
		{"a new repository is scaffolded", 0, "", false, HistoryEmpty},
		{"our own initial commit is recovered", 1, unit, false, HistoryRecover},
		{"one commit we didn't make is foreign", 1, "", false, HistoryForeign},
		{"another Unit's initial commit is foreign", 1, "shop/billing-api", false, HistoryForeign},
		{"a second commit after ours is foreign", 2, unit, false, HistoryForeign},
		{"two commits we didn't make are foreign", 2, "", false, HistoryForeign},
		// #1888: spec.adopt takes over whatever history there is.
		{"an adopted repository with commits is adopted", 2, "", true, HistoryAdopt},
		{"an adopted repository with one foreign commit is adopted", 1, "", true, HistoryAdopt},
		{"an adopted repository holding our own initial commit is adopted, not recovered", 1, unit, true, HistoryAdopt},
		{"an adopted repository with no commits has nothing to adopt", 0, "", true, HistoryNothingToAdopt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ScaffoldHistory(tt.commits, tt.initialFor, unit, tt.adopt); got != tt.want {
				t.Errorf("ScaffoldHistory(%d, %q, adopt=%t) = %v, want %v", tt.commits, tt.initialFor, tt.adopt, got, tt.want)
			}
		})
	}
}

// thopus scaffold and thopus status read a repository whose first commit is
// the Unit's scaffold as scaffolded however many commits followed it:
// a Task's merged pull request or a thopus update made them refuse it as
// "has commits thopus didn't make".
func TestScaffoldedHistoryAfterAMerge(t *testing.T) {
	t.Parallel()
	const unit = "shop/orders-api"
	tests := []struct {
		name        string
		commits     int
		scaffoldFor string
		adopt       bool
		want        ExistingHistory
	}{
		{"a new repository is scaffolded", 0, "", false, HistoryEmpty},
		{"our scaffold alone is scaffolded", 1, unit, false, HistoryRecover},
		{"our scaffold and a merge after it are scaffolded", 2, unit, false, HistoryRecover},
		{"our scaffold and many commits after it are scaffolded", 1000, unit, false, HistoryRecover},
		{"a history holding no scaffold is foreign", 3, "", false, HistoryForeign},
		{"another Unit's scaffold is foreign", 2, "shop/billing-api", false, HistoryForeign},
		{"an adopted repository holding our scaffold is adopted", 2, unit, true, HistoryAdopt},
		{"an adopted repository with no commits has nothing to adopt", 0, "", true, HistoryNothingToAdopt},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ScaffoldedHistory(tt.commits, tt.scaffoldFor, unit, tt.adopt); got != tt.want {
				t.Errorf("ScaffoldedHistory(%d, %q, adopt=%t) = %v, want %v", tt.commits, tt.scaffoldFor, tt.adopt,
					got, tt.want)
			}
		})
	}
}

func TestCheckStandard(t *testing.T) {
	t.Parallel()
	standard := CatalogEntry{Side: SideStandard, Name: "strict-standard", SupportedFrameworks: []string{"go-cli"}}
	tests := []struct {
		name      string
		framework string
		standard  *CatalogEntry
		want      string
	}{
		{"no standard", "python-fastapi", nil, ""},
		{"listed framework", "go-cli", &standard, ""},
		{"unlisted framework", "python-fastapi", &standard, "strict-standard does not support python-fastapi"},
		{"#97: no framework, as an adoption may name none", "", &standard,
			"strict-standard supports only the Frameworks it lists, and the Unit names no frameworkRef"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := CheckStandard(tt.framework, tt.standard)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("CheckStandard() = %v, want nil", err)
				}
				return
			}
			if _, ok := errors.AsType[*FitError](err); !ok {
				t.Fatalf("CheckStandard() = %v, want *FitError", err)
			}
			if err.Error() != tt.want {
				t.Errorf("message = %q, want %q", err.Error(), tt.want)
			}
		})
	}
}

func TestCheckWiring(t *testing.T) {
	t.Parallel()
	framework := CatalogEntry{Side: SideFramework, Name: "aws-lambda-ts", SupportedTypes: []string{TypeFunction}}
	dynamodb := CatalogEntry{Side: SideConnector, Name: "dynamodb", WiredBy: []string{"aws-lambda-ts", "aws-lambda-go"}}
	postgres := CatalogEntry{Side: SideConnector, Name: "postgres"}
	tests := []struct {
		name      string
		framework string
		entries   []CatalogEntry
		want      string
	}{
		{"no connector", "python-fastapi", []CatalogEntry{framework}, ""},
		{"wiredBy unset", "python-fastapi", []CatalogEntry{framework, postgres}, ""},
		{"framework inside wiredBy", "aws-lambda-go", []CatalogEntry{framework, postgres, dynamodb}, ""},
		{"framework outside wiredBy", "python-fastapi", []CatalogEntry{framework, postgres, dynamodb},
			"dynamodb is not wired by python-fastapi, only by aws-lambda-ts and aws-lambda-go"},
		{"only connectors are checked", "python-fastapi",
			[]CatalogEntry{{Side: SideStandard, Name: "aws-standard", WiredBy: []string{"aws-lambda-ts"}}}, ""},
		{"no Framework, an adopted repository's (#60): nothing is wired", "", []CatalogEntry{postgres, dynamodb}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := CheckWiring(tt.framework, tt.entries)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("CheckWiring() = %v, want nil", err)
				}
				return
			}
			wiring, ok := errors.AsType[*WiringError](err)
			if !ok {
				t.Fatalf("CheckWiring() = %v, want *WiringError", err)
			}
			if wiring.Connector != "dynamodb" || wiring.Framework != tt.framework {
				t.Errorf("WiringError = %+v, want Connector dynamodb and Framework %s", wiring, tt.framework)
			}
			if err.Error() != tt.want {
				t.Errorf("message = %q, want %q", err.Error(), tt.want)
			}
		})
	}
}

func TestClusterNamespace(t *testing.T) {
	t.Parallel()
	tests := []struct {
		host string
		want string
		ok   bool
	}{
		{"gitea.gitea.svc.cluster.local", "gitea", true},
		{"gitea.git-host.svc", "git-host", true},
		{"gitea.example.com", "", false},
		{"localhost", "", false},
	}
	for _, tt := range tests {
		got, ok := ClusterNamespace(tt.host)
		if got != tt.want || ok != tt.ok {
			t.Errorf("ClusterNamespace(%q) = %q, %v; want %q, %v", tt.host, got, ok, tt.want, tt.ok)
		}
	}
}

func TestTouchedPaths(t *testing.T) {
	t.Parallel()
	protected := []string{".gitea/", "Makefile"}
	tests := []struct {
		changed []string
		want    []string
	}{
		{[]string{"cmd/main.go", "README.md"}, nil},
		{[]string{".gitea/workflows/check.yaml", "cmd/a.go"}, []string{".gitea/workflows/check.yaml"}},
		{[]string{"Makefile"}, []string{"Makefile"}},
		{[]string{"Makefile.local", "tools/Makefile", ".gitea"}, nil},
	}
	for _, tt := range tests {
		if got := TouchedPaths(tt.changed, protected); !slices.Equal(got, tt.want) {
			t.Errorf("TouchedPaths(%v) = %v, want %v", tt.changed, got, tt.want)
		}
	}
}

func TestBaseState(t *testing.T) {
	t.Parallel()
	const pr, push = "check / check (pull_request)", "check / check (push)"
	tests := []struct {
		name     string
		required []string
		state    string
		contexts map[string]string
		want     string
	}{
		{name: "green", required: []string{"check*"}, state: "success", contexts: map[string]string{push: "success"},
			want: "success"},
		{name: "no status yet", required: []string{"check*"}, want: ""},
		{name: "only skipped checks", required: []string{"check*"}, contexts: map[string]string{push: "skipped"}, want: ""},
		{name: "no check matches", required: []string{"check*"}, state: "failure",
			contexts: map[string]string{"lint / lint (push)": "failure"}, want: ""},
		{name: "red", required: []string{"check*"}, state: "failure",
			contexts: map[string]string{push: "failure", "lint / lint (push)": "success"}, want: "failure"},
		{name: "errored", required: []string{"check*"}, state: "error", contexts: map[string]string{push: "error"},
			want: "failure"},
		{name: "red beats pending", required: []string{"check*"}, state: "failure",
			contexts: map[string]string{push: "failure", pr: "pending"}, want: "failure"},
		{name: "pending", required: []string{"check*"}, state: "pending",
			contexts: map[string]string{push: "pending", pr: "success"}, want: "pending"},
		{name: "a skipped check next to a passing one", required: []string{"check*"}, state: "success",
			contexts: map[string]string{push: "success", pr: "skipped"}, want: "success"},
		{name: "no required checks: the combined state", state: "failure", contexts: map[string]string{push: "failure"},
			want: "failure"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := BaseState(tt.required, tt.state, tt.contexts); got != tt.want {
				t.Errorf("BaseState(%v, %q, %v) = %q, want %q", tt.required, tt.state, tt.contexts, got, tt.want)
			}
		})
	}
}

func TestUnpassedChecks(t *testing.T) {
	t.Parallel()
	const pr, push = "check / check (pull_request)", "check / check (push)"
	tests := []struct {
		name     string
		contexts map[string]string
		want     []string
	}{
		{name: "a passing check", contexts: map[string]string{pr: "success"}},
		{name: "a skipped push check next to a passing one", contexts: map[string]string{pr: "success", push: "skipped"}},
		{name: "only skipped checks", contexts: map[string]string{pr: "skipped", push: "skipped"}, want: []string{"check*"}},
		{name: "no checks", want: []string{"check*"}},
		{name: "no check matches", contexts: map[string]string{"CI / check (pull_request)": "success"}, want: []string{"check*"}},
		{name: "a pending match", contexts: map[string]string{pr: "success", push: "pending"}, want: []string{"check*"}},
		{name: "a failed match", contexts: map[string]string{pr: "success", push: "failure"}, want: []string{"check*"}},
		{name: "an errored match", contexts: map[string]string{pr: "error", push: "skipped"}, want: []string{"check*"}},
		{name: "a warning match", contexts: map[string]string{pr: "success", push: "warning"}, want: []string{"check*"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := UnpassedChecks([]string{"check*"}, tt.contexts); !slices.Equal(got, tt.want) {
				t.Errorf("UnpassedChecks(%v) = %v, want %v", tt.contexts, got, tt.want)
			}
		})
	}
}

func TestMatchGlob(t *testing.T) {
	t.Parallel()
	tests := []struct {
		pattern, s string
		want       bool
	}{
		{"check*", "check / check (pull_request)", true},
		{"check*", "check", true},
		{"check*", "CI / check (pull_request)", false},
		{"*check*", "CI / check (pull_request)", true},
		{"check / *(push)", "check / check (pull_request)", false},
		{"a*a", "a", false},
		{"check", "check", true},
		{"check", "checks", false},
	}
	for _, tt := range tests {
		if got := matchGlob(tt.pattern, tt.s); got != tt.want {
			t.Errorf("matchGlob(%q, %q) = %v, want %v", tt.pattern, tt.s, got, tt.want)
		}
	}
}
