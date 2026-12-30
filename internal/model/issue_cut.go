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
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// An issue cut from the ontology (docs/design.md, "Small tasks", #813): the
// planner says what it is about and the one check that proves it done, the
// engine says what that rests on, and the issue gets the rules as short text
// with their examples, what nobody has settled, and the version it was cut
// from. It gets no added facts (#804). An issue that says no about: is what it
// was before.

const (
	// MaxIssueAbout is how many files, links and Units an issue may be about: one
	// about more is no small task.
	MaxIssueAbout = 10
	// maxIssueAboutName is the longest name in it, as the status keeps it.
	maxIssueAboutName = 500
	// maxCutRules is the most bytes the rules take in an issue. The others are
	// named, as the Unit's slice has rules first.
	maxCutRules = 8 << 10
	// maxChangedLines is how many changes an issue's text lists, and
	// maxChangedLine the longest.
	maxChangedLines = 50
	maxChangedLine  = 500
)

// Limits on the changes a Problem's status keeps of an issue.
const (
	MaxStatusChanged     = 3
	maxStatusChangedText = 200
)

// LabelOntologyChanged marks an issue, open or closed, whose part of the
// ontology is different from what it was cut from.
const LabelOntologyChanged = "ontology/changed"

// OntologyChangedDescription is that label's.
const OntologyChangedDescription = "What this was cut from has changed since"

// cutPrecedence tells a builder which text wins, as nobody is there to ask and
// one that isn't told picks a side and doesn't say so (#804).
const cutPrecedence = "Where two lines here don't fit, the rules count first, then the acceptance criteria. Where " +
	"something is left open, choose the least that keeps both, and say in the pull request what you chose."

// IssueCut is the cut of an issue: what its builder is told.
type IssueCut struct {
	ontology.Cut
	// Repository is the Problem's repository and Commit that of its main it was
	// cut from.
	Repository, Commit string
}

// checkCuts refuses an issue whose about: names nothing, or that has only one
// of about: and check:. The context is the one the plan leaves.
func checkCuts(plan Plan, reading ContextReading, refuse func(string, string, ...any)) {
	for _, issue := range plan.Issues {
		switch {
		case len(issue.About) == 0 && issue.Check == "":
			continue
		case len(issue.About) == 0:
			refuse(issue.File, "has a check: and no about:; name the context files, links or Units it is about, or put "+
				"the check among the acceptance criteria")
			continue
		case issue.Check == "":
			refuse(issue.File, "has an about: and no check:; say in one sentence the check that proves it is done, such "+
				"as check: make check passes with a test that orders a product that is gone")
			continue
		case len(issue.About) > MaxIssueAbout:
			refuse(issue.File, "is about %d things; an issue is one sitting's work, so at most %d: split it",
				len(issue.About), MaxIssueAbout)
			continue
		}
		if slices.ContainsFunc(issue.About, func(id string) bool { return len(id) > maxIssueAboutName }) {
			refuse(issue.File, "about: has a name of more than %d bytes; name the file instead of its link", maxIssueAboutName)
			continue
		}
		if _, err := reading.graph.Cut(ontology.Task{Unit: issue.Unit, About: issue.About}); err != nil {
			refuse(issue.File, "about: %v", err)
		}
	}
}

// CutIssue is a plan's issue with what its cut adds: its check first and each
// rule after the acceptance criteria, then the rules, what isn't settled and
// the version. An issue without about: comes back as it is.
func (r ContextReading) CutIssue(issue PlanIssue, repository, commit string) (PlanIssue, error) {
	if len(issue.About) == 0 {
		return issue, nil
	}
	cut, err := r.graph.Cut(ontology.Task{Unit: issue.Unit, About: issue.About})
	if err != nil {
		return PlanIssue{}, err
	}
	c := IssueCut{Cut: cut, Repository: repository, Commit: commit}
	criteria := []string{"- [ ] Proof: " + oneLine(issue.Check)}
	shown, _ := c.rules()
	for _, rule := range shown {
		line := fmt.Sprintf("- [ ] Keeps the rule `%s` below", rule.ID)
		switch {
		case rule.Picks != "":
			line = fmt.Sprintf("- [ ] Built as `%s` below chose", rule.ID)
		case len(rule.OK) > 0 && len(rule.No) > 0:
			line += ": what is right passes and what is wrong doesn't"
		case len(rule.No) > 0:
			line += ": what is wrong doesn't pass"
		case len(rule.OK) > 0:
			line += ": what is right passes"
		}
		criteria = append(criteria, line)
	}
	issue.Body = addCriteria(issue.Body, criteria) + "\n\n" + c.Text()
	return issue, nil
}

