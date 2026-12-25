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

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The slices (docs/design.md, "What a Unit's agents get"): what of a Problem's
// context the agents of one Unit are given. A slice is what a prompt quotes,
// so it holds no more than that, in whole files, and says what it leaves out.

const (
	// MaxSliceBytes is the most a Unit's slice holds, and the most of one that
	// a prompt quotes.
	MaxSliceBytes = 16 << 10
	// maxLeftOutNamed is how many left-out files a slice names. The list stays
	// under 2 KiB, so that a prompt that quotes 4 KiB has room for files too.
	maxLeftOutNamed = 20
	// minCutBytes is the least of a cut file that is worth showing.
	minCutBytes = 512
)

// sliceLinkedHeading goes above the files that don't name the Unit.
const sliceLinkedHeading = "\n# Linked one step away\n"

// UnitSlices are the slices of a Problem's context, by Unit: for each Unit
// some file names, those files, then the files they link to one step away,
// each verbatim and once, in at most MaxSliceBytes. A Unit no file names has
// none.
func UnitSlices(problem string, context []ContextFile) map[string]string {
	byName := map[string]ContextFile{}
	named := map[string][]string{}
	for _, f := range context {
		byName[f.Name] = f
		for _, u := range f.Units {
			if !slices.Contains(named[u], f.Name) {
				named[u] = append(named[u], f.Name)
			}
		}
	}
	out := map[string]string{}
	for unit, own := range named {
		slices.Sort(own)
		var linked []string
		for _, name := range own {
			for _, l := range byName[name].Links {
				if _, ok := byName[l.To]; ok && !slices.Contains(own, l.To) && !slices.Contains(linked, l.To) {
					linked = append(linked, l.To)
				}
			}
		}
		slices.Sort(linked)
		s := unitSlice{problem: problem, unit: unit}
		for _, name := range own {
			s.files = append(s.files, &slicedFile{ContextFile: byName[name], shown: shownWhole})
		}
		for _, name := range linked {
			s.files = append(s.files, &slicedFile{ContextFile: byName[name], linked: true, shown: shownWhole})
		}
		out[unit] = s.fit()
	}
	return out
}

// unitSlice is one Unit's slice in the making: its files in the order it
// shows them.
type unitSlice struct {
	problem, unit string
	files         []*slicedFile
}

type slicedFile struct {
	ContextFile
	linked bool
	shown  shown
	// start is what is shown of a cut file.
	start string
}

// shown is how much of a file a slice shows.
type shown int

const (
	shownNot shown = iota
	shownCut
	shownWhole
)

// fit is the slice within the budget. When not every file fits, those that
// name the Unit go before those only linked to, among them the rules first,
// and then the smaller ones, so that as many as possible are there. A file
// that is over the budget by itself could never be there whole, so the first
// such one gets the room that is left.
func (s unitSlice) fit() string {
	if text := s.String(); len(text) <= MaxSliceBytes {
		return text
	}
	for _, f := range s.files {
		f.shown = shownNot
	}
	used := 0
	for _, f := range s.ranked() {
		if used+len(f.Text) > MaxSliceBytes {
			continue
		}
		f.shown = shownWhole
		if len(s.String()) > MaxSliceBytes {
			f.shown = shownNot
			continue
		}
		used += len(f.Text)
	}
	for _, f := range s.ranked() {
		if len(f.Text) <= MaxSliceBytes {
			continue
		}
		f.shown = shownCut
		room := MaxSliceBytes - len(s.String())
		if room < minCutBytes {
			f.shown = shownNot
			break
		}
		f.start = Clip(f.Text, room)
		if end := strings.LastIndexByte(f.start, '\n'); end > room/2 {
			f.start = f.start[:end]
		}
		break
	}
	return s.String()
}

// ranked are the files, the ones to keep first.
func (s unitSlice) ranked() []*slicedFile {
	last := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	return slices.SortedStableFunc(slices.Values(s.files), func(a, b *slicedFile) int {
		return cmp.Or(last(a.linked)-last(b.linked), last(a.Core != coreRule)-last(b.Core != coreRule),
			len(a.Text)-len(b.Text))
	})
}

func (s unitSlice) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# The context of Unit %s\n\n", s.unit)
	s.leftOut(&b)
	fmt.Fprintf(&b, "Problem %s's context files that name this Unit, then what they link to one step away. "+
		"The operator writes this file from the Problem's %s/ each round; don't edit it.\n", s.problem, ContextDir)
	linked := false
	for _, f := range s.files {
		if f.shown == shownNot {
			continue
		}
		if f.linked && !linked {
			linked = true
			b.WriteString(sliceLinkedHeading)
		}
		text := strings.TrimRight(f.Text, "\n")
		if f.shown == shownCut {
			text = strings.TrimRight(f.start, "\n")
		}
		fmt.Fprintf(&b, "\n## %s\n\n%s\n", ContextFilePath(f.Name), text)
	}
	return b.String()
}

// leftOut lists what the slice doesn't show, the most wanted first.
func (s unitSlice) leftOut(b *strings.Builder) {
	left := slices.DeleteFunc(s.ranked(), func(f *slicedFile) bool { return f.shown == shownWhole })
	if len(left) == 0 {
		return
	}
	fmt.Fprintf(b, "Left out, because this file holds at most %s; read what your work touches in this repository:\n",
		sizeText(MaxSliceBytes))
	for _, f := range left[:min(len(left), maxLeftOutNamed)] {
		more := ""
		if f.shown == shownCut {
			more = ", only its start is below"
		}
		fmt.Fprintf(b, "- %s (%s%s)\n", ContextFilePath(f.Name), sizeText(len(f.Text)), more)
	}
	if more := len(left) - maxLeftOutNamed; more > 0 {
		fmt.Fprintf(b, "- and %d more in %s/\n", more, ContextDir)
	}
	b.WriteString("\n")
}

func sizeText(n int) string {
	if n < 1<<10 {
		return fmt.Sprintf("%d bytes", n)
	}
	return fmt.Sprintf("%d KiB", (n+1<<10-1)>>10)
}

// sliceSection is where a file starts in a slice.
var sliceSection = regexp.MustCompile(`(?m)^## (` + ContextDir + `/\S+\.md)\n\n`)

// QuoteSlice is what a prompt with room for limit bytes quotes of a slice:
// its opening and the files that fit, whole, and the paths of the others. When
// not one file fits it is the slice's first limit bytes, and the file cut
// there is among the others.
func QuoteSlice(slice string, limit int) (quote string, others []string) {
	if len(slice) <= limit {
		return slice, nil
	}
	starts := sliceSection.FindAllStringSubmatchIndex(slice, -1)
	if len(starts) == 0 {
		return strings.ToValidUTF8(slice[:limit], ""), nil
	}
	var b strings.Builder
	b.WriteString(slice[:starts[0][0]])
	fits := false
	for i, at := range starts {
		end := len(slice)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		if text := slice[at[0]:end]; b.Len()+len(text) <= limit {
			b.WriteString(text)
			fits = true
		} else {
			others = append(others, slice[at[2]:at[3]])
			// The heading of the linked files is at the end of the file before it.
			if strings.HasSuffix(text, sliceLinkedHeading+"\n") && b.Len()+len(sliceLinkedHeading)+1 <= limit {
				b.WriteString(sliceLinkedHeading + "\n")
			}
		}
	}
	if fits {
		quote = strings.TrimSuffix(strings.TrimRight(b.String(), "\n"), strings.TrimRight(sliceLinkedHeading, "\n"))
		return strings.TrimRight(quote, "\n"), others
	}
	return strings.ToValidUTF8(slice[:limit], ""), others
}
