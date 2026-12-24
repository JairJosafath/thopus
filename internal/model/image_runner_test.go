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

import "testing"

// #685: a runner's labels as a host lists them, with a schema or without.
func TestRunnerTakes685(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		labels []string
		want   bool
	}{
		{nil, false},
		{[]string{"go", "base"}, false},
		{[]string{"go", "image"}, true},
		{[]string{"image:host"}, true},
		{[]string{"image-large:host"}, false},
	} {
		if got := RunnerTakes(tt.labels, ImageRunnerLabel); got != tt.want {
			t.Errorf("RunnerTakes(%q) = %v, want %v", tt.labels, got, tt.want)
		}
	}
}
