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
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"

	"github.com/JairJosafath/thopus/internal/model"
)

// price is what one plan and one call of the judge cost, in US dollars.
type price struct{ plan, judge float64 }

// measured is what one planning call and its scoring cost on average at list
// prices, rounded up (results/), and measuredPasses what the one plan with every
// step cost (#820), which is more than the five before it. An
// earlier results file named with -before or -plans, or gone on with at -out,
// gives its own averages instead, when its plans were made the same way.
var measured, measuredPasses = price{plan: 0.40, judge: 0.03}, price{plan: 4.70, judge: 0.06}

// tryPrices are what one try of each step cost in that plan, rounded up; ""
// is the planning call.
var tryPrices = map[model.PassStep]float64{
	"": 1.15, model.StepClose: 0.35, model.StepLookUp: 0.55, model.StepRead: 0.40,
	model.StepAsk: 1.05, model.StepReadAgain: 0.45, model.StepCorrect: 0.50,
}

func prices(o options) (price, error) {
	out := measured
	if !o.oneCall {
		out = measuredPasses
	}
	for _, path := range []string{o.before, o.plans, o.out} {
		if path == "" {
			continue
		}
		r, err := readResults(path)
		if errors.Is(err, os.ErrNotExist) && path == o.out {
			continue
		}
		if err != nil {
			return out, err
		}
		plans, plan, judged, judge := r.spent()
		if plans > 0 && plan > 0 && r.Planner == o.planner && r.Passes != o.oneCall {
			out.plan = plan / float64(plans)
		}
		if judged > 0 && judge > 0 && r.Judge == o.judge {
			out.judge = judge / float64(judged)
		}
	}
	return out, nil
}

// spent counts the plans and the judge's calls with an answer, and their cost.
func (r *results) spent() (plans int, plan float64, judged int, judge float64) {
	for _, p := range r.Runs {
		plans++
		plan += p.USD
		for _, s := range append(slices.Clip(p.Scores), p.Second) {
			if s != nil {
				judged++
				judge += s.USD
			}
		}
		if p.Reading != nil {
			judged++
			judge += p.Reading.USD
		}
	}
	return plans, plan, judged, judge
}

// work is what a run still has to do.
type work struct{ plans, scores, again, second, readings int }

func (t work) judged() int { return t.scores + t.again + t.second + t.readings }

// todo counts what is missing from the results.
func (r *results) todo(ideas []idea, o options) work {
	var t work
	for _, i := range ideas {
		for n := 1; n <= o.runs; n++ {
			p := r.find(i.ID, n)
			if p == nil || p.Files == nil {
				if o.plans != "" {
					continue
				}
				t.plans++
				p = &planned{}
			}
			if o.standIn {
				continue
			}
			if len(p.Scores) < 1 {
				t.scores++
			}
			if n <= o.twice && len(p.Scores) < 2 {
				t.again++
			}
			if len(i.Second) > 0 && p.Second == nil {
				t.second++
			}
			if p.Reading == nil {
				t.readings++
			}
		}
	}
	return t
}

// cost says what the work costs before any of it starts.
func (t work) cost(pr price, o options) string {
	if o.standIn {
		return fmt.Sprintf("%d plans by the stand-in, no scores: free.", t.plans)
	}
	plan, judge := float64(t.plans)*pr.plan, float64(t.judged())*pr.judge
	way := "each with its passes"
	if o.oneCall {
		way = "each in one planning call"
	}
	return fmt.Sprintf(`This run makes %d plans with %s, %s, about $%.2f each: $%.2f.
It scores them with %s: %d scorings, %d of them again, %d against a second checklist,
and %d readings, about $%.2f each: $%.2f.
Together about $%.2f at list prices; a login with a subscription spends its limits instead.
It stops before the call, or the try of one, that may take it over $%.2f (-max-usd).`,
		t.plans, o.planner, way, pr.plan, plan, o.judge, t.scores, t.again, t.second, t.readings, pr.judge, judge,
		plan+judge, o.maxUSD)
}

// errBudget says -max-usd leaves no room for a call.
var errBudget = errors.New("not started: -max-usd is reached")

// worker does the runs, at most o.parallel at a time.
type worker struct {
	o     options
	setup setup
	price price
	log   io.Writer
	// judgeCommand is Claude Code, or a test's stand-in.
	judgeCommand []string
	// agent is the built thopus-agent, and dir the run's temporary folder.
	agent, dir string

	mu  sync.Mutex
	res *results
	// used is what this run spent, and held what its calls under way may.
	used, held float64
}

