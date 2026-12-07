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
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/model"
)

// TestStandInProblemReleasesOnTheMerge holds the guide's stand-in Problem to a
// release that follows the merge of its issue (#477). The stand-in files its
// issue without release: now, so under a cadence that cuts, the Problem's
// default of every Day at 18:00 UTC, v0.1.0 waited for 18:00 and Verify
// Release's hour-long wait for the release run could never end.
func TestStandInProblemReleasesOnTheMerge(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	sample := filepath.Join("config", "samples", "problem", "stand-in.yaml")
	var problem struct {
		Kind string `yaml:"kind"`
		Spec struct {
			ReleaseCadence *struct {
				Every   string `yaml:"every"`
				At      string `yaml:"at"`
				Weekday string `yaml:"weekday"`
			} `yaml:"releaseCadence"`
		} `yaml:"spec"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, root, sample)), &problem); err != nil {
		t.Fatalf("%s: %v", sample, err)
	}
	c := problem.Spec.ReleaseCadence
	if c == nil {
		t.Fatalf("%s has no spec.releaseCadence: the Problem's default cuts once a day at %s, "+
			"so v0.1.0 waits for the cut, not the merge (#477)", sample, model.DefaultCutAt)
	}
	if cadence := (model.ReleaseCadence{Every: c.Every, At: c.At, Weekday: c.Weekday}); cadence.Cuts() {
		t.Errorf("%s releases every %s, a cadence that cuts: v0.1.0 waits for the cut, not the merge; "+
			"want every: %s (#477)", sample, c.Every, model.CadenceRelease)
	}
}

// TestVerifyReleaseKeepsTheChartsGitProvider holds Verify Release's "Scaffold
// orders-api" to the chart's GitProvider gitea (#477): config/samples has a
// GitProvider gitea of its own, the dev Kind's, whose CI pool is on
// thopus/gitea-runner-*:dev that no node of the check pulls. Applied over the
// chart's, it put webshop's pool on those images and no check of the Problem's
// app ever ended. The step drops it with hack/drop-kind.sh, from the guide's
// clone, as the release's checkout has no such script.
func TestVerifyReleaseKeepsTheChartsGitProvider(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	samples := readFile(t, root, "config", "samples", "webshop", "factory.yaml")
	if !strings.Contains(samples, "kind: GitProvider") || !strings.Contains(samples, "gitea-runner-go:dev") {
		t.Skip("config/samples has no GitProvider of the dev Kind's runner images to keep off the chart's")
	}
	workflow := readFile(t, root, ".github", "workflows", "verify-release.yml")
	step := verifyReleaseStep(t, workflow, "Scaffold orders-api")
	drop := "$KUBECTL kustomize config/samples | guide/hack/drop-kind.sh GitProvider gitea | $KUBECTL apply -f -"
	if !strings.Contains(step.Run, drop) {
		t.Errorf("step %q doesn't apply config/samples without its GitProvider gitea (%q); "+
			"the sample's dev runner images replace the chart's (#477)", "Scaffold orders-api", drop)
	}
	if !strings.Contains(step.Run, "set -o pipefail") {
		t.Errorf("step %q pipes the sample through hack/drop-kind.sh without pipefail: a failed build applies nothing "+
			"and passes", "Scaffold orders-api")
	}
	// Only where the chart made no GitProvider gitea does the whole sample go on.
	if strings.Contains(step.Run, "$KUBECTL apply -k config/samples") &&
		!strings.Contains(step.Run, "if $KUBECTL -n webshop get gitprovider gitea") {
		t.Errorf("step %q applies all of config/samples over the chart's GitProvider gitea (#477)", "Scaffold orders-api")
	}
}

// TestVerifyReleaseProblemFailsFastWhenStuck holds the Problem step to failing in
// minutes when its Task can't go on, not at the job's hour (#477): it polls
// hack/stuck-pods.sh, from the guide's clone, while it waits for the release
// run, and prints the Tasks' and the pods' state when it gives up.
func TestVerifyReleaseProblemFailsFastWhenStuck(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	workflow := readFile(t, root, ".github", "workflows", "verify-release.yml")
	step := verifyReleaseStep(t, workflow, verifyProblemStep)
	for _, want := range []string{
		"hack/stuck-pods.sh",
		"poll_check=watch_release until_field crew/stand-in-demo '{.status.lastRelease.run}'",
		"{ stuck_report; exit 1; }",
		"$KUBECTL -n webshop get pods -o wide",
	} {
		if !strings.Contains(step.Run, want) {
			t.Errorf("step %q doesn't have %q: a stuck Task would sit out the job's hour (#477)", verifyProblemStep, want)
		}
	}
}

// TestVerifyReleaseSavesGiteaJobLogs holds Verify Release's evidence to the
// Gitea side of a failed check (#477): v0.32.0's Problem stopped on main's
// checks of its app, and the evidence had the pods' logs but not the check's,
// so why it failed was unknown. "Collect the evidence" runs
// hack/gitea-job-logs.sh, from the guide's clone, with the admin credential:
// each project repository's default branch with its statuses, and the
// failed jobs' logs, bounded.
func TestVerifyReleaseSavesGiteaJobLogs(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	workflow := readFile(t, root, ".github", "workflows", "verify-release.yml")
	step := verifyReleaseStep(t, workflow, "Collect the evidence")
	for _, want := range []string{
		`GITEA_USER=$user GITEA_PASS=$pass "$GITHUB_WORKSPACE/guide/hack/gitea-job-logs.sh"`,
		`"http://localhost:$GITEA_PORT" gitea-jobs $owners`,
		"grep -vx templates",
	} {
		if !strings.Contains(step.Run, want) {
			t.Errorf("step %q doesn't have %q: a failed check in a project repository leaves no log (#477)",
				"Collect the evidence", want)
		}
	}
	script := readFile(t, root, "hack", "gitea-job-logs.sh")
	for _, want := range []string{"LOG_LINES=${LOG_LINES:-400}", "MAX_JOBS=${MAX_JOBS:-30}"} {
		if !strings.Contains(script, want) {
			t.Errorf("hack/gitea-job-logs.sh doesn't bound its evidence with %q (#477)", want)
		}
	}
}
