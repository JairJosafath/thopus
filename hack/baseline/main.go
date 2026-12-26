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
// Command baseline runs thopus's planner on the same ideas each time and
// scores what comes out, so a change to the planner shows as numbers (#820):
//
//	go run ./hack/baseline                       say what a run does and costs; run nothing
//	go run ./hack/baseline -spend -out FILE      run it, and write FILE.json and FILE.md
//	go run ./hack/baseline -table FILE           print the table of a saved run; free
//
// It calls models only with -spend, with whatever Claude Code login the
// machine has: it never reads, prints or stores a credential. README.md, next
// to this file, says how to compare two runs.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"
)

// maxParallel is how many model runs go side by side at most: a plan
// takes the same few minutes of one login's limit whoever pays.
const maxParallel = 6

// plannerCommand is Claude Code as the planner runs it here. The sandbox is
// the fence of the factory's own agents, which skip the permission checks;
// this machine is no sandbox, so the checks stay on. The person's own
// settings, plugins and MCP servers stay out, as a sandbox has none.
const plannerCommand = "claude -p --permission-mode auto --setting-sources project --strict-mcp-config " +
	"--no-session-persistence --output-format stream-json --verbose"

type options struct {
	root, out, table, before, plans, ideas string
	runs, parallel, twice                  int
	maxUSD                                 float64
	planner, judge, command                string
	timeout                                time.Duration
	spend, standIn, oneCall                bool
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
	case errors.Is(err, errFlags):
		os.Exit(2)
	default:
		_, _ = fmt.Fprintln(os.Stderr, "baseline:", err)
		os.Exit(1)
	}
}

// errFlags is a flag that did not parse; the flag set has printed why.
var errFlags = errors.New("bad flags")

func parse(args []string, stderr io.Writer) (options, error) {
	var o options
	flags := flag.NewFlagSet("baseline", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.BoolVar(&o.spend, "spend", false, "call the models, which costs money; without it nothing runs")
	flags.StringVar(&o.out, "out", "", "write the results to this path, as .json and .md; a file already there is "+
		"gone on with, and what it holds is not paid for again")
	flags.StringVar(&o.table, "table", "", "print the table of this results file and stop; free")
	flags.StringVar(&o.before, "before", "", "an earlier results file to compare with; exit 1 when a tiny idea grew")
	flags.StringVar(&o.plans, "plans", "", "score the plans of this results file again, and plan nothing; "+
		"with -one-call, as they were before their passes")
	flags.BoolVar(&o.oneCall, "one-call", false, "make one planning call of a round and take no passes, "+
		"as before #809")
	flags.StringVar(&o.ideas, "ideas", "",
		"only these ideas, by id, comma-separated (default: all but those set aside; \"all\" adds them)")
	flags.IntVar(&o.runs, "runs", 2, "how often each idea is planned")
	flags.IntVar(&o.twice, "twice", 1, "of how many runs of each idea the plan is scored twice, "+
		"to show how steady scoring is")
	flags.IntVar(&o.parallel, "parallel", maxParallel, fmt.Sprintf("model runs side by side, at most %d", maxParallel))
	flags.Float64Var(&o.maxUSD, "max-usd", 15, "stop before a call, or a try of one, that may take the run over this")
	flags.StringVar(&o.planner, "planner-model", "", "the planner's model (default: the chart's)")
	flags.StringVar(&o.judge, "judge-model", "claude-sonnet-5-5", "the model that scores and reads the plans")
	flags.StringVar(&o.command, "planner-command", plannerCommand, "what thopus-agent runs as Claude Code")
	flags.DurationVar(&o.timeout, "timeout", 30*time.Minute, "how long one model run may take")
	flags.BoolVar(&o.standIn, "stand-in", false, "plan with thopus's scripted stand-in and score nothing: free, "+
		"to try the command")
	flags.StringVar(&o.root, "root", ".", "the repository's root")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return o, err
		}
		return o, errFlags
	}
	switch {
	case flags.NArg() > 0:
		return o, fmt.Errorf("unknown argument %q", flags.Arg(0))
	case o.parallel < 1 || o.parallel > maxParallel:
		return o, fmt.Errorf("-parallel %d: want 1 to %d", o.parallel, maxParallel)
	case o.runs < 1 || o.twice < 0 || o.maxUSD <= 0:
		return o, errors.New("-runs and -max-usd must be above 0, and -twice 0 or more")
	case (o.spend || o.standIn) && o.out == "":
		return o, errors.New("-out says where the results go")
	}
	o.out = strings.TrimSuffix(o.out, ".json")
	return o, nil
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	o, err := parse(args, stderr)
	if err != nil {
		return err
	}
	if o.table != "" {
		res, err := readResults(o.table)
		if err != nil {
			return err
		}
		return report(o, res, stdout)
	}
	ideas, err := loadIdeas(o.ideas)
	if err != nil {
		return err
	}
	setup, err := readSetup(o.root)
	if err != nil {
		return err
	}
	if o.planner == "" {
		o.planner = setup.plannerModel
	}
	res, err := start(ctx, o, ideas)
	if err != nil {
		return err
	}
	todo := res.todo(ideas, o)
	if err := res.mixes(todo, o, commit(ctx, o.root)); err != nil {
		return err
	}
	price, err := prices(o)
	if err != nil {
		return err
	}
	todo.planUSD = res.plansUSD(ideas, o, price)
	say(stdout, "%s", todo.cost(price, o))
	if !o.spend && !o.standIn {
		say(stdout, "Nothing ran and nothing was spent. Add -spend -out FILE to run it.")
		return nil
	}
	w := &worker{o: o, setup: setup, res: res, price: price, log: stderr, judgeCommand: []string{"claude"}}
	if err := w.do(ctx, ideas, todo); err != nil {
		return err
	}
	return report(o, res, stdout)
}

