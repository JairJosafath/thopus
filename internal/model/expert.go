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
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// Experts (docs/design.md, "Looking something up", #810): one question about
// the world is looked up by one agent, and what it found is confirmed or
// refused by another, who sees the source and not the first one's reasoning.
// This file holds the rules: which question may be asked, what counts as a
// fact, and how an answer reaches the context. The runner opens the pages and
// runs the two agents (internal/agentrunner/expert.go).

// Bounds of what an expert returns, in bytes: the answer travels in the pod's
// termination message, so all of it has to fit there.
const (
	MaxExpertFacts  = 3
	maxExpertAsk    = 500
	maxExpertClaim  = 300
	minExpertQuote  = 20
	maxExpertQuote  = 300
	maxExpertWhere  = 160
	maxExpertSource = 250
	maxExpertWhy    = 200
	// maxExpertName leaves room for the "-fact-99" of the files it brings.
	maxExpertName = 55
)

// What of the build an answer may change.
const (
	DecidesUnit  = "unit"
	DecidesRoute = "route"
	DecidesRule  = "rule"
)

// coreQuestion is the core of a question's file.
const coreQuestion = "question"

// BuildPart is a part of the build that the answer to a question decides: a
// Unit, the route of one (where and how it runs), or a rule of the context.
type BuildPart struct {
	What string `json:"what"`
	// Name is the Unit's, of a route too, or the rule's file.
	Name string `json:"name"`
}

// ExpertQuestion is one named question about the world.
type ExpertQuestion struct {
	// Name is the question's file in the context.
	Name string `json:"name"`
	Ask  string `json:"ask"`
	// Where is where the answer has to hold, such as a country or a version.
	Where string `json:"where,omitempty"`
	// Field is law, medicine or money when the question is about one.
	Field string `json:"field,omitempty"`
	// Decides is what of the build the answer changes, Assume what the build does until
	// there is one, and Otherwise what it does when that turns out wrong.
	// The expert sees none of the three, so that they don't steer it.
	Decides   []BuildPart `json:"decides"`
	Assume    string      `json:"assume"`
	Otherwise string      `json:"otherwise"`
}

var expertName = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// Problem says why the question isn't worth an expert, or "". Only one whose
// answer changes the build is: it names a Unit, a route or a rule that is
// there, and says what would be done otherwise. units and rules are those of
// the round, by name.
func (q ExpertQuestion) Problem(units, rules []string) string {
	switch {
	case !expertName.MatchString(q.Name) || len(q.Name) > maxExpertName:
		return fmt.Sprintf("name %q is no name for a file of at most %d lowercase letters, digits and dashes", q.Name, maxExpertName)
	case flat(q.Ask) == "" || len(q.Ask) > maxExpertAsk:
		return fmt.Sprintf("ask has to be one question of at most %d bytes", maxExpertAsk)
	case len(q.Where) > maxExpertWhere:
		return fmt.Sprintf("where has at most %d bytes", maxExpertWhere)
	case q.Field != "" && !slices.Contains(ontology.Professions(), q.Field):
		return fmt.Sprintf("field %q is none of %s", q.Field, strings.Join(ontology.Professions(), ", "))
	case len(q.Decides) == 0:
		return "it changes nothing in the build: decides has to name the unit, the route or the rule that its answer changes"
	}
	for _, c := range q.Decides {
		there, what := units, "Unit"
		switch c.What {
		case DecidesUnit, DecidesRoute:
		case DecidesRule:
			there, what = rules, "rule in the context"
		default:
			return fmt.Sprintf("decides says %q; it takes %s, %s or %s, and a name", c.What, DecidesUnit, DecidesRoute, DecidesRule)
		}
		if !slices.Contains(there, c.Name) {
			return fmt.Sprintf("decides names %q, which is no %s", c.Name, what)
		}
	}
	switch assume, otherwise := flat(q.Assume), flat(q.Otherwise); {
	case assume == "":
		return "assume is empty: say what the build does until there is an answer"
	case otherwise == "" || strings.EqualFold(assume, otherwise):
		return "otherwise has to say what the build does when assume is wrong; when that is the same, nobody needs the answer"
	}
	return ""
}

