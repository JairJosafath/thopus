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

package kubernetes

import (
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
)

// #932: a line for Kubernetes on a page for users fails, and a count only falls.
func TestCheck(t *testing.T) {
	t.Parallel()
	const kubectl = "kubectl get crews\n"
	guide := func(body string) *content.Page {
		return &content.Page{Source: "docs/a.md", Section: "guides", Title: "A", Body: "\n\n" + body, Guide: true}
	}
	listed := func(n int) map[string]int { return map[string]int{"docs/a.md": n} }
	for name, c := range map[string]struct {
		page    *content.Page
		pages   map[string]int
		want    string // the start of the one problem, "" for none
		says    string // what else it says
		warning bool
	}{
		"none":                {page: guide("Press *Retry*.\n")},
		"a page off the list": {page: guide("Text.\n" + kubectl), want: "docs/a.md:4: line 4 has kubectl", says: "through the UI"},
		"in a sentence":       {page: guide("Do it with `kubectl`.\n"), want: "docs/a.md:3: line 3 has"},
		"helm":                {page: guide("helm list\n"), want: "docs/a.md:3: line 3 has"},
		"a manifest":          {page: guide("```yaml\napiVersion: v1\nkind: Secret\n```\n"), want: "docs/a.md:4: line 4 has"},
		"a manifest in a list": {
			page: guide("1. Save it:\n\n   ```yaml\n   apiVersion: v1\n   ```\n"), want: "docs/a.md:6: line 6 has",
		},
		"the title": {
			page: &content.Page{Source: "docs/a.md", Title: "Use kubectl", Body: "\n", Guide: true}, want: "docs/a.md:1: line 1 has",
		},
		"other words":       {page: guide("Helm, kubectls, the helmet and an apiVersion: none is a command.\n")},
		"as many as listed": {page: guide(kubectl + kubectl), pages: listed(2)},
		"one more than listed": {
			page: guide(kubectl + kubectl + kubectl), pages: listed(2),
			want: "docs/a.md:3: 3 lines (3, 4, 5) have kubectl", says: "allows 2, which may only fall",
		},
		"one fewer than listed": {
			page: guide(kubectl), pages: listed(2),
			want: "docs/site/site.yaml: docs/a.md has fewer lines", says: "lower it from 2 to 1", warning: true,
		},
		"none left": {
			page: guide("Text.\n"), pages: listed(2),
			want: "docs/site/site.yaml: no page for users at docs/a.md", says: "take its line out", warning: true,
		},
		"a listed page that is gone": {
			page: guide("Text.\n"), pages: map[string]int{"docs/b.md": 1},
			want: "docs/site/site.yaml: no page for users at docs/b.md", warning: true,
		},
		"a section for people who know Kubernetes": {
			page: &content.Page{Source: "docs/a.md", Section: "advanced", Body: "\n" + kubectl, Guide: true},
		},
		"a generated page": {page: &content.Page{Source: "config/crd/bases/a.yaml", Section: "reference", Body: "\n" + kubectl}},
	} {
		got := Check([]*content.Page{c.page}, List{Sections: []string{"advanced"}, Pages: c.pages})
		if c.want == "" {
			if len(got) > 0 {
				t.Errorf("%s: the problems are %q, want none", name, got)
			}
			continue
		}
		if len(got) != 1 || !strings.HasPrefix(got[0].String(), c.want) || !strings.Contains(got[0].What, c.says) || got[0].Warning != c.warning {
			t.Errorf("%s: the problems are %+v, want %q with %q, a warning: %v", name, got, c.want, c.says, c.warning)
		}
	}
}

func TestCheckIsInOrder(t *testing.T) {
	t.Parallel()
	got := Check(nil, List{Pages: map[string]int{"docs/c.md": 1, "docs/a.md": 1, "docs/b.md": 1}})
	if !slices.IsSortedFunc(got, func(a, b content.Problem) int { return strings.Compare(a.What, b.What) }) || len(got) != 3 {
		t.Errorf("the problems are %q", got)
	}
}
