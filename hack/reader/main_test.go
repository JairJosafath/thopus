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
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// The lists name only places their example has, or, for the control, had.
func TestExamplesAndLists809(t *testing.T) {
	t.Parallel()
	o := options{root: "../.."}
	jobs, err := plan(&o)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 5 || o.reader == "" {
		t.Fatalf("%d readings by %q", len(jobs), o.reader)
	}
	for _, j := range jobs {
		if j.name == "deposit-corrected" {
			continue
		}
		for _, k := range j.known {
			raw, err := json.Marshal(map[string]any{"told": map[string]string{"what": "w"}, "findings": []model.Finding{
				{Places: k.Places, Kind: k.Sort, Story: k.Mistake, Change: "c"}}})
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := model.ParseFindings(string(raw), j.context, j.units); err != nil {
				t.Errorf("%s of %s can't be a finding: %v", k.ID, j.name, err)
			}
		}
	}
}

func TestMatchesHoldTheJudgeToThePlaces809(t *testing.T) {
	t.Parallel()
	list := []known{{ID: "A", Places: []string{"sell/changes/loaf"}}, {ID: "B", Places: []string{"oven"}},
		{ID: "C", Places: []string{"till"}}}
	findings := []model.Finding{{Places: []string{"loaf"}}}
	got, err := matches(list, findings,
		[]byte(`{"known": [{"id": "A", "finding": 1}, {"id": "B", "finding": 1}, {"id": "C", "finding": 0}]}`))
	if err != nil || !got[0].caught() || got[1].caught() || got[2].caught() {
		t.Errorf("matches() = %+v, %v; want only A caught, as B is elsewhere", got, err)
	}
	for _, bad := range []string{`{"known": []}`, `{"known": [{"id": "B"}, {"id": "A"}, {"id": "C"}]}`,
		`{"known": [{"id": "A", "finding": 2}, {"id": "B"}, {"id": "C"}]}`} {
		if _, err := matches(list, findings, []byte(bad)); err == nil {
			t.Errorf("an answer like %s is taken", bad)
		}
	}
}

// The saved tables are those of the saved results.
func TestSavedTables809(t *testing.T) {
	t.Parallel()
	saved, err := filepath.Glob("results/*.json")
	if err != nil || len(saved) == 0 {
		t.Fatal("no results", err)
	}
	for _, p := range saved {
		var b strings.Builder
		if err := run(t.Context(), []string{"-table", p}, &b); err != nil || !strings.Contains(b.String(), "Together $") {
			t.Errorf("%s: %v\n%s", p, err, b.String())
		}
	}
}