// asksWorld reports whether a file asks what a source can answer.
func asksWorld(text string) bool { return ontology.Key(text, "ask") == "world" }

// ExpertQuestionOf reads a question from its file in the context, and refuses
// one that isn't worth an expert (Problem). units are the round's, by name.
func ExpertQuestionOf(name string, context []ContextFile, units []string) (ExpertQuestion, error) {
	i := slices.IndexFunc(context, func(f ContextFile) bool { return f.Name == name })
	if i < 0 || ontology.Key(context[i].Text, "core") != coreQuestion {
		return ExpertQuestion{}, fmt.Errorf("%s is no question in the context", name)
	}
	if !asksWorld(context[i].Text) {
		return ExpertQuestion{}, fmt.Errorf("%s is for the person: it doesn't say ask: world", name)
	}
	text := context[i].Text
	q := ExpertQuestion{Name: name, Ask: flat(ontology.Body(text)), Where: flat(ontology.Key(text, "where")),
		Field: ontology.Key(text, "field"), Assume: flat(ontology.Key(text, "assume")), Otherwise: flat(ontology.Key(text, "otherwise"))}
	if q.Field == "" && unnamedCountry(q.Where) {
		q.Where = "" // it holds anywhere, and nobody can look for a country without a name
	}
	for _, one := range ontology.Keys(text, "decides") {
		what, part, _ := strings.Cut(flat(one), " ")
		q.Decides = append(q.Decides, BuildPart{What: what, Name: part})
	}
	if why := q.Problem(units, ContextRules(context)); why != "" {
		return ExpertQuestion{}, fmt.Errorf("%s isn't looked up: %s", name, why)
	}
	if asksSoftware(name, context) {
		if most := maxExpertAsk - len(softwareAsk); len(q.Ask) > most {
			return ExpertQuestion{}, fmt.Errorf("%s isn't looked up: ask has to be one question of at most %d bytes when a choice about "+
				"software rests on it", name, most)
		}
		q.Ask += softwareAsk
	}
	return q, nil
}

// ContextRules are the rules of a context, by name: what a question's
// decides may name besides Units.
func ContextRules(context []ContextFile) []string {
	var out []string
	for _, f := range context {
		if ontology.Key(f.Text, "core") == "rule" {
			out = append(out, f.Name)
		}
	}
	return out
}

// ExpertReason is why a question has no answer, or a fact wasn't taken. They
// are the only words about it that reach the context: what an agent wrote
// after reading a page doesn't.
type ExpertReason string

// The reasons.
const (
	UnknownNoSource     ExpertReason = "no good source found"
	UnknownNotReachable ExpertReason = "source not reachable"
	UnknownNotOnPage    ExpertReason = "the quote is not on the page"
	UnknownNotBacked    ExpertReason = "the source does not back the claim"
	UnknownNoAnswer     ExpertReason = "what was found does not answer it"
	UnknownDisagree     ExpertReason = "authorities disagree"
	UnknownNotWhole     ExpertReason = "what was found holds for only part of what was asked"
	UnknownPartly       ExpertReason = "only part of what was found could be confirmed"
	UnknownForm         ExpertReason = "no answer in the form that was asked"
)

// ExpertFact is one thing a source says about the world.
type ExpertFact struct {
	Claim  string `json:"claim"`
	Quote  string `json:"quote"`
	Source string `json:"source"`
	Where  string `json:"where"`
	// Field is law, medicine or money, "" for anything else.
	Field string `json:"field,omitempty"`
	// Date is the day the source was opened. The runner sets it.
	Date string `json:"date,omitempty"`
}

// ExpertFindings is what an expert returns: facts, or why there are none.
type ExpertFindings struct {
	Facts []ExpertFact `json:"facts"`
	// Disagree says that the facts are of authorities that contradict each other.
	Disagree bool   `json:"disagree"`
	Unknown  string `json:"unknown"`
}

