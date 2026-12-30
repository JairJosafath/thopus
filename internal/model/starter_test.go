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
	"regexp"
	"strings"
	"testing"
)

// TestStarterJobName: one name per run, and always one that a label takes (#944).
func TestStarterJobName(t *testing.T) {
	t.Parallel()
	first := StarterRun{Project: "shop", UID: "u1", Template: "t1"}
	if again := first; again.JobName() != first.JobName() {
		t.Error("the same run has two names")
	}
	seen := map[string]StarterRun{}
	for _, run := range []StarterRun{
		first,
		{Project: "shop", UID: "u2", Template: "t1"},
		{Project: "shop", UID: "u1", Template: "t2"},
		{Project: "shop", UID: "u1", Template: "t1", Retry: "1"},
		{Project: "shop", UID: "u1", Template: "t1", Retry: "--help $(id) \n ../../x"},
		{Project: "shop2", UID: "u1", Template: "t1"},
		{Project: "0", UID: "u1", Template: "t1"},
		{Project: strings.Repeat("a", 63), UID: "u1", Template: "t1"},
		{Project: strings.Repeat("a", 39) + strings.Repeat("-", 20) + "b", UID: "u1", Template: "t1"},
	} {
		name := run.JobName()
		if other, ok := seen[name]; ok {
			t.Errorf("%+v and %+v are both %s", run, other, name)
		}
		seen[name] = run
		if len(name) > 63 || !regexp.MustCompile(`^starter-[a-z0-9]([-a-z0-9]*[a-z0-9])?$`).MatchString(name) {
			t.Errorf("%+v: %q is no DNS label", run, name)
		}
	}
}

// TestStarterFailure: each reason has words that say what to do, without kubectl, and
// what a Job says besides them is never shown (#944).
func TestStarterFailure(t *testing.T) {
	t.Parallel()
	seen := map[string]string{}
	for _, why := range []string{StarterNameRefused, StarterNameTaken, StarterGitHostDown, StarterTemplatesMissing,
		StarterProjectGone, StarterTimeout, "anything else"} {
		got := StarterFailure(why+"\n", "shop", "gitea/starter-shop-1")
		if other, ok := seen[got]; ok {
			t.Errorf("%s and %s read the same", why, other)
		}
		seen[got] = why
		if !strings.Contains(got, "Try again") && !strings.Contains(got, "try again") &&
			!strings.Contains(got, "another name") {
			t.Errorf("%s doesn't say what to do: %s", why, got)
		}
		if strings.Contains(got, "kubectl") || strings.Contains(got, "anything else") {
			t.Errorf("%s: %s", why, got)
		}
	}
}
