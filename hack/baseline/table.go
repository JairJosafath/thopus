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
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
)

// row is one idea of a table: the averages of its runs that gave a plan.
type row struct {
	id, title string
	tiny      bool
	aside     bool
	runs      []*planned
	planned   int
	failed    int
	refused   int

	notes, plan, second float64 // shares of the checklists
	wrong               float64
	parts, issues       float64
	noteFiles, files    float64
	questions           float64
	usd, minutes        float64
}

func mean(runs []*planned, of func(*planned) float64) float64 {
	if len(runs) == 0 {
		return 0
	}
	total := 0.0
	for _, p := range runs {
		total += of(p)
	}
	return total / float64(len(runs))
}

// cover is the share of the checklist a plan covers, over its scorings.
func (p *planned) cover() (notes, plan float64) {
	for _, s := range p.Scores {
		n, w := s.share()
		notes, plan = notes+n, plan+w
	}
	k := float64(max(1, len(p.Scores)))
	return notes / k, plan / k
}

func (p *planned) wrong() int {
	if p.Reading == nil {
		return 0
	}
	return len(p.Reading.Wrong)
}

func (r *results) rows() []row {
	all, _ := loadIdeas(everyIdea)
	var out []row
	for _, i := range all {
		w := row{id: i.ID, title: i.Title, tiny: i.Tiny, aside: i.Aside}
		for _, p := range r.Runs {
			if p.Idea != i.ID {
				continue
			}
			w.usd += p.USD
			if p.Files == nil {
				w.failed++
				continue
			}
			if len(p.Refused) > 0 {
				w.refused++
			}
			w.runs = append(w.runs, p)
		}
		w.planned = len(w.runs)
		if w.planned+w.failed == 0 {
			continue
		}
		w.usd /= float64(w.planned + w.failed)
		w.notes = mean(w.runs, func(p *planned) float64 { n, _ := p.cover(); return n })
		w.plan = mean(w.runs, func(p *planned) float64 { _, n := p.cover(); return n })
		w.second = mean(w.runs, func(p *planned) float64 {
			if p.Second == nil {
				return math.NaN()
			}
			_, n := p.Second.share()
			return n
		})
		w.wrong = mean(w.runs, func(p *planned) float64 { return float64(p.wrong()) })
		w.parts = mean(w.runs, func(p *planned) float64 { return float64(p.size().Parts) })
		w.issues = mean(w.runs, func(p *planned) float64 { return float64(p.size().Issues) })
		w.noteFiles = mean(w.runs, func(p *planned) float64 { return float64(p.size().Notes) })
		w.files = mean(w.runs, func(p *planned) float64 { return float64(p.size().Files) })
		w.questions = mean(w.runs, func(p *planned) float64 { return float64(p.size().Questions) })
		w.minutes = mean(w.runs, func(p *planned) float64 { return p.Minutes })
		out = append(out, w)
	}
	return out
}

// each lists a value of every run, such as "62 / 56".
func (w row) each(of func(*planned) string) string {
	if len(w.runs) == 0 {
		return "-"
	}
	parts := make([]string, 0, len(w.runs))
	for _, p := range w.runs {
		parts = append(parts, of(p))
	}
	return strings.Join(parts, " / ")
}

func percent(share float64) string { return fmt.Sprintf("%.0f", 100*share) }

// average is the mean over the ideas that aren't tiny, one idea one vote.
func average(rows []row, of func(row) float64) float64 {
	total, n := 0.0, 0
	for _, w := range rows {
		if !w.tiny && !w.aside && w.planned > 0 {
			total, n = total+of(w), n+1
		}
	}
	return total / float64(max(1, n))
}