// lastObject finds the last JSON object in an agent's output that take
// accepts, so an agent may think aloud before it.
func lastObject(output string, take func(raw []byte) bool) bool {
	for end := strings.LastIndex(output, "}"); end >= 0; end = strings.LastIndex(output[:end], "}") {
		for start := strings.LastIndex(output[:end], "{"); start >= 0; start = strings.LastIndex(output[:start], "{") {
			if take([]byte(output[start : end+1])) {
				return true
			}
		}
	}
	return false
}

// ParseExpert reads what an expert found from the last JSON object in its
// output that says so.
func ParseExpert(output string) (ExpertFindings, error) {
	var f ExpertFindings
	if !lastObject(output, func(raw []byte) bool {
		f = ExpertFindings{}
		return json.Unmarshal(raw, &f) == nil && (len(f.Facts) > 0 || flat(f.Unknown) != "")
	}) {
		return ExpertFindings{}, errors.New("the answer has no JSON object with facts, or with why it is unknown")
	}
	if len(f.Facts) > MaxExpertFacts {
		return ExpertFindings{}, fmt.Errorf("the answer has %d facts; give at most %d, those that answer the question", len(f.Facts), MaxExpertFacts)
	}
	f.Unknown = flat(f.Unknown)
	for i := range f.Facts {
		one := &f.Facts[i]
		one.Claim, one.Where, one.Source = flat(one.Claim), flat(one.Where), strings.TrimSpace(one.Source)
		one.Quote, one.Field = strings.Trim(PlainText(one.Quote), `" `), strings.ToLower(flat(one.Field))
		one.Date = ""
		if !slices.Contains(ontology.Professions(), one.Field) {
			one.Field = ""
		}
	}
	return f, nil
}

// Problem says what is wrong with the form of a fact, or "". A claim and a
// where are plain sentences: nothing in them can pass for a link, code or
// another part of the file they end up in.
func (f ExpertFact) Problem() string {
	for _, one := range []struct {
		name, text  string
		least, most int
	}{
		{"claim", f.Claim, 1, maxExpertClaim},
		{"where", f.Where, 1, maxExpertWhere},
		{"quote", f.Quote, minExpertQuote, maxExpertQuote},
		{"source", f.Source, 1, maxExpertSource},
	} {
		if n := len(one.text); n < one.least || n > one.most {
			return fmt.Sprintf("%s has %d bytes; it needs %d to %d", one.name, n, one.least, one.most)
		}
	}
	for _, one := range []struct{ name, text string }{{"claim", f.Claim}, {"where", f.Where}} {
		if strings.ContainsAny(one.text, "`<>{}[]#|") || strings.Contains(one.text, "://") {
			return one.name + " has to be a plain sentence, without links, code or markup"
		}
	}
	if u, err := url.Parse(f.Source); err != nil || u.Scheme != remoteScheme || u.Host == "" || u.User != nil {
		return "source has to be the https address of the page"
	}
	return ""
}

// flat is a text on one line, without characters that don't show.
func flat(s string) string { return strings.Join(strings.Fields(strings.Map(visible, s)), " ") }

func visible(r rune) rune {
	switch {
	// Soft hyphen, zero-width characters and joiners, the marks that turn a
	// text's direction, and the byte order mark.
	case r == 0xad, r >= 0x200b && r <= 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x2060 && r <= 0x2069, r == 0xfeff:
		return -1
	case r < ' ' && r != '\n' && r != '\t' && r != '\r', r == 0x7f:
		return ' '
	}
	return r
}

var straight = strings.NewReplacer("‘", "'", "’", "'", "‚", "'", "“", `"`, "”", `"`, "„", `"`, "‐", "-", "‑", "-", "–", "-", "—", "-", "−", "-",
	"…", "...")

// PlainText is a text as pages and quotes are compared: on one line, with
// plain quotation marks and dashes.
func PlainText(s string) string { return flat(straight.Replace(s)) }

