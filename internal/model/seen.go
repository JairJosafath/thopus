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
	"path"
	"slices"
	"strings"
	"time"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// What was seen working (docs/design.md, "What was seen is kept apart", #819):
// what a Unit's CI says of a commit on its main, which links that has seen
// work, and the files that keep it. Which links a check covers comes from the
// issues a round filed and nothing else: no pull request, test or commit can
// say it.

const (
	// SeenDir holds what was seen on the Problem repository's main, a file a
	// Unit. Only the operator writes it, and it reads no plan's.
	SeenDir = "seen"
	// seenCI starts the place of what a Unit's CI saw.
	seenCI = "ci/"
	// seenRefresh is how old the last look may be before another passing commit
	// is worth a commit of its own, when it says nothing new.
	seenRefresh = 24 * time.Hour
	// maxUnplannedSeen is how many unplanned things a Unit keeps, newest first.
	maxUnplannedSeen = 20
	// SeenHistory is how many commits of a Unit's main are looked at, and
	// SeenLooks at how many of them its CI is read at most.
	SeenHistory = 100
	SeenLooks   = 10
)

const seenHead = "# What was seen working. The operator writes this file from the Git host's CI, and only the operator does:\n" +
	"# a change made here by hand is written over.\n"

// SeenPath is the file of what was seen of a Unit.
func SeenPath(unit string) string { return SeenDir + "/" + unit + ".yaml" }

// SeenPlace is the place of what a Unit's CI saw.
func SeenPlace(unit string) string { return seenCI + unit }

// CommitLook is what a Unit's CI says of one commit.
type CommitLook struct {
	Commit string
	// State is "success", "failure", "pending" or "", for one that says nothing.
	State string
	// Run is the page of the run that says it, and At when that started.
	Run string
	At  time.Time
	// Failed are the runs that failed.
	Failed []int64
}

// LookAt judges a commit by its CI runs, listed newest first, and its checks:
// required, state and contexts as BaseState has them. Agents may be able to
// write a commit's statuses, so a status alone says nothing: a run has to say
// the same. Only runs a push or a pull request started count.
func LookAt(commit string, required []string, state string, contexts map[string]string, runs []WorkflowRun) CommitLook {
	look := CommitLook{Commit: commit}
	known := map[string]bool{}
	var passed, failed *WorkflowRun
	for i, run := range runs {
		key := run.Workflow + "\x00" + run.Event
		if run.Event != "push" && run.Event != "pull_request" || known[key] {
			continue
		}
		known[key] = true
		if run.Status != CIRunCompleted {
			look.State = checkPending
			return look
		}
		switch run.Conclusion {
		case checkSuccess:
			if passed == nil {
				passed = &runs[i]
			}
		case checkSkipped, "neutral":
		case checkCancelled:
			// It was stopped, which says nothing of the code.
			return look
		default:
			if failed == nil {
				failed = &runs[i]
			}
			look.Failed = append(look.Failed, run.ID)
		}
	}
	base := BaseState(required, state, contexts)
	switch {
	case failed != nil && checksFailed(base):
		look.State, look.Run, look.At = checkFailure, failed.URL, failed.Started
	case failed == nil && passed != nil && base == checkSuccess:
		look.State, look.Run, look.At = checkSuccess, passed.URL, passed.Started
	case base == checkPending:
		look.State = checkPending
	}
	return look
}

// Passes, Fails and Runs say how the look came out.
func (l CommitLook) Passes() bool { return l.State == checkSuccess }
func (l CommitLook) Fails() bool  { return l.State == checkFailure }
func (l CommitLook) Runs() bool   { return l.State == checkPending }

// SeenWork is a merged issue of a Unit whose code a passing commit has.
type SeenWork struct {
	Number int
	Title  string
	// About is what a round cut it from; none for an issue no round filed.
	About []string
}

// SeenNews is what a Unit's CI has to say.
type SeenNews struct {
	Unit string
	// Passed is the newest commit that passed, none without a commit, and Done
	// the issues it has, oldest first.
	Passed CommitLook
	Done   []SeenWork
	// Fails is the newest commit with a result, when that failed, and again once
	// its failed jobs ran again.
	Fails CommitLook
}

