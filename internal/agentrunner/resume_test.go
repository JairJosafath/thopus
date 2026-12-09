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

package agentrunner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// Step 5 of docs/plans/done/harness-choice.md (#553): under lean, a fix or
// send-back session resumes the round's session with only the failure.

// resumingClaude is the stand-in Claude Code in the "fix", "fix-blocked"
// and "fix-forgets" modes. It writes its arguments to args-n.txt. Session 1
// leaves crop.go and answers, with a blocked note in "fix-blocked"; a later
// one leaves FIXED, which the tests' checks look for, and answers. In
// "fix-forgets" a --resume finds no conversation, as Claude Code says when it
// has no transcript of the session.
func resumingClaude(mode string, n int) int {
	dir := os.Getenv(standInClaudeDir)
	_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("args-%d.txt", n)), []byte(strings.Join(os.Args[1:], "\n")), 0o600)
	if mode == "fix-forgets" && slices.Contains(os.Args, "--resume") {
		fmt.Fprintln(os.Stderr, "Error: No conversation found with session ID: "+os.Args[slices.Index(os.Args, "--resume")+1])
		return 1
	}
	file, answer := "FIXED", "Fixed."
	if n == 1 {
		file, answer = "crop.go", "Cropped."
		if mode == "fix-blocked" {
			answer = "Looked at the tests.\n" + model.BlockedPrefix + " the check fails before any change."
		}
	}
	_ = os.WriteFile(file, []byte("done\n"), 0o600)
	result, _ := json.Marshal(map[string]any{"type": "result", "subtype": "success", "is_error": false,
		"result": answer, "total_cost_usd": 0.01})
	fmt.Println(string(result))
	return 0
}

// sessionArgs reads the arguments the stand-in's session n ran with.
func sessionArgs(t *testing.T, log string, n int) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(log, fmt.Sprintf("args-%d.txt", n)))
	if err != nil {
		t.Fatalf("session %d: %v", n, err)
	}
	return strings.Split(string(data), "\n")
}

// flagValue is the value of flag in args, "" without it.
func flagValue(args []string, flag string) string {
	if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
		return args[i+1]
	}
	return ""
}

// Checks of the tests: passesOnBase fails once crop.go is there until FIXED
// is, silently; failsOnBase fails, with output, until FIXED is there.
var (
	passesOnBase = []string{"sh", "-c", "test ! -e crop.go || test -e FIXED"}
	failsOnBase  = []string{"sh", "-c", "if [ ! -e FIXED ]; then echo 'download: 404 Not Found'; exit 1; fi"}
)

