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
	"strings"
	"testing"
)

// harness-choice, decision 8: the median's interval from order statistics,
// against the ranks of the published table (n 6 to 8: the extremes; 9 to 11:
// the second; 12 to 14: the third; 20: the sixth; 50: the 18th), and the
// whole range, said so, below six values.
func TestMedianInterval(t *testing.T) {
	t.Parallel()
	seq := func(n int) []float64 {
		out := make([]float64, n)
		for i := range out {
			out[i] = float64(n - i) // given out of order
		}
		return out
	}
	for _, tt := range []struct {
		name              string
		values            []float64
		median, low, high float64
		rangeOnly         bool
	}{
		{name: "none", values: nil},
		{name: "one", values: []float64{7}, median: 7, low: 7, high: 7, rangeOnly: true},
		{name: "two", values: []float64{4, 2}, median: 3, low: 2, high: 4, rangeOnly: true},
		{name: "five", values: seq(5), median: 3, low: 1, high: 5, rangeOnly: true},
		{name: "six", values: seq(6), median: 3.5, low: 1, high: 6},
		{name: "eight", values: seq(8), median: 4.5, low: 1, high: 8},
		{name: "nine", values: seq(9), median: 5, low: 2, high: 8},
		{name: "eleven", values: seq(11), median: 6, low: 2, high: 10},
		{name: "twelve", values: seq(12), median: 6.5, low: 3, high: 10},
		{name: "twenty", values: seq(20), median: 10.5, low: 6, high: 15},
		{name: "fifty", values: seq(50), median: 25.5, low: 18, high: 33},
		{name: "ties", values: []float64{5, 5, 5, 5, 5, 5}, median: 5, low: 5, high: 5},
	} {
		got := MedianInterval(tt.values)
		want := MedianEstimate{Median: tt.median, Low: tt.low, High: tt.high, N: len(tt.values), Range: tt.rangeOnly}
		if got != want {
			t.Errorf("%s: MedianInterval = %+v, want %+v", tt.name, got, want)
		}
	}
}

