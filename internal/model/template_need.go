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
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// A round that lacks a Framework has one drafted (#814; docs/design.md, "A
// template that agents drafted"). The planner says which part lacks it; the
// operator checks that against the catalog, decides the steps and counts them.

// The files of a round that lacks a Framework.
const (
	// PlanNeedsTemplateFile is where the planner names it, beside
	// PlanNeedsInputFile, which stays what the round ends with when no draft
	// can be proven.
	PlanNeedsTemplateFile = "plan/needs-template.yaml"
	// PlanDraftDir is where a draft is in the plan of its step's branch.
	PlanDraftDir = "plan/draft"
)

// MaxDraftTries is how many drafts of one template a round takes at most.
// It is no setting, as MaxPasses isn't: what the third try gets wrong with two
// failed proofs in front of it, a fourth does too.
const MaxDraftTries = 3

// TemplateNeed is plan/needs-template.yaml: the Framework a round lacks, and all
// parts of its plan.
type TemplateNeed struct {
	Template TemplateWanted `yaml:"template"`
	Parts    []Part         `yaml:"parts"`
}

// TemplateWanted is the Framework to draft.
type TemplateWanted struct {
	// Name is the Framework's, which the part named in For has as its framework.
	Name string `yaml:"name"`
	For  string `yaml:"for"`
	// What says in a few sentences what it has to be good for.
	What string `yaml:"what"`
	// Over says of each installed Framework for the part's type why it won't do.
	Over map[string]string `yaml:"over,omitempty"`
}

