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

package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const pinned = "actions/checkout@de0fac2e4500dabe0009e67214ff5f5447ce83dd"

// rendered is a workflow with what the templates' have: a container, a job's
// env, a step's, conditions, variables, secrets and an earlier job's output.
const rendered = `name: check
on: [push]
permissions:
  contents: read
jobs:
  check:
    name: check
    runs-on: ${{ vars.THOPUS_CI_RUNS_ON || 'ubuntu-latest' }}
    container: ${{ vars.THOPUS_CI_IMAGE_GO || 'example.com/go:1' }}
    timeout-minutes: 60
    env:
      SOURCE: ${{ github.server_url }}/${{ github.repository }}
      TAG: ${{ github.ref_name }}
    outputs:
      code: ${{ steps.changes.outputs.code }}
    steps:
      - name: Check out
        uses: ` + pinned + ` # v6.0.2
      - id: changes
        env:
          TAG: its own
          SCOPE: ${{ vars.SCOPE || 'vars.SCOPE' }}
          TOKEN: ${{ secrets.TOKEN }}
        run: |
          echo "$TAG" # as it is
      - if: ${{ steps.changes.outputs.code == 'true' }}
        shell: bash
        run: make check
  plain:
    runs-on: ${{ vars.THOPUS_CI_RUNS_ON || 'ubuntu-latest' }}
    needs: check
    steps:
      - uses: ` + pinned + `
      - run: echo ${{ needs.check.outputs.code }}
`

// converts runs the command on a workflow file with text in it.
func converts(t *testing.T, text string, args ...string) (action, string, error) {
	t.Helper()
	dir := t.TempDir()
	file, out := filepath.Join(dir, "check.yaml"), filepath.Join(dir, "made", "action.yml")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	var a action
	err := run(append([]string{"-workflow", file, "-out", out}, args...), &stdout, io.Discard)
	if err != nil {
		return a, "", err
	}
	data, err := os.ReadFile(out) //nolint:gosec // the test's own file
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(data, &a); err != nil {
		t.Fatal(err)
	}
	return a, strings.TrimSpace(stdout.String()), nil
}

// TestJobAction369: the action has the job's steps as the file has them, and
// what a composite action lacks is where the job had it.
func TestJobAction369(t *testing.T) {
	t.Parallel()
	a, image, err := converts(t, rendered, "-job", "check", "-input", "github.repository=repository",
		"-input", "github.ref_name=tag", "-output", "extra=steps.changes.outputs.extra")
	if err != nil {
		t.Fatal(err)
	}
	if image != "example.com/go:1" || len(a.Runs.Steps) != 4 {
		t.Fatalf("image %q, %d steps; want the workflow's, and 3 steps with the render's place after the first",
			image, len(a.Runs.Steps))
	}
	first, replaced, changes, check := a.Runs.Steps[0], a.Runs.Steps[1], a.Runs.Steps[2], a.Runs.Steps[3]
	for what, got := range map[string][2]string{
		"the checkout":              {first.Uses, pinned},
		"the place":                 {replaced.Run, place},
		"the script":                {changes.Run, "echo \"$TAG\" # as it is\n"},
		"a container's shell":       {changes.Shell, "sh -e {0}"},
		"a step's own shell":        {check.Shell, "bash"},
		"the condition":             {check.If, "steps.changes.outputs.code == 'true'"},
		"the job's env":             {changes.Env["SOURCE"], "${{ github.server_url }}/${{ inputs.repository }}"},
		"an input in the job's env": {check.Env["TAG"], "${{ inputs.tag }}"},
		"a step's env over it":      {changes.Env["TAG"], "its own"},
		"a variable, not a literal": {changes.Env["SCOPE"], "${{ '' || 'vars.SCOPE' }}"},
		"a secret":                  {changes.Env["TOKEN"], "${{ '' }}"},
		"the job's output":          {a.Outputs["code"].Value, "${{ steps.changes.outputs.code }}"},
		"another output":            {a.Outputs["extra"].Value, "${{ steps.changes.outputs.extra }}"},
	} {
		if got[0] != got[1] {
			t.Errorf("%s: %q, want %q", what, got[0], got[1])
		}
	}

	a, image, err = converts(t, rendered, "-job", "plain", "-input", "needs.check.outputs.code=code")
	if err != nil || image != "" {
		t.Fatalf("a job without a container: image %q, %v", image, err)
	}
	if s := a.Runs.Steps[2]; s.Shell != "bash -e {0}" || s.Run != "echo ${{ inputs.code }}" {
		t.Errorf("a job without a container: %+v", s)
	}
}

// TestJobActionRefuses369: what the action can't show is an error, never a
// step that quietly does less than the file.
func TestJobActionRefuses369(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ old, new, want string }{
		"an earlier job's output": {"", "", "needs.check.outputs.code"},
		"a job key":               {"    needs: check\n", "    strategy: {}\n", `"strategy"`},
		"a workflow key":          {"on: [push]\n", "on: [push]\ndefaults: {}\n", `"defaults"`},
		"a step key": {"      - run: echo", "      - continue-on-error: true\n        run: echo",
			`"continue-on-error"`},
		"another runner": {"'ubuntu-latest' }}\n    needs", "'macos-latest' }}\n    needs", "macos-latest"},
		"a checkout at a tag": {"      - uses: " + pinned + "\n      - run", "      - uses: actions/checkout@v6\n      - run",
			"actions/checkout"},
	} {
		text := strings.Replace(rendered, tt.old, tt.new, 1)
		if _, _, err := converts(t, text, "-job", "plain"); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want an error with %s", name, err, tt.want)
		}
	}
	if _, _, err := converts(t, rendered, "-job", "gone"); err == nil || !strings.Contains(err.Error(), "check") {
		t.Errorf("a job that isn't there: %v, want the jobs there are", err)
	}
}