// See is what was seen, with the news in it: a passing check has seen the links
// its issues cover, and a failing one no longer sees any it saw before. What
// says nothing new is left as it was, so that main gets no commit for it.
func (r ContextReading) See(seen []ontology.Sighting, news SeenNews, now time.Time) []ontology.Sighting {
	place := SeenPlace(news.Unit)
	last := map[string]ontology.Sighting{}
	fails := map[string]bool{}
	var out, unplanned []ontology.Sighting
	for _, s := range r.WithSeen(seen).graph.Seen() {
		switch {
		case s.Where != place:
			out = append(out, s)
		case s.About == "":
			unplanned = append(unplanned, s)
		case s.Seen == ontology.Confirmed:
			last[s.About] = s
		default:
			fails[s.About] = true
		}
	}
	failing := news.Fails.Commit != ""
	if news.Passed.Commit != "" {
		saw := func(because string) ontology.Sighting {
			return ontology.Sighting{Seen: ontology.Confirmed, Where: place, At: stamp(news.Passed.At, now),
				Commit: news.Passed.Commit, Run: news.Passed.Run, Because: because}
		}
		fresh := map[string]ontology.Sighting{}
		var odd bool
		for _, w := range news.Done {
			because := fmt.Sprintf("#%d %s", w.Number, clip(oneLine(w.Title), maxStatusContextText))
			if len(w.About) == 0 {
				id := fmt.Sprintf("%s-%d", news.Unit, w.Number)
				if _, ok := r.graph.Get(news.Unit); ok && !slices.ContainsFunc(unplanned, func(s ontology.Sighting) bool { return s.ID == id }) {
					s := ontology.NewUnplanned(id, fmt.Sprintf("Issue #%d “%s” was merged and passes, and nothing in the context "+
						"says so", w.Number, clip(oneLine(w.Title), maxStatusContextText)), news.Unit)
					s.Where, s.At, s.Commit, s.Run = place, stamp(news.Passed.At, now), news.Passed.Commit, news.Passed.Run
					unplanned, odd = append(unplanned, s), true
				}
				continue
			}
			for _, id := range r.graph.Covers(ontology.Task{Unit: news.Unit, About: w.About}) {
				fresh[id] = saw(because)
			}
		}
		again := odd
		for id := range fresh {
			again = again || last[id].About == ""
		}
		// Of what was seen before, a passing commit says it still works.
		for _, s := range last {
			at, err := time.Parse(time.RFC3339, s.At)
			again = again || fails[s.About] || err != nil || now.Sub(at) >= seenRefresh && s.Commit != news.Passed.Commit
		}
		switch {
		case failing:
			// It passed before what fails now: news only of what nobody saw yet.
			for id, s := range fresh {
				if last[id].About == "" {
					s.About = id
					last[id] = s
				}
			}
		case again:
			for id, s := range last {
				if _, ok := fresh[id]; !ok {
					fresh[id] = saw(s.Because)
				}
			}
			for id, s := range fresh {
				s.About = id
				last[id] = s
			}
			clear(fails)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(last)) {
		s := last[id]
		out = append(out, s)
		if failing || fails[id] {
			out = append(out, r.failed(seen, s, news, place, now))
		}
	}
	if over := len(unplanned) - maxUnplannedSeen; over > 0 {
		slices.SortStableFunc(unplanned, func(a, b ontology.Sighting) int { return strings.Compare(b.At, a.At) })
		unplanned = unplanned[:maxUnplannedSeen]
	}
	return append(out, unplanned...)
}

// failed is that something seen before fails now: as it was found first.
func (r ContextReading) failed(seen []ontology.Sighting, worked ontology.Sighting, news SeenNews, place string,
	now time.Time) ontology.Sighting {
	for _, s := range seen {
		if s.About == worked.About && s.Where == place && s.Seen == ontology.Missing {
			return s
		}
	}
	at := stamp(news.Fails.At, now)
	if before, err := time.Parse(time.RFC3339, worked.At); err == nil {
		// A run may have started before the one that passed ended.
		at = stamp(laterOf(news.Fails.At, before.Add(time.Second)), now)
	}
	return ontology.Sighting{About: worked.About, Seen: ontology.Missing, Where: place, At: at,
		Commit: news.Fails.Commit, Run: news.Fails.Run}
}

func laterOf(a, b time.Time) time.Time {
	if a.Before(b) {
		return b
	}
	return a
}

func stamp(at, now time.Time) string {
	if at.IsZero() {
		at = now
	}
	return at.UTC().Format(time.RFC3339)
}

// WithSeen is the same context with what was seen of it.
func (r ContextReading) WithSeen(seen []ontology.Sighting) ContextReading {
	r.graph = r.graph.WithSeen(seen)
	return r
}

// CanBeSeen reports whether the context has a typed file: free notes have
// nothing to see.
func (r ContextReading) CanBeSeen() bool {
	return slices.ContainsFunc(r.files, func(f ContextFile) bool { return f.Typed })
}

// ReadSeen reads what was seen from main's files, and says what it can't read.
func ReadSeen(files map[string]string) ([]ontology.Sighting, error) {
	of := ontology.Files{}
	for p, text := range files {
		if path.Dir(p) == SeenDir {
			of[p] = text
		}
	}
	seen, errs := ontology.ReadSeen(of)
	if len(errs) > 0 {
		return seen, errs
	}
	return seen, nil
}

// SeenFiles are the files that hold what was seen, by path.
func SeenFiles(seen []ontology.Sighting) (map[string]string, error) {
	of := map[string][]ontology.Sighting{}
	for _, s := range seen {
		p := SeenPath(path.Base(s.Where))
		of[p] = append(of[p], s)
	}
	out := map[string]string{}
	for p, list := range of {
		text, err := ontology.WriteSeen(seenHead, list)
		if err != nil {
			return nil, err
		}
		out[p] = text
	}
	return out, nil
}

// CarrySeen is what was seen of main's context as it stands after a round or a
// person changed it: a link that changed is one nobody has seen.
func CarrySeen(seen []ontology.Sighting, main []ContextFile, units []ontology.Unit, round []ContextFile,
	changes []ontology.Proposal) []ontology.Sighting {
	if len(seen) == 0 {
		return nil
	}
	return ontology.Plan(contextTexts(main), units, contextAsk(round, changes)).Carry(seen)
}

// UnplannedSeen are the ids of what was seen and is in no plan, which a rule or
// a question may close.
func UnplannedSeen(seen []ontology.Sighting) []string {
	var out []string
	for _, s := range seen {
		if s.About == "" {
			out = append(out, s.ID)
		}
	}
	return out
}

// checkUnplanned refuses a plan that closes something unplanned nobody saw.
func checkUnplanned(was, is ContextReading, known []string, refuse func(string, string, ...any)) {
	before := was.graph.ClosesUnplanned()
	for id, pin := range is.graph.ClosesUnplanned() {
		if _, ok := before[id]; !ok && !slices.Contains(known, id) {
			refuse(PlanContextDir+"/"+pin+".md", "closes %q, and nothing by that name was seen; use a name %s has",
				ontology.UnplannedKey(id), ContextGapsFile)
		}
	}
}

// MainFails is the question for the person when a Unit's main fails and
// links that worked fail with it. Nothing in the context is changed for it.
func MainFails(unit, commit, run string, lost []string, since time.Time) NeedsYou {
	names := make([]string, 0, 3)
	for _, id := range lost[:min(len(lost), 3)] {
		names = append(names, "`"+id+"`")
	}
	what := strings.Join(names, ", ")
	if more := len(lost) - len(names); more > 0 {
		what += fmt.Sprintf(" and %d more", more)
	}
	question := fmt.Sprintf("The checks of %s fail on its main at %s, and these worked before: %s. What should happen?",
		unit, commit[:min(len(commit), 12)], what)
	why := "The plan still says they work, and thopus never changes it by itself."
	if run != "" {
		why += " The run: " + run
	}
	return NeedsYou{Kind: AttentionUnit, Name: unit, Question: question,
		Recommend: "Fix main's checks, or revert the change that broke them.", Why: why, Since: since}
}

// maxStatusSeen is how much of what was seen a Problem's status lists.
const maxStatusSeen = 300

// SeenStatus is what was seen as a Problem's status shows it: what fails now
// first, then what nobody planned, then what works, and how many there are.
func (r ContextReading) SeenStatus() (list []ontology.Sighting, all int) {
	var fails, works []ontology.Sighting
	done := map[string]bool{}
	seen := r.graph.Seen()
	slices.SortStableFunc(seen, func(a, b ontology.Sighting) int { return strings.Compare(a.About, b.About) })
	for _, s := range seen {
		if s.About == "" || done[s.About] {
			continue
		}
		done[s.About] = true
		switch p, worked, failed := r.graph.Proved(s.About); p {
		case ontology.FailsNow:
			fails = append(fails, worked, failed)
		case ontology.SeenWorking:
			works = append(works, worked)
		}
	}
	list = slices.Concat(fails, r.graph.Unplanned(), works)
	all = len(list)
	list = list[:min(all, maxStatusSeen)]
	for i, s := range list {
		list[i].Say, list[i].Commit = clip(s.Say, maxStatusContextWrong), clip(s.Commit, 64)
	}
	return list, all
}

// seenLines are what gaps.md says of what was seen: only what differs from the
// plan, as a link nobody has seen yet is no gap.
func (r ContextReading) seenLines() (fails, unplanned []string) {
	list, _ := r.SeenStatus()
	for _, s := range list {
		switch {
		case s.About == "":
			unplanned = append(unplanned, fmt.Sprintf("%s: %s [%s]", strings.Join(s.Near, ", "), oneLine(s.Say), ontology.UnplannedKey(s.ID)))
		case s.Seen == ontology.Missing:
			fails = append(fails, fmt.Sprintf("%s: fails in %s since %s", s.About, s.Where, s.At))
		}
	}
	return fails, unplanned
}