// QuotedOn says whether a page, as PlainText has it, holds a quote word for
// word: in one piece, and not cut from the middle of a word or a number.
func QuotedOn(page, quote string) bool { return quoteAt(page, quote) >= 0 }

func quoteAt(page, quote string) int {
	if quote == "" {
		return -1
	}
	word := func(s string, last bool) bool {
		if s == "" {
			return false
		}
		c := s[0]
		if last {
			c = s[len(s)-1]
		}
		return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
	}
	for from := 0; ; {
		i := strings.Index(page[from:], quote)
		if i < 0 {
			return -1
		}
		i += from
		end := i + len(quote)
		if word(page[:i], true) && word(quote, false) || word(quote, true) && word(page[end:], false) {
			from = i + 1
			continue
		}
		return i
	}
}

// Around is what of a page a reader needs to judge a quote: how the page
// opens, which tells whose it is, and at most size bytes around the quote. It
// says where it left something out.
func Around(page, quote string, size int) string {
	at := max(quoteAt(page, quote), 0)
	if len(page) <= size {
		return page
	}
	const cut = " [...] "
	from := max(0, at-size/2)
	to := min(len(page), from+size)
	from = max(0, to-size)
	// Never in the middle of a word, so never in the middle of a character.
	if from > 0 {
		if i := strings.IndexByte(page[from:at+1], ' '); i >= 0 {
			from += i + 1
		} else {
			from = at
		}
	}
	if to < len(page) {
		if i := strings.LastIndexByte(page[at+len(quote):to], ' '); i >= 0 {
			to = at + len(quote) + i
		}
	}
	out := page[from:to]
	if to < len(page) {
		out += cut
	}
	if from > 0 {
		opens := page[:min(from, 600)]
		if i := strings.LastIndexByte(opens, ' '); i >= 0 {
			opens = opens[:i]
		}
		out = opens + cut + out
	}
	return out
}

// SourceCheck is what the second agent says of one fact, or what thopus-agent
// found before it could. A fact counts only when all four are yes.
type SourceCheck struct {
	// Follows: the claim says no more, no less and nothing else than the
	// quote does where it stands on the page.
	Follows bool
	// Holds: it holds where the fact says.
	Holds bool
	// Good: the source is one to go by for this.
	Good bool
	// Answers: it answers the question, or a part it needs.
	Answers bool
	// Refused, when given, is why the second agent never saw it.
	Refused ExpertReason
	// Why is for the expert's next try and the run's log, never the context.
	Why string
}

// Reason is why the fact isn't taken, "" when it is.
func (c SourceCheck) Reason() ExpertReason {
	switch {
	case c.Refused != "":
		return c.Refused
	case !c.Good:
		return UnknownNoSource
	case !c.Follows || !c.Holds:
		return UnknownNotBacked
	case !c.Answers:
		return UnknownNoAnswer
	}
	return ""
}

// SourceReading is the second agent's answer: a check for each fact it was
// given, in order, whether they contradict each other, and their field.
type SourceReading struct {
	Checks []SourceCheck
	// Whole: the facts answer the question for all it has to hold for.
	Whole    bool
	Disagree bool
	Field    string
}

// ParseSourceReading reads the second agent's answer about n facts from the
// last JSON object in its output that has one. Only a plain "yes" is a yes,
// and a fact it says nothing of isn't confirmed.
func ParseSourceReading(output string, n int) (SourceReading, error) {
	var v struct {
		Facts []struct {
			Fact                               int
			Follows, Holds, Good, Answers, Why string
		}
		Whole    string
		Disagree bool
		Field    string
	}
	if !lastObject(output, func(raw []byte) bool {
		v.Facts, v.Whole, v.Disagree, v.Field = nil, "", false, ""
		return json.Unmarshal(raw, &v) == nil && len(v.Facts) > 0
	}) {
		return SourceReading{}, errors.New("the answer has no JSON object with facts")
	}
	yes := func(s string) bool { return strings.EqualFold(strings.TrimSpace(s), "yes") }
	out := SourceReading{Checks: make([]SourceCheck, n), Whole: yes(v.Whole), Disagree: v.Disagree}
	if f := strings.ToLower(flat(v.Field)); slices.Contains(ontology.Professions(), f) {
		out.Field = f
	}
	for i := range out.Checks {
		out.Checks[i].Why = "the second reader said nothing of it"
	}
	told := map[int]bool{}
	for _, f := range v.Facts {
		if f.Fact < 1 || f.Fact > n || told[f.Fact] {
			return SourceReading{}, fmt.Errorf("the answer names fact %d, which it wasn't given or told of already", f.Fact)
		}
		told[f.Fact] = true
		out.Checks[f.Fact-1] = SourceCheck{Follows: yes(f.Follows), Holds: yes(f.Holds), Good: yes(f.Good), Answers: yes(f.Answers),
			Why: clip(flat(f.Why), maxExpertWhy)}
	}
	return out, nil
}

