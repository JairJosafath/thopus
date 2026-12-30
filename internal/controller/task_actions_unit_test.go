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

package controller

import (
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// #953: the advice to free memory or run fewer jobs couldn't help when the
// runner's own limit killed the check. The issue says what can, in words that
// need no Kubernetes, and leaves the setting's name to the documentation.
func TestFailureNoteOutOfMemory953(t *testing.T) {
	t.Parallel()
	got := failureNote(model.ReasonRunnerOutOfMemory, "CI run http://ci/1 was killed")
	for _, want := range []string{"CI run http://ci/1 was killed\n\n", "The issue itself needs no change",
		"doesn't count towards the limit", "gives the CI runner more memory, or frees some on its machine",
		"Troubleshooting"} {
		if !strings.Contains(got, want) {
			t.Errorf("failureNote() = %q, want %q in it", got, want)
		}
	}
	for _, not := range []string{"fewer jobs", "limits.memory", "kubectl", "helm", "container"} {
		if strings.Contains(got, not) {
			t.Errorf("failureNote() = %q, want no %q in it", got, not)
		}
	}
}
