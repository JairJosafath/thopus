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
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Preferences, stated and learned (docs/plans/done/ontology.md, step 6; #504).
// What the person states lives on the Problem (or the Project, the
// namespace's defaults): the layout, which thopus acts on, and plain
// sentences the planner follows. What the planner infers it proposes in
// plan/preferences.yaml; a proposal waits for the person's yes before it is
// a learned preference the planner follows like a stated one.

// The layouts of a Problem's Units in repositories.
const (
	// LayoutMonorepo puts the Problem's Units of one stack in one
	// repository, each in a folder named after it: the default (owner).
	LayoutMonorepo = "monorepo"
	// LayoutMultirepo gives each Unit a repository of its own, named after
	// it, with its code at the root.
	LayoutMultirepo = "multirepo"
)

// The preference files: what the operator writes for the planner, and what
// a plan proposes and answers.
const (
	WorkspacePreferencesFile = "model/preferences.yaml"
	PlanPreferencesFile      = "plan/preferences.yaml"
)

// AttentionPreference is the status.needsYou kind of a learned preference
// waiting for the person's yes.
const AttentionPreference = "Preference"

// Limits on preferences, as the Problem's status holds them.
const (
	// MaxPreferenceProposals is how many preferences one round proposes.
	MaxPreferenceProposals = 3
	// MaxWaitingPreferences is how many proposals wait for an answer at once.
	MaxWaitingPreferences = 10
	// MaxLearnedPreferences is how many learned preferences a Problem holds.
	MaxLearnedPreferences = 50
	// MaxRefusedPreferences is how many refused proposals a Problem
	// remembers; the oldest is forgotten first.
	MaxRefusedPreferences = 50
	// MaxPreferenceSentence and MaxPreferenceEvidence are the longest
	// sentence and evidence, in characters: a sentence is as long as one of
	// spec.preferences may be.
	MaxPreferenceSentence = 300
	MaxPreferenceEvidence = 1000
)

// Layout is the layout a Problem's new Units follow: the Problem's, else
// its Project's, else monorepo.
func Layout(problem, project string) string {
	for _, l := range []string{problem, project} {
		if l == LayoutMonorepo || l == LayoutMultirepo {
			return l
		}
	}
	return LayoutMonorepo
}

// StatedPreferences are the sentences the planner follows as the person
// stated them: the Problem's, else its Project's, and where they come from.
func StatedPreferences(problem, project []string) (stated []string, from string) {
	switch {
	case len(problem) > 0:
		return slices.Clone(problem), KindProblem
	case len(project) > 0:
		return slices.Clone(project), "Project"
	}
	return nil, ""
}

// Preference is one preference the planner learned or proposed: a sentence
// and the evidence it inferred it from.
type Preference struct {
	Name     string `yaml:"name"`
	Sentence string `yaml:"sentence"`
	Evidence string `yaml:"evidence"`
	// Round is the round that proposed it.
	Round int `yaml:"round,omitempty"`
	// Since is when it was proposed: a waiting one needs the person since then.
	Since time.Time `yaml:"-"`
}

// PreferenceAnswer is a plan's answer to a waiting proposal, as a new
// prompt gave it.
type PreferenceAnswer struct {
	Name string
	Yes  bool
	Why  string
}

// Preferences is what a Problem's planner follows and what waits on the
// person.
type Preferences struct {
	// Layout is the layout new Units follow (Layout); LayoutFrom says where
	// it is set: Problem, Project or default.
	Layout     string
	LayoutFrom string
	// Stated are the sentences the person wrote; StatedFrom says where:
	// Problem or Project.
	Stated     []string
	StatedFrom string
	// Learned are the proposals the person said yes to, oldest first.
	Learned []Preference
	// Waiting are the proposals that wait for the person's answer.
	Waiting []Preference
	// Refused are the proposals the person said no to, newest last.
	Refused []Preference
}

// planPreferences is plan/preferences.yaml.
type planPreferences struct {
	Propose []struct {
		Name     string `yaml:"name"`
		Sentence string `yaml:"sentence"`
		Evidence string `yaml:"evidence"`
	} `yaml:"propose"`
	Answers []struct {
		Name   string `yaml:"name"`
		Answer string `yaml:"answer"`
		Why    string `yaml:"why"`
	} `yaml:"answers"`
}

// parsePlanPreferences reads plan/preferences.yaml strictly: the
// preferences the round proposes and its answers to waiting ones.
func parsePlanPreferences(s string) ([]Preference, []PreferenceAnswer, error) {
	const shape = "the file holds propose: [{name, sentence, evidence}] and answers: [{name, answer: yes or no, why}]"
	var file planPreferences
	dec := yaml.NewDecoder(strings.NewReader(s))
	dec.KnownFields(true)
	if err := dec.Decode(&file); err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, fmt.Errorf("%w; %s", err, shape)
	}
	var proposals []Preference
	for _, p := range file.Propose {
		proposals = append(proposals, Preference{Name: strings.TrimSpace(p.Name),
			Sentence: oneParagraph(p.Sentence), Evidence: oneParagraph(p.Evidence)})
	}
	var answers []PreferenceAnswer
	for _, a := range file.Answers {
		answer := PreferenceAnswer{Name: strings.TrimSpace(a.Name), Why: oneParagraph(a.Why)}
		switch strings.ToLower(strings.TrimSpace(a.Answer)) {
		case "yes":
			answer.Yes = true
		case "no":
		default:
			return nil, nil, fmt.Errorf("answers: %q has answer %q; write yes or no", a.Name, a.Answer)
		}
		answers = append(answers, answer)
	}
	return proposals, answers, nil
}

