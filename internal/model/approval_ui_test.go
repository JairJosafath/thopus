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
	"encoding/json"
	"os"
	"testing"
)

// TestApprovalAnswersAreTheUIs994 holds the approval rules' answers and the
// names of rules and labels to the file the UI's copies are held to
// (ui/src/model/approvalOutlook.test.ts): the UI says from them which waiting
// changes other rules would merge (#994).
func TestApprovalAnswersAreTheUIs994(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../ui/src/model/testdata/approval/answers.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name   string
		Rules  []ApprovalRule
		Change ApprovalChange
		Key    string
		Seen   string
		Want   struct {
			Require string
			Rule    int
			Why     string
		}
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("answers.json has no case")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			if got := ApprovalRulesKey(c.Rules) + HeldLabelsKey(c.Change.Held); got != c.Key {
				t.Errorf("the key is %q, answers.json has %q", got, c.Key)
			}
			if len(c.Change.Held) > 0 {
				if got := PersonLabelsMessage(c.Change.Held); got != c.Seen {
					t.Errorf("the labels' message is %q, answers.json has %q", got, c.Seen)
				}
			}
			got := ApprovalFor(c.Rules, c.Change)
			if got.Require != c.Want.Require || got.Rule != c.Want.Rule || got.Why != c.Want.Why {
				t.Errorf("ApprovalFor is %+v, answers.json has %+v", got, c.Want)
			}
		})
	}
}