// ParseTemplateNeed reads a needs-template.yaml strictly.
func ParseTemplateNeed(data string) (TemplateNeed, error) {
	var need TemplateNeed
	dec := yaml.NewDecoder(bytes.NewReader([]byte(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&need); err != nil {
		if errors.Is(err, io.EOF) {
			err = errors.New("is empty: name the Framework under template, and the plan's parts")
		}
		return TemplateNeed{}, err
	}
	return need, CheckPartNames(need.Parts)
}

// Part is the part the template is for.
func (n TemplateNeed) Part() (Part, bool) {
	i := slices.IndexFunc(n.Parts, func(p Part) bool { return p.Name == n.Template.For })
	if i < 0 {
		return Part{}, false
	}
	return n.Parts[i], true
}

// maxTemplateName keeps the name of the template's repository a DNS label.
const maxTemplateName = 63 - len(templateRepositoryPrefix)

const templateRepositoryPrefix = "template-"

// TemplateRepository is the repository the operator keeps a drafted template in.
func TemplateRepository(framework string) string { return templateRepositoryPrefix + framework }

// CheckTemplateNeed says why nothing is to be drafted for a need: the catalog
// has what the plan asks for, or the plan doesn't say why it won't do.
func CheckTemplateNeed(need TemplateNeed, have Installed) []string {
	var out []string
	add := func(format string, args ...any) {
		out = append(out, PlanNeedsTemplateFile+": "+fmt.Sprintf(format, args...))
	}
	t := need.Template
	if reason := CheckDNSLabel(t.Name); reason != "" {
		add("template.name: %s", reason)
	} else if len(t.Name) > maxTemplateName {
		add("template.name: at most %d characters", maxTemplateName)
	}
	if strings.TrimSpace(t.What) == "" {
		add("template.what is empty: say what the Framework has to be good for")
	}
	if len(t.What) > maxTemplateWhat {
		add("template.what has %d characters; at most %d fit", len(t.What), maxTemplateWhat)
	}
	if _, ok := have.entry(SideFramework, t.Name); ok {
		add("Framework %s is installed: plan with it", t.Name)
	}
	part, ok := need.Part()
	if !ok {
		add("template.for names %q, which is no part of the plan", t.For)
		return out
	}
	if part.Framework != t.Name {
		add("part %s has framework %q, and the template is %q", part.Name, part.Framework, t.Name)
	}
	fitting := have.fitting(SideFramework, func(e CatalogEntry) bool { return e.Supports(part.Type) })
	for _, name := range fitting {
		if strings.TrimSpace(t.Over[name]) == "" {
			add("Framework %s is installed for a %s: plan with it, or say under template.over why it won't do", name, part.Type)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(t.Over)) {
		if !slices.Contains(fitting, name) {
			add("template.over names %s, which is no installed Framework for a %s", name, part.Type)
		}
	}
	return out
}

const maxTemplateWhat = 2000

// needsTemplateText is problem.md's section for a project that has templates
// drafted. It is not in the planner's guide, which says the same to everybody.
const needsTemplateText = `
## When a Framework is missing

The factory can have a missing one drafted, proven and shown to the person. So when nothing installed can
start a part of the plan (rule 3), write ` + "`plan/needs-template.yaml`" + ` beside ` + "`needs-input.md`" + `, and no other file but
` + "`choices.md` and `summary.md`" + `. Name one Framework, that of the part the rest builds on; the round goes on once
it is there. Only a kind of app that nothing installed fits needs one: a template you would only like better is none.

` + "```yaml" + `
template:
  name: godot-web          # the new Framework: what it is made with, not what this app is called
  for: game                # a part below
  what: A 2D game in Godot 4 that exports to the web, with one headless test.
  over: {react-vite: It has no game loop and no physics.}   # every installed Framework for that type, and why not
parts:                     # every app of the plan, as you would write it in model.yaml
  - {name: game, type: static-site, framework: godot-web}
  - {name: scores, type: service, framework: python-fastapi, standard: python-standard, connectors: [postgres]}
` + "```" + `
`

// A round's drafting takes two kinds of step in turn: an agent drafts, and
// then the draft's own commands run in a sandbox with no agent in it.
const (
	draftPrefix = "draft-"
	provePrefix = "prove-"
)

// DraftStep is the step in which an agent writes try n of a draft, from 1.
func DraftStep(n int) PassStep { return PassStep(draftPrefix + strconv.Itoa(n)) }

// ProveStep is the step that proves try n.
func ProveStep(n int) PassStep { return PassStep(provePrefix + strconv.Itoa(n)) }

// Drafts reports whether a step has an agent draft a template.
func (s PassStep) Drafts() bool { return draftTry(s, draftPrefix) > 0 }

// Proves reports whether a step proves a draft: no agent runs in it.
func (s PassStep) Proves() bool { return draftTry(s, provePrefix) > 0 }

// Try is which try of a draft a step is of, 0 for any other step.
func (s PassStep) Try() int { return max(draftTry(s, draftPrefix), draftTry(s, provePrefix)) }

func draftTry(s PassStep, kind string) int {
	n, ok := strings.CutPrefix(string(s), kind)
	if !ok || len(n) != 1 || n[0] < '1' || n[0] > '0'+MaxDraftTries {
		return 0
	}
	return int(n[0] - '0')
}

// DraftStepDone is a step of a round's drafting that is over.
type DraftStepDone struct {
	Step   PassStep
	Failed bool
}

// NextDraftStep is what a round does after the steps it took: the next one, or
// "" when it is over, proven or not. A draft is followed by its proof, a failure
// of either by the next try.
func NextDraftStep(done []DraftStepDone) (next PassStep, proven bool) {
	if len(done) == 0 {
		return DraftStep(1), false
	}
	last := done[len(done)-1]
	n := last.Step.Try()
	switch {
	case !last.Failed && last.Step.Drafts():
		return ProveStep(n), false
	case !last.Failed && last.Step.Proves():
		return "", true
	case n == 0 || n >= MaxDraftTries:
		return "", false
	}
	return DraftStep(n + 1), false
}

// planNeeds reads what a plan can't go on without: its question, "" for none,
// and with that the template it lacks, nil when it names none.
func planNeeds(files map[string]string) (input string, template *TemplateNeed, err error) {
	s, ok := files[PlanNeedsInputFile]
	input = strings.TrimSpace(s)
	if ok && input == "" {
		return "", nil, fmt.Errorf("%s is empty: write one sentence saying what you need and why, "+
			"or leave the file out", PlanNeedsInputFile)
	}
	if s, ok = files[PlanNeedsTemplateFile]; !ok {
		return input, nil, nil
	}
	need, err := ParseTemplateNeed(s)
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", PlanNeedsTemplateFile, err)
	}
	if input == "" {
		return "", nil, fmt.Errorf("%s goes with %s, which says what the person hears when no template can be made",
			PlanNeedsTemplateFile, PlanNeedsInputFile)
	}
	return input, &need, nil
}

// AttentionTemplate is the kind of a drafted template that waits for a person.
const AttentionTemplate = "Template"

// WaitingTemplate is a proven draft as a person is asked about it.
type WaitingTemplate struct {
	Namespace, Problem string
	Framework, Part    string
	// Guides are the files of it that agents follow.
	Guides []string
	// Checks counts what only a person can check.
	Checks int
	// Repository is the address of the repository with it, on Branch at Commit.
	Repository, Branch, Commit string
	Digest                     string
	// Listed is the entry of the list of shared templates it is, such as
	// browser-game@v1.2.0, "" for one an agent drafted, and List that list.
	Listed, List string
	Since        time.Time
}

// PlanDraftReviewFile is what the operator writes beside a proven draft: all
// that a person has to read before a yes.
const PlanDraftReviewFile = "plan/template-review.txt"

// TemplateNeedsYou asks a person about a proven draft.
func TemplateNeedsYou(t WaitingTemplate) NeedsYou {
	n := NeedsYou{Kind: AttentionTemplate, Name: t.Framework, Since: t.Since,
		Question: fmt.Sprintf("%s needs Framework %s, which nothing installed has. An agent drafted it and its proof holds: may it be installed?",
			t.Part, t.Framework)}
	if t.Listed != "" {
		n.Question = fmt.Sprintf("%s needs a Framework that isn't installed. The shared template %s has one, %s, and its proof holds here too: "+
			"may it be installed? It is from the list %s, and nobody of this project wrote it.", t.Part, t.Listed, t.Framework, Clip(t.List, 300))
	}
	n.Recommend = fmt.Sprintf("Read %s on branch %s of %s (commit %.12s), then say yes, or No for no: "+
		`kubectl -n %s patch problem %s --type merge -p '{"spec":{"templateAnswer":{"digest":"%s","answer":"Yes"}}}'`,
		PlanDraftReviewFile, t.Branch, t.Repository, t.Commit, t.Namespace, t.Problem, t.Digest)
	n.Why = "Other agents will follow what it brings"
	if len(t.Guides) > 0 {
		n.Why += " (" + strings.Join(ClipList(t.Guides, 5, 100), ", ") + ")"
	}
	n.Why += fmt.Sprintf(", and its proof can't show %d things that wait for you. The round goes on after your yes.", t.Checks)
	return n
}

// ReportParts is CheckParts, with every text short enough for a status.
func ReportParts(parts []Part, have Installed) []PartReport {
	out := CheckParts(parts[:min(len(parts), maxReportedParts)], have)
	for i := range out {
		out[i].Needs = out[i].Needs[:min(len(out[i].Needs), maxReportedNeeds)]
		for j, n := range out[i].Needs {
			out[i].Needs[j].What, out[i].Needs[j].Make = Clip(n.What, 300), Clip(n.Make, 300)
		}
	}
	return out
}

const (
	maxReportedParts = 40
	maxReportedNeeds = 20
)