// samePreference compares two sentences or two pieces of evidence as a
// person reads them: case and spacing aside.
func samePreference(a, b string) bool {
	return strings.EqualFold(oneParagraph(a), oneParagraph(b))
}

// checkPreferences checks what a plan proposes and answers: a proposal
// has a new name, a sentence and its evidence, says what no stated,
// learned or waiting preference says, and doesn't come back on the evidence
// the person refused it on; an answer names a waiting proposal and is given
// only in a round that takes a new prompt, which is where the person's yes
// or no is.
func checkPreferences(plan Plan, current CurrentModel, refuse func(string, string, ...any)) {
	prefs := current.Preferences
	if n := len(plan.Proposals); n > MaxPreferenceProposals {
		refuse(PlanPreferencesFile, "proposes %d preferences; a round proposes at most %d, so keep the ones "+
			"with the strongest evidence", n, MaxPreferenceProposals)
	}
	answered := 0
	for _, a := range plan.PreferenceAnswers {
		if slices.ContainsFunc(prefs.Waiting, func(p Preference) bool { return p.Name == a.Name }) {
			answered++
		}
	}
	if n := len(prefs.Waiting) - answered + len(plan.Proposals); len(plan.Proposals) > 0 && n > MaxWaitingPreferences {
		refuse(PlanPreferencesFile, "would leave %d proposals waiting for the person; at most %d wait at once, "+
			"so propose again once the person has answered some", n, MaxWaitingPreferences)
	}
	yes := 0
	for _, a := range plan.PreferenceAnswers {
		if a.Yes {
			yes++
		}
	}
	if n := len(prefs.Learned) + yes; n > MaxLearnedPreferences {
		refuse(PlanPreferencesFile, "would make %d learned preferences; a Problem holds at most %d, so say in %s "+
			"that the person should copy the ones they keep into spec.preferences", n, MaxLearnedPreferences,
			PlanChoicesFile)
	}
	checkProposals(plan, prefs, refuse)
	checkPreferenceAnswers(plan, current, refuse)
}