// addCriteria adds items to the end of the body's acceptance criteria.
func addCriteria(body string, items []string) string {
	section, ok := criteriaSection(body)
	if !ok {
		return strings.TrimRight(body, "\n") + "\n\n## Acceptance criteria\n\n" + strings.Join(items, "\n")
	}
	start := criteriaHeading.FindStringIndex(body)[1]
	before, after := body[:start]+strings.TrimRight(section, "\n "), body[start+len(section):]
	out := before + "\n" + strings.Join(items, "\n")
	if after != "" {
		out += "\n\n" + after
	}
	return out
}

// rules are those that fit, and the names of the others.
func (c IssueCut) rules() (shown []ontology.Rule, others []string) {
	size := 0
	for _, r := range c.Rules {
		if size += len(ruleText(r)); size > maxCutRules && len(shown) > 0 {
			others = append(others, "`"+r.ID+"`")
			continue
		}
		shown = append(shown, r)
	}
	return shown, others
}

func ruleText(r ontology.Rule) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- **%s**: %s\n", r.ID, r.Text)
	if r.Picks != "" {
		fmt.Fprintf(&b, "  - Chosen: %s\n", r.Picks)
	}
	for _, over := range r.Over {
		fmt.Fprintf(&b, "  - Not: %s\n", oneLine(over))
	}
	for _, ok := range r.OK {
		fmt.Fprintf(&b, "  - Right: %s\n", ok)
	}
	for _, no := range r.No {
		fmt.Fprintf(&b, "  - Wrong: %s\n", no)
	}
	return b.String()
}

// Text is what the cut adds below an issue's own text.
func (c IssueCut) Text() string {
	var b strings.Builder
	if shown, others := c.rules(); len(shown) > 0 {
		b.WriteString("## Rules to keep\n\n")
		for _, r := range shown {
			b.WriteString(ruleText(r))
		}
		if len(others) > 0 {
			fmt.Fprintf(&b, "\nThese didn't fit; read them in `%s/`: %s.\n", ContextDir, strings.Join(others, ", "))
		}
		b.WriteString("\n")
	}
	var open, answered []string
	for _, q := range c.Asked {
		line := fmt.Sprintf("- **%s**: %s ", q.ID, oneLine(q.Text))
		switch {
		case strings.TrimSpace(q.Answer) != "":
			answered = append(answered, line+"Answer: "+oneLine(q.Answer))
		case strings.TrimSpace(q.Assume) != "":
			open = append(open, line+"Nobody has answered yet. Go on with: "+oneLine(q.Assume))
		default:
			open = append(open, line+"Nobody has answered yet. Choose, and say in the pull request what you chose.")
		}
	}
	for _, part := range c.Unsaid {
		open = append(open, fmt.Sprintf("- What `%s` and `%s` send each other is written nowhere. Look at what `%s` "+
			"has now, and say in the pull request what you assumed.", c.Unit, part, part))
	}
	for _, s := range []struct {
		title string
		lines []string
	}{{"Asked and answered", answered}, {"Assume this", open}} {
		if len(s.lines) > 0 {
			fmt.Fprintf(&b, "## %s\n\n%s\n\n", s.title, strings.Join(s.lines, "\n"))
		}
	}
	b.WriteString(cutPrecedence + "\n\n")
	about := make([]string, len(c.About))
	for i, id := range c.About {
		about[i] = "`" + id + "`"
	}
	fmt.Fprintf(&b, "Cut from %s, in `%s/`", strings.Join(about, ", "), ContextDir)
	if c.Repository != "" {
		fmt.Fprintf(&b, " of `%s`", c.Repository)
	}
	if c.Commit != "" {
		fmt.Fprintf(&b, " at commit %s", c.Commit)
	}
	b.WriteString(".")
	return b.String()
}

// cutCommit is the line of IssueCut.Text that names the commit.
var cutCommit = regexp.MustCompile("(?m)^Cut from .+, in `" + ContextDir + "/` of `.+` at commit ([0-9a-f]{1,64})\\.\r?$")

