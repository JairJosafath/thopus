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
	"math"
	"slices"
	"strings"
	"testing"
)

// publicFixture is the report the fixture's Tasks give to publish: public.json
// and public.md beside report.json (#66).
func publicFixture(t *testing.T) Report {
	t.Helper()
	period := reportFixturePeriod
	period.Name, period.Projects = "public", 2
	return PublicReport(period, readReportFixture(t))
}

// #66: what leaves the cluster unless its owner says otherwise. The numbers are
// the full report's, and no name of the fixture is on the page or in the JSON.
func TestPublicReportFixture(t *testing.T) {
	t.Parallel()
	r := publicFixture(t)
	document, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	page := reportPage(t, r)
	// To run with -update, as TestFactoryReportFixture.
	checkReportFiles(t, r.Name, page, document)

	full := FactoryReport(reportFixturePeriod, readReportFixture(t))
	if r.Merged != full.Merged || r.Failed != full.Failed || *r.Cost.MedianMilliUSD != *full.Cost.MedianMilliUSD ||
		*r.NoPersonCommit.Share != *full.NoPersonCommit.Share {
		t.Errorf("the public report's numbers are not the full one's: %+v", r)
	}
	for _, m := range full.MergedTasks {
		if strings.Contains(string(document)+page, m.Task) {
			t.Errorf("the public report names the Task %s", m.Task)
		}
	}
	for _, name := range []string{"implementer", "senior", "quality", "shop", "Plain words", "What the Scorers found",
		"under `mergedTasks`"} {
		if strings.Contains(string(document)+page, name) {
			t.Errorf("the public report has %q in it", name)
		}
	}
	if !strings.Contains(page, "- Names. The report names no project") {
		t.Error("the page doesn't say that the names were left out")
	}
}

// A model or a reason that someone typed is replaced before the counting, so a
// row's median is over all its Tasks, and the Tasks given stay as they were.
func TestPublicReportReplacesBeforeItCounts(t *testing.T) {
	t.Parallel()
	private := func(name string, cost int64) ReportTask {
		task := mergedTask(10)
		task.CostMilliUSD = cost
		task.Runs = []TaskMetricRun{{Role: RoleImplementer, Harness: "claude-code", Model: name}}
		return task
	}
	failed := ReportTask{TaskMetricFacts: TaskMetricFacts{Kind: "Implement", Phase: TaskFailed,
		History: []TaskMetricStep{{At: minutesAgo(5), Phase: TaskFailed, Reason: "see https://git.acme.example"}}},
		Completed: minutesAgo(5)}
	tasks := []ReportTask{private("acme/one", 1000), private("acme/two", 3000), private("opus", 500), failed}
	r := PublicReport(period(), tasks)
	if len(r.ByConfig) != 2 || r.ByConfig[0].Key != "claude-code · another model" || r.ByConfig[0].Merged != 2 ||
		*r.ByConfig[0].Cost.MedianMilliUSD != 2000 || r.ByConfig[1].Key != "claude-code · opus" {
		t.Errorf("by configuration = %+v", r.ByConfig)
	}
	if !slices.Equal(r.FailedByReason, []ReportCount{{Key: "Other", Tasks: 1}}) {
		t.Errorf("failed by reason = %+v", r.FailedByReason)
	}
	if tasks[0].Runs[0].Model != "acme/one" || tasks[3].History[0].Reason == "Other" {
		t.Error("the Tasks given were changed")
	}
}

func TestReportPublicModel(t *testing.T) {
	t.Parallel()
	for _, model := range []string{"", "opus", "Opus", "sonnet[1m]", "claude-opus-5-6", "claude-3-5-sonnet-20241022",
		"claude-sonnet-5-6[1m]", "gpt-5.2-codex", "gpt-5", "o3", "gemini-3-pro"} {
		if got := ReportPublicModel(model); got != model {
			t.Errorf("%q is a public model's name, and became %q", model, got)
		}
	}
	for _, model := range []string{"acme", "claude-acme", "claude-opus-acme", "gpt-5-acme", "us.anthropic.claude-opus-5-6",
		"arn:aws:bedrock:eu-west-1:123456789012:x", "http://10.0.0.1/opus", "opus\nacme", "claude-opus-123456789012"} {
		if got := ReportPublicModel(model); got != ReportOtherModel {
			t.Errorf("%q became %q, want %q", model, got, ReportOtherModel)
		}
	}
}

