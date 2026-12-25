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

package drawing

import "strings"

// Letters are measured as Arial, which Helvetica, Liberation Sans and Arimo
// match exactly, so that a text takes the room the layout gave it. The
// numbers are thousandths of the size, for the characters from space to ~.
// They were read from Liberation Sans 2.
var (
	regularWidths = [95]int{
		278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556,
		556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556, 1015, 667, 667, 722, 722, 667,
		611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667,
		667, 611, 278, 278, 278, 469, 556, 333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500,
		222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584,
	}
	boldWidths = [95]int{
		278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556,
		556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611, 975, 722, 722, 722, 722, 667,
		611, 778, 722, 278, 556, 722, 611, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667,
		667, 611, 333, 278, 333, 584, 556, 333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556,
		278, 889, 611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584,
	}
	// Letters outside ASCII, at the wider of regular and bold.
	otherWidths = map[int]string{
		278:  "‘’íìîï",
		333:  "·",
		350:  "•",
		400:  "°",
		500:  "“”",
		549:  "≥≤≠",
		556:  "£€–«»éèêëáàâäåãç§",
		584:  "×",
		611:  "óòôöõøúùûüñß",
		667:  "ÉÈ",
		722:  "ÁÀÄÅÜÇÑ",
		737:  "©®",
		750:  "✓",
		778:  "ÖØ",
		889:  "æ",
		944:  "œ",
		1000: "—…→←Æ",
	}
)

// lineHeight is the distance between two lines of text, in tenths of the size.
const lineHeight = 13

// TextWidth is how wide a line of text is, in pixels, rounded up.
func TextWidth(s string, size int, bold bool) int {
	total := 0
	for _, r := range s {
		total += runeWidth(r, bold)
	}
	return (total*size + 999) / 1000
}

func runeWidth(r rune, bold bool) int {
	if r >= ' ' && r <= '~' {
		if bold {
			return boldWidths[r-' ']
		}
		return regularWidths[r-' ']
	}
	for w, letters := range otherWidths {
		if strings.ContainsRune(letters, r) {
			return w
		}
	}
	// A letter of another script: as wide as it is high, the widest there is.
	return 1000
}

// LineHeight is the distance between two lines of a text of this size.
func LineHeight(size int) int { return size * lineHeight / 10 }

// Wrap breaks a text into lines no wider than width, as few as it takes, and
// about as wide as each other. It never breaks inside a word: a word that is
// wider stands alone on its line, and the caller makes the box as wide as the
// widest line.
func Wrap(s string, size int, bold bool, width int) []string {
	lines := fill(s, size, bold, width)
	for len(lines) > 1 {
		narrower := fill(s, size, bold, Widest(lines, size, bold)-1)
		if len(narrower) > len(lines) || Widest(narrower, size, bold) >= Widest(lines, size, bold) {
			break
		}
		lines = narrower
	}
	return lines
}

func fill(s string, size int, bold bool, width int) []string {
	var lines []string
	line := ""
	for word := range strings.FieldsSeq(s) {
		if line == "" {
			line = word
			continue
		}
		if TextWidth(line+" "+word, size, bold) <= width {
			line += " " + word
			continue
		}
		lines = append(lines, line)
		line = word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// Widest is the width of the widest line.
func Widest(lines []string, size int, bold bool) int {
	w := 0
	for _, l := range lines {
		w = max(w, TextWidth(l, size, bold))
	}
	return w
}
