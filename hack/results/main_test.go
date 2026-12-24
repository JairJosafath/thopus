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

package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// fixture is the report to publish that the report's fixture gives
// (internal/model, TestPublicReportFixture).
const fixture = "../../ui/src/model/testdata/report/public.json"

const readmeText = "# thopus\n\nWords.\n\n" + begin + end + "\nMore words.\n"

// readmeNumbers is README's block for the fixture, called v0.5.0.
const readmeNumbers = `
**14** changes merged by the factory's agents · **83%** with no commit by a person (10 of 12) · ` +
	`**$1.01** the median cost of a merged change (over 12).
That is 6 October to 5 November 2026, from [the report of v0.5.0](docs/results/v0.5.0.md).

`

const siteText = `# go run ./hack/results writes this from docs/results/v0.5.0.json. Don't edit it.
report: "v0.5.0"
source: "docs/results/v0.5.0.md"
period: "6 October to 5 November 2026"
numbers:
  - {value: "14", text: "changes merged by the factory's agents"}
  - {value: "83%", text: "with no commit by a person (10 of 12)"}
  - {value: "$1.01", text: "the median cost of a merged change (over 12)"}
`

// checkout is a repository with README and no report.
func checkout(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{model.ReportDir, "docs/site"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	write(t, root, readme, readmeText)
	return root
}

func write(t *testing.T, root, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// text is a file's, and "" when it is not there.
func text(t *testing.T, root, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, name)) //nolint:gosec // a file of the test's
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// addReport puts the fixture's report in root's results as name's, changed.
func addReport(t *testing.T, root, name string, change func(*model.Report)) {
	t.Helper()
	raw, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var r model.Report
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	r.Name = name
	if change != nil {
		change(&r)
	}
	document, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, filepath.Join(model.ReportDir, name+".json"), string(document))
}

// #66: what is committed quotes the newest report, or nothing without one. A
// failure here is mended by `go run ./hack/results`.
func TestRepositoryQuotesTheNewestReport(t *testing.T) {
	t.Parallel()
	if err := run("../..", true, "", io.Discard); err != nil {
		t.Error(err)
	}
}

// With no report README's block is empty and the site has no file; with one,
// both and the report's page are its, and any difference fails the check.
func TestNumbersComeFromTheReport(t *testing.T) {
	t.Parallel()
	root := checkout(t)
	if err := run(root, true, "", io.Discard); err != nil {
		t.Errorf("without a report: %v", err)
	}
	addReport(t, root, "v0.5.0", nil)
	const stale = "README.md, docs/results/v0.5.0.md, docs/site/numbers.yaml: not what"
	if err := run(root, true, "", io.Discard); err == nil || !strings.Contains(err.Error(), stale) {
		t.Errorf("with a report nothing quotes yet, the check says %v", err)
	}
	if text(t, root, readme) != readmeText {
		t.Error("the check wrote README")
	}
	if err := run(root, false, "", io.Discard); err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(readmeText, begin, begin+readmeNumbers, 1); text(t, root, readme) != want {
		t.Errorf("README is\n%s\nwant\n%s", text(t, root, readme), want)
	}
	if got := text(t, root, siteNumbers); got != siteText {
		t.Errorf("the site's numbers are\n%s\nwant\n%s", got, siteText)
	}
	if !strings.HasPrefix(text(t, root, "docs/results/v0.5.0.md"), "# The factory's numbers: v0.5.0\n") {
		t.Error("the report's page isn't written")
	}

	for name, change := range map[string][2]string{
		readme:                   {"**83%**", "**93%**"},
		siteNumbers:              {"$1.01", "$0.01"},
		"docs/results/v0.5.0.md": {"| Merged a change | 14 |", "| Merged a change | 41 |"},
	} {
		was := text(t, root, name)
		write(t, root, name, strings.Replace(was, change[0], change[1], 1))
		if err := run(root, true, "", io.Discard); err == nil || !strings.Contains(err.Error(), name+": not what") {
			t.Errorf("%s changed by hand: the check says %v", name, err)
		}
		write(t, root, name, was)
	}

	// The report goes, and so does all that quoted it.
	if err := os.Remove(filepath.Join(root, "docs/results/v0.5.0.json")); err != nil {
		t.Fatal(err)
	}
	if err := run(root, false, "", io.Discard); err != nil {
		t.Fatal(err)
	}
	if text(t, root, readme) != readmeText || text(t, root, siteNumbers) != "" {
		t.Error("the numbers outlive their report")
	}
}

// The newest is the one whose period ends last, by release when two end at
// once, and only a release's report counts.
func TestNewestReport(t *testing.T) {
	t.Parallel()
	root := checkout(t)
	ends := func(to string) func(*model.Report) { return func(r *model.Report) { r.To = to } }
	addReport(t, root, "v0.9.0", nil)
	addReport(t, root, "v0.10.0", nil)
	addReport(t, root, "2026-12", ends("2026-12-31T00:00:00Z"))
	for _, step := range []struct{ add, to, want string }{
		{"v0.8.0", "2026-11-05T11:00:00Z", "v0.10.0"},
		{"v0.9.1", "2026-11-05T13:00:00Z", "v0.9.1"},
	} {
		addReport(t, root, step.add, ends(step.to))
		r, err := newestReport(filepath.Join(root, model.ReportDir))
		if err != nil {
			t.Fatal(err)
		}
		if r.Name != step.want {
			t.Errorf("the newest report is %s, want %s", r.Name, step.want)
		}
	}
}

// What can't be quoted stops the generator, and says why.
func TestRefuses(t *testing.T) {
	t.Parallel()
	for want, change := range map[string]func(*testing.T, string){
		"v0.5.0 can't be published: it is empty": func(t *testing.T, root string) {
			addReport(t, root, "v0.5.0", func(r *model.Report) { r.Merged = 0 })
		},
		`v0.5.0.json says it is the report of "v0.4.0"`: func(t *testing.T, root string) {
			addReport(t, root, "v0.5.0", func(r *model.Report) { r.Name = "v0.4.0" })
		},
		"is no report": func(t *testing.T, root string) { write(t, root, "docs/results/v0.5.0.json", `{"merge": 3}`) },
		"put these two lines back": func(t *testing.T, root string) {
			addReport(t, root, "v0.5.0", nil)
			write(t, root, readme, "# thopus\n")
		},
	} {
		root := checkout(t)
		change(t, root)
		if err := run(root, false, "", io.Discard); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %v, want %q", err, want)
		}
		if text(t, root, siteNumbers) != "" {
			t.Errorf("%q: numbers were written all the same", want)
		}
	}
}
