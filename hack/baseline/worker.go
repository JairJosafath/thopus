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
	"maps"
	"os"
	"slices"
	"sync"

	"github.com/JairJosafath/thopus/internal/model"
)

// price is what one plan and one call of the judge cost, in US dollars.
// tiny is a plan that takes no passes, and ideas what an idea's own plans cost.
type price struct {
	plan, tiny, judge float64
	ideas             map[string]float64
}

// of is what a plan of an idea costs: as its own did, or else as those of its
// size. One average of all said $1.14 for a step that cost $6.89 (#820).
func (p price) of(i idea) float64 {
	switch own, ok := p.ideas[i.ID]; {
	case ok:
		return own
	case i.Tiny && p.tiny > 0:
		return p.tiny
	}
	return p.plan
}

// measured is what one planning call and its scoring cost on average at list
// prices, rounded up (results/), and measuredPasses what the one plan with every
// step cost (#820), which is more than the five before it. An
// earlier results file named with -before or -plans, or gone on with at -out,
// gives its own averages instead, when its plans were made the same way.
var measured, measuredPasses = price{plan: 0.40, tiny: 0.40, judge: 0.03}, price{plan: 4.70, tiny: 0.40, judge: 0.06}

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
		judged, judge := r.judgeSpent()
		if r.Planner == o.planner && r.Passes != o.oneCall {
			out.learn(r)
		}
		if judged > 0 && judge > 0 && r.Judge == o.judge {
			out.judge = judge / float64(judged)
		}
	}
	return out, nil
}

// learn takes the prices of earlier plans: the average of each idea, and of
// all that took passes for an idea that has none. A small plan takes none, so it
// says nothing of a larger one.
func (p *price) learn(r *results) {
	sum, n := map[string]float64{}, map[string]float64{}
	var all, plans float64
	for _, one := range r.Runs {
		if one.USD <= 0 || one.Files == nil {
			continue
		}
		sum[one.Idea] += one.USD
		n[one.Idea]++
		if !r.Passes || len(one.Calls) > 1 {
			all, plans = all+one.USD, plans+1
		}
	}
	p.ideas = maps.Clone(p.ideas)
	if p.ideas == nil {
		p.ideas = map[string]float64{}
	}
	for id := range sum {
		p.ideas[id] = sum[id] / n[id]
	}
	if plans > 0 {
		p.plan = all / plans
	}
}

// judgeSpent counts the judge's calls with an answer, and their cost.
func (r *results) judgeSpent() (judged int, judge float64) {
	for _, p := range r.Runs {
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
	return judged, judge
}

// plansSpent is what the plans cost.
func (r *results) plansSpent() (usd float64) {
	for _, p := range r.Runs {
		usd += p.USD
	}
	return usd
}

// work is what a run still has to do.
type work struct {
	plans, scores, again, second, readings int
	// planUSD is what the plans may cost, once priced.
	planUSD float64
}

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

// plansUSD is what the plans still missing may cost.
func (r *results) plansUSD(ideas []idea, o options, pr price) (usd float64) {
	for _, i := range ideas {
		usd += pr.of(i) * float64(r.todo([]idea{i}, o).plans)
	}
	return usd
}

// cost says what the work costs before any of it starts.
func (t work) cost(pr price, o options) string {
	if o.standIn {
		return fmt.Sprintf("%d plans by the stand-in, no scores: free.", t.plans)
	}
	plan, judge := t.planUSD, float64(t.judged())*pr.judge
	way := "each with its passes"
	if o.oneCall {
		way = "each in one planning call"
	}
	return fmt.Sprintf(`This run makes %d plans with %s, %s, about $%.2f each: $%.2f.
It scores them with %s: %d scorings, %d of them again, %d against a second checklist,
and %d readings, about $%.2f each: $%.2f.
Together about $%.2f at list prices; a login with a subscription spends its limits instead.
It stops before the call, or the try of one, that may take it over $%.2f (-max-usd).`,
		t.plans, o.planner, way, plan/float64(max(t.plans, 1)), plan, o.judge,
		t.scores, t.again, t.second, t.readings, pr.judge, judge,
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
		if err := w.hold(ctx, w.price.of(i)); err != nil {
			return err
		}
		held := &hold{left: w.price.of(i)}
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
