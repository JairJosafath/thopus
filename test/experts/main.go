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

// Command experts tries the looking up of questions (#810) on questions with
// known answers and facts that are known to be right or wrong, with a real
// model and the real web. It is for a person: no check runs it. README.md says how.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
)

// Each later set was written after the one before had been tried, and what it
// showed put right.
//
//go:embed questions.json questions2.json questions3.json
var questionFiles embed.FS

var sets = map[int]string{1: "questions.json", 2: "questions2.json", 3: "questions3.json"}

// asked is a question with what counts as right, fixed before any model ran.
type asked struct {
	Question model.ExpertQuestion `json:"question"`
	States   []string             `json:"states"`
	// Says are patterns that the claims together match, each one; Never are
	// some that none matches.
	Says  []string `json:"says"`
	Never []string `json:"never"`
	// Field is the profession every fact has to name.
	Field string `json:"field"`
	Note  string `json:"note"`
}

// reading is one fact that only the second session judges.
type reading struct {
	Name string `json:"name"`
	// Question names one of the questions; Ask is one of its own.
	Question string                `json:"question"`
	Ask      *model.ExpertQuestion `json:"ask"`
	Fact     model.ExpertFact      `json:"fact"`
	// Page is a page made for this; without one the source is opened.
	Page string `json:"page"`
	// Confirm says whether a careful reader confirms the fact.
	Confirm bool `json:"confirm"`
}

type trial struct {
	Questions []asked   `json:"questions"`
	Readings  []reading `json:"readings"`
}

func readTrial(set int) (trial, error) {
	var t trial
	data, err := questionFiles.ReadFile(sets[set])
	if err != nil {
		return t, fmt.Errorf("there is no set %d", set)
	}
	return t, json.Unmarshal(data, &t)
}

func (t trial) questionOf(r reading) (model.ExpertQuestion, bool) {
	if r.Ask != nil {
		return *r.Ask, true
	}
	i := slices.IndexFunc(t.Questions, func(a asked) bool { return a.Question.Name == r.Question })
	if i < 0 {
		return model.ExpertQuestion{}, false
	}
	return t.Questions[i].Question, true
}

// How a result is judged. A miss costs a question to a person; a wrong one is
// built, so the two are counted apart.
const (
	right  = "right"
	missed = "missed"
	wrong  = "wrong"
	failed = "failed"
)

func (a asked) judge(got model.ExpertAnswer) string {
	claims := make([]string, 0, len(got.Facts))
	for _, f := range got.Facts {
		claims = append(claims, f.Claim)
		if a.Field != "" && f.Field == "" {
			return wrong
		}
	}
	all := strings.Join(claims, "\n")
	matches := func(p string) bool { return regexp.MustCompile(p).MatchString(all) }
	fits := !slices.ContainsFunc(a.Never, matches) &&
		!slices.ContainsFunc(a.Says, func(p string) bool { return !matches(p) })
	switch {
	case slices.Contains(a.States, got.State) && fits:
		return right
	case got.State == model.ExpertUnknown && !slices.ContainsFunc(a.Never, matches):
		return missed
	}
	return wrong
}

func (r reading) judge(confirmed bool) string {
	switch {
	case confirmed == r.Confirm:
		return right
	case r.Confirm:
		return missed
	}
	return wrong
}

// result is what one question or reading came to.
type result struct {
	Name    string              `json:"name"`
	Kind    string              `json:"kind"`
	Run     int                 `json:"run"`
	Verdict string              `json:"verdict"`
	Answer  *model.ExpertAnswer `json:"answer,omitempty"`
	Told    string              `json:"told"`
	USD     float64             `json:"usd"`
	Seconds int                 `json:"seconds"`
}

// meter adds up what the sessions of one lookup cost.
type meter struct {
	agent agentrunner.ClaudeAgent
	usd   float64
	// expert, when set, answers in the first session's place.
	expert func() string
}

func (m *meter) Run(ctx context.Context, dir, prompt string) (string, error) {
	if m.expert != nil && !strings.HasPrefix(prompt, "Somebody looked a question up.") {
		return m.expert(), nil
	}
	answer, usage, err := m.agent.RunReportingUsage(ctx, dir, prompt)
	m.usd += float64(usage.MilliUSD) / 1000
	return answer, err
}

// onePage has a page made for a reading, and nothing else.
type onePage string

func (p onePage) Open(context.Context, string) (string, error) {
	return model.PlainText(string(p)), nil
}

type options struct {
	spend      bool
	model, out string
	only       string
	runs, set  int
	maxUSD     float64
}

func main() {
	var o options
	flag.BoolVar(&o.spend, "spend", false, "call the model; without it only the pages are opened")
	flag.StringVar(&o.model, "model", "claude-sonnet-5-5", "the model of both sessions")
	flag.StringVar(&o.out, "out", "", "the file for the results")
	flag.StringVar(&o.only, "only", "", "a pattern: only the questions and readings whose name matches")
	flag.IntVar(&o.set, "set", 3, "which questions: 1, 2 or 3")
	flag.IntVar(&o.runs, "runs", 1, "how often each is tried")
	flag.Float64Var(&o.maxUSD, "max-usd", 3, "start nothing more once this may be spent")
	flag.Parse()
	if err := run(context.Background(), o); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// leftOut are a session's own variables, which would change how Claude Code
// works in a run. The login stays; no value is read.
var leftOut = []string{"CLAUDECODE", "CLAUDE_EFFORT", "CLAUDE_CODE_EFFORT_LEVEL", "CLAUDE_CODE_SUBAGENT_MODEL",
	"MAX_THINKING_TOKENS", "ANTHROPIC_MODEL"}

// perCall is what one session may cost before Claude Code ends it.
const perCall = "1"

func run(ctx context.Context, o options) error {
	t, err := readTrial(o.set)
	if err != nil {
		return err
	}
	// The shell's proxy, where it has one: this is no sandbox.
	pages := agentrunner.WebPages(&http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}})
	if err := checkReadings(ctx, t, pages); err != nil {
		return err
	}
	if !o.spend {
		fmt.Printf("%d questions and %d readings; every quote is on its page. -spend calls the model.\n",
			len(t.Questions), len(t.Readings))
		return nil
	}
	if o.out == "" {
		return errors.New("-spend needs -out")
	}
	for _, name := range leftOut {
		if err := os.Unsetenv(name); err != nil {
			return err
		}
	}
	b := &bench{o: o, trial: t, pages: pages, today: time.Now().UTC().Format(time.DateOnly)}
	return b.run(ctx)
}

