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
	"testing"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// A correction gets the tries its Problem gives it, and never more than its
// Agent has (#820).
func TestPlanTries820(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		tries     string
		maxRounds int32
		want      int32
	}{{"", 0, 3}, {"", 4, 4}, {"2", 0, 2}, {"2", 3, 2}, {"5", 3, 3}, {"0", 3, 3}, {"many", 3, 3}} {
		task := &factoryv1beta1.Task{}
		task.Annotations = map[string]string{factoryv1beta1.AnnotationPlanTries: tc.tries}
		agent := &factoryv1beta1.Agent{Spec: factoryv1beta1.AgentSpec{MaxRounds: tc.maxRounds}}
		if got := planTries(task, agent); got != tc.want {
			t.Errorf("planTries(%q, maxRounds %d) = %d, want %d", tc.tries, tc.maxRounds, got, tc.want)
		}
	}
}