// What became of a question.
const (
	// ExpertKnown: every fact found was confirmed, and they answer it.
	ExpertKnown = "known"
	// ExpertUnknown: it stays open. There may be facts all the same, when only
	// part of what was found could be confirmed.
	ExpertUnknown = "unknown"
	// ExpertDisagree: authorities contradict each other, so it is for a person
	// to say which one to follow.
	ExpertDisagree = "disagree"
)

// ExpertAnswer is what came of one question. Its facts are confirmed.
type ExpertAnswer struct {
	Question string `json:"question"`
	State    string `json:"state"`
	// Reason is why it isn't known.
	Reason ExpertReason `json:"reason,omitempty"`
	Facts  []ExpertFact `json:"facts,omitempty"`
	// Date is the day it was looked up, such as 2026-12-25.
	Date string `json:"date"`
}

// Unknown is the answer to a question nothing could be found for.
func (q ExpertQuestion) Unknown(date string, reason ExpertReason) ExpertAnswer {
	return ExpertAnswer{Question: q.Name, State: ExpertUnknown, Reason: reason, Date: date}
}

// SettleExpert weighs what an expert found against the checks of its facts,
// one for each in order. The question is known only when every fact was
// confirmed: one that fell may have been the exception to the others. A true
// fact that is merely beside the question is left out, and spoils nothing.
func SettleExpert(q ExpertQuestion, found ExpertFindings, reading SourceReading, date string) ExpertAnswer {
	if len(found.Facts) == 0 {
		return q.Unknown(date, UnknownNoSource)
	}
	out := ExpertAnswer{Question: q.Name, State: ExpertKnown, Date: date}
	var first, beside ExpertReason
	for i, f := range found.Facts {
		reason := UnknownNotBacked
		if i < len(reading.Checks) {
			reason = reading.Checks[i].Reason()
		}
		if reason == "" {
			// Whoever says it is about law is believed: too many warnings do less harm.
			for _, field := range []string{reading.Field, q.Field} {
				if f.Field == "" {
					f.Field = field
				}
			}
			f.Date = date
			out.Facts = append(out.Facts, f)
		} else if reason == UnknownNoAnswer {
			beside = reason
		} else if first == "" {
			first = reason
		}
	}
	switch {
	case len(out.Facts) == 0:
		return q.Unknown(date, cmp.Or(first, beside))
	case found.Disagree || reading.Disagree:
		out.State, out.Reason = ExpertDisagree, UnknownDisagree
	case first != "":
		out.State, out.Reason = ExpertUnknown, UnknownPartly
	case !reading.Whole:
		out.State, out.Reason = ExpertUnknown, UnknownNotWhole
	}
	return out
}