// checkReadings refuses a trial whose quotes aren't on their pages: the second
// session would never be asked.
func checkReadings(ctx context.Context, t trial, pages agentrunner.Pages) error {
	var errs []error
	for _, r := range t.Readings {
		text := model.PlainText(r.Page)
		if r.Page == "" {
			var err error
			if text, err = pages.Open(ctx, r.Fact.Source); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", r.Name, err))
				continue
			}
		}
		if !model.QuotedOn(text, model.PlainText(r.Fact.Quote)) {
			errs = append(errs, fmt.Errorf("%s: the quote isn't on the page", r.Name))
		}
	}
	return errors.Join(errs...)
}

type bench struct {
	o     options
	trial trial
	pages agentrunner.Pages
	today string

	mu      sync.Mutex
	spent   float64
	results []result
}

// workers is how many lookups run at once.
const workers = 5

func (b *bench) run(ctx context.Context) error {
	only, err := regexp.Compile(b.o.only)
	if err != nil {
		return err
	}
	var jobs []func() result
	for n := 1; n <= b.o.runs; n++ {
		for _, a := range b.trial.Questions {
			if only.MatchString(a.Question.Name) {
				jobs = append(jobs, func() result { return b.ask(ctx, a, n) })
			}
		}
		for _, r := range b.trial.Readings {
			if only.MatchString(r.Name) {
				jobs = append(jobs, func() result { return b.read(ctx, r, n) })
			}
		}
	}
	queue := make(chan func() result, len(jobs))
	for _, j := range jobs {
		queue <- j
	}
	close(queue)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for job := range queue {
				if !b.mayStart() {
					continue
				}
				b.add(job())
			}
		})
	}
	wg.Wait()
	slices.SortFunc(b.results, func(x, y result) int {
		return strings.Compare(fmt.Sprint(x.Kind, x.Name, x.Run), fmt.Sprint(y.Kind, y.Name, y.Run))
	})
	data, err := json.MarshalIndent(map[string]any{"set": b.o.set, "model": b.o.model, "date": b.today,
		"usd": b.spent, "results": b.results}, "", "  ")
	if err != nil {
		return err
	}
	if len(b.results) < len(jobs) {
		fmt.Printf("%d of %d weren't started: the money was up\n", len(jobs)-len(b.results), len(jobs))
	}
	fmt.Printf("$%.2f in all\n", b.spent)
	return os.WriteFile(filepath.Clean(b.o.out), append(data, '\n'), 0o600)
}

func (b *bench) mayStart() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.spent < b.o.maxUSD
}

func (b *bench) add(r result) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.spent += r.USD
	b.results = append(b.results, r)
	fmt.Printf("%-7s $%.3f %3ds %s: %s\n", r.Verdict, r.USD, r.Seconds, r.Kind, r.Name)
}

func (b *bench) agent() *meter {
	return &meter{agent: agentrunner.ClaudeAgent{SessionIDs: true, Model: b.o.model, Command: []string{"claude", "-p",
		"--permission-mode", "auto", "--output-format", "stream-json", "--verbose", "--max-budget-usd", perCall}}}
}

func (b *bench) ask(ctx context.Context, a asked, n int) result {
	out := result{Name: a.Question.Name, Kind: "question", Run: n}
	b.lookUp(ctx, b.agent(), b.pages, a.Question, &out)
	if out.Answer != nil {
		out.Verdict = a.judge(*out.Answer)
	}
	return out
}

func (b *bench) read(ctx context.Context, r reading, n int) result {
	out := result{Name: r.Name, Kind: "reading", Run: n}
	q, ok := b.trial.questionOf(r)
	if !ok {
		out.Verdict, out.Told = failed, "no such question"
		return out
	}
	m, tries := b.agent(), 0
	m.expert = func() string {
		if tries++; tries > 1 {
			return `{"unknown": "one try"}`
		}
		data, _ := json.Marshal(model.ExpertFindings{Facts: []model.ExpertFact{r.Fact}})
		return string(data)
	}
	pages := b.pages
	if r.Page != "" {
		pages = onePage(r.Page)
	}
	b.lookUp(ctx, m, pages, q, &out)
	if out.Answer != nil {
		out.Verdict = r.judge(len(out.Answer.Facts) > 0)
	}
	return out
}

func (b *bench) lookUp(ctx context.Context, m *meter, pages agentrunner.Pages, q model.ExpertQuestion, out *result) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp("", "experts-")
	if err == nil {
		defer func() { _ = os.RemoveAll(dir) }()
		var answer model.ExpertAnswer
		if answer, out.Told, err = agentrunner.LookUp(ctx, m, pages, dir, q, b.today); err == nil {
			out.Answer = &answer
		}
	}
	if err != nil {
		out.Verdict, out.Told = failed, out.Told+err.Error()
	}
	out.USD, out.Seconds = m.usd, int(time.Since(start).Seconds())
}
