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
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// What stands of a correction (#820). One refused sentence threw away what a
// correction had put right in eight other files. So on its last try thopus-agent
// takes back only the findings whose correction can't stand, each in every file
// it touches: a rule and the issue that repeats it stay as they are together, or
// change together. What it leaves is held to the same check as any correction.

// SettleCorrection is a correction without what can't stand in it, and the
// findings that fell, by number. It is after itself, with none, when all of it stands, when
// nothing would be left, or when it is no plan: the check then says why.
func SettleCorrection(before, after map[string]string) (settled map[string]string, fell []string, err error) {
	if why, err := RefusePass(StepCorrect, before, after); err != nil || why == "" {
		return after, nil, err
	}
	was, err := ReadPassState(before)
	if err != nil {
		return nil, nil, err
	}
	_, reading, err := was.Items(before)
	if err != nil {
		return nil, nil, err
	}
	answers, err := ParsePassAnswers(after[PlanAnswersFile])
	if err != nil {
		return after, nil, nil //nolint:nilerr // the check says it to the planner
	}
	c := newSettling(reading, answers, before, after)
	// Each time round at least one more finding falls, or it is over.
	for range len(c.found) + 1 {
		files := c.files()
		refusals := was.checkCorrections(reading, c.answers(files), before, files)
		if len(refusals) == 0 {
			break
		}
		if !c.drop(refusals) {
			return after, nil, nil
		}
	}
	files := c.files()
	files[PlanAnswersFile], err = writeAnswers(c.answers(files))
	if err != nil {
		return nil, nil, err
	}
	if why, err := RefusePass(StepCorrect, before, files); err != nil || why != "" || !c.anyStands() {
		return after, nil, err
	}
	return files, slices.Sorted(maps.Keys(c.fell)), nil
}

// A settling is a correction while its findings fall.
type settling struct {
	before, after map[string]string
	// found are the findings to correct by number, and said the first answer to each.
	found map[string]Finding
	said  map[string]PassAnswer
	fell  map[string]string // why, by number
	edits map[string][]edit
}

// An edit is a run of lines that a correction replaced in a file, and the
// findings it was for.
type edit struct {
	from, to int // the lines of before
	lines    []string
	of       []string
}

func newSettling(r Reading, answers []PassAnswer, before, after map[string]string) *settling {
	c := &settling{before: before, after: after, found: map[string]Finding{}, said: map[string]PassAnswer{},
		fell: map[string]string{}, edits: map[string][]edit{}}
	all := PassItems(Reading{Findings: r.Findings}, nil)
	for i, f := range r.Findings {
		if f.Kind == findingWrong {
			c.found[all[i].ID] = f
		}
	}
	for _, a := range answers {
		if _, twice := c.said[a.To]; !twice && c.found[a.To].Kind != "" {
			c.said[a.To] = a
		}
	}
	for file, is := range after {
		was, had := before[file]
		if !had || was == is || file == PlanAnswersFile {
			continue
		}
		for _, e := range editsOf(was, is) {
			e.of = c.owners(file, was, e)
			c.edits[file] = append(c.edits[file], e)
		}
	}
	return c
}

// owners are the findings an edit was for: of those whose answers name its
// file, the ones that share most words with it. They stand or fall together. What thopus
// found by comparing words asks for no text of its own, so it owns an edit
// only when no other finding names the file.
func (c *settling) owners(file, was string, e edit) []string {
	var read, compared []string
	for _, id := range slices.Sorted(maps.Keys(c.said)) {
		switch a := c.said[id]; {
		case a.Did != passFixed || !slices.Contains(a.In, file):
		case len(c.found[id].Files) > 0:
			compared = append(compared, id)
		default:
			read = append(read, id)
		}
	}
	if len(read) == 0 {
		return compared
	}
	old := subjectWords(strings.ToLower(strings.Join(strings.Split(was, "\n")[e.from:e.to], "\n")))
	is := subjectWords(strings.ToLower(strings.Join(e.lines, "\n")))
	changed := map[string]bool{}
	for _, w := range is {
		changed[w] = changed[w] || !slices.Contains(old, w)
	}
	for _, w := range old {
		changed[w] = changed[w] || !slices.Contains(is, w)
	}
	// A year that became a day says nothing of whose it is; then all its words count.
	for _, all := range []bool{false, true} {
		shares, most := map[string]int{}, 0
		for _, id := range read {
			says := subjectWords(strings.ToLower(c.found[id].Story + " " + c.found[id].Change))
			for w, is := range changed {
				if (is || all) && hasWord(says, w) {
					shares[id]++
				}
			}
			most = max(most, shares[id])
		}
		if most > 0 {
			return slices.DeleteFunc(read, func(id string) bool { return shares[id] < most })
		}
	}
	return read
}

