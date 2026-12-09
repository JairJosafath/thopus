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
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestEveryAPIBreakNamesItsNotes holds test/compat/breaks.txt to its notes
// (#616): each break ends "; notes: PAGE#ANCHOR", and PAGE has a heading whose
// anchor is ANCHOR. deploy/dedicated/install.sh prints the line when it
// refuses an upgrade across the break, so the notes it sends a person to,
// which say how to bring an install's work over, exist.
func TestEveryAPIBreakNamesItsNotes(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	notes := regexp.MustCompile(`; notes: (\S+)#(\S+)$`)
	breaks := 0
	for line := range strings.SplitSeq(readFile(t, root, "test", "compat", "breaks.txt"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		breaks++
		release, _, _ := strings.Cut(line, " ")
		m := notes.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("test/compat/breaks.txt: %s names no notes; end its line with \"; notes: PAGE#ANCHOR\"", release)
			continue
		}
		page, anchor := m[1], m[2]
		anchors := map[string]bool{}
		for h := range strings.SplitSeq(readFile(t, root, filepath.FromSlash(page)), "\n") {
			if title, ok := strings.CutPrefix(strings.TrimLeft(h, "#"), " "); ok && strings.HasPrefix(h, "#") {
				anchors[headingAnchor(title)] = true
			}
		}
		if !anchors[anchor] {
			t.Errorf("test/compat/breaks.txt: %s's notes are %s#%s, and %s has no heading with that anchor",
				release, page, anchor, page)
		}
	}
	if breaks == 0 {
		t.Fatal("test/compat/breaks.txt names no break; v0.33.0 is one")
	}
}

// headingAnchor is the anchor GitHub gives a Markdown heading: lower case,
// spaces to hyphens, and every other character but letters, digits, hyphens
// and underscores dropped.
func headingAnchor(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		switch {
		case r == ' ':
			b.WriteRune('-')
		case r == '-' || r == '_' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestHeadingAnchor(t *testing.T) {
	t.Parallel()
	for title, want := range map[string]string{
		"Across the v0.33.0 break":            "across-the-v0330-break",
		"Upgrading":                           "upgrading",
		"What the install used, for its cost": "what-the-install-used-for-its-cost",
		"UI actions behind an Ingress":        "ui-actions-behind-an-ingress",
		"1. Install the factory":              "1-install-the-factory",
		"Bring `restore.sh`'s work_over":      "bring-restoreshs-work_over",
	} {
		if got := headingAnchor(title); got != want {
			t.Errorf("headingAnchor(%q) = %q; want %q", title, got, want)
		}
	}
}
