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
	"testing"
	"time"
)

// A pool pod that never starts, or whose runner the Git host dropped, gives
// its place back; one with a job never does (#1023).
func TestRunnerPlace1023(t *testing.T) {
	t.Parallel()
	const limit = 30 * time.Minute
	now := time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	for name, tc := range map[string]struct {
		place RunnerPlace
		want  RunnerPlaceStep
	}{
		"a new pod starts": {RunnerPlace{Created: ago(30 * time.Second), Reason: "PodInitializing"},
			RunnerPlaceStep{Recheck: 90 * time.Second}},
		"a slow image pull keeps its place, and is said": {RunnerPlace{Created: ago(29 * time.Minute), Reason: "ImagePullBackOff"},
			RunnerPlaceStep{Waits: "not started since 20:31Z: ImagePullBackOff", Recheck: time.Minute}},
		"no reason is no colon": {RunnerPlace{Created: ago(10 * time.Minute)},
			RunnerPlaceStep{Waits: "not started since 20:50Z", Recheck: 20 * time.Minute}},
		"a pod that never starts is replaced": {RunnerPlace{Created: ago(limit), Reason: "Unschedulable"},
			RunnerPlaceStep{Failed: RunnerNotStarted}},
		"one the host gave a job is not, however late it looks": {RunnerPlace{Created: ago(2 * limit), Listed: true, Busy: true},
			RunnerPlaceStep{Recheck: RunnerCheckEvery}},
		"an idle runner waits for a job without limit": {RunnerPlace{Created: ago(48 * time.Hour), Started: true, Listed: true},
			RunnerPlaceStep{Recheck: RunnerCheckEvery}},
		"a runner missing for the first time is remembered": {RunnerPlace{Created: ago(time.Hour), Started: true},
			RunnerPlaceStep{UnlistedSince: now, Recheck: RunnerUnlistedLimit}},
		"and has time to be listed, or its pod to end": {
			RunnerPlace{Created: ago(time.Hour), Started: true, UnlistedSince: ago(4 * time.Minute)},
			RunnerPlaceStep{UnlistedSince: ago(4 * time.Minute), Recheck: time.Minute}},
		"one still missing is replaced": {
			RunnerPlace{Created: ago(time.Hour), Started: true, UnlistedSince: ago(RunnerUnlistedLimit)},
			RunnerPlaceStep{Failed: RunnerNotListed}},
		"one listed again is forgotten": {
			RunnerPlace{Created: ago(time.Hour), Started: true, Listed: true, UnlistedSince: ago(time.Hour)},
			RunnerPlaceStep{Recheck: RunnerCheckEvery}},
		"one with a job is never replaced": {
			RunnerPlace{Created: ago(time.Hour), Started: true, Listed: true, Busy: true, UnlistedSince: ago(time.Hour)},
			RunnerPlaceStep{Recheck: RunnerCheckEvery}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := tc.place.Step(limit, now); got != tc.want {
				t.Errorf("Step() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