// markdown is the table of one run.
func (r *results) markdown() string {
	rows := r.rows()
	var b strings.Builder
	fmt.Fprintf(&b, "thopus %s, %s. Planned by %s %s, scored and read by %s.\n\n",
		r.Commit, r.Date, r.Planner, r.way(), r.Judge)
	b.WriteString("Each cell has one value per run. Coverage is the percentage of the idea's checklist.\n\n")
	b.WriteString("| Idea | In the notes | Whole plan | Facts wrong | Parts | Issues | " +
		"Notes | Files | Questions | Cost | Minutes |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
	num := func(of func(*planned) int) func(*planned) string {
		return func(p *planned) string { return fmt.Sprint(of(p)) }
	}
	scored := func(p *planned, s string) string {
		if len(p.Scores) == 0 {
			return "-"
		}
		return s
	}
	for _, w := range rows {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n", w.title,
			w.each(func(p *planned) string { n, _ := p.cover(); return scored(p, percent(n)) }),
			w.each(func(p *planned) string { _, n := p.cover(); return scored(p, percent(n)) }),
			w.each(func(p *planned) string {
				if p.Reading == nil {
					return "-"
				}
				return fmt.Sprint(p.wrong())
			}),
			w.each(num(func(p *planned) int { return p.size().Parts })),
			w.each(num(func(p *planned) int { return p.size().Issues })),
			w.each(num(func(p *planned) int { return p.size().Notes })),
			w.each(num(func(p *planned) int { return p.size().Files })),
			w.each(num(func(p *planned) int { return p.size().Questions })),
			w.each(func(p *planned) string { return fmt.Sprintf("$%.2f", p.USD) }),
			w.each(func(p *planned) string { return fmt.Sprintf("%.1f", p.Minutes) }))
	}
	avg := func(of func(row) float64) float64 { return average(rows, of) }
	fmt.Fprintf(&b, "| **Average, without the tiny idea** | **%s** | **%s** | "+
		"%.1f | %.1f | %.1f | %.1f | %.1f | %.1f | $%.2f | %.1f |\n",
		percent(avg(func(w row) float64 { return w.notes })), percent(avg(func(w row) float64 { return w.plan })),
		avg(func(w row) float64 { return w.wrong }), avg(func(w row) float64 { return w.parts }),
		avg(func(w row) float64 { return w.issues }), avg(func(w row) float64 { return w.noteFiles }),
		avg(func(w row) float64 { return w.files }), avg(func(w row) float64 { return w.questions }),
		avg(func(w row) float64 { return w.usd }), avg(func(w row) float64 { return w.minutes }))
	r.remarks(&b, rows)
	b.WriteString(passTable(rows))
	return b.String()
}

// remarks says under the table what its numbers rest on.
func (r *results) remarks(b *strings.Builder, rows []row) {
	runs, refused, failed := 0, 0, 0
	for _, w := range rows {
		runs, refused, failed = runs+w.planned, refused+w.refused, failed+w.failed
	}
	fmt.Fprintf(b, "\n- %d of %d plans passed thopus's own check", runs-refused, runs)
	if failed > 0 {
		fmt.Fprintf(b, "; %d runs gave no plan and count only in the cost", failed)
	}
	b.WriteString(".\n")
	plan := r.plansSpent()
	_, judge := r.judgeSpent()
	fmt.Fprintf(b, "- The run cost $%.2f at list prices: $%.2f to plan, $%.2f to score and read.\n",
		plan+judge, plan, judge)
	b.WriteString(r.steadiness())
	b.WriteString(chance(rows))
	for _, w := range rows {
		if !math.IsNaN(w.second) && w.planned > 0 {
			fmt.Fprintf(b, "- %s against the second checklist, by someone who had not seen the first: %s%% of the whole plan, "+
				"%s%% on the first.\n", w.title, percent(w.second), percent(w.plan))
		}
	}
	unfound := 0
	for _, p := range r.Runs {
		for _, s := range append(slices.Clip(p.Scores), p.Second) {
			if s == nil {
				continue
			}
			for _, pt := range s.Points {
				if pt.Unfound {
					unfound++
				}
			}
		}
	}
	fmt.Fprintf(b, "- %d grades counted as no because the judge's quote is not in the plan.\n", unfound)
}

// steadiness says how far two scorings of the same plan differ.
func (r *results) steadiness() string {
	twice, points, same := 0, 0, 0
	notes, plan := 0.0, 0.0
	for _, p := range r.Runs {
		if len(p.Scores) < 2 {
			continue
		}
		twice++
		a, b := p.Scores[0], p.Scores[1]
		for n := range a.Points {
			points += 2
			if a.Points[n].Notes == b.Points[n].Notes {
				same++
			}
			if a.Points[n].Plan == b.Points[n].Plan {
				same++
			}
		}
		an, ap := a.share()
		bn, bp := b.share()
		notes, plan = notes+math.Abs(an-bn), plan+math.Abs(ap-bp)
	}
	if twice == 0 {
		return ""
	}
	return fmt.Sprintf("- %d plans were scored twice: %d of %d grades were the same, and "+
		"a plan's percentage moved by %s points "+
		"in the notes and %s in the whole plan on average.\n", twice, same, points,
		percent(notes/float64(twice)), percent(plan/float64(twice)))
}