// AnswerLookup is an answer in the form a pass works in: a file for each fact,
// and what the question's own file then says. A question with nothing confirmed
// changes nothing: the pass then tells why. Nothing is written over (#805).
func AnswerLookup(q ExpertQuestion, a ExpertAnswer, context []ContextFile) (LookupAnswer, error) {
	ask := LookupAnswer{Question: q.Name}
	if a.Question != q.Name {
		return ask, fmt.Errorf("the answer is to %q, and the question is %q", a.Question, q.Name)
	}
	taken := map[string]bool{}
	text := ""
	for _, f := range context {
		taken[f.Name] = true
		if f.Name == q.Name {
			text = f.Text
		}
	}
	if ontology.Key(text, "core") != coreQuestion {
		return ask, fmt.Errorf("%s is no question in the context", q.Name)
	}
	claims := make([]string, len(a.Facts))
	for i, f := range a.Facts {
		claims[i] = f.Claim
	}
	answer := strings.Join(claims, " ")
	if was := ontology.Key(text, "answer"); was != "" {
		return ask, fmt.Errorf("%s is answered already: %q. This one is %s: %q", q.Name, was, a.State, answer)
	}
	if len(a.Facts) == 0 {
		ask.Unknown = string(a.Reason)
		return ask, nil
	}
	names := make([]string, len(a.Facts))
	for i, n := 0, 1; i < len(names); n++ {
		name := q.Name + "-fact"
		if n > 1 {
			name = fmt.Sprintf("%s-fact-%d", q.Name, n)
		}
		if !taken[name] {
			names[i] = name
			i++
		}
	}
	for i, f := range a.Facts {
		var against []string
		if a.State == ExpertDisagree {
			against = slices.Concat(names[:i], names[i+1:])
		}
		file, err := factFile(names[i], q.Name, f, against)
		if err != nil {
			return ask, err
		}
		one, err := ParseContextFile(ContextFilePath(names[i]), file)
		if err != nil {
			return ask, err
		}
		ask.Files = append(ask.Files, one)
	}
	why := "looked up on " + a.Date
	set := func(key, value string) {
		ask.Changes = append(ask.Changes, ontology.Proposal{Verb: ontology.Set, On: q.Name, Key: key, Why: why,
			Value: &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.DoubleQuotedStyle, Value: value}})
	}
	if a.State == ExpertKnown {
		set("answer", answer)
		return ask, nil
	}
	set("looked", fmt.Sprintf("%s: %s, %s", a.Date, ExpertUnknown, a.Reason))
	return ask, nil
}

func factFile(name, question string, f ExpertFact, against []string) (string, error) {
	front := struct {
		Kind         string
		Core         string
		Name         string
		Standing     string
		About        []string `yaml:",flow"`
		Field        string   `yaml:",omitempty"`
		Professional string   `yaml:",omitempty"`
		Quote        string
		Source       string
		Date         string
		Where        string
		Against      []string `yaml:",flow,omitempty"`
	}{Kind: "Fact", Core: "fact", Name: name, Standing: "checked", About: []string{question}, Field: f.Field,
		Quote: f.Quote, Source: f.Source, Date: f.Date, Where: f.Where, Against: against}
	if f.Field != "" {
		front.Professional = ontology.NobodyYet
	}
	head, err := yaml.Marshal(front)
	if err != nil {
		return "", err
	}
	return "---\n" + string(head) + "---\n" + f.Claim + "\n", nil
}

// checkVouched refuses what a round says was checked. No agent can say it of
// its own work: only a fact that confirmed holds, word for word, was looked
// at by another. Which professional looked is for a person to say.
func checkVouched(outcome ontology.Outcome, after, confirmed []ContextFile, refuse func(string, string, ...any)) {
	for _, v := range outcome.Vouched() {
		file, _, _ := strings.Cut(v.ID, "/")
		subject, text := PlanChangesFile, ""
		for _, f := range after {
			if f.Name == file {
				text = f.Text
				if strings.HasPrefix(f.Path, PlanContextDir) {
					subject = f.Path
				}
			}
		}
		switch {
		case v.Key == "professional":
			refuse(subject, "%s; only a person says which professional looked at it, so write professional: %s", v, ontology.NobodyYet)
		case !slices.ContainsFunc(confirmed, func(f ContextFile) bool { return f.Name == file && f.Text == text }):
			refuse(subject, "%s; nobody can say that of their own work, so write assumed. A fact is checked once another agent "+
				"has opened its source and found the claim in it", v)
		}
	}
}