// files are the plan's files with the edits of the findings that stand.
func (c *settling) files() map[string]string {
	out := maps.Clone(c.before)
	out[PlanAnswersFile] = c.after[PlanAnswersFile]
	for file, edits := range c.edits {
		lines := strings.Split(c.before[file], "\n")
		for _, e := range slices.Backward(edits) {
			if len(e.of) > 0 && !slices.ContainsFunc(e.of, c.hasFallen) {
				lines = slices.Replace(lines, e.from, e.to, e.lines...)
			}
		}
		out[file] = strings.Join(lines, "\n")
	}
	return out
}

func (c *settling) hasFallen(id string) bool { _, ok := c.fell[id]; return ok }

// answers are the answers that go with files.
func (c *settling) answers(files map[string]string) []PassAnswer {
	out := make([]PassAnswer, 0, len(c.found))
	for _, id := range slices.SortedFunc(maps.Keys(c.found), byNumber) {
		a, ok := c.said[id]
		switch why, fell := c.fell[id]; {
		case fell:
			a = PassAnswer{To: id, Did: passRefused, Why: why}
		case !ok:
			a = PassAnswer{To: id}
		case len(c.found[id].Files) > 0 && a.Did == passFixed:
			in := slices.DeleteFunc(slices.Clone(a.In), func(file string) bool { return files[file] == c.before[file] })
			if len(in) < len(a.In) {
				a.Left = strings.TrimSpace(a.Left + " A correction of a file it names was taken back.")
			}
			a.In = in
		}
		out = append(out, a)
	}
	return out
}

func byNumber(a, b string) int {
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

// drop takes back the findings that refusals are about, and those that share
// an edit with one. It reports whether any fell.
func (c *settling) drop(refusals []correctionRefusal) bool {
	n := len(c.fell)
	fall := func(id, why string) {
		if c.found[id].Kind != "" && !c.hasFallen(id) {
			c.fell[id] = why
		}
	}
	for _, r := range refusals {
		if r.to != "" {
			fall(r.to, strings.TrimPrefix(r.Reason, r.to+": "))
			continue
		}
		for _, e := range c.edits[r.Subject] {
			for _, id := range e.of {
				fall(id, r.Subject+": "+r.Reason)
			}
		}
	}
	for grew := true; grew; {
		grew = false
		for file, edits := range c.edits {
			for _, e := range edits {
				if !slices.ContainsFunc(e.of, c.hasFallen) {
					continue
				}
				for _, id := range e.of {
					if !c.hasFallen(id) {
						fall(id, file+": shares a sentence with a correction that was refused")
						grew = true
					}
				}
			}
		}
	}
	return len(c.fell) > n
}

func (c *settling) anyStands() bool {
	for id, a := range c.said {
		if !c.hasFallen(id) && a.Did == passFixed && len(a.In) > 0 {
			return true
		}
	}
	return false
}

func writeAnswers(answers []PassAnswer) (string, error) {
	text, err := yaml.Marshal(answers)
	return string(text), err
}

// editsOf are the runs of lines that differ between two texts. List items
// that were each replaced are an edit each.
func editsOf(before, after string) []edit {
	a, b := strings.Split(before, "\n"), strings.Split(after, "\n")
	// same[i][j] is how many lines a[i:] and b[j:] have in common, in order.
	same := make([][]int, len(a)+1)
	for i := range same {
		same[i] = make([]int, len(b)+1)
	}
	for i, x := range slices.Backward(a) {
		for j, y := range slices.Backward(b) {
			if same[i][j] = max(same[i+1][j], same[i][j+1]); x == y {
				same[i][j] = same[i+1][j+1] + 1
			}
		}
	}
	var out []edit
	for i, j := 0, 0; i < len(a) || j < len(b); {
		if i < len(a) && j < len(b) && a[i] == b[j] {
			i, j = i+1, j+1
			continue
		}
		fromA, fromB := i, j
		for (i < len(a) || j < len(b)) && (i == len(a) || j == len(b) || a[i] != b[j]) {
			if j == len(b) || i < len(a) && same[i+1][j] >= same[i][j+1] {
				i++
			} else {
				j++
			}
		}
		if i-fromA == j-fromB && !slices.ContainsFunc(slices.Concat(a[fromA:i], b[fromB:j]), func(line string) bool { return !newPart.MatchString(line) }) {
			for k := range i - fromA {
				out = append(out, edit{from: fromA + k, to: fromA + k + 1, lines: b[fromB+k : fromB+k+1]})
			}
			continue
		}
		out = append(out, edit{from: fromA, to: i, lines: b[fromB:j]})
	}
	return out
}