// checkProposals checks each preference a plan proposes.
func checkProposals(plan Plan, prefs Preferences, refuse func(string, string, ...any)) {
	known := func(name string) string {
		for _, list := range []struct {
			what  string
			prefs []Preference
		}{{"learned", prefs.Learned}, {"waiting", prefs.Waiting}, {"refused", prefs.Refused}} {
			if slices.ContainsFunc(list.prefs, func(p Preference) bool { return p.Name == name }) {
				return list.what
			}
		}
		return ""
	}
	seen := map[string]bool{}
	for _, p := range plan.Proposals {
		subject := PlanPreferencesFile + " " + p.Name
		if reason := CheckDNSLabel(p.Name); reason != "" {
			refuse(subject, "proposal %s", reason)
		}
		if seen[p.Name] {
			refuse(subject, "is proposed twice; propose each preference once")
		}
		seen[p.Name] = true
		if what := known(p.Name); what != "" {
			refuse(subject, "is the name of a %s preference; give the proposal a name of its own", what)
		}
		switch n := utf8.RuneCountInString(p.Sentence); {
		case n == 0:
			refuse(subject, "has no sentence; write the preference as one plain sentence")
		case n > MaxPreferenceSentence:
			refuse(subject, "has a sentence of %d characters; it may be at most %d", n, MaxPreferenceSentence)
		}
		switch n := utf8.RuneCountInString(p.Evidence); {
		case n == 0:
			refuse(subject, "has no evidence; say what the person accepted, rejected or re-prompted that shows it")
		case n > MaxPreferenceEvidence:
			refuse(subject, "has evidence of %d characters; it may be at most %d", n, MaxPreferenceEvidence)
		}
		for _, s := range prefs.Stated {
			if samePreference(s, p.Sentence) {
				refuse(subject, "is a preference the person stated already; propose only what they haven't said")
			}
		}
		for _, list := range [][]Preference{prefs.Learned, prefs.Waiting} {
			if slices.ContainsFunc(list, func(o Preference) bool { return samePreference(o.Sentence, p.Sentence) }) {
				refuse(subject, "says what a learned or waiting preference says; propose only something new")
			}
		}
		for _, r := range prefs.Refused {
			if p.Evidence != "" && samePreference(r.Evidence, p.Evidence) {
				refuse(subject, "rests on the evidence the person refused %s on; propose again only on new evidence",
					r.Name)
			}
		}
	}
}

// checkPreferenceAnswers checks a plan's answers to waiting proposals.
func checkPreferenceAnswers(plan Plan, current CurrentModel, refuse func(string, string, ...any)) {
	prefs := current.Preferences
	answers := map[string]bool{}
	for _, a := range plan.PreferenceAnswers {
		subject := PlanPreferencesFile + " " + a.Name
		if answers[a.Name] {
			refuse(subject, "is answered twice; answer each proposal once")
		}
		answers[a.Name] = true
		if !current.NewPrompt {
			refuse(subject, "is answered in a round with no new prompt; only the person says yes or no, in a "+
				"prompt, so leave the answer out")
		}
		if !slices.ContainsFunc(prefs.Waiting, func(p Preference) bool { return p.Name == a.Name }) {
			refuse(subject, "is not a proposal waiting for the person (%s lists them); answer only those",
				WorkspacePreferencesFile)
		}
		if a.Why == "" {
			refuse(subject, "has no why; quote the prompt that answers it")
		}
	}
}

// ApplyPreferences is what the Problem's preferences are once a round's
// plan is applied: its answers move waiting proposals to the learned or
// the refused ones, and its proposals wait, made in round at now.
func ApplyPreferences(prefs Preferences, plan Plan, round int, now time.Time) Preferences {
	out := prefs
	out.Learned, out.Refused = slices.Clone(prefs.Learned), slices.Clone(prefs.Refused)
	out.Waiting = nil
	for _, w := range prefs.Waiting {
		i := slices.IndexFunc(plan.PreferenceAnswers, func(a PreferenceAnswer) bool { return a.Name == w.Name })
		switch {
		case i < 0:
			out.Waiting = append(out.Waiting, w)
		case plan.PreferenceAnswers[i].Yes:
			out.Learned = append(out.Learned, w)
		default:
			out.Refused = append(out.Refused, w)
		}
	}
	for _, p := range plan.Proposals {
		p.Round, p.Since = round, now
		out.Waiting = append(out.Waiting, p)
	}
	if n := len(out.Refused) - MaxRefusedPreferences; n > 0 {
		out.Refused = out.Refused[n:]
	}
	return out
}

