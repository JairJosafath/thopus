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
	"fmt"
	"math"
	"slices"
	"strings"
)

// What a Benchmark compares, and how (docs/plans/done/harness-choice.md,
// decisions 8 and 9): rates with their Wilson interval, and minutes, cost,
// tokens and each role's first turn as medians with a distribution-free 95%
// interval. A variant is named ahead only when the intervals part.

// MedianMinRuns is how many values a median needs before its interval is a
// 95% one: below it, the interval is the whole range, which covers the
// median less often (94% at five values, 75% at three), and no comparison
// rests on it.
const MedianMinRuns = 6

// MedianEstimate is the median of N values with its 95% interval, Low to High.
// Range says N is below MedianMinRuns, so Low and High are the smallest and
// the largest value instead. A MedianEstimate of no values is all zero.
type MedianEstimate struct {
	Median, Low, High float64
	N                 int
	Range             bool
}

// MedianInterval is the median of values with a distribution-free 95%
// interval for it, from order statistics: the k-th smallest and the k-th
// largest value, k the largest for which fewer than k of n values fall below
// the median with chance at most 2.5% (the binomial counterpart of the
// Wilson interval the rates use). It assumes nothing of the values'
// distribution. Below MedianMinRuns values it is the whole range, and says
// so (Range).
func MedianInterval(values []float64) MedianEstimate {
	n := len(values)
	if n == 0 {
		return MedianEstimate{}
	}
	sorted := slices.Sorted(slices.Values(values))
	m := MedianEstimate{N: n, Median: sorted[n/2]}
	if n%2 == 0 {
		m.Median = (sorted[n/2-1] + sorted[n/2]) / 2
	}
	k := medianRank(n)
	if k == 0 {
		m.Range = true
		k = 1
	}
	m.Low, m.High = sorted[k-1], sorted[n-k]
	return m
}

// medianRank is the largest k for which the chance that fewer than k of n
// values fall below the median, P(Binomial(n, 1/2) < k), is at most 2.5%;
// zero when even k = 1 is more (n below six).
func medianRank(n int) int {
	const tail = 0.025
	k, cum := 0, 0.0
	for i := range n {
		cum += binomialHalf(n, i)
		if cum > tail {
			break
		}
		k = i + 1
	}
	return k
}

// binomialHalf is P(Binomial(n, 1/2) = i), from logs so a large n doesn't
// underflow.
func binomialHalf(n, i int) float64 {
	ln, _ := math.Lgamma(float64(n + 1))
	li, _ := math.Lgamma(float64(i + 1))
	lr, _ := math.Lgamma(float64(n - i + 1))
	return math.Exp(ln - li - lr - float64(n)*math.Ln2)
}

// Below is whether m's interval is wholly below o's, both from at least
// MedianMinRuns values: the one case a comparison names m smaller.
func (m MedianEstimate) Below(o MedianEstimate) bool {
	return m.N >= MedianMinRuns && o.N >= MedianMinRuns && m.High < o.Low
}

// NamedRate is a rate with what it is of: a Scorer's criterion.
type NamedRate struct {
	Name string
	Rate Rate
}

// RoleMedian is a role's median first turn in a variant.
type RoleMedian struct {
	Role      string
	FirstTurn MedianEstimate
}

// VariantResult is what a Benchmark variant's finished Tasks came to, as
// CompareBenchmark compares it: per Task the approval, each criterion's pass
// rate, minutes, cost and tokens, and each role's first turn per run.
type VariantResult struct {
	Name         string
	Approval     Rate
	Criteria     []NamedRate
	Minutes      MedianEstimate
	CostMilliUSD MedianEstimate
	Tokens       MedianEstimate
	FirstTurns   []RoleMedian
}

// comparisonMax is the most a comparison says: the Benchmark status's
// comparison field holds 1000 bytes.
const comparisonMax = 1000