// start is the results the run adds to: the file at -out, the plans of
// -plans without their scores, or none yet.
func start(ctx context.Context, o options, ideas []idea) (*results, error) {
	fresh := &results{Commit: commit(ctx, o.root), Date: time.Now().UTC().Format(time.DateOnly), Planner: o.planner,
		Judge: o.judge, Scoring: scoring(), Checklists: checklists(ideas), Passes: !o.oneCall}
	if o.standIn {
		fresh.Planner = "stand-in"
	}
	if o.out != "" {
		old, err := readResults(o.out)
		if err == nil {
			fresh.Commit, fresh.Date, fresh.Planner, fresh.Passes = old.Commit, old.Date, old.Planner, old.Passes
			for id, sum := range old.Checklists {
				if fresh.Checklists[id] == "" {
					fresh.Checklists[id] = sum
				}
			}
			if why := differ(old, fresh); why != "" {
				return nil, fmt.Errorf("%s was made with %s; write to another -out", o.out, why)
			}
			fresh.Runs = old.Runs
			return fresh, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	if o.plans != "" {
		old, err := readResults(o.plans)
		if err != nil {
			return nil, err
		}
		fresh.Commit, fresh.Date, fresh.Planner = old.Commit, old.Date, old.Planner
		fresh.Passes = old.Passes && !o.oneCall
		for _, r := range old.Runs {
			if slices.ContainsFunc(ideas, func(i idea) bool { return i.ID == r.Idea }) {
				r.Scores, r.Second, r.Reading = nil, nil, nil
				if o.oneCall {
					r.beforePasses()
				}
				fresh.Runs = append(fresh.Runs, r)
			}
		}
	}
	return fresh, nil
}

// mixes refuses to add plans to results of another planner: one file holds
// one planner's.
func (r *results) mixes(todo work, o options, head string) error {
	want := o.planner
	if o.standIn {
		want = "stand-in"
	}
	if len(r.Runs) == 0 || todo.plans == 0 {
		return nil
	}
	if r.Passes == o.oneCall {
		return fmt.Errorf("%s has plans made %s; write to another -out", o.out, r.way())
	}
	if r.Commit == head && r.Planner == want {
		return nil
	}
	return fmt.Errorf("%s has plans by %s at %s, and this is %s at %s; write to another -out",
		o.out, r.Planner, r.Commit, want, head)
}

// report writes the table to stdout and, for a run, beside its results.
func report(o options, res *results, stdout io.Writer) error {
	table := res.markdown()
	var grew error
	if o.before != "" {
		before, err := readResults(o.before)
		if err != nil {
			return err
		}
		compared, err := compare(before, res)
		if err != nil {
			return err
		}
		table += "\n" + compared
		if g := grown(before, res); len(g) > 0 {
			grew = fmt.Errorf("the tiny idea grew: %s", strings.Join(g, "; "))
		}
	}
	say(stdout, "\n%s", table)
	if o.table == "" {
		if err := os.WriteFile(o.out+".md", []byte(table), 0o644); err != nil { //nolint:gosec // a page to read
			return err
		}
	}
	return grew
}

func say(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format+"\n", args...) }
