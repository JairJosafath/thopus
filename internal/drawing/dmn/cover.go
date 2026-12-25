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
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/drawing"
)

// mostCases is how many cases of a table are gone through, one by one.
const mostCases = 100_000

// A test is one entry of an input: it holds when a part does, or with not when
// none does.
type test struct {
	any, not bool
	words    []string // values that aren't numbers
	ranges   []between
}

// between is a range of numbers; without an end it goes on for ever.
type between struct {
	low, high         *big.Rat
	lowOpen, highOpen bool
}

// parse reads S-FEEL's unary tests.
func parse(s string) (test, error) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return test{}, errors.New("it is empty; \"-\" says that any value will do")
	case s == "-":
		return test{any: true}, nil
	}
	var t test
	if in, ok := strings.CutPrefix(s, "not("); ok && strings.HasSuffix(in, ")") {
		t.not, s = true, strings.TrimSuffix(in, ")")
	}
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		r, number, err := numbers(part)
		switch {
		case err != nil:
			return t, err
		case number:
			t.ranges = append(t.ranges, r)
		case part == "":
			return t, fmt.Errorf("%q has an empty part", s)
		default:
			t.words = append(t.words, part)
		}
	}
	if len(t.words) > 0 && len(t.ranges) > 0 {
		return t, fmt.Errorf("%q has numbers and words", s)
	}
	return t, nil
}

func numbers(s string) (r between, ok bool, err error) {
	number := func(s string) (*big.Rat, error) {
		n, ok := new(big.Rat).SetString(strings.TrimSpace(s))
		if !ok {
			return nil, fmt.Errorf("%q is no number", s)
		}
		return n, nil
	}
	for _, c := range []string{"<=", ">=", "<", ">"} {
		rest, found := strings.CutPrefix(s, c)
		if !found {
			continue
		}
		n, err := number(rest)
		if c[0] == '<' {
			return between{high: n, highOpen: c == "<"}, true, err
		}
		return between{low: n, lowOpen: c == ">"}, true, err
	}
	if from, to, found := strings.Cut(s, ".."); found && len(from) > 0 && len(to) > 0 {
		first, last := from[0], to[len(to)-1]
		if !strings.ContainsRune("[(]", rune(first)) || !strings.ContainsRune("])[", rune(last)) {
			return r, false, fmt.Errorf("the range %q has no brackets", s)
		}
		low, err := number(from[1:])
		if err != nil {
			return r, false, err
		}
		high, err := number(to[:len(to)-1])
		if err == nil && low.Cmp(high) > 0 {
			err = fmt.Errorf("the range %q ends before it starts", s)
		}
		return between{low, high, first != '[', last != ']'}, true, err
	}
	if n, err := number(s); err == nil {
		return between{low: n, high: n}, true, nil
	}
	return r, false, nil
}

// An input's cases are the values that its tests can tell apart: each word, or
// each number they name and the stretches between those.
type cases struct {
	says  []string
	holds func(t test, i int) bool
}

func (t Table) cases(k int) (cases, *drawing.Broken) {
	in := t.Inputs[k]
	var words []string
	var ends []*big.Rat
	for _, r := range t.Rules {
		p, _ := parse(r.In[k])
		for _, w := range p.words {
			if len(in.Values) > 0 && !slices.Contains(in.Values, w) {
				return cases{}, &drawing.Broken{Rule: "values", At: in.Name, Says: fmt.Sprintf("%q is no value it can have", w)}
			}
			if !slices.Contains(words, w) {
				words = append(words, w)
			}
		}
		for _, b := range p.ranges {
			for _, e := range []*big.Rat{b.low, b.high} {
				if e != nil {
					ends = append(ends, e)
				}
			}
		}
	}
	if len(words) > 0 && len(ends) > 0 {
		return cases{}, &drawing.Broken{Rule: "values", At: in.Name, Says: "one rule tests it as a number and another as a word"}
	}
	if len(ends) == 0 {
		if len(in.Values) > 0 {
			words = in.Values
		} else {
			words = append(words, "another value")
		}
		return cases{says: words, holds: func(t test, i int) bool {
			return t.any || slices.Contains(t.words, words[i]) != t.not
		}}, nil
	}
	return stretches(ends), nil
}

