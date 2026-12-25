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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/JairJosafath/thopus/internal/ontology"
)

func TestLookAt819(t *testing.T) {
	t.Parallel()
	required := []string{"check / check (*"}
	run := func(workflow, event, status, conclusion string) WorkflowRun {
		return WorkflowRun{ID: 7, Workflow: workflow, Event: event, Status: status, Conclusion: conclusion, URL: "run"}
	}
	green := map[string]string{"check / check (push)": "success"}
	red := map[string]string{"check / check (push)": "failure"}
	pass, fail := run("check.yaml", "push", "completed", "success"), run("check.yaml", "push", "completed", "failure")
	for _, tc := range []struct {
		name     string
		contexts map[string]string
		runs     []WorkflowRun
		want     string
	}{
		{"a run and its status pass", green, []WorkflowRun{pass}, "success"},
		{"a status no run backs, as an agent could write", green, nil, ""},
		{"a status that says otherwise than its run", green, []WorkflowRun{fail}, ""},
		{"a run by hand backs nothing", green, []WorkflowRun{run("check.yaml", "workflow_dispatch", "completed", "success")}, ""},
		{"a skipped run backs nothing", green, []WorkflowRun{run("check.yaml", "push", "completed", "skipped")}, ""},
		{"another workflow's run passes, and the check has no status", nil, []WorkflowRun{pass}, ""},
		{"it fails", red, []WorkflowRun{fail}, "failure"},
		{"a red status no run backs", red, []WorkflowRun{pass}, ""},
		{"it was cancelled, which says nothing", red, []WorkflowRun{run("check.yaml", "push", "completed", "cancelled")}, ""},
		{"it still runs", green, []WorkflowRun{run("check.yaml", "push", "in_progress", "")}, "pending"},
		{"the newest run of a workflow counts", green, []WorkflowRun{pass, fail}, "success"},
		{"another workflow failed", green, []WorkflowRun{pass, run("deploy.yaml", "push", "completed", "failure")}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := LookAt("abc", required, "", tc.contexts, tc.runs); got.State != tc.want {
				t.Errorf("got %+v, want %q", got, tc.want)
			}
		})
	}
}

const (
	lintDone    = "lint/performed by/linter"
	lintChanges = "lint/changes/finding"
)

func seenContext(t *testing.T, more ...ContextFile) ([]ContextFile, []ontology.Unit) {
	t.Helper()
	file := func(name, text string) ContextFile {
		files := ReadContextDir(map[string]string{ContextDir + "/" + name + ".md": text}, ContextDir)
		if len(files) != 1 {
			t.Fatalf("%s: %v", name, files)
		}
		return files[0]
	}
	return append([]ContextFile{
		file("lint", "---\nkind: Step\ncore: action\nname: lint\ntrigger: a save\nlinks:\n  - {to: linter, as: performed by}\n"+
			"  - {to: finding, as: changes, effect: made}\n---\nReads a rule.\n"),
		file("finding", "---\nkind: Concept\ncore: thing\nname: finding\nlinks:\n  - {to: linter, as: kept by}\n---\nOne mistake.\n"),
	}, more...), []ontology.Unit{{Name: "linter"}}
}