// CompareBenchmark says in a sentence or two what the variants show. A
// variant is ahead on approval or a criterion only when its rate's interval
// is wholly above the other's; faster, cheaper or leaner, or with a smaller
// first turn for a role, only when its median's interval is wholly below
// the other's, both from at least MedianMinRuns runs. Else no clear
// difference, at how many runs. Nothing finished says so.
func CompareBenchmark(variants []VariantResult) string {
	runs, fewest := 0, -1
	for _, v := range variants {
		runs += v.Approval.N
		if fewest < 0 || v.Approval.N < fewest {
			fewest = v.Approval.N
		}
	}
	if runs == 0 {
		return "No run has finished yet."
	}
	var found []string
	for _, a := range variants {
		for _, b := range variants {
			if a.Name == b.Name {
				continue
			}
			found = append(found, aheadOn(a, b)...)
		}
	}
	var out string
	if len(found) > 0 {
		out = strings.Join(found, "; ") + ", their 95% intervals apart."
	} else {
		out = fmt.Sprintf("No clear difference at %d finished runs: the 95%% intervals overlap.", runs)
	}
	if fewest < MedianMinRuns {
		out += fmt.Sprintf(" Minutes, cost, tokens and first turns are compared from %d finished runs a variant.",
			MedianMinRuns)
	}
	if len(out) > comparisonMax {
		cut := strings.LastIndex(out[:comparisonMax-4], "; ")
		if cut < 0 {
			cut = comparisonMax - 4
		}
		out = out[:cut] + " ..."
	}
	return out
}

// aheadOn is every measure a is ahead of b on.
func aheadOn(a, b VariantResult) []string {
	var out []string
	if rateAhead(a.Approval, b.Approval) {
		out = append(out, fmt.Sprintf("approval: %s (%s) is ahead of %s (%s)", a.Name, rateText(a.Approval),
			b.Name, rateText(b.Approval)))
	}
	for _, ca := range a.Criteria {
		for _, cb := range b.Criteria {
			if ca.Name == cb.Name && rateAhead(ca.Rate, cb.Rate) {
				out = append(out, fmt.Sprintf("%s: %s (%s) is ahead of %s (%s)", ca.Name, a.Name, rateText(ca.Rate),
					b.Name, rateText(cb.Rate)))
			}
		}
	}
	for _, m := range []struct {
		what, word string
		a, b       MedianEstimate
		unit       medianUnit
	}{
		{"minutes", "faster than", a.Minutes, b.Minutes, minutesUnit},
		{"cost", "cheaper than", a.CostMilliUSD, b.CostMilliUSD, dollarsUnit},
		{"tokens", "leaner than", a.Tokens, b.Tokens, tokensUnit},
	} {
		if m.a.Below(m.b) {
			out = append(out, fmt.Sprintf("%s: %s (%s) is %s %s (%s)", m.what, a.Name, medianText(m.a, m.unit),
				m.word, b.Name, medianText(m.b, m.unit)))
		}
	}
	for _, ra := range a.FirstTurns {
		for _, rb := range b.FirstTurns {
			if ra.Role == rb.Role && ra.FirstTurn.Below(rb.FirstTurn) {
				out = append(out, fmt.Sprintf("%s's first turn: %s (%s) is smaller than %s (%s)", ra.Role, a.Name,
					medianText(ra.FirstTurn, tokensUnit), b.Name, medianText(rb.FirstTurn, tokensUnit)))
			}
		}
	}
	return out
}

func rateAhead(a, b Rate) bool { return a.N > 0 && b.N > 0 && a.Low > b.High }

func rateText(r Rate) string { return fmt.Sprintf("%d%%, %d to %d%%", r.Percent, r.Low, r.High) }

// medianUnit is how a median of a measure reads: a format for one value,
// with the unit said once.
type medianUnit struct {
	format string
	scale  float64
	unit   string
}

var (
	minutesUnit = medianUnit{format: "%.0f", scale: 1, unit: " min"}
	dollarsUnit = medianUnit{format: "$%.2f", scale: 1000}
	tokensUnit  = medianUnit{format: "%.0f", scale: 1, unit: " tokens"}
)

