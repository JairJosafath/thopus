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
	"strings"
	"testing"
	"time"
)

func TestNextAgentLeft985(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		facts AgentLeftFacts
		after time.Duration
		want  AgentLeftStep
	}{
		{"a slip is waited for", AgentLeftFacts{Phase: TaskImplementing}, 4 * time.Minute, AgentLeftWait},
		{"and ends at the grace", AgentLeftFacts{Phase: TaskImplementing}, 5 * time.Minute, AgentLeftEnd},
		{"as does one not started", AgentLeftFacts{Phase: TaskPending}, 5 * time.Minute, AgentLeftEnd},
		{"an answer from before the drop is taken", AgentLeftFacts{Phase: TaskImplementing, Answered: true},
			time.Hour, AgentLeftGoOn},
		{"what waits for its checks goes on", AgentLeftFacts{Phase: TaskChecking}, time.Hour, AgentLeftGoOn},
		{"what waits for a person goes on", AgentLeftFacts{Phase: TaskAwaitingApproval}, time.Hour, AgentLeftGoOn},
		{"without its Agent nothing does", AgentLeftFacts{Phase: TaskChecking, Stuck: true}, time.Hour, AgentLeftEnd},
		{"after the same grace", AgentLeftFacts{Phase: TaskChecking, Stuck: true}, time.Minute, AgentLeftWait},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := tt.facts
			f.Since, f.Grace, f.Now = since, 5*time.Minute, since.Add(tt.after)
			if got := NextAgentLeft(f); got != tt.want {
				t.Errorf("NextAgentLeft() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestAgentLeftEnds985(t *testing.T) {
	t.Parallel()
	const free = " This doesn't count as a try."
	spot := NamedSpot{Spot: SpotSpecWriter, Agent: "laptop"}
	begin := "No Crew of Unit api names Agent laptop as its spec writer any more, so its work ended here."
	tests := []struct {
		name, pull, branch string
		again              bool
		want               string
	}{
		{"a pull request, again", "https://git/pulls/3", "task/api-1", true,
			" Its pull request https://git/pulls/3 stays, and the agent the Crew names now goes on from there."},
		{"a branch, again", "", "task/api-1", true,
			" What it pushed stays on branch task/api-1, and the agent the Crew names now goes on from there."},
		{"nothing, again", "", "", true, " The Crew starts it again with the agent it names now."},
		{"a branch, nobody named", "", "task/api-1", false,
			" What it pushed stays on branch task/api-1, for the next try to go on from."},
		{"nothing, nobody named", "", "", false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := AgentLeftEnds("api", spot, tt.pull, tt.branch, tt.again); got != begin+tt.want+free {
				t.Errorf("AgentLeftEnds() = %q, want %q", got, begin+tt.want+free)
			}
		})
	}
}

func TestLeftBranch985(t *testing.T) {
	t.Parallel()
	left := LeftTry{Name: "api-1", Created: 10, Left: true, Branch: "task/api-1"}
	tests := []struct {
		name  string
		tries []LeftTry
		want  string
	}{
		{"the try its agent left", []LeftTry{left}, "api-1"},
		{"none", nil, ""},
		{"one that pushed nothing", []LeftTry{{Name: "api-1", Created: 10, Left: true}}, ""},
		{"an older one, once another try had its go", []LeftTry{left, {Name: "api-1-2", Created: 20,
			Branch: "task/api-1-2"}}, ""},
		{"the Task itself and later ones don't count", []LeftTry{left, {Name: "api-1-3", Created: 30},
			{Name: "api-1-4", Created: 40}}, "api-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := LeftBranch("api-1-3", 30, tt.tries)
			if ok != (tt.want != "") || ok && got.Name != tt.want {
				t.Errorf("LeftBranch() = %+v, %v, want %q", got, ok, tt.want)
			}
		})
	}
}

func TestCostsNoTry985(t *testing.T) {
	t.Parallel()
	for reason, want := range map[string]bool{ReasonAgentLeftCrew: true, ReasonRunnerLost: true, ReasonFailed: false} {
		if got := CostsNoTry(reason); got != want {
			t.Errorf("CostsNoTry(%s) = %v, want %v", reason, got, want)
		}
	}
}

// #985: the operator's ended for a left Agent closes the run while its claim
// holds, where one for silence is too early to count; and a session of the
// left Agent then has nothing to answer.
func TestEndLeftClosesALiveClaim985(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	offer, err := OutsideTurnMarker("api-1", 1, "api-1-r1-implement", RoleImplementer, "laptop", "dev",
		ClaimLease, ClaimGrace)
	if err != nil {
		t.Fatal(err)
	}
	claim, err := SessionMarker(MarkerClaim, "s1")
	if err != nil {
		t.Fatal(err)
	}
	for why, closed := range map[string]bool{EndLeft: true, EndSilent: false} {
		ended, err := EndedMarker(why)
		if err != nil {
			t.Fatal(err)
		}
		comments := []HostComment{{ID: 1, Author: "operator", Created: at, Body: offer},
			{ID: 2, Author: "dev", Created: at.Add(time.Minute), Body: claim},
			{ID: 3, Author: "operator", Created: at.Add(2 * time.Minute), Body: ended}}
		if got := ReadOutsideOffer(comments, "operator", "dev").Claim.Closed; got != closed {
			t.Errorf("a claim held, ended for %s: closed %v, want %v", why, got, closed)
		}
		comments[2].Author = "dev"
		if ReadOutsideOffer(comments, "operator", "dev").Claim.Closed {
			t.Errorf("ended for %s by the account itself closed the run", why)
		}
	}
}

func TestOfferOnBranch985(t *testing.T) {
	t.Parallel()
	line, err := OutsideTurnMarker("api-1-2", 1, "api-1-2-r1-implement", RoleImplementer, "laptop", "Dev",
		ClaimLease, ClaimGrace)
	if err != nil {
		t.Fatal(err)
	}
	for branch, want := range map[string]string{"task/api-1": "task/api-1", "task/api-1-2": "task/api-1-2",
		"": "task/api-1-2"} {
		on, err := OnBranch(line, "api-1-2", branch)
		if err != nil {
			t.Fatal(err)
		}
		if named := strings.Contains(on, "branch="); named != (branch == "task/api-1") {
			t.Errorf("OnBranch(%q) = %q", branch, on)
		}
		comments := []HostComment{{Author: "operator", Body: on}, {Author: "stranger",
			Body: strings.Replace(line, "account=Dev", "account=other", 1)}}
		if got := ReadOutsideOffer(comments, "operator", "dev"); got.Branch() != want || !got.Named {
			t.Errorf("the offer on %q reads back branch %q, named %v; want %q", branch, got.Branch(), got.Named, want)
		}
		if got := OfferedAccounts(comments, "", "Operator"); len(got) != 1 || got[0] != "dev" {
			t.Errorf("OfferedAccounts() = %v, want dev alone", got)
		}
	}
	if _, err := OnBranch("no marker", "api-1-2", "task/api-1"); err == nil {
		t.Error("OnBranch took a line that is no marker")
	}
}
