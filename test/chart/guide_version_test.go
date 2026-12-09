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

package chart

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestGuideInstallsTheChartVersion holds docs/getting-started.md, and every
// page under docs/getting-started/ that sets VERSION, to the release the chart
// names: a tag's guide installs that tag's release (#370).
// Release refuses a tag other than the chart's version, so a bump that misses
// the guide fails here first.
func TestGuideInstallsTheChartVersion(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	chart, err := os.ReadFile(filepath.Join(root, "dist", "chart", "Chart.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^version: *(\S+)$`).FindSubmatch(chart)
	if m == nil {
		t.Fatal("dist/chart/Chart.yaml has no version")
	}
	version := string(m[1])

	guide, err := os.ReadFile(filepath.Join(root, "docs", "getting-started.md"))
	if err != nil {
		t.Fatal(err)
	}
	sets := regexp.MustCompile(`(?m)^VERSION=(\S+)$`).FindAllSubmatch(guide, -1)
	if len(sets) == 0 {
		t.Fatal("docs/getting-started.md sets no VERSION")
	}
	for _, s := range sets {
		if string(s[1]) != version {
			t.Errorf("docs/getting-started.md sets VERSION=%s; the chart is %s", s[1], version)
		}
	}
	says := regexp.MustCompile("The commands use the release `([^`]+)`").FindSubmatch(guide)
	if says == nil {
		t.Fatal("docs/getting-started.md no longer says which release its commands use")
	}
	if string(says[1]) != version {
		t.Errorf("docs/getting-started.md says its commands use the release %s; the chart is %s", says[1], version)
	}

	// The guide's pages (#53): each VERSION a page sets is the chart's too,
	// and the upgrade's page and the dedicated install's (#616), whose
	// install.sh refuses a version other than its clone's, set one, so a
	// release bump has those pages to move.
	pages, err := filepath.Glob(filepath.Join(root, "docs", "getting-started", "*.md"))
	if err != nil || len(pages) == 0 {
		t.Fatalf("docs/getting-started/ has no pages: %v", err)
	}
	upgrade, dedicated := false, false
	for _, page := range pages {
		text, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		name, _ := filepath.Rel(root, page)
		for _, s := range regexp.MustCompile(`(?m)^VERSION=(\S+)$`).FindAllSubmatch(text, -1) {
			upgrade = upgrade || filepath.Base(page) == "operations.md"
			dedicated = dedicated || filepath.Base(page) == "dedicated.md"
			if string(s[1]) != version {
				t.Errorf("%s sets VERSION=%s; the chart is %s", name, s[1], version)
			}
		}
	}
	if !upgrade {
		t.Error("docs/getting-started/operations.md, the upgrade's page, sets no VERSION")
	}
	if !dedicated {
		t.Error("docs/getting-started/dedicated.md, the dedicated install's and upgrade's page, sets no VERSION")
	}
}