// medianText is "12 min, 10 to 15 min": the median, then its interval.
func medianText(m MedianEstimate, u medianUnit) string {
	f := func(v float64) string { return fmt.Sprintf(u.format, v/u.scale) }
	return fmt.Sprintf("%s%s, %s to %s%s", f(m.Median), u.unit, f(m.Low), f(m.High), u.unit)
}

// BenchmarkRoleRun is one agent run of a Benchmark variant's Task, as the
// Task recorded it: its role, the Agent configuration it ran on, its first
// turn when its harness reported one (with the overhead estimate), and its
// tokens when its agent reported them.
type BenchmarkRoleRun struct {
	Role, Agent, Harness, Approach, Model string
	Context                               *RunContext
	Tokens                                *TokenUsage
}

// BenchmarkRole is what a variant's runs of one role came to: the Agent
// configuration most of them ran on, how many there were, their first turn
// with its interval, and the median overhead and tokens a run, with how
// many runs reported each.
type BenchmarkRole struct {
	Role, Agent, Harness, Approach, Model string
	Runs                                  int
	FirstTurn                             MedianEstimate
	Overhead                              float64
	Tokens                                MedianEstimate
}

// benchmarkRoleOrder is the order of the roles a Benchmark's Tasks run; any
// other comes after them, by name.
var benchmarkRoleOrder = []string{RoleImplementer, RoleReviewer, RoleVerifier}

// BenchmarkRoles groups a variant's runs by role. A role's configuration is
// the one most of its runs had (the first seen on a tie): a variant's Agent
// can be edited while its Benchmark runs, and each run keeps its own. Only a
// run's first main session reports its first turn (decision 6), so a role's
// first turn is over the runs that did. A run without a role is left out.
func BenchmarkRoles(runs []BenchmarkRoleRun) []BenchmarkRole {
	type acc struct {
		configs                     map[[4]string]int
		order                       [][4]string
		n                           int
		firsts, overheads, tokenses []float64
	}
	byRole := map[string]*acc{}
	var roles []string
	for _, r := range runs {
		if r.Role == "" {
			continue
		}
		a := byRole[r.Role]
		if a == nil {
			a = &acc{configs: map[[4]string]int{}}
			byRole[r.Role] = a
			roles = append(roles, r.Role)
		}
		a.n++
		cfg := [4]string{r.Agent, r.Harness, r.Approach, r.Model}
		if a.configs[cfg] == 0 {
			a.order = append(a.order, cfg)
		}
		a.configs[cfg]++
		if r.Context != nil {
			if over, ok := r.Context.Overhead(); ok {
				a.firsts = append(a.firsts, float64(r.Context.FirstTurnTokens))
				a.overheads = append(a.overheads, float64(over))
			}
		}
		if r.Tokens != nil && r.Tokens.RunsWithout == 0 {
			if total := r.Tokens.Total(); total > 0 {
				a.tokenses = append(a.tokenses, float64(total))
			}
		}
	}
	slices.SortFunc(roles, func(x, y string) int {
		if d := roleRank(x) - roleRank(y); d != 0 {
			return d
		}
		return strings.Compare(x, y)
	})
	out := make([]BenchmarkRole, 0, len(roles))
	for _, role := range roles {
		a := byRole[role]
		best := a.order[0]
		for _, cfg := range a.order {
			if a.configs[cfg] > a.configs[best] {
				best = cfg
			}
		}
		out = append(out, BenchmarkRole{Role: role, Agent: best[0], Harness: best[1], Approach: best[2],
			Model: best[3], Runs: a.n, FirstTurn: MedianInterval(a.firsts),
			Overhead: MedianInterval(a.overheads).Median, Tokens: MedianInterval(a.tokenses)})
	}
	return out
}

// roleRank places the roles a Benchmark runs first, in benchmarkRoleOrder,
// and the rest after them.
func roleRank(role string) int {
	if i := slices.Index(benchmarkRoleOrder, role); i >= 0 {
		return i
	}
	return len(benchmarkRoleOrder)
}