// do plans and scores what the results miss, and saves them after each step.
func (w *worker) do(ctx context.Context, ideas []idea, todo work) error {
	dir, err := os.MkdirTemp("", "thopus-baseline-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	w.dir = dir
	if todo.plans > 0 {
		if w.agent, err = buildAgent(ctx, w.o.root, dir); err != nil {
			return err
		}
	}
	slots := make(chan struct{}, w.o.parallel)
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var errs []error
	for n := 1; n <= w.o.runs; n++ {
		for _, i := range ideas {
			wg.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				if err := w.one(ctx, i, n); err != nil {
					errMu.Lock()
					defer errMu.Unlock()
					errs = append(errs, fmt.Errorf("%s, run %d: %w", i.ID, n, err))
				}
			})
		}
	}
	wg.Wait()
	say(w.log, "Spent $%.2f.", w.used)
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w\nWhat is done is in %s.json; the same command goes on from there", err, w.o.out)
	}
	return nil
}

// one plans an idea once and scores the plan, but for what the results hold.
func (w *worker) one(ctx context.Context, i idea, n int) error {
	p := w.res.locked(&w.mu, i.ID, n)
	if p == nil || p.Files == nil {
		if w.o.plans != "" {
			return nil
		}
		if err := w.hold(ctx, w.price.plan); err != nil {
			return err
		}
		held := &hold{left: w.price.plan}
		p = w.plan(ctx, i, n, held)
		w.release(held)
		if err := w.save(func() { w.res.put(p) }); err != nil {
			return err
		}
		say(w.log, "%s, run %d: planned in %.1f minutes for $%.2f", i.ID, n, p.Minutes, p.USD)
	}
	if p.Failed != "" {
		return errors.New(p.Failed)
	}
	if w.o.standIn {
		return nil
	}
	return w.judgeAll(ctx, i, p)
}

// judgeAll makes the scorings and the reading p still lacks.
func (w *worker) judgeAll(ctx context.Context, i idea, p *planned) error {
	files, want := withoutOwn(p.Files), 1
	if p.Run <= w.o.twice {
		want = 2
	}
	grade := func(list []string, keep func(*score)) error {
		var s *score
		var err error
		if spent := w.spend(ctx, w.price.judge, func() float64 {
			s, err = w.score(ctx, i, files, list)
			return s.USD
		}); spent != nil {
			return spent
		}
		if err != nil {
			return err
		}
		return w.save(func() { keep(s) })
	}
	for len(p.Scores) < want {
		if err := grade(i.Expect, func(s *score) { p.Scores = append(p.Scores, s) }); err != nil {
			return err
		}
	}
	if len(i.Second) > 0 && p.Second == nil {
		if err := grade(i.Second, func(s *score) { p.Second = s }); err != nil {
			return err
		}
	}
	if p.Reading != nil {
		return nil
	}
	var r *reading
	var err error
	if spent := w.spend(ctx, w.price.judge, func() float64 {
		r, err = w.read(ctx, i, files)
		return r.USD
	}); spent != nil {
		return spent
	}
	if err != nil {
		return err
	}
	return w.save(func() { p.Reading = r })
}

// spend makes a call that costs about estimate, unless -max-usd leaves no
// room for it beside what is spent and under way.
func (w *worker) spend(ctx context.Context, estimate float64, call func() float64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if w.o.standIn {
		estimate = 0
	}
	w.mu.Lock()
	if w.used+w.held+estimate > w.o.maxUSD {
		w.mu.Unlock()
		return errBudget
	}
	w.held += estimate
	w.mu.Unlock()
	usd := call()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.held -= estimate
	w.used += usd
	return nil
}

// hold keeps room for a plan that costs about estimate. Its tries take from it.
func (w *worker) hold(ctx context.Context, estimate float64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if w.o.standIn {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.used+w.held+estimate > w.o.maxUSD {
		return errBudget
	}
	w.held += estimate
	return nil
}

// A hold is the room a plan under way still has of its own.
type hold struct{ left float64 }

// room is the most that a plan's next try, of about estimate, may cost: all that
// is neither spent nor held for others. It is errBudget when that isn't enough.
func (w *worker) room(h *hold, estimate float64) (float64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	left := w.o.maxUSD - w.used - (w.held - h.left)
	if !w.o.standIn && estimate > left {
		return 0, errBudget
	}
	return left, nil
}

// paid counts what a try of a plan cost, at once, so that the next one sees it.
func (w *worker) paid(h *hold, usd float64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.used += usd
	was := h.left
	h.left = max(0, was-usd)
	w.held -= was - h.left
}

func (w *worker) release(h *hold) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.o.standIn {
		w.held -= h.left
	}
	h.left = 0
}

// save changes the results and writes them.
func (w *worker) save(change func()) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	change()
	return w.res.write(w.o.out)
}

func (r *results) locked(mu *sync.Mutex, id string, n int) *planned {
	mu.Lock()
	defer mu.Unlock()
	return r.find(id, n)
}

// put adds a plan, in place of an earlier try that failed. What that try
// cost is kept.
func (r *results) put(p *planned) {
	for n, old := range r.Runs {
		if old.Idea == p.Idea && old.Run == p.Run {
			p.USD += old.USD
			r.Runs[n] = p
			return
		}
	}
	r.Runs = append(r.Runs, p)
}