func TestLaterSessionsOfARound(t *testing.T) {
	t.Parallel()
	fixAlone := `"sh -c test ! -e crop.go || test -e FIXED" fails. Fix every failure, then run it again until it passes. Output:` + "\n"
	sentBackAlone := `You stopped with a "Blocked:" line. "sh -c if [ ! -e FIXED ]; then echo 'download: 404 Not Found'; exit 1; fi" ` +
		"fails on main in this workspace too, before any change:\ndownload: 404 Not Found\n" +
		"It was green in CI when this Task started, so that is not a reason to block the issue: CI runs the check " +
		`and decides it. Do the issue now, going on from what the working tree holds, and end your summary with a "Blocked:" ` +
		"line again only if something else blocks it."
	tests := []struct {
		name, approach, mode string
		check                []string
		// resumed means session 2 resumes session 1 and is told want alone;
		// else it is a fresh session whose prompt is the round's, then
		// fresh. A forgotten session (session 2 failed to resume) makes
		// session 3 that fresh one.
		resumed bool
		want    string
		fresh   string
		forgot  bool
	}{
		{name: "lean fix: the failure alone", approach: model.ApproachLean, mode: "fix", check: passesOnBase,
			resumed: true, want: fixAlone},
		{name: "default fix: a fresh session with the round's prompt", approach: model.ApproachDefault, mode: "fix",
			check: passesOnBase, fresh: "\n\n---\n\nAn earlier session in this workspace worked on the task above. " + fixAlone},
		{name: "unset is the default", mode: "fix", check: passesOnBase,
			fresh: "\n\n---\n\nAn earlier session in this workspace worked on the task above. " + fixAlone},
		{name: "lean send-back: why alone", approach: model.ApproachLean, mode: "fix-blocked", check: failsOnBase,
			resumed: true, want: sentBackAlone},
		{name: "default send-back: a fresh session with the round's prompt and its answer",
			approach: model.ApproachDefault, mode: "fix-blocked", check: failsOnBase,
			fresh: "worked on the task above and stopped with a \"Blocked:\" line. Its answer:\nLooked at the tests."},
		{name: "lean, the session forgotten: a fresh one", approach: model.ApproachLean, mode: "fix-forgets",
			check: passesOnBase, forgot: true,
			fresh: "\n\n---\n\nAn earlier session in this workspace worked on the task above. " + fixAlone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			url := bareRepo(t, map[string]string{"README.md": "hi\n"})
			agent, log := standInAgent(t, tt.mode)
			agent.SessionIDs = true
			job := testJob(t, url, RoleImplement, 1, tt.check...)
			job.Approach = tt.approach
			result := Run(context.Background(), job, agent, t.TempDir())
			if result.Error != "" || result.Commit == "" || result.Blocked != "" {
				t.Fatalf("Run() = %+v, want a pushed commit", result)
			}
			sent := prompts(t, log)
			first := sessionArgs(t, log, 1)
			id := flagValue(first, "--session-id")
			if id == "" || slices.Contains(first, "--resume") {
				t.Fatalf("the round's session ran with %q, want a fresh one with an ID", first)
			}
			second := sessionArgs(t, log, 2)
			if tt.resumed || tt.forgot {
				if got := flagValue(second, "--resume"); got != id || slices.Contains(second, "--session-id") {
					t.Errorf("session 2 ran with %q, want --resume %s", second, id)
				}
			}
			if tt.resumed {
				if len(sent) != 2 || sent[1] != tt.want {
					t.Errorf("the resumed session's prompt = %q, want %q alone", sent[1:], tt.want)
				}
				return
			}
			n := 2
			if tt.forgot {
				n = 3
			}
			fresh := sessionArgs(t, log, n)
			if slices.Contains(fresh, "--resume") || flagValue(fresh, "--session-id") == "" ||
				flagValue(fresh, "--session-id") == id {
				t.Errorf("session %d ran with %q, want a fresh session with an ID of its own", n, fresh)
			}
			if len(sent) != n || !strings.HasPrefix(sent[n-1], strings.TrimRight(sent[0], "\n")) ||
				!strings.Contains(sent[n-1], tt.fresh) {
				t.Errorf("session %d's prompt = %q, want the round's prompt %q, then %q", n, sent[n-1:], sent[0], tt.fresh)
			}
		})
	}
}

func TestRoundSession(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		approach  string
		resumable bool
		id        string
		handoffs  int
		want      string
	}{
		{name: "lean resumes the newest session", approach: model.ApproachLean, resumable: true, id: "s1", want: "s1"},
		{name: "default starts fresh", approach: model.ApproachDefault, resumable: true, id: "s1"},
		{name: "an agent that can't resume starts fresh", approach: model.ApproachLean, id: "s1"},
		{name: "no session yet, as at a checkpoint's check", approach: model.ApproachLean, resumable: true},
		{name: "a session handed off for size: fresh", approach: model.ApproachLean, resumable: true, id: "s2",
			handoffs: 1},
		{name: "an unknown approach starts fresh", approach: "fat", resumable: true, id: "s1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			log := &sessionLog{}
			if tt.id != "" {
				log.started(tt.id)
			}
			for range tt.handoffs {
				log.handedOff()
			}
			p := &runProgress{resumable: tt.resumable, sessions: log}
			if got := p.roundSession(Job{Approach: tt.approach}); got != tt.want {
				t.Errorf("roundSession() = %q, want %q", got, tt.want)
			}
		})
	}
}