// stretches numbers the cases of a number: 0 is below the first end, 1 is that
// end, 2 is between it and the next, and so on.
func stretches(ends []*big.Rat) cases {
	slices.SortFunc(ends, func(a, b *big.Rat) int { return a.Cmp(b) })
	ends = slices.CompactFunc(ends, func(a, b *big.Rat) bool { return a.Cmp(b) == 0 })
	var says []string
	for i, e := range ends {
		if i == 0 {
			says = append(says, "less than "+e.RatString())
		} else {
			says = append(says, fmt.Sprintf("between %s and %s", ends[i-1].RatString(), e.RatString()))
		}
		says = append(says, e.RatString())
	}
	says = append(says, "more than "+ends[len(ends)-1].RatString())
	at := func(e *big.Rat) int {
		return 2*slices.IndexFunc(ends, func(x *big.Rat) bool { return x.Cmp(e) == 0 }) + 1
	}
	return cases{says: says, holds: func(t test, i int) bool {
		if t.any {
			return true
		}
		in := slices.ContainsFunc(t.ranges, func(b between) bool {
			return (b.low == nil || i > at(b.low) || i == at(b.low) && !b.lowOpen) &&
				(b.high == nil || i < at(b.high) || i == at(b.high) && !b.highOpen)
		})
		return in != t.not
	}}
}

// cover goes through every case there can be, and says for which no rule holds,
// and for which more hold than the hit policy allows.
func (t Table) cover() []drawing.Broken {
	var all []cases
	count := 1
	for k := range t.Inputs {
		c, broken := t.cases(k)
		if broken != nil {
			return []drawing.Broken{*broken}
		}
		all = append(all, c)
		if count *= len(c.says); count > mostCases {
			return []drawing.Broken{{Rule: "complete", At: t.Name, Says: "it has too many cases to go through; split the decision"}}
		}
	}
	tests := make([][]test, len(t.Rules))
	for i, r := range t.Rules {
		for _, e := range r.In {
			p, _ := parse(e)
			tests[i] = append(tests[i], p)
		}
	}
	var out []drawing.Broken
	told := map[string]bool{}
	tell := func(rule, at, says string) {
		if !told[rule+at] {
			told[rule+at] = true
			out = append(out, drawing.Broken{Rule: rule, At: at, Says: says})
		}
	}
	used := make([]bool, len(t.Rules))
	for n := range count {
		var here []string
		var hold []int
		pick := make([]int, len(all))
		for k, rest := len(all)-1, n; k >= 0; k-- {
			pick[k], rest = rest%len(all[k].says), rest/len(all[k].says)
		}
		for k, c := range all {
			here = append(here, t.Inputs[k].Name+" is "+c.says[pick[k]])
		}
		for i := range tests {
			ok := true
			for k, c := range all {
				ok = ok && c.holds(tests[i][k], pick[k])
			}
			if ok {
				hold, used[i] = append(hold, i), true
			}
		}
		says := strings.Join(here, ", ")
		if len(hold) == 0 && t.Hit != Collect && t.Hit != RuleOrder && t.Hit != OutputOrder {
			tell("complete", t.Name, "no rule says what happens when "+says)
		}
		t.clash(hold, says, tell)
	}
	for i, u := range used {
		if !u {
			tell("rules", fmt.Sprintf("rule %d", i+1), "it never holds")
		}
	}
	return out
}

func (t Table) clash(hold []int, says string, tell func(rule, at, says string)) {
	if len(hold) < 2 {
		return
	}
	a, b := hold[0], hold[1]
	at := fmt.Sprintf("rules %d and %d", a+1, b+1)
	if t.Hit == Unique {
		tell("overlap", at, "both hold when "+says+"; with U only one may")
	}
	if t.Hit == Any {
		for _, o := range hold[1:] {
			if !slices.Equal(t.Rules[a].Out, t.Rules[o].Out) {
				tell("overlap", fmt.Sprintf("rules %d and %d", a+1, o+1), "both hold when "+says+", and say something else; with A they say the same")
			}
		}
	}
}