// CutCommit is the commit an issue's text says it was cut from, "" when it names
// none. The operator's line comes after what the planner wrote, so the last counts.
func CutCommit(body string) string {
	all := cutCommit.FindAllStringSubmatch(body, -1)
	if len(all) == 0 {
		return ""
	}
	return all[len(all)-1][1]
}

// CutRecord is what a Problem's status keeps of an issue that was cut.
type CutRecord struct {
	Unit  string
	About []string
	// Round is the round that filed it.
	Round int
	// Context is the commit it was cut from.
	Context string
	// Changed are the first changes since, "" for none.
	Changed []string
}

// CutTouch is a filed issue that a change touches: its place in the list, and
// each change in a sentence.
type CutTouch struct {
	At   int
	Says []string
}

// TouchedIssues are the issues that rest on something this context says
// otherwise than an older one, and all of them with the names their files have
// now.
func (r ContextReading) TouchedIssues(older ContextReading, issues []CutRecord) ([]CutTouch, []CutRecord) {
	tasks := make([]ontology.Task, len(issues))
	for i, c := range issues {
		tasks[i] = ontology.Task{Unit: c.Unit, About: c.About}
	}
	touched, now := r.graph.Touched(older.graph, tasks)
	followed := slices.Clone(issues)
	for i := range followed {
		followed[i].About = now[i].About
	}
	out := make([]CutTouch, len(touched))
	for i, t := range touched {
		out[i] = CutTouch{At: t.At, Says: t.Says}
		c := &followed[t.At]
		c.Changed = slices.Clone(c.Changed)
		for _, s := range t.Says {
			if s = clip(s, maxStatusChangedText); len(c.Changed) < MaxStatusChanged && !slices.Contains(c.Changed, s) {
				c.Changed = append(c.Changed, s)
			}
		}
	}
	return out, followed
}

// UnplannedChanges are the issues, by their place in the list, with a change no
// later round filed an issue about: what the next round's planner has to see.
func UnplannedChanges(issues []CutRecord) []int {
	var out []int
	for i, c := range issues {
		if len(c.Changed) > 0 && !slices.ContainsFunc(issues, func(later CutRecord) bool {
			return later.Round > c.Round && later.Unit == c.Unit &&
				slices.ContainsFunc(later.About, func(id string) bool { return slices.Contains(c.About, id) })
		}) {
			out = append(out, i)
		}
	}
	return out
}

// The section that an issue's text gets when the ontology changes, between
// two markers so that the next change finds it.
const (
	changedStart = "<!-- c4-ontology-changed -->"
	changedEnd   = "<!-- /c4-ontology-changed -->"
)

// ChangedIssueBody is an issue's text with changes to what it was cut from,
// added to those it lists already.
func ChangedIssueBody(body string, says []string) string {
	before, rest, found := strings.Cut(body, changedStart+"\n")
	var lines []string
	after := ""
	if found {
		var section string
		section, after, _ = strings.Cut(rest, changedEnd)
		for line := range strings.SplitSeq(section, "\n") {
			if strings.HasPrefix(line, "- ") {
				lines = append(lines, line)
			}
		}
	}
	for _, s := range says {
		line := "- " + clip(strings.ReplaceAll(oneLine(s), "<!--", "&lt;!--"), maxChangedLine)
		if !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	// The newest are the ones that count.
	lines = lines[max(0, len(lines)-maxChangedLines):]
	return strings.TrimRight(before, "\n") + "\n\n" + changedStart + "\n## Changed since this was cut\n\n" +
		"What this issue rests on is different now. Where the text above says otherwise, this counts.\n\n" +
		strings.Join(lines, "\n") + "\n" + changedEnd + "\n" + strings.TrimLeft(after, "\n")
}

// PlanTasks are the tasks of a plan's issues, for a planner to see what none
// of them is about.
func PlanTasks(files map[string]string) ([]ontology.Task, error) {
	var out []ontology.Task
	for _, p := range slices.Sorted(maps.Keys(files)) {
		issue, err := parsePlanIssue(p, files[p])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		if len(issue.About) > 0 {
			out = append(out, ontology.Task{Unit: issue.Unit, About: issue.About})
		}
	}
	return out, nil
}