// A median is below another only when both rest on six values and the
// intervals part.
func TestMedianBelow(t *testing.T) {
	t.Parallel()
	low := MedianInterval([]float64{1, 2, 3, 4, 5, 6})
	high := MedianInterval([]float64{10, 11, 12, 13, 14, 15})
	touching := MedianInterval([]float64{6, 7, 8, 9, 10, 11})
	fewLow := MedianInterval([]float64{1, 2, 3})
	for _, tt := range []struct {
		name string
		a, b MedianEstimate
		want bool
	}{
		{"apart", low, high, true},
		{"the other way", high, low, false},
		{"touching", low, touching, false},
		{"under six on one side", fewLow, high, false},
		{"none", MedianEstimate{}, high, false},
	} {
		if got := tt.a.Below(tt.b); got != tt.want {
			t.Errorf("%s: Below = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// harness-choice, decision 8: the comparison names a variant ahead, faster,
// cheaper, leaner or with a smaller first turn only when the intervals part,
// and says no clear difference otherwise, with the runs it rests on.
func TestCompareBenchmark(t *testing.T) {
	t.Parallel()
	six := func(from float64) MedianEstimate {
		return MedianInterval([]float64{from, from + 1, from + 2, from + 3, from + 4, from + 5})
	}
	cents := func(from float64) MedianEstimate {
		return MedianInterval([]float64{from, from + 10, from + 20, from + 30, from + 40, from + 50})
	}
	three := func(from float64) MedianEstimate { return MedianInterval([]float64{from, from + 1, from + 2}) }
	for _, tt := range []struct {
		name     string
		variants []VariantResult
		want     []string
		absent   []string
	}{
		{
			name:     "nothing finished",
			variants: []VariantResult{{Name: "a"}, {Name: "b"}},
			want:     []string{"No run has finished yet."},
		},
		{
			name: "overlapping rates",
			variants: []VariantResult{{Name: "a", Approval: NewRate(4, 5)},
				{Name: "b", Approval: NewRate(2, 5)}},
			want: []string{"No clear difference at 10 finished runs: the 95% intervals overlap.",
				"compared from 6 finished runs a variant"},
		},
		{
			name: "approval apart",
			variants: []VariantResult{{Name: "a", Approval: NewRate(18, 20)},
				{Name: "b", Approval: NewRate(2, 20)}},
			want: []string{"approval: a (90%, 70 to 97%) is ahead of b (10%, 3 to 30%), their 95% intervals apart."},
		},
		{
			name: "a criterion apart",
			variants: []VariantResult{
				{Name: "a", Approval: NewRate(10, 20), Criteria: []NamedRate{{`tests "Has a test"`, NewRate(18, 20)}}},
				{Name: "b", Approval: NewRate(10, 20), Criteria: []NamedRate{{`tests "Has a test"`, NewRate(2, 20)}}}},
			want:   []string{`tests "Has a test": a (90%, 70 to 97%) is ahead of b (10%, 3 to 30%)`},
			absent: []string{"approval:"},
		},
		{
			name: "lean leaner, cheaper and faster, its first turn smaller",
			variants: []VariantResult{
				{Name: "default", Approval: NewRate(3, 6), Tokens: six(200000), CostMilliUSD: cents(3000),
					Minutes: six(30), FirstTurns: []RoleMedian{{RoleImplementer, six(30000)}}},
				{Name: "lean", Approval: NewRate(3, 6), Tokens: six(100000), CostMilliUSD: cents(1000),
					Minutes: six(10), FirstTurns: []RoleMedian{{RoleImplementer, six(20000)}}}},
			want: []string{
				"minutes: lean (12 min, 10 to 15 min) is faster than default (32 min, 30 to 35 min)",
				"cost: lean ($1.02, $1.00 to $1.05) is cheaper than default ($3.02, $3.00 to $3.05)",
				"tokens: lean (100002 tokens, 100000 to 100005 tokens) is leaner than default",
				"implement's first turn: lean (20002 tokens, 20000 to 20005 tokens) is smaller than default",
				"their 95% intervals apart."},
			absent: []string{"approval:", "than lean", "compared from"},
		},
		{
			name: "medians apart under six runs name nothing",
			variants: []VariantResult{
				{Name: "default", Approval: NewRate(1, 3), Tokens: three(200000)},
				{Name: "lean", Approval: NewRate(1, 3), Tokens: three(100000)}},
			want: []string{"No clear difference at 6 finished runs",
				"Minutes, cost, tokens and first turns are compared from 6 finished runs a variant."},
			absent: []string{"leaner"},
		},
		{
			name: "medians overlapping",
			variants: []VariantResult{
				{Name: "default", Approval: NewRate(3, 6), Tokens: six(100003)},
				{Name: "lean", Approval: NewRate(3, 6), Tokens: six(100000)}},
			want:   []string{"No clear difference at 12 finished runs: the 95% intervals overlap."},
			absent: []string{"leaner", "compared from"},
		},
	} {
		got := CompareBenchmark(tt.variants)
		for _, w := range tt.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q lacks %q", tt.name, got, w)
			}
		}
		for _, a := range tt.absent {
			if strings.Contains(got, a) {
				t.Errorf("%s: %q says %q", tt.name, got, a)
			}
		}
	}
}

// The comparison fits the status's 1000 bytes, cut between findings.
func TestCompareBenchmarkFits(t *testing.T) {
	t.Parallel()
	a, b := make([]NamedRate, 0, 30), make([]NamedRate, 0, 30)
	for i := range 30 {
		name := strings.Repeat("x", 40) + string(rune('a'+i%26))
		a = append(a, NamedRate{name, NewRate(18, 20)})
		b = append(b, NamedRate{name, NewRate(2, 20)})
	}
	got := CompareBenchmark([]VariantResult{{Name: "a", Approval: NewRate(10, 20), Criteria: a},
		{Name: "b", Approval: NewRate(10, 20), Criteria: b}})
	if len(got) > comparisonMax || !strings.HasSuffix(got, " ...") {
		t.Errorf("%d bytes: %q", len(got), got)
	}
}

// Each role's runs come together under the configuration most of them ran
// on; the first turn counts the runs that reported one, the tokens those
// whose agent reported them all.
func TestBenchmarkRoles(t *testing.T) {
	t.Parallel()
	ctx := func(first, bytes int64) *RunContext { return &RunContext{FirstTurnTokens: first, PromptBytes: bytes} }
	runs := []BenchmarkRoleRun{
		{Role: RoleReviewer, Agent: "reviewer-lean", Harness: "claude-code", Approach: "lean", Model: "m",
			Context: ctx(21000, 4000), Tokens: &TokenUsage{Input: 10, Output: 20, CacheRead: 30, CacheWrite: 40}},
		{Role: "fix", Agent: "x"},
		{Role: RoleImplementer, Agent: "implementer", Harness: "claude-code", Approach: "default",
			Context: ctx(30000, 8000), Tokens: &TokenUsage{Input: 1000}},
		{Role: RoleImplementer, Agent: "implementer-edited", Approach: "lean",
			Context: ctx(20000, 8000), Tokens: &TokenUsage{Input: 3000}},
		{Role: RoleImplementer, Agent: "implementer", Harness: "claude-code", Approach: "default",
			Tokens: &TokenUsage{Input: 500, RunsWithout: 1}},
		{Role: RoleImplementer, Agent: "implementer", Harness: "claude-code", Approach: "default",
			Context: &RunContext{PromptBytes: 100}},
		{Role: "", Agent: "nobody"},
		{Role: "audit", Agent: "y"},
	}
	got := BenchmarkRoles(runs)
	roles := make([]string, 0, len(got))
	for _, r := range got {
		roles = append(roles, r.Role)
	}
	if strings.Join(roles, ",") != "implement,review,audit,fix" {
		t.Fatalf("roles = %v", roles)
	}
	impl := got[0]
	if impl.Agent != "implementer" || impl.Harness != "claude-code" || impl.Approach != "default" || impl.Runs != 4 {
		t.Errorf("implement = %+v", impl)
	}
	if impl.FirstTurn != MedianInterval([]float64{30000, 20000}) || impl.Overhead != 23000 {
		t.Errorf("implement's first turn %+v, overhead %v", impl.FirstTurn, impl.Overhead)
	}
	if impl.Tokens != MedianInterval([]float64{1000, 3000}) {
		t.Errorf("implement's tokens %+v", impl.Tokens)
	}
	rev := got[1]
	if rev.Approach != "lean" || rev.Model != "m" || rev.Overhead != 20000 || rev.Tokens.Median != 100 || rev.Runs != 1 {
		t.Errorf("review = %+v", rev)
	}
	if got[3].FirstTurn.N != 0 || got[3].Tokens.N != 0 {
		t.Errorf("a role that reported nothing has numbers: %+v", got[3])
	}
}
