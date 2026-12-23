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

package versions

import (
	"slices"
	"testing"
)

func TestPick(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		releases []string
		keep     int
		folders  []string // folder=tag
		older    []string
	}{
		{"nothing released", nil, 6, []string{"next="}, nil},
		{"only before the oldest", []string{"v0.32.0"}, 6, []string{"next="}, []string{"v0.32.0"}},
		{
			"newest patch of a minor, by number",
			[]string{"v0.33.2", "v0.33.10", "v0.33.9", "v0.32.0"}, 6,
			[]string{"next=", "latest=v0.33.10", "v0.33=v0.33.10"},
			[]string{"v0.32.0"},
		},
		{
			"minors by number, and the ones past the limit",
			[]string{"v0.33.0", "v0.100.1", "v0.34.0", "v1.0.0", "v0.34.1"}, 2,
			[]string{"next=", "latest=v1.0.0", "v1.0=v1.0.0", "v0.100=v0.100.1"},
			[]string{"v0.34.1", "v0.33.0"},
		},
		{
			"no pre-releases or other tags",
			[]string{"v0.34.0-rc.1", "chart-v0.35.0", "v0.36", "v0.33.0"}, 6,
			[]string{"next=", "latest=v0.33.0", "v0.33=v0.33.0"}, nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			built, older := Pick(tc.releases, tc.keep, Minor{0, 33})
			folders := make([]string, 0, len(built))
			for _, v := range built {
				folders = append(folders, v.Folder+"="+v.Tag)
				if newest := built[min(1, len(built)-1)]; v.Newest != (v.Tag != "" && v.Tag == newest.Tag) {
					t.Errorf("%s: Newest = %v", v.Folder, v.Newest)
				}
			}
			if !slices.Equal(folders, tc.folders) || !slices.Equal(older, tc.older) {
				t.Errorf("built %v, older %v; want %v, %v", folders, older, tc.folders, tc.older)
			}
		})
	}
}
