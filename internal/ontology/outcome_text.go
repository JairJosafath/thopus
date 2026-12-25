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

package ontology

import (
	"fmt"
	"slices"
	"strings"
)

// String is the outcome as text: what breaks, the exact lines, what they mean,
// the gaps and what else is touched.
func (o Outcome) String() string {
	var b strings.Builder
	section := func(title string, lines []string) {
		if len(lines) > 0 {
			fmt.Fprintf(&b, "%s:\n", title)
			for _, l := range lines {
				b.WriteString("  " + strings.ReplaceAll(l, "\n", "\n  ") + "\n")
			}
		}
	}
	if len(o.Files) == 0 && len(o.Broken) == 0 {
		return "Changes nothing.\n"
	}
	section("Can't be done", texts(o.Broken, Error.Error))
	files := make([]string, len(o.Files))
	for i, f := range o.Files {
		how := "changed"
		switch {
		case f.Before == "":
			how = "new"
		case f.After == "":
			how = "gone"
		}
		files[i] = fmt.Sprintf("%s, %s\n%s", f.Path, how, strings.TrimSuffix(lineDiff(f.Before, f.After), "\n"))
	}
	section("Files", files)
	section("Meaning", texts(o.Changes, Change.String))
	section("New gaps", texts(o.NewGaps, o.after.GapText))
	section("Closed gaps", texts(o.ClosedGaps, o.before.GapText))
	section("Reaches", texts(o.Affected, func(s Step) string {
		g := o.after
		if _, ok := g.Get(s.ID); !ok {
			g = o.before
		}
		return strings.TrimSuffix(g.TraceText([]Step{s}), "\n")
	}))
	section("Somebody said this themselves", o.Stated)
	section("Was wrong already", texts(o.Already, Error.Error))
	return b.String()
}

func texts[T any](list []T, text func(T) string) []string {
	out := make([]string, len(list))
	for i, one := range list {
		out[i] = text(one)
	}
	return out
}

// maxDiffCells bounds the work of comparing two texts line by line.
const maxDiffCells = 4 << 20

// lineDiff is how one text becomes another: "- " and "+ " before the lines
// that go and come. Lines that stay are left out.
func lineDiff(before, after string) string {
	a, b := splitLines(before), splitLines(after)
	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	var out strings.Builder
	gone := func(l string) { out.WriteString("- " + l + "\n") }
	come := func(l string) { out.WriteString("+ " + l + "\n") }
	if len(a)*len(b) > maxDiffCells {
		for _, l := range a {
			gone(l)
		}
		for _, l := range b {
			come(l)
		}
		return out.String()
	}
	// same[i][j] is how many lines a[i:] and b[j:] have in common, in order.
	same := make([][]int, len(a)+1)
	for i := range same {
		same[i] = make([]int, len(b)+1)
	}
	for i, gone := range slices.Backward(a) {
		for j, come := range slices.Backward(b) {
			same[i][j] = max(same[i+1][j], same[i][j+1])
			if gone == come {
				same[i][j] = same[i+1][j+1] + 1
			}
		}
	}
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			i, j = i+1, j+1
		case j == len(b) || i < len(a) && same[i+1][j] >= same[i][j+1]:
			gone(a[i])
			i++
		default:
			come(b[j])
			j++
		}
	}
	return out.String()
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}
