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
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// What of a report may leave the cluster, and when its numbers may be quoted
// (#66, docs/plans/done/results-report.md, "What leaves the cluster").

const (
	// ReportOtherModel stands for a model that ReportPublicModel doesn't know.
	ReportOtherModel = "another model"
	// reportOtherReason stands for a failure's reason that isn't one word as
	// the operator's are.
	reportOtherReason = "Other"
)

const reportUnnamed = "Names. The report names no project, repository, Task, Agent or Scorer, and calls a model it " +
	"doesn't know \"" + ReportOtherModel + "\". The person who made it could have named them, and didn't, so no " +
	"number here can be held against its pull requests."

var (
	// reportPublicModel is the names the public models go by. A model is what
	// someone typed into an Agent: it can be a cloud's address with an account
	// number, or a model of the company's own.
	reportPublicModel = regexp.MustCompile(`(?i)^(` +
		`(opus|sonnet|haiku|fable)|` +
		`claude(-[0-9]{1,8})*-(opus|sonnet|haiku|fable)(-[0-9]{1,8})*|` +
		`gpt-[0-9]+(\.[0-9]+)?(-(codex|mini|nano|pro|max))*|` +
		`o[0-9](-(mini|pro))?|` +
		`gemini-[0-9]+(\.[0-9]+)?(-(pro|flash|lite))*` +
		`)(\[1m\])?$`)
	reportReason = regexp.MustCompile(`^[A-Z][A-Za-z]{0,63}$`)
)

// ReportPublicModel is model when it is the name of a public one, or none (the
// harness's default), and ReportOtherModel otherwise.
func ReportPublicModel(model string) string {
	if model == "" || reportPublicModel.MatchString(model) {
		return model
	}
	return ReportOtherModel
}

// PublicReport is FactoryReport with nothing in it that names something of the
// cluster. What a number is grouped by is changed before the counting, so two
// models without a public name share a row and its median is over both.
func PublicReport(period ReportPeriod, tasks []ReportTask) Report {
	public := slices.Clone(tasks)
	for i := range public {
		t := &public[i]
		t.Runs, t.History = slices.Clone(t.Runs), slices.Clone(t.History)
		for j := range t.Runs {
			t.Runs[j].Model = ReportPublicModel(t.Runs[j].Model)
		}
		for j, step := range t.History {
			if step.Phase == TaskFailed && step.Reason != "" && !reportReason.MatchString(step.Reason) {
				t.History[j].Reason = reportOtherReason
			}
		}
	}
	r := FactoryReport(period, public)
	r.Unnamed = true
	r.ByAgent, r.Scorers, r.MergedTasks = nil, nil, nil
	r.NotShown = append(slices.Clone(r.NotShown), reportUnnamed)
	return r
}

// ReportRepository is a repository's web address as a report that names it may
// say it: https, at a host that a reader outside the cluster could reach, with
// no name and password in it. Any other is empty.
func ReportRepository(address string) string {
	u, err := url.Parse(address)
	if err != nil || !strings.HasPrefix(address, "https://") || u.Port() != "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	_, notIP := netip.ParseAddr(host)
	if notIP == nil || !strings.Contains(host, ".") {
		return ""
	}
	for _, inside := range []string{".local", ".localhost", ".internal", ".svc", ".lan", ".home", ".corp", ".test"} {
		if strings.HasSuffix(host, inside) {
			return ""
		}
	}
	return (&url.URL{Scheme: u.Scheme, Host: host, Path: u.Path}).String()
}

// The bounds outside which a report isn't quoted. A share and a median of fewer
// than five changes say more about one change than about the factory. A merged
// change that cost under a cent or over a thousand dollars, or that took under
// a minute, is a mistake or a stand-in's.
const (
	reportFewest      = 5
	reportCostLeast   = 10
	reportCostMost    = 1_000_000
	reportMergeFloorS = 60
)

