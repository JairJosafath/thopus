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
	"bytes"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// TestDraw asks for the diagrams of the deposit example, as an agent does
// (#811).
func TestDraw(t *testing.T) {
	t.Parallel()
	run := func(want int, args ...string) (string, string) {
		t.Helper()
		var out, wrong bytes.Buffer
		all := append([]string{"-in", "../../internal/drawing/example/deposit",
			"-units", "case-app>case-records,daily-jobs>case-records", "draw"}, args...)
		if got := contextMain(all, &out, &wrong); got != want {
			t.Fatalf("draw %v: exit %d, want %d: %s", args, got, want, wrong.String())
		}
		return out.String(), wrong.String()
	}
	all, _ := run(0)
	for line := range strings.Lines(all) {
		name, _, _ := strings.Cut(line, ": ")
		if text, _ := run(0, name); !strings.Contains(text, "Drawn from the ontology at ") {
			t.Errorf("%s says nothing: %s", name, text)
		}
		run(0, "-easy", name)
	}
	if n := strings.Count(all, "\n"); n != 9 || strings.Contains(all, "missing") {
		t.Errorf("want 9 diagrams without a gap:\n%s", all)
	}
	for _, args := range [][]string{{"-svg", "containers"}, {"-svg", "-easy", "containers"}} {
		svg, _ := run(0, args...)
		if err := drawing.Verify([]byte(svg)); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	if _, wrong := run(2, "nothing"); !strings.Contains(wrong, "states/case") {
		t.Errorf("a wrong name doesn't say which there are: %s", wrong)
	}
	run(2, "-aws-icons", t.TempDir(), "aws")
}

func TestDrawSaysWhatIsMissing(t *testing.T) {
	t.Parallel()
	dir := writeContext(t, map[string]string{
		"stock.md": "---\nkind: Record\ncore: thing\nname: stock\nlinks:\n  - {to: api, as: kept by}\n---\nWhat is left.\n",
	})
	var out, wrong bytes.Buffer
	got := contextMain([]string{"-in", dir, "draw", "data"}, &out, &wrong)
	if got != 0 || !strings.Contains(out.String(), "primary-key: Stock") {
		t.Errorf("exit %d: %s%s", got, out.String(), wrong.String())
	}
	got = contextMain([]string{"-in", dir, "draw", "-svg", "data"}, &out, &wrong)
	if got != 2 || !strings.Contains(wrong.String(), "doesn't say enough") {
		t.Errorf("exit %d: %s", got, wrong.String())
	}
}
