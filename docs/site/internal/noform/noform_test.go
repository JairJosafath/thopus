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

package noform

import (
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
)

// #994: a page for users sends nobody to a file for an everyday setting.
func TestCheck(t *testing.T) {
	t.Parallel()
	const scorer = "Judges: [who](../advanced/b.md#a-scorer).\n"
	guide := func(body string) *content.Page {
		return &content.Page{Source: "docs/guides/a.md", Section: "guides", Title: "A", Body: "\n\n" + body, Guide: true}
	}
	for name, c := range map[string]struct {
		page    *content.Page
		want    string // the start of the one problem, "" for none
		says    string
		warning bool
	}{
		"a page that names the place": {page: guide("Press *Change what waits*.\n\n" + scorer)},
		"no form":                     {page: guide(scorer + "\nIt has no form yet: [a file](../advanced/crew.md).\n"), want: "docs/guides/a.md:5: says \"no form\"", says: "noForm.stays"},
		"over two lines":              {page: guide(scorer + "\nText. There is no\nform in it.\n"), want: "docs/guides/a.md:5:"},
		"in other words":              {page: guide(scorer + "\nThat is not in the UI yet.\n"), want: "docs/guides/a.md:5:"},
		"what the UI can't do yet":    {page: guide(scorer + "\nThe UI can't change it yet.\n"), want: "docs/guides/a.md:5:"},
		"only in files":               {page: guide(scorer + "\nRoutes are only in files.\n"), want: "docs/guides/a.md:5:"},
		"in a table": {
			page: guide("| A | B |\n| --- | --- |\n| [Scorers](../advanced/b.md#a-scorer) | who |\n| Routes | no form |\n"),
			want: "docs/guides/a.md:6:",
		},
		"in the title": {
			page: &content.Page{Source: "docs/guides/a.md", Title: "No form for it", Body: "\n\n" + scorer, Guide: true}, want: "docs/guides/a.md:1:",
		},
		"beside a link to what stays":     {page: guide("A scorer has no form: [who\nmakes it](../advanced/b.md#a-scorer).\n")},
		"beside another part of its page": {page: guide(scorer + "\nNo form: [how](../advanced/b.md#other).\n"), want: "docs/guides/a.md:5:"},
		"in code":                         {page: guide(scorer + "\n```text\nno form yet\n```\n")},
		"other words":                     {page: guide(scorer + "\nThe form says so. No formula, and not yet.\n")},
		"what stays, on no page": {
			page: guide("Text.\n"), want: "docs/site/site.yaml: no page for users links to docs/advanced/b.md#a-scorer", says: `take "Scorers" out`, warning: true,
		},
	} {
		got := Check([]*content.Page{c.page, {Source: "docs/advanced/c.md", Section: "advanced", Body: "\nIt has no form.\n", Guide: true}},
			List{Sections: []string{"advanced"}, Stays: []Item{{What: "Scorers", Page: "docs/advanced/b.md#a-scorer"}}})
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

// An entry without an anchor is all of its page.
func TestAWholePageStays(t *testing.T) {
	t.Parallel()
	p := &content.Page{Source: "docs/a.md", Body: "\n\nIt has no form: [who](advanced/t.md#a-gpu).\n", Guide: true}
	if got := Check([]*content.Page{p}, List{Stays: []Item{{What: "Test environments", Page: "docs/advanced/t.md"}}}); len(got) > 0 {
		t.Errorf("the problems are %q, want none", got)
	}
}