// CheckPublish is why r's numbers can't be quoted, on README and elsewhere;
// nil when they can. A report of nothing, one that lacks a number the headline
// quotes, one whose numbers don't add up and one that a script's agents made
// are refused.
func (r Report) CheckPublish() error {
	to, err := time.Parse(time.RFC3339, r.To)
	if err != nil {
		return fmt.Errorf("its period ends at %q, which is no time", r.To)
	}
	if r.From != "" {
		from, err := time.Parse(time.RFC3339, r.From)
		if err != nil || !from.Before(to) {
			return fmt.Errorf("its period runs from %q to %q, which is no period", r.From, r.To)
		}
	}
	people, cost := r.NoPersonCommit, r.Cost
	switch {
	case r.Merged == 0:
		return errors.New("it is empty: no Task merged a change in the period")
	case r.Merged > 0 && r.Merged < reportFewest:
		return fmt.Errorf("it counts %d merged %s, too few for a share or a median: at least %d", r.Merged,
			plural(r.Merged, "change", "changes"), reportFewest)
	case people.Of == 0 || people.Share == nil:
		return errors.New("it can't say how many changes merged without a person's commit: no merged Task's commits " +
			"were read from the Git host")
	case cost.Tasks == 0 || cost.MedianMilliUSD == nil:
		return errors.New("it can't say what a change cost: no merged Task's agents reported a cost")
	case r.Merged < 0 || r.Failed < 0 || people.Tasks < 0 || people.Tasks > people.Of || people.Of > r.Merged ||
		cost.Tasks < 0 || cost.Tasks > r.Merged:
		return fmt.Errorf("its numbers don't add up: %d merged, %d of %d with no person's commit, %d with a cost",
			r.Merged, people.Tasks, people.Of, cost.Tasks)
	case reportPercent(people.Share) != reportPercent(reportRatio(people.Tasks, people.Of)):
		return fmt.Errorf("its numbers don't add up: %d of %d is not %s", people.Tasks, people.Of,
			reportPercent(people.Share))
	case *cost.MedianMilliUSD < reportCostLeast:
		return errors.New("its median cost of a merged change is under a cent, which no model's work costs")
	case *cost.MedianMilliUSD > reportCostMost:
		return fmt.Errorf("its median cost of a merged change is %s, which is over %s", reportMoney(cost.MedianMilliUSD),
			reportMoney(new(float64(reportCostMost))))
	case r.Usage != nil:
		return errors.New("it holds what the install used and paid (--usage), which is not for publishing")
	}
	for _, g := range r.ByConfig {
		if g.Key == reportStandIn || strings.HasPrefix(g.Key, reportStandIn+" · ") {
			return fmt.Errorf("a script played the agent (harness %s) for %d of its %d merged changes: choose the "+
				"projects that real agents work on", reportStandIn, g.Merged, r.Merged)
		}
	}
	for _, lead := range r.LeadTimes {
		if lead.Key == LeadToMerge && lead.MedianSeconds != nil && *lead.MedianSeconds < reportMergeFloorS {
			return fmt.Errorf("its median time to a merge is %s, which no agent's work takes",
				reportDuration(lead.MedianSeconds))
		}
	}
	return nil
}

// reportStandIn is the harness of the script that plays an agent.
const reportStandIn = "stand-in"

func reportRatio(tasks, of int) *float64 { return new(float64(tasks) / float64(of)) }

// ReportNumber is one number of a headline and what it counts.
type ReportNumber struct {
	Value, Text string
}

// ReportHeadline is what README and the docs site quote of a report.
type ReportHeadline struct {
	// Period is the report's, by its days: "6 October to 5 November 2026".
	Period string
	// Merged, NoPerson and Cost are the three numbers.
	Merged, NoPerson, Cost ReportNumber
}

// Headline is the three numbers to quote of r, and an error when CheckPublish
// has one.
func (r Report) Headline() (ReportHeadline, error) {
	if err := r.CheckPublish(); err != nil {
		return ReportHeadline{}, err
	}
	return ReportHeadline{
		Period: reportDays(r.From, r.To),
		Merged: ReportNumber{fmt.Sprint(r.Merged),
			plural(r.Merged, "change", "changes") + " merged by the factory's agents"},
		NoPerson: ReportNumber{reportPercent(r.NoPersonCommit.Share),
			"with no commit by a person (" + reportOf(r.NoPersonCommit) + ")"},
		Cost: ReportNumber{reportMoney(r.Cost.MedianMilliUSD),
			fmt.Sprintf("the median cost of a merged change (over %d)", r.Cost.Tasks)},
	}, nil
}

// reportDays writes a period by its days in UTC.
func reportDays(from, to string) string {
	const day, whole = "2 January", "2 January 2006"
	end, err := time.Parse(time.RFC3339, to)
	if err != nil {
		return to
	}
	end = end.UTC()
	start, err := time.Parse(time.RFC3339, from)
	if err != nil {
		return "up to " + end.Format(whole)
	}
	start = start.UTC()
	switch {
	case start.Format(whole) == end.Format(whole):
		return end.Format(whole)
	case start.Year() == end.Year():
		return start.Format(day) + " to " + end.Format(whole)
	}
	return start.Format(whole) + " to " + end.Format(whole)
}
