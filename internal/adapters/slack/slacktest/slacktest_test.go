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

package slacktest

import "testing"

// Two posts within one microsecond got the same ts, so a client read one of
// them only: TestCatchUpReadsEveryPage failed now and then (#820).
func TestTickIsFresh820(t *testing.T) {
	t.Parallel()
	s := &Server{}
	last := ""
	for range 100_000 {
		ts := s.tick()
		if ts <= last {
			t.Fatalf("a ts of %s came after %s", ts, last)
		}
		last = ts
	}
}