// compare sets two runs side by side. It refuses when they weren't scored
// the same way: score the old plans again first.
func compare(before, after *results) (string, error) {
	if why := differ(before, after); why != "" {
		return "", fmt.Errorf("can't compare: the earlier results have %s; score its plans again with -plans", why)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Before (thopus %s, %s, %s) → after (thopus %s, %s, %s), the average of the runs:\n\n",
		before.Commit, before.Date, before.way(), after.Commit, after.Date, after.way())
	b.WriteString("| Idea | In the notes | Whole plan | Facts wrong | Parts | Files | Questions | Cost |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	line := func(title string, a, z func(func(row) float64) float64) {
		both := func(form string, of func(row) float64) string { return fmt.Sprintf(form+" → "+form, a(of), z(of)) }
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n", title,
			both("%.0f", func(w row) float64 { return 100 * w.notes }),
			both("%.0f", func(w row) float64 { return 100 * w.plan }),
			both("%.1f", func(w row) float64 { return w.wrong }), both("%.1f", func(w row) float64 { return w.parts }),
			both("%.1f", func(w row) float64 { return w.files }), both("%.1f", func(w row) float64 { return w.questions }),
			both("$%.2f", func(w row) float64 { return w.usd }))
	}
	var old, now []row
	for _, w := range after.rows() {
		rows := before.rows()
		i := slices.IndexFunc(rows, func(x row) bool { return x.id == w.id })
		if i < 0 || rows[i].planned == 0 || w.planned == 0 {
			continue
		}
		old, now = append(old, rows[i]), append(now, w)
		line(w.title, func(of func(row) float64) float64 { return of(rows[i]) },
			func(of func(row) float64) float64 { return of(w) })
	}
	if len(now) == 0 {
		return "", errors.New("can't compare: no idea has a plan in both results")
	}
	line("**Average, without the tiny idea**", func(of func(row) float64) float64 { return average(old, of) },
		func(of func(row) float64) float64 { return average(now, of) })
	return b.String(), nil
}

// grown says what of the tiny ideas is bigger than it was in any run before:
// their parts, notes, files and questions.
func grown(before, after *results) []string {
	var out []string
	for _, w := range after.rows() {
		rows := before.rows()
		i := slices.IndexFunc(rows, func(x row) bool { return x.id == w.id })
		if !w.tiny || i < 0 || rows[i].planned == 0 || w.planned == 0 {
			continue
		}
		for _, c := range []struct {
			what string
			of   func(size) int
		}{
			{"parts", func(s size) int { return s.Parts }},
			{"notes", func(s size) int { return s.Notes }},
			{"files", func(s size) int { return s.Files }},
			{"questions", func(s size) int { return s.Questions }},
		} {
			most := func(runs []*planned) int {
				n := 0
				for _, p := range runs {
					n = max(n, c.of(p.size()))
				}
				return n
			}
			if was, is := most(rows[i].runs), most(w.runs); is > was {
				out = append(out, fmt.Sprintf("%s went from %d %s to %d", w.id, was, c.what, is))
			}
		}
	}
	return out
}

// chance says how far two runs of the same planner on the same idea differ:
// a smaller difference between two planners means nothing.
func chance(rows []row) string {
	pairs, notes, plan := 0, 0.0, 0.0
	for _, w := range rows {
		if len(w.runs) < 2 || len(w.runs[0].Scores) == 0 || len(w.runs[1].Scores) == 0 {
			continue
		}
		an, ap := w.runs[0].cover()
		bn, bp := w.runs[1].cover()
		pairs, notes, plan = pairs+1, notes+math.Abs(an-bn), plan+math.Abs(ap-bp)
	}
	if pairs == 0 {
		return ""
	}
	return fmt.Sprintf("- Two runs of the same planner on the same idea differ by "+
		"%s points in the notes and %s in the whole "+
		"plan on average, over %d ideas.\n", percent(notes/float64(pairs)), percent(plan/float64(pairs)), pairs)
}

// passTable says what each run's passes did; "" when none was made with them.
func passTable(rows []row) string {
	var b strings.Builder
	for _, w := range rows {
		for _, p := range w.runs {
			if p.Over == "" {
				continue
			}
			if b.Len() == 0 {
				b.WriteString("\nWhat the passes did. *Found* counts the reader's findings and what the files don't tell.\n\n" +
					"| Idea, run | Gaps closed | Looked up | Found, then found again | Sent back | " +
					"First plan | Passes | Over because |\n" +
					"| --- | --- | --- | --- | --- | --- | --- | --- |\n")
			}
			closed, looked, found, back, passes := "-", "-", []string{}, 0, 0.0
			for _, c := range p.Calls {
				back += len(c.Refused)
				if c.Step != "" {
					passes += c.USD
				}
				switch {
				case c.Failed != "":
				case c.Step == model.StepClose:
					closed = fmt.Sprintf("%d of %d", c.Closed, c.Gaps)
				case c.Step == model.StepLookUp:
					looked = fmt.Sprint(c.LookedUp)
				case c.Step.ReadsFresh():
					found = append(found, fmt.Sprint(c.Found))
				}
			}
			if len(found) == 0 {
				found = []string{"-"}
			}
			fmt.Fprintf(&b, "| %s, %d | %s | %s | %s | %d | $%.2f | $%.2f | %s |\n", w.title, p.Run, closed, looked,
				strings.Join(found, ", "), back, p.USD-passes, passes, p.Over)
		}
	}
	return b.String()
}
