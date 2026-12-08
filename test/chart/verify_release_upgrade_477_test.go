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

package chart

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestVerifyReleaseUpgradesNoInstallAcrossAnAPIBreak runs Verify Release's
// plan on a stub hack/previous-release.sh, with the repository's
// hack/upgrade-break.sh and test/compat/breaks.txt. v0.33.0 replaced the C4
// kinds with no migration, by the owner's word, so no v0.32.0 install
// upgrades to it: its check upgraded one all the same and failed on Crew
// orders-cli, whose reference to its Container the new schema drops (#477). The plan
// checks no upgrade across the break, and says why; it still checks one
// from the break on, and a from given by hand as given.
func TestVerifyReleaseUpgradesNoInstallAcrossAnAPIBreak(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..")
	workflow := readFile(t, root, ".github", "workflows", "verify-release.yml")
	var plan string
	for _, s := range workflowSteps(t, workflow, "plan") {
		if strings.Contains(s.Run, "hack/previous-release.sh") {
			plan = s.Run
		}
	}
	if plan == "" {
		t.Fatal("Verify Release's plan job has no step that runs hack/previous-release.sh")
	}

	dir := t.TempDir()
	write := func(path, content string, mode os.FileMode) {
		t.Helper()
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("plan.sh", plan, 0o600)
	write("hack/upgrade-break.sh", readFile(t, root, "hack", "upgrade-break.sh"), 0o700)
	write("test/compat/breaks.txt", readFile(t, root, "test", "compat", "breaks.txt"), 0o600)
	// The previous release is $STUB_PREV; none was skipped.
	write("hack/previous-release.sh", `#!/usr/bin/env bash
[ "$1" = --skipped ] || printf '%s\n' "$STUB_PREV"
`, 0o700)

	cases := []struct {
		tag, prev, from string
		upgrade         string // the release the upgrade check starts from; empty for none
		says            string
	}{
		{"v0.33.0", "v0.32.0", "", "", "v0.33.0 has no upgrade path from v0.32.0: v0.33.0 broke the API"},
		{"v0.33.1", "v0.33.0", "", "v0.33.0", "v0.33.1 upgrades from v0.33.0"},
		{"v0.34.0", "v0.33.1", "", "v0.33.1", "v0.34.0 upgrades from v0.33.1"},
		{"v0.32.0", "v0.31.0", "", "v0.31.0", "v0.32.0 upgrades from v0.31.0"},
		{"v0.33.0", "v0.32.0", "v0.32.0", "v0.32.0", "v0.33.0 upgrades from v0.32.0"},
		{"v0.33.0", "v0.32.0", "v0.33.0", "v0.33.0", "v0.33.0 upgrades from v0.33.0"},
		{"v0.1.0", "", "", "", "v0.1.0 is the first release"},
	}
	for _, c := range cases {
		t.Run(c.tag+"/from="+c.prev+c.from, func(t *testing.T) {
			t.Parallel()

			out := filepath.Join(t.TempDir(), "output")
			summary := filepath.Join(t.TempDir(), "summary")
			cmd := exec.Command("bash", "-e", "plan.sh")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "TAG="+c.tag, "FROM_INPUT="+c.from, "STUB_PREV="+c.prev,
				"GITHUB_OUTPUT="+out, "GITHUB_STEP_SUMMARY="+summary)
			log, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("the plan failed: %v\n%s", err, log)
			}
			if !strings.Contains(string(log), c.says) {
				t.Errorf("the plan doesn't say %q\n%s", c.says, log)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			var checks []struct{ Check, From string }
			for line := range strings.SplitSeq(string(data), "\n") {
				if v, ok := strings.CutPrefix(line, "checks="); ok {
					if err := json.Unmarshal([]byte(v), &checks); err != nil {
						t.Fatalf("checks=%s: %v", v, err)
					}
				}
			}
			upgrade := ""
			for _, ch := range checks {
				if ch.Check == "upgrade" {
					upgrade = ch.From
				}
			}
			if upgrade != c.upgrade {
				t.Errorf("tag %s, previous %q, from %q: the upgrade check starts from %q; want %q\n%s",
					c.tag, c.prev, c.from, upgrade, c.upgrade, log)
			}
			if len(checks) < 2 {
				t.Errorf("the plan checks %v; want install and multinode always", checks)
			}
		})
	}
}