func seenAs(seen []ontology.Sighting) string {
	out := make([]string, len(seen))
	for i, s := range seen {
		name := s.About + s.ID
		out[i] = name + " " + s.Seen + " " + s.Commit + " " + s.At
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

func TestSee819(t *testing.T) {
	t.Parallel()
	files, units := seenContext(t)
	r := ReadContext(files, units)
	noon := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	passed := func(commit string, at time.Time) CommitLook {
		return CommitLook{Commit: commit, State: "success", Run: "run-" + commit, At: at}
	}
	failed := func(commit string, at time.Time) CommitLook {
		return CommitLook{Commit: commit, State: "failure", Run: "run-" + commit, At: at}
	}
	done := []SeenWork{{Number: 4, Title: "Lint", About: []string{"lint"}}}
	first := r.See(nil, SeenNews{Unit: "linter", Passed: passed("a", noon), Done: done}, noon)
	if got, want := seenAs(first), lintChanges+" confirmed a 2026-12-20T12:00:00Z\n"+lintDone+" confirmed a 2026-12-20T12:00:00Z"; got != want {
		t.Fatalf("first:\n%s", got)
	}
	if s := first[0]; s.Where != "ci/linter" || s.Run != "run-a" || s.Because != "#4 Lint" {
		t.Errorf("says %+v", s)
	}

	t.Run("nothing new is no change", func(t *testing.T) {
		t.Parallel()
		soon := noon.Add(time.Hour)
		if got := r.See(first, SeenNews{Unit: "linter", Passed: passed("b", soon), Done: done}, soon); seenAs(got) != seenAs(first) {
			t.Error(seenAs(got))
		}
	})
	t.Run("a day later it is seen again", func(t *testing.T) {
		t.Parallel()
		next := noon.Add(25 * time.Hour)
		if got := seenAs(r.See(first, SeenNews{Unit: "linter", Passed: passed("b", next)}, next)); strings.Count(got, " b ") != 2 {
			t.Error(got)
		}
	})
	t.Run("work without what it is about covers nothing", func(t *testing.T) {
		t.Parallel()
		if got := r.See(nil, SeenNews{Unit: "linter", Passed: passed("a", noon)}, noon); len(got) != 0 {
			t.Error(got)
		}
	})

	lost := r.See(first, SeenNews{Unit: "linter", Passed: passed("a", noon), Fails: failed("b", noon.Add(time.Hour))}, noon.Add(2*time.Hour))
	t.Run("a failure keeps when it worked", func(t *testing.T) {
		t.Parallel()
		if len(lost) != 4 || strings.Count(seenAs(lost), "confirmed a") != 2 || strings.Count(seenAs(lost), "missing b") != 2 {
			t.Fatal(seenAs(lost))
		}
		if list, all := r.WithSeen(lost).SeenStatus(); all != 4 || list[0].About != lintChanges || list[1].Seen != ontology.Missing {
			t.Errorf("status %v", list)
		}
		if gaps := r.WithSeen(lost).GapsFile("p"); !strings.Contains(gaps, "## Worked before, and fails now") {
			t.Error(gaps)
		}
		q := MainFails("linter", "b", "run-b", []string{lintChanges}, noon)
		if q.Kind != AttentionUnit || !strings.Contains(q.Question, lintChanges) {
			t.Errorf("asks %+v", q)
		}
	})
	t.Run("the same failure again is no change", func(t *testing.T) {
		t.Parallel()
		if got := r.See(lost, SeenNews{Unit: "linter", Fails: failed("c", noon.Add(3*time.Hour))}, noon.Add(3*time.Hour)); seenAs(got) != seenAs(lost) {
			t.Error(seenAs(got))
		}
	})
	t.Run("and once it passes nothing is lost", func(t *testing.T) {
		t.Parallel()
		at := noon.Add(4 * time.Hour)
		got := r.See(lost, SeenNews{Unit: "linter", Passed: passed("d", at)}, at)
		if len(got) != 2 || strings.Count(seenAs(got), "confirmed d") != 2 {
			t.Error(seenAs(got))
		}
	})
	t.Run("files hold it, by Unit", func(t *testing.T) {
		t.Parallel()
		out, err := SeenFiles(lost)
		if err != nil || len(out) != 1 {
			t.Fatal(out, err)
		}
		back, err := ReadSeen(out)
		if err != nil || seenAs(back) != seenAs(lost) {
			t.Errorf("read back %s, %v", seenAs(back), err)
		}
	})
	t.Run("a link that changes loses it, in a round or by a person", func(t *testing.T) {
		t.Parallel()
		changes, err := ontology.ParseProposals("plan/changes.yaml", "- {set: "+lintChanges+", key: effect, value: dropped, why: w}")
		if err != nil {
			t.Fatal(err)
		}
		if got := CarrySeen(first, files, units, nil, changes); len(got) != 1 || got[0].About != lintDone {
			t.Error(seenAs(got))
		}
	})
}

func TestUnplannedSeen819(t *testing.T) {
	t.Parallel()
	files, units := seenContext(t)
	r := ReadContext(files, units)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	news := SeenNews{Unit: "linter", Passed: CommitLook{Commit: "a", State: "success", At: now}}
	for n := range maxUnplannedSeen + 5 {
		news.Done = append(news.Done, SeenWork{Number: n + 1, Title: "Extra\nthing"})
	}
	seen := r.See(nil, news, now)
	if len(seen) != maxUnplannedSeen {
		t.Errorf("keeps %d", len(seen))
	}
	if gaps := r.WithSeen(seen).GapsFile("p"); !strings.Contains(gaps, "## Seen, and in no plan") || !strings.Contains(gaps, "“Extra thing” was merged") {
		t.Error(gaps)
	}
	rule := func(id string) ContextFile {
		return ReadContextDir(map[string]string{ContextDir + "/extra.md": "---\nkind: Rule\ncore: rule\nname: extra\nabout: [linter]\n" +
			"closes: [unplanned " + id + "]\n---\nIt stays out.\n"}, ContextDir)[0]
	}
	for id, wrong := range map[string]int{"linter-1": 0, "linter-99": 1} {
		more, _ := seenContext(t, rule(id))
		var refused []string
		checkUnplanned(r, ReadContext(more, units), UnplannedSeen(seen), func(subject, _ string, _ ...any) { refused = append(refused, subject) })
		if len(refused) != wrong {
			t.Errorf("%s: refused %v", id, refused)
		}
	}
}

// Free notes have nothing to see, and get no file.
func TestNotesHaveNothingSeen819(t *testing.T) {
	t.Parallel()
	notes := ReadContextDir(map[string]string{ContextDir + "/idea.md": "---\nkind: Concept\nname: idea\n---\nAn idea.\n"}, ContextDir)
	r := ReadContext(notes, nil)
	if r.CanBeSeen() || r.GapsFile("p") != "" {
		t.Error("a note asks for something")
	}
	if out, err := SeenFiles(nil); err != nil || len(out) != 0 {
		t.Error(out, err)
	}
}
