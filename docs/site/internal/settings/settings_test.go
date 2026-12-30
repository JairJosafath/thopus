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

package settings

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	t.Parallel()
	const good = "github: https://example.com/o/r/\nbranch: main\nminors: 2\noldest: v1.2\n"
	for _, tc := range []struct{ name, yaml, err string }{
		{"good", good, ""},
		{"unknown field", good + "minor: 3\n", "field minor not found"},
		{"no minors", strings.Replace(good, "minors: 2", "minors: 0", 1), "at least 1"},
		{"oldest is a patch", strings.Replace(good, "v1.2", "v1.2.0", 1), "such as v0.33"},
		{"no branch", strings.Replace(good, "main", "''", 1), "must be set"},
		{"a page's count", good + "kubernetes: {pages: {docs/a.md: 1}}\n", ""},
		{"a count of none", good + "kubernetes: {pages: {docs/a.md: 0}}\n", "leaves the list"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := parse([]byte(tc.yaml))
			if tc.err == "" {
				if err != nil || s.GitHub != "https://example.com/o/r" {
					t.Errorf("got %+v, %v", s, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("error = %v, want %q", err, tc.err)
			}
		})
	}
}

func TestMayBeUnlisted(t *testing.T) {
	t.Parallel()
	s := Settings{Unlisted: []string{"docs/design.md", "docs/plans/"}}
	for path, want := range map[string]bool{
		"docs/design.md":     true,
		"docs/plans/a/b.md":  true,
		"docs/plans.md":      false,
		"docs/design.md.txt": false,
	} {
		if got := s.MayBeUnlisted(path); got != want {
			t.Errorf("MayBeUnlisted(%s) = %v", path, got)
		}
	}
}
