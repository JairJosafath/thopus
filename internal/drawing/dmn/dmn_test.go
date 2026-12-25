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

package dmn

import (
	"slices"
	"testing"

	"github.com/JairJosafath/thopus/internal/drawing"
)

func rule(out string, in ...string) Rule { return Rule{In: in, Out: []string{out}} }

func TestCheck(t *testing.T) {
	t.Parallel()
	answer, days := Clause{Name: "answer", Values: []string{"yes", "no"}}, Clause{Name: "days"}
	next := []Clause{{Name: "next"}}
	for name, tc := range map[string]struct {
		table Table
		rules []string // that are broken
	}{
		"complete":                       {Table{Hit: Unique, Inputs: []Clause{answer, days}, Rules: []Rule{rule("a", "yes", "-"), rule("b", "no", "< 30"), rule("c", "no", ">= 30")}}, nil},
		"ranges that meet":               {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("a", "< 0"), rule("b", "[0..30)"), rule("c", "[30..60]"), rule("d", "> 60")}}, nil},
		"decimals":                       {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("a", "<= 0.5"), rule("b", "> 0.5")}}, nil},
		"both hold at 30":                {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("a", "<= 30"), rule("b", ">= 30")}}, []string{"overlap"}},
		"nothing holds at 30":            {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("a", "< 30"), rule("b", "> 30")}}, []string{"complete"}},
		"nothing holds between":          {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("a", "<= 30"), rule("b", ">= 31")}}, []string{"complete"}},
		"a value is forgotten":           {Table{Hit: Unique, Inputs: []Clause{answer}, Rules: []Rule{rule("a", "yes")}}, []string{"complete"}},
		"words without their values":     {Table{Hit: Unique, Inputs: []Clause{{Name: "answer"}}, Rules: []Rule{rule("a", "yes"), rule("b", "no")}}, []string{"complete"}},
		"not":                            {Table{Hit: Unique, Inputs: []Clause{{Name: "answer"}}, Rules: []Rule{rule("a", "yes"), rule("b", "not(yes)")}}, nil},
		"not a range":                    {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("a", "[1..5]"), rule("b", "not([1..5])")}}, nil},
		"any, and they agree":            {Table{Hit: Any, Inputs: []Clause{days}, Rules: []Rule{rule("a", "<= 30"), rule("a", ">= 30")}}, nil},
		"any, and they don't":            {Table{Hit: Any, Inputs: []Clause{days}, Rules: []Rule{rule("a", "<= 30"), rule("b", ">= 30")}}, []string{"overlap"}},
		"first":                          {Table{Hit: First, Inputs: []Clause{days}, Rules: []Rule{rule("a", "< 30"), rule("b", "-")}}, nil},
		"collect needn't cover":          {Table{Hit: Collect, Inputs: []Clause{days}, Rules: []Rule{rule("a", "< 30"), rule("b", "< 10")}}, nil},
		"a rule that never holds":        {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("a", "-"), rule("b", "(5..5)")}}, []string{"rules"}},
		"priority without an order":      {Table{Hit: Priority, Inputs: []Clause{days}, Rules: []Rule{rule("a", "-")}}, []string{"hit-policy"}},
		"no such policy":                 {Table{Hit: "X", Inputs: []Clause{days}, Rules: []Rule{rule("a", "-")}}, []string{"hit-policy"}},
		"a value it can't have":          {Table{Hit: Unique, Inputs: []Clause{answer}, Rules: []Rule{rule("a", "maybe"), rule("b", "not(maybe)")}}, []string{"values"}},
		"words and numbers":              {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("a", "yes"), rule("b", "< 3")}}, []string{"values"}},
		"an empty test":                  {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("a", "")}}, []string{"entries"}},
		"an empty outcome":               {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("", "-")}}, []string{"entries"}},
		"a range from high to low":       {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("a", "[5..1]")}}, []string{"entries"}},
		"a comparison with a word":       {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("a", "< many")}}, []string{"entries"}},
		"more tests than inputs":         {Table{Hit: Unique, Inputs: []Clause{days}, Rules: []Rule{rule("a", "-", "-")}}, []string{"entries"}},
		"no rules":                       {Table{Hit: Unique, Inputs: []Clause{days}}, []string{"clauses"}},
		"two inputs with the same name":  {Table{Hit: Unique, Inputs: []Clause{days, days}, Rules: []Rule{rule("a", "-", "-")}}, []string{"clauses"}},
		"one name for input and outcome": {Table{Hit: Unique, Inputs: []Clause{{Name: "next"}}, Rules: []Rule{rule("a", "-")}}, []string{"clauses"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tc.table.Name, tc.table.Outputs = "What next", next
			var got []string
			for _, b := range Check(tc.table) {
				if !slices.Contains(got, b.Rule) {
					got = append(got, b.Rule)
				}
			}
			if !slices.Equal(got, tc.rules) {
				t.Errorf("got %v, want %v", Check(tc.table), tc.rules)
			}
			file, broken, err := Draw(tc.table, "v1", drawing.Auto)
			if err != nil || (file == nil) != (len(tc.rules) > 0) {
				t.Errorf("a file: %v, broken: %v, error: %v", file != nil, broken, err)
			}
		})
	}
}