// PreferenceNeedsYou is the status.needsYou item of a proposal waiting for
// the person's answer, whatever the autopilot: only the person says yes.
func PreferenceNeedsYou(p Preference) NeedsYou {
	return NeedsYou{Kind: AttentionPreference, Name: p.Name,
		Question:  fmt.Sprintf("The planner proposes to follow %q from now on.", p.Sentence),
		Recommend: "Say yes or no in a prompt; a yes adds it to status.learnedPreferences.",
		Why:       p.Evidence, Since: p.Since}
}

// workspacePreferences is model/preferences.yaml.
type workspacePreferences struct {
	Layout     string       `yaml:"layout"`
	LayoutFrom string       `yaml:"layoutFrom"`
	Stated     []string     `yaml:"stated,omitempty"`
	StatedFrom string       `yaml:"statedFrom,omitempty"`
	Learned    []Preference `yaml:"learned,omitempty"`
	Waiting    []Preference `yaml:"waiting,omitempty"`
	Refused    []Preference `yaml:"refused,omitempty"`
}

func workspacePrefs(p Preferences) workspacePreferences {
	layout := Layout(p.Layout, "")
	from := p.LayoutFrom
	if from == "" {
		from = "default"
	}
	return workspacePreferences{Layout: layout, LayoutFrom: from, Stated: p.Stated, StatedFrom: p.StatedFrom,
		Learned: p.Learned, Waiting: p.Waiting, Refused: p.Refused}
}

// renderPreferences is problem.md's section on preferences and the layout.
func renderPreferences(p Preferences) string {
	var b strings.Builder
	b.WriteString("\n## Preferences\n\n")
	switch Layout(p.Layout, "") {
	case LayoutMultirepo:
		b.WriteString("The layout is **multirepo**: each new Unit gets a repository of its own, named after it, " +
			"with its code at the root. Leave a new Unit's `place` out, and the operator gives it that.")
	default:
		b.WriteString("The layout is **monorepo**: the Problem's Units of one stack (GitProvider, Standard and " +
			"Deployment) share one repository, each in a folder named after it. Leave a new Unit's `place` out, " +
			"and the operator puts it beside the Units of its stack, or in a repository named after the Problem.")
	}
	fmt.Fprintf(&b, " A plan whose new Units' places break the layout fails; only the person changes it.\n\n"+
		"Follow the stated and learned preferences in `%s` as the person's own. Propose one you inferred from "+
		"what the person accepted, rejected or re-prompted in `%s`, with its evidence; it waits for the "+
		"person's yes. Answer a waiting one there only when a **new** prompt says yes or no to it.\n",
		WorkspacePreferencesFile, PlanPreferencesFile)
	return b.String()
}

// stack is what Units that share a repository have in common, as a plan
// reads it: the GitProvider, Standard and Deployment, a Bundle's resolved.
func stack(o PlanObject, bundles []Bundle) [3]string {
	standard, deployment := o.Standard, o.Deployment
	if o.Bundle != "" {
		if b, ok := findBundle(bundles, o.Bundle); ok {
			standard, deployment = b.Standard, b.Deployment
		}
	}
	return [3]string{o.GitProvider, standard, deployment}
}