func TestReportRepository(t *testing.T) {
	t.Parallel()
	for address, want := range map[string]string{
		"https://github.com/JairJosafath/thopus": "https://github.com/JairJosafath/thopus",
		"https://me:token@github.com/a/b?x=y#z":  "https://github.com/a/b",
		"http://github.com/a/b":                  "",
		"https://gitea:3000/a/b":                 "",
		"https://gitea/a/b":                      "",
		"https://10.0.0.4/a/b":                   "",
		"https://[::1]/a/b":                      "",
		"https://gitea-http.gitea.svc/a/b":       "",
		"https://git.svc.cluster.local/a/b":      "",
		"":                                       "",
		"::":                                     "",
	} {
		if got := ReportRepository(address); got != want {
			t.Errorf("%q became %q, want %q", address, got, want)
		}
	}
}

// #66: an empty or absurd report is refused, with the reason.
func TestReportCheckPublish(t *testing.T) {
	t.Parallel()
	if err := publicFixture(t).CheckPublish(); err != nil {
		t.Fatalf("the fixture's report can't be published: %v", err)
	}
	for want, change := range map[string]func(*Report){
		"it is empty":                        func(r *Report) { r.Merged = 0 },
		"no merged Task's commits were read": func(r *Report) { r.NoPersonCommit = ReportShare{} },
		"reported a cost":                    func(r *Report) { r.Cost = ReportCost{} },
		"11 of 10 with no person's commit":   func(r *Report) { r.NoPersonCommit.Tasks, r.NoPersonCommit.Of = 11, 10 },
		"10 of 12 is not 100%":               func(r *Report) { r.NoPersonCommit.Share = new(1.0) },
		"15 with a cost":                     func(r *Report) { r.Cost.Tasks = 15 },
		"under a cent":                       func(r *Report) { r.Cost.MedianMilliUSD = new(4.0) },
		"is $2500.00, which is over $1000":   func(r *Report) { r.Cost.MedianMilliUSD = new(2.5e6) },
		"cost of a merged change is –":       func(r *Report) { r.Cost.MedianMilliUSD = new(math.Inf(1)) },
		"a script played the agent (harness stand-in) for 5 of its 14": func(r *Report) {
			r.ByConfig = slices.Clone(r.ByConfig)
			r.ByConfig[0].Key = "stand-in · default model"
		},
		"median time to a merge is 20s": func(r *Report) {
			r.LeadTimes = slices.Clone(r.LeadTimes)
			r.LeadTimes[2].MedianSeconds = new(20.0)
		},
		"--usage":            func(r *Report) { r.Usage = &InstallUsage{} },
		"which is no time":   func(r *Report) { r.To = "yesterday" },
		"which is no period": func(r *Report) { r.From = r.To },
	} {
		r := publicFixture(t)
		change(&r)
		if err := r.CheckPublish(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %v, want %q", err, want)
		}
		if _, err := r.Headline(); err == nil {
			t.Errorf("%q: it has a headline all the same", want)
		}
	}
}

func TestReportHeadline(t *testing.T) {
	t.Parallel()
	got, err := publicFixture(t).Headline()
	if err != nil {
		t.Fatal(err)
	}
	if want := (ReportHeadline{Period: "6 October to 5 November 2026",
		Merged:   ReportNumber{"14", "changes merged by the factory's agents"},
		NoPerson: ReportNumber{"83%", "with no commit by a person (10 of 12)"},
		Cost:     ReportNumber{"$1.01", "the median cost of a merged change (over 12)"}}); got != want {
		t.Errorf("headline %+v, want %+v", got, want)
	}
	for _, c := range [][3]string{
		{"", "2026-11-05T12:00:00Z", "up to 5 November 2026"},
		{"2026-11-05T01:00:00Z", "2026-11-05T12:00:00Z", "5 November 2026"},
		{"2026-12-24T01:00:00Z", "2027-01-05T12:00:00Z", "24 December 2026 to 5 January 2027"},
	} {
		if got := reportDays(c[0], c[1]); got != c[2] {
			t.Errorf("from %q to %q is %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
