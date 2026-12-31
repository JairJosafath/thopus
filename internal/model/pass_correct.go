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
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// What the last pass and the last reading leave (#820). A sentence the last
// reading finds wrong would stay in its file, so one short run may correct it.
// Nobody reads that run's work again, so the operator holds it to the
// findings: which files it touches, and how much it writes.

// WrongItems are the findings of a reading that say something is wrong, by
// their number in it. Only these are corrected.
func WrongItems(r Reading) []PassItem {
	items := PassItems(Reading{Findings: r.Findings}, nil)
	var out []PassItem
	for i, f := range r.Findings {
		if f.Kind == findingWrong {
			out = append(out, items[i])
		}
	}
	return out
}

// checkCorrections says why the correction of what a reading found wrong can't
// stand: before and after are the plan's files.
func (s PassState) checkCorrections(r Reading, answers []PassAnswer, before, after map[string]string) []correctionRefusal {
	graph := contextGraph(s.After, s.Units)
	var out []correctionRefusal
	refuse := func(id, format string, args ...any) {
		out = append(out, correctionRefusal{Refusal{PlanAnswersFile, fmt.Sprintf("%s: %s", id, fmt.Sprintf(format, args...))}, id})
	}
	refuseFile := func(file, format string, args ...any) {
		out = append(out, correctionRefusal{Refusal: Refusal{file, fmt.Sprintf(format, args...)}})
	}
	open := map[string]Finding{}
	for _, i := range WrongItems(r) {
		n, _ := strconv.Atoi(i.ID)
		open[i.ID] = r.Findings[n-1]
	}
	// room is how many words a file may gain, and asked what its findings say.
	room, asked := map[string]int{}, map[string][]string{}
	seen := map[string]bool{}
	for _, a := range answers {
		f, ok := open[a.To]
		switch {
		case !ok:
			refuse(a.To, "nothing wrong was found by that name")
			continue
		case seen[a.To]:
			refuse(a.To, "is answered twice")
			continue
		}
		seen[a.To] = true
		switch {
		case (a.Did == passNo || a.Did == passRefused) && strings.TrimSpace(a.Why) != "":
		case a.Did == passNo:
			refuse(a.To, "says no without a why")
		case a.Did != passFixed:
			refuse(a.To, "did: %q is none of %s, %s", a.Did, passFixed, passNo)
		case len(a.In) == 0 && len(f.Files) > 0 && strings.TrimSpace(a.Why) != "":
			// thopus compared words, and every file it names is fine.
		case len(a.In) == 0:
			refuse(a.To, "says fixed, with no in: naming the files you corrected")
		default:
			for _, file := range a.In {
				switch {
				case !correctable(graph, f, file):
					refuse(a.To, "corrects %s, which it isn't about", file)
				case before[file] == after[file]:
					refuse(a.To, "says fixed in %s, which is as it was before", file)
				}
				room[file] += roomPerWord * len(strings.Fields(f.Change))
				asked[file] = append(asked[file], f.Story+" "+f.Change)
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(open)) {
		if !seen[id] {
			refuse(id, "has no answer; %s and %s are both fine", passFixed, passNo)
		}
	}
	all := maps.Clone(before)
	maps.Copy(all, after)
	for _, file := range slices.Sorted(maps.Keys(all)) {
		was, had := before[file]
		is, has := after[file]
		more, claimed := room[file]
		switch {
		case file == PlanAnswersFile || had && has && was == is:
		case !had || !has:
			refuseFile(file, "a correction adds no file and takes none away")
		case !claimed:
			refuseFile(file, "was changed, and no answer says for which finding")
		case textParts(is) > textParts(was)+askedCriteria(file, was, is, asked[file]):
			refuseFile(file, "got a new key, paragraph or list item: say the correction in the sentence that is wrong")
		case len(strings.Fields(is)) > len(strings.Fields(was))+more:
			refuseFile(file, "got longer by %d words, and its corrections may take %d: replace the wrong sentence",
				len(strings.Fields(is))-len(strings.Fields(was)), more)
		default:
			if name := newName(is, strings.Join(asked[file], " "), before); name != "" {
				refuseFile(file, "brings in %s, which neither the plan nor the finding names: "+
					"correct what is wrong, and add no new subject", name)
			}
		}
	}
	return out
}

// A correctionRefusal is why a correction can't stand: for one answer, by the
// finding it is to, or for a file when to is empty.
type correctionRefusal struct {
	Refusal
	to string
}

func refusalsOf(list []correctionRefusal) []Refusal {
	out := make([]Refusal, len(list))
	for i, r := range list {
		out[i] = r.Refusal
	}
	return out
}

// roomPerWord is how many words a file may gain for each word of the change
// proposed for it: a sentence that says it whole takes more than the proposal.
const roomPerWord = 2

var newPart = regexp.MustCompile(`^\s*(?:[-*+] |\d+[.)] |#|\|)`)

// textParts is how many keys, paragraphs, headings and list items a file has.
// A line isn't one: a sentence that is replaced may wrap otherwise (#820).
func textParts(text string) int {
	n, front, open := 0, false, false
	for i, line := range strings.Split(strings.TrimSpace(text), "\n") {
		switch {
		case strings.TrimSpace(line) == "---" && (i == 0 || front):
			front, open = i == 0, false
		case front:
			if frontKey.MatchString(line) {
				n++
			}
		case strings.TrimSpace(line) == "":
			open = false
		case newPart.MatchString(line) || !open:
			n++
			open = true
		}
	}
	return n
}

var frontKey = regexp.MustCompile(`^(?:[-\w]+:|\s*- )`)

// askedCriteria is how many acceptance criteria an issue may gain: the new
// ones that say what a finding of that issue asks for, at most one for each. A
// builder is held to the criteria, so some corrections need one (#820).
func askedCriteria(file, was, is string, asked []string) int {
	if !strings.HasPrefix(file, planIssuesDir) {
		return 0
	}
	old := criterion.FindAllString(was, -1)
	n := 0
	for _, line := range criterion.FindAllString(is, -1) {
		if i := slices.Index(old, line); i >= 0 {
			old = slices.Delete(old, i, i+1)
			continue
		}
		// One that was there and is said otherwise is not new.
		if i := slices.IndexFunc(old, func(o string) bool { return mostlyIn(line, o) }); i >= 0 {
			old = slices.Delete(old, i, i+1)
			continue
		}
		if i := slices.IndexFunc(asked, func(a string) bool { return mostlyIn(line, a) }); i >= 0 {
			asked = slices.Delete(slices.Clone(asked), i, i+1)
			n++
		}
	}
	return n
}

var criterion = regexp.MustCompile(`(?m)^[ \t]*[-*] \[[ xX]\] .*$`)

// mostlyIn reports whether at least half of what a line speaks of is in a text.
func mostlyIn(line, text string) bool {
	words, in := subjectWords(strings.ToLower(line)), subjectWords(strings.ToLower(text))
	n := 0
	for _, w := range words {
		if hasWord(in, w) {
			n++
		}
	}
	return n > 0 && 2*n >= len(words)
}

// newName is a name in code quotes that a corrected text has and that neither
// the plan before it nor its findings give, or "". A finding gives one, too, in
// words: "a confirm different person flag" gives `confirmDifferentPerson`. Then
// each word of the name is the finding's or the plan's, and one is the finding's.
func newName(text, asked string, before map[string]string) string {
	var plan strings.Builder
	for _, name := range slices.Sorted(maps.Keys(before)) {
		if name != PlanAnswersFile && name != PlanFindingsFile {
			plan.WriteString(before[name] + "\n\n")
		}
	}
	known := strings.Join(strings.Fields(plan.String()+" "+asked), " ")
	inFinding := nameWords(asked)
	inPlan := append(nameWords(plan.String()), "true", "false", "null")
	for _, name := range codeNames(text) {
		if strings.Contains(known, name) {
			continue
		}
		words := nameWords(name)
		if !slices.ContainsFunc(words, func(w string) bool { return slices.Contains(inFinding, w) }) ||
			slices.ContainsFunc(words, func(w string) bool { return !slices.Contains(inFinding, w) && !slices.Contains(inPlan, w) }) {
			return "`" + name + "`"
		}
	}
	return ""
}

var (
	codeBlock = regexp.MustCompile(`\n\s*\n|\n\s*(?:[-*+] |#|` + "```" + `[^\n]*)`)
	codeName  = regexp.MustCompile("`([^`]+)`")
	nameHump  = regexp.MustCompile(`(\p{Ll})(\p{Lu})`)
	nameWord  = regexp.MustCompile(`\pL+|\d+`)
)

// codeNames are the names in code quotes of a text. One may wrap onto the next
// line, but not onto the next paragraph or list item.
func codeNames(text string) []string {
	var out []string
	for _, block := range codeBlock.Split(text, -1) {
		for _, m := range codeName.FindAllStringSubmatch(strings.Join(strings.Fields(block), " "), -1) {
			out = append(out, m[1])
		}
	}
	return out
}

// nameWords are the words of a name or a text, small: roundId and round_id
// are round and id.
func nameWords(text string) []string {
	return nameWord.FindAllString(strings.ToLower(nameHump.ReplaceAllString(text, "$1 $2")), -1)
}

// correctable reports whether a file may be corrected for a finding: one it
// names or one around it, an issue, as each may say the same wrong thing to a
// builder, or what the person reads of the round.
func correctable(graph *ontology.Graph, f Finding, file string) bool {
	if strings.HasPrefix(file, planIssuesDir) || file == PlanChoicesFile || file == PlanSummaryFile || slices.Contains(f.Files, file) {
		return true
	}
	of := func(place string) bool {
		name, _, _ := strings.Cut(place, "/")
		return file == PlanContextDir+"/"+name+".md"
	}
	return slices.ContainsFunc(f.Places, of) || graph != nil && slices.ContainsFunc(around(graph, f.Places), of)
}

// LeftAfterCorrection is what the last reading found and the correction of it
// didn't settle, from the plan's files before and after it. An answer that says
// fixed isn't enough: what it says it left, and what other files still say of
// the old sentence, goes along too. thopus-agent wrote the findings as they were
// read, so their numbers are those of the answers.
func (s PassState) LeftAfterCorrection(before, after map[string]string) (Reading, error) {
	var r Reading
	if err := json.Unmarshal([]byte(after[PlanFindingsFile]), &r); err != nil {
		return Reading{}, fmt.Errorf("%s: %w", PlanFindingsFile, err)
	}
	answers, err := ParsePassAnswers(after[PlanAnswersFile])
	if err != nil {
		return Reading{}, err
	}
	graph := contextGraph(s.After, s.Units)
	if graph == nil {
		return Reading{}, fmt.Errorf("the corrected context has mistakes")
	}
	all := r.Findings
	r.Findings = nil
	keep := func(f Finding) {
		// A correction may have taken away the link it was about.
		if f, reason := findingOf(f, graph); reason == "" {
			r.Findings = append(r.Findings, f)
		}
	}
	var corrected []string
	for _, a := range answers {
		if a.Did == passFixed {
			corrected = append(corrected, a.In...)
		}
	}
	for i, f := range all {
		n := slices.IndexFunc(answers, func(a PassAnswer) bool { return a.To == strconv.Itoa(i+1) })
		if n >= 0 && len(f.Files) > 0 && (answers[n].Did == passNo || answers[n].Did == passFixed && len(answers[n].In) == 0) {
			continue // thopus compared words, and somebody who read them says why they are fine
		}
		if n < 0 || answers[n].Did != passFixed {
			if since := slices.DeleteFunc(slices.Clone(corrected), func(file string) bool {
				return f.Kind == findingWrong || !slices.ContainsFunc(contextNames([]string{file}), func(name string) bool {
					return slices.Contains(f.Places, name)
				})
			}); len(since) > 0 {
				f.Change = fmt.Sprintf("As far as it fits what %s says now, which was corrected after this was found: %s", fileNames(since), f.Change)
			}
			keep(f)
			continue
		}
		a := answers[n]
		if rest := slices.DeleteFunc(slices.Clone(f.Files), func(file string) bool { return slices.Contains(a.In, file) }); len(rest) > 0 &&
			strings.TrimSpace(a.Why) == "" {
			keep(Finding{Kind: findingWrong, Places: f.Places, Story: "Only a part of this was corrected, and not " + fileNames(rest) + ". " + f.Story,
				Change: f.Change})
		}
		if left := strings.TrimSpace(a.Left); left != "" {
			// First what is left, as a long story is cut at its end.
			f.Story = "Only a part of this was corrected. Still open: " + left + " " + f.Story
			keep(f)
		}
		if stale := s.stillSays(graph, f, a.In, before, after); len(stale) > 0 {
			keep(staleFinding(f, a.In, stale))
		}
	}
	return r, nil
}

// staleFinding is what is left of a finding whose sentence was corrected in
// some files and not in others.
func staleFinding(f Finding, corrected, stale []string) Finding {
	return Finding{Kind: findingWrong, Places: append(contextNames(slices.Concat(stale, corrected)), f.Places...),
		Story:  fmt.Sprintf("A sentence was corrected in %s. What it said before may still be in %s.", fileNames(corrected), fileNames(stale)),
		Change: fmt.Sprintf("Build what %s says now, also where %s says otherwise.", fileNames(corrected), fileNames(stale))}
}

// stillSays are the files that may still rest on what a correction took away:
// those around the corrected ones and the finding's own, the issues of its
// Units, and the choices and summary the person reads. One does that still has a name, an
// amount or a run of words that a corrected file has no longer, or another
// amount for what a corrected one is about. The operator can't tell what a
// sentence means, so this may name a file that is fine, and miss one that says
// the same in other words.
func (s PassState) stillSays(graph *ontology.Graph, f Finding, corrected []string, before, after map[string]string) []string {
	gone := map[string]bool{}
	from := slices.Clone(f.Places)
	changed := make([]amountChange, 0, len(corrected))
	for _, file := range corrected {
		changed = append(changed, amountChanges(before[file], after[file])...)
		is := marksOf(after[file])
		for mark := range marksOf(before[file]) {
			if !is[mark] {
				gone[mark] = true
			}
		}
		if name, ok := strings.CutPrefix(file, PlanContextDir+"/"); ok {
			from = append(from, strings.TrimSuffix(name, ".md"))
		}
	}
	var out []string
	look := func(file string) {
		text, there := after[file]
		if !there || slices.Contains(corrected, file) || slices.Contains(out, file) {
			return
		}
		for mark := range marksOf(text) {
			if gone[mark] {
				out = append(out, file)
				return
			}
		}
		read := file == PlanChoicesFile || file == PlanSummaryFile
		if slices.ContainsFunc(changed, func(c amountChange) bool { return c.against(text) }) ||
			read && slices.ContainsFunc(corrected, func(c string) bool { return saysOtherwise(before[c], after[c], text) }) {
			out = append(out, file)
		}
	}
	for _, name := range around(graph, from) {
		look(PlanContextDir + "/" + name + ".md")
	}
	units := leftoverUnits(leftoverAbout(from, graph), graph, s.Units)
	for _, i := range s.Plan.Issues {
		if slices.Contains(units, i.Unit) {
			look(i.File)
		}
	}
	look(PlanChoicesFile)
	look(PlanSummaryFile)
	return out
}

// An amount is a number with its unit and the words it stands among.
type amount struct {
	number, unit string
	about        []string
}

// An amountChange is an amount that a correction took from what it was of, and
// what it says of that now.
type amountChange struct {
	was amount
	is  []amount
}

var (
	amountParts = regexp.MustCompile(`(\d+(?:[.,]\d+)?) ?(%|°?\pL+)`)
	clauseEnd   = regexp.MustCompile(`[.,:](?:\s|$)|[;()]|\n\s*\n|\n- `)
	sentenceEnd = regexp.MustCompile(`[.](?:\s|$)|\n\s*\n|\n- `)
)

// noSubject are words of four letters or more that say nothing of what an
// amount is of.
var noSubject = strings.Fields("about above after again another at before below between each every from have into least less " +
	"line lines more most once only other over than that their them then there they this under until when where which while with " +
	"degree degrees hour hours minute minutes second seconds day days week weeks month months year years")

// amountsIn are the amounts of a text. What one is of are the words of its
// clause or, when that has none, of its sentence.
func amountsIn(text string) []amount {
	var out []amount
	for _, sentence := range sentenceEnd.Split(strings.ToLower(text), -1) {
		for _, clause := range clauseEnd.Split(sentence, -1) {
			for _, m := range amountParts.FindAllStringSubmatch(clause, -1) {
				a := amount{number: m[1], unit: m[2], about: subjectWords(clause)}
				if len(a.about) == 0 {
					a.about = subjectWords(sentence)
				}
				out = append(out, a)
			}
		}
	}
	return out
}

func subjectWords(text string) []string {
	return slices.DeleteFunc(markWord.FindAllString(text, -1), func(w string) bool {
		return utf8.RuneCountInString(w) < 4 || w[0] >= '0' && w[0] <= '9' || slices.Contains(noSubject, w)
	})
}

// sameSubject reports whether two amounts share a word, or the start of one, as
// humid and humidity do.
func (a amount) sameSubject(b amount) bool {
	return slices.ContainsFunc(a.about, func(x string) bool {
		return slices.ContainsFunc(b.about, func(y string) bool { return strings.HasPrefix(x, y) || strings.HasPrefix(y, x) })
	})
}

func (a amount) same(b amount) bool { return a.number == b.number && a.unit == b.unit }

// amountChanges are the amounts of before that after no longer gives for the
// same thing, though it may give them for another.
func amountChanges(before, after string) []amountChange {
	now := amountsIn(after)
	var out []amountChange
	for _, was := range amountsIn(before) {
		if slices.ContainsFunc(now, func(is amount) bool {
			return is.same(was) && (is.sameSubject(was) || len(was.about) == 0)
		}) {
			continue
		}
		c := amountChange{was: was}
		for _, is := range now {
			if is.unit == was.unit && is.sameSubject(was) {
				c.is = append(c.is, is)
			}
		}
		out = append(out, c)
	}
	return out
}

// against reports whether a text goes against a changed amount: it has the
// old one, for the same thing or without a word on what it is of, or for the same
// thing one that the corrected file doesn't give.
func (c amountChange) against(text string) bool {
	return slices.ContainsFunc(amountsIn(text), func(a amount) bool {
		switch {
		case a.same(c.was):
			return a.sameSubject(c.was) || len(a.about) == 0 || len(c.was.about) == 0
		case a.unit != c.was.unit || !a.sameSubject(c.was) || len(c.is) == 0:
			return false
		}
		return !slices.ContainsFunc(c.is, a.same)
	})
}

// around are the things of a graph and those one link or pin away, a rule's
// neighbours on the same thing among them. A Unit is around everything it
// does, so none is followed.
func around(graph *ontology.Graph, from []string) []string {
	var out []string
	add := func(id string) bool {
		it, ok := graph.Get(id)
		if !ok || it.Kind == ontology.UnitKind {
			return false
		}
		if it.Class != ontology.Link && !slices.Contains(out, id) {
			out = append(out, id)
		}
		return true
	}
	pins := func(id string) {
		for _, p := range graph.Pins(id) {
			add(p.ID)
		}
	}
	for _, id := range from {
		if !add(id) {
			continue
		}
		it, _ := graph.Get(id)
		pins(id)
		for _, on := range append(slices.Clone(it.About), it.From, it.To) {
			if on != "" && add(on) {
				pins(on)
			}
		}
		for _, l := range graph.Links(id) {
			add(l.From)
			add(l.To)
		}
	}
	return out
}

// staleWords is how many words in a row are too many to be the same by chance.
const staleWords = 5

var (
	markName   = regexp.MustCompile("`[^`\n]+`")
	markAmount = regexp.MustCompile(`\d+(?:[.,]\d+)? ?(?:%|°?\pL+)`)
	markWord   = regexp.MustCompile(`[\pL\d]+`)
)

// marksOf are what tells one sentence of a file from another: the names in
// code quotes, the amounts with their unit and each run of staleWords words.
func marksOf(text string) map[string]bool {
	text = strings.ToLower(strings.Join(strings.Fields(text), " "))
	out := map[string]bool{}
	for _, re := range []*regexp.Regexp{markName, markAmount} {
		for _, m := range re.FindAllString(text, -1) {
			out[strings.ReplaceAll(m, " ", "")] = true
		}
	}
	words := markWord.FindAllString(text, -1)
	for i := range len(words) - staleWords + 1 {
		out[strings.Join(words[i:i+staleWords], " ")] = true
	}
	return out
}

// notLookedUp is what a question about the world says when its round ends and
// nobody looked it up.
const notLookedUp = "Not looked up: what we assume is not checked against a source."

// NotLookedUp are the questions about the world the round wrote that are still
// open and say nothing of a look-up, each saying so now. The last pass writes
// them after the look-ups; an answer that came later would reach no issue.
func (s PassState) NotLookedUp() []ContextFile {
	graph := contextGraph(s.After, s.Units)
	if graph == nil {
		return nil
	}
	var out []ContextFile
	for _, q := range graph.Questions() {
		i := slices.IndexFunc(s.Plan.Context, func(f ContextFile) bool { return f.Name == q.ID })
		if !q.World || i < 0 || strings.TrimSpace(ontology.Key(s.Plan.Context[i].Text, "looked")) != "" {
			continue
		}
		if marked, ok := markNotLookedUp(s.Plan.Context, i); ok {
			out = append(out, marked)
		}
	}
	return out
}

// markNotLookedUp is the question files[i] of a round's context saying that nobody
// looked it up, and false when it can't.
func markNotLookedUp(files []ContextFile, i int) (ContextFile, bool) {
	name := files[i].Name
	mark := ontology.Proposal{Verb: ontology.Set, On: name, Key: "looked", Why: "the round is over", Value: &yaml.Node{}}
	mark.Value.SetString(notLookedUp)
	if waitsForCountry(files[i].Text) {
		mark.Value.SetString(waitsLookedUp)
	}
	after, refusals := ContextAfter(files, nil, []ontology.Proposal{mark})
	j := slices.IndexFunc(after, func(f ContextFile) bool { return f.Name == name })
	if len(refusals) > 0 || j < 0 {
		return ContextFile{}, false
	}
	return ContextFile{Name: name, Path: path.Join(PlanContextDir, name+".md"), Text: after[j].Text}, true
}

// Leftovers are the context files the operator adds to a round's plan when its
// passes are over: the country nobody named, when a look-up waits for it, what
// the last reading found and nobody settled, as questions, and the questions about the world nobody looked up, marked so.
func (s PassState) Leftovers(r Reading, round int) []ContextFile {
	return slices.Concat(s.askCountry(), LeftoverQuestions(s.After, s.Units, r.Findings, round), s.NotLookedUp())
}