// LayOut gives each Unit the plan creates without a place the place its
// Problem's layout says (docs/plans/done/ontology.md, Preferences): with
// multirepo, a repository of its own at the root, which is no place; with
// monorepo, a folder named after it in the repository of the plan's Units
// of its stack that sit in folders, else in a repository named after the
// Problem, else, when that holds another stack, one named
// <problem>-<unit>. The plan's own places are kept; CheckPlan says whether
// they fit the layout.
func LayOut(plan Plan, current CurrentModel) Plan {
	if Layout(current.Layout, "") != LayoutMonorepo {
		return plan
	}
	created, _ := PlanDiff(plan, current)
	isNew := map[string]bool{}
	for _, o := range created {
		isNew[o.Name] = true
	}
	out := plan
	out.Objects = slices.Clone(plan.Objects)
	placeOf := func(o PlanObject) *PlanPlace {
		if o.Place == nil && !isNew[o.Name] {
			if before, ok := findObject(current.Objects, o.Ref()); ok {
				return before.Place
			}
		}
		return o.Place
	}
	for i, o := range out.Objects {
		if o.Kind != KindUnit || !isNew[o.Name] || o.Place != nil {
			continue
		}
		own := stack(o, current.Bundles)
		repository := ""
		taken := false
		for _, s := range out.Objects {
			p := placeOf(s)
			if s.Name == o.Name || p == nil {
				continue
			}
			if p.Path != "" && stack(s, current.Bundles) == own {
				repository = p.Repository
				break
			}
			if p.Repository == current.Problem || p.Repository == "units-"+current.Problem {
				taken = true
			}
		}
		if repository == "" {
			repository = current.Problem
			if strings.HasPrefix(repository, ProblemRepository("")) {
				// A repository named problem-* is a Problem's own.
				repository = "units-" + repository
			}
			if taken || slices.Contains(current.OtherUnits, current.Problem) ||
				slices.ContainsFunc(out.Objects, func(s PlanObject) bool {
					return !isNew[s.Name] && s.Name == current.Problem && placeOf(s) == nil
				}) {
				repository = current.Problem + "-" + o.Name
			}
		}
		o.Place = &PlanPlace{Repository: repository, Path: o.Name}
		out.Objects[i] = o
	}
	return out
}

// checkLayout refuses the places a plan gives its new Units that break the
// Problem's layout. A new Unit without a place is LayOut's to place.
func checkLayout(plan Plan, current CurrentModel, refuse func(string, string, ...any)) {
	created, _ := PlanDiff(plan, current)
	layout := Layout(current.Layout, "")
	laid := LayOut(plan, current)
	for _, o := range created {
		if o.Kind != KindUnit || o.Place == nil {
			continue
		}
		subject := o.Ref().String()
		switch layout {
		case LayoutMultirepo:
			if o.Place.Path != "" || o.Place.Repository != o.Name {
				refuse(subject, "place puts it in %s; the Problem's layout is multirepo, so a new Unit gets a "+
					"repository of its own, named after it, at the root: leave place out", describePlace(*o.Place))
			}
		default:
			if o.Place.Path == "" {
				refuse(subject, "place puts it at the root of repository %s; the Problem's layout is monorepo, so "+
					"a new Unit lives in a folder: leave place out, or give it a path", o.Place.Repository)
				continue
			}
			for _, s := range laid.Objects {
				if s.Name == o.Name || s.Kind != KindUnit {
					continue
				}
				p := s.Place
				if p == nil {
					if before, ok := findObject(current.Objects, s.Ref()); ok {
						p = before.Place
					}
				}
				if p != nil && p.Path != "" && p.Repository != o.Place.Repository &&
					stack(s, current.Bundles) == stack(o, current.Bundles) {
					refuse(subject, "place puts it in repository %s, but Unit %s of the same stack is in %s; the "+
						"Problem's layout is monorepo, so Units of one stack share a repository: leave place out",
						o.Place.Repository, s.Name, p.Repository)
					break
				}
			}
		}
	}
}

// describePlace says where a place is, for a refusal.
func describePlace(p PlanPlace) string {
	if p.Path == "" {
		return "the root of repository " + p.Repository
	}
	return "folder " + p.Path + " of repository " + p.Repository
}
