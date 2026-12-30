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
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/JairJosafath/thopus/internal/ontology"
)

// KindProject is the Project's kind, the namespace's home.
const KindProject = "Project"

// KindProblem is the Problem kind's name.
const KindProblem = "Problem"

// PlanAPIVersion is the apiVersion the planner writes on every object in a
// plan: the storage version (docs/plans/done/api-versions.md, decision 5).
const PlanAPIVersion = "factory.thopus.io/v1beta1"

// planAPIVersions are the apiVersions a plan may carry: every served version,
// since a plan a person wrote by hand, or one written before an upgrade, may
// still say an older one. Every kind serves v1beta1 alone (#1963); a version
// served beside it joins the list while it shares v1beta1's plan fields, as
// the operator reads a plan's fields the same at either and applies them as
// objects at the storage version.
var planAPIVersions = []string{PlanAPIVersion}

// Limits on one round's plan (B7).
const (
	MaxPlanObjects = 20
	MaxPlanIssues  = 10
)

// The files of a plan, on the planner's plan/<round> branch (B5).
const (
	PlanModelFile      = "plan/model.yaml"
	PlanChoicesFile    = "plan/choices.md"
	PlanNeedsInputFile = "plan/needs-input.md"
	PlanSummaryFile    = "plan/summary.md"
	PlanReleasesFile   = "plan/releases.yaml"
	PlanParallelFile   = "plan/parallel.yaml"
	PlanDomainsFile    = "plan/domains.yaml"
	planIssuesDir      = "plan/issues/"
)

// PlanDir is the folder of the problem repository the planner writes; the
// operator writes the rest of it (B4).
const PlanDir = "plan"

// The files the operator keeps on the problem repository's main for the planner (B4).
const (
	ProblemFile  = "problem.md"
	PlannerGuide = "PLANNER.md"
)

// PlanBranch is the branch a round's plan is pushed to (B5).
func PlanBranch(round int) string { return "plan/" + strconv.Itoa(round) }

// PassBranch is the branch a step of a round's passes pushes its plan to: the
// whole plan as the step leaves it, so the one before it stays as it was (#809).
func PassBranch(round int, step PassStep) string {
	if step == "" {
		return PlanBranch(round)
	}
	return PlanBranch(round) + "-" + string(step)
}

// planKinds are the kinds a plan may write (B6): Units only. The Problem is
// the object the plan is for, and the rest is the person's.
var planKinds = []string{KindUnit}

// PlanObject is one Unit, from a plan or from the namespace.
type PlanObject struct {
	// APIVersion is set for a plan's objects; the namespace's leave it empty.
	APIVersion string
	Kind       string
	Name       string

	DisplayName string
	Description string

	// Problem is the Problem the Unit is part of. A plan may leave it out:
	// its Units are the Problem's.
	Problem string
	// Type, GitProvider, Bundle, Framework, Standard, Compute and Deployment
	// are a Unit's. A plan's Unit names a Bundle or its sides, never
	// both; the namespace's carries both the Bundle and what it expanded to.
	Type        string
	GitProvider string
	Bundle      string
	Framework   string
	Standard    string
	Compute     string
	Deployment  string
	// Checks is a Unit's spec.checks: from a plan, empty when model.yaml
	// leaves it out, which leaves the Unit's setting alone.
	Checks string
	// Operations is a Unit's spec.operations: nil when model.yaml leaves
	// it out, which leaves the defaults to the factory.
	Operations *OperationsChoices
	// Connectors are the Unit's spec.connectorRefs: the Connectors it is
	// scaffolded with. A round may add one; one added after the scaffold is
	// not applied.
	Connectors []string
	// Uses are the Unit's spec.uses: the other Units it works with. A round
	// may add one, never take one away or change whether it bundles.
	Uses []PlanUse
	// Place is a Unit's spec.place: the repository and the folder of it
	// its code lives in (#270), nil for a repository of its own named after
	// it. It is set when the Unit is made and never changed by a round.
	Place *PlanPlace
}

// PlanPlace is a Unit's spec.place.
type PlanPlace struct {
	Repository string `yaml:"repository"`
	Path       string `yaml:"path"`
}

// PlanUse is one entry of a Unit's spec.uses.
type PlanUse struct {
	Unit    string `yaml:"unit"`
	Bundles bool   `yaml:"bundles,omitempty"`
}

// UsesUnit reports whether the Unit uses the Unit called name.
func (o PlanObject) UsesUnit(name string) bool {
	return slices.ContainsFunc(o.Uses, func(u PlanUse) bool { return u.Unit == name })
}

// Ref returns the object's kind and name.
func (o PlanObject) Ref() Ref { return Ref{o.Kind, o.Name} }

// PlanIssue is one issue a plan files, from plan/issues/<nn>-<unit>.md.
type PlanIssue struct {
	File   string
	N      int
	Unit   string
	Title  string
	Labels []string
	Body   string
	// After are the round numbers (N) of the plan's issues whose work this one
	// needs merged first, from any Unit of the round.
	After []int
	// Uses are the Units whose released Go module this one builds on:
	// it is readied once each has published one (docs/plans/done/app-modules.md).
	Uses []string
	// About are the context files, links and Units it is cut from, and Check the
	// one check that proves it is done (issue_cut.go, #813).
	About []string
	Check string
	// ReleaseNow says the front matter's release: now marks it bigger: once
	// merged, its release goes out at once (docs/plans/done/release-cadence.md, C9).
	ReleaseNow bool
}

// Plan is what a planner pushed for one round.
type Plan struct {
	// Objects is the whole story model the round leaves: what the namespace
	// holds, changed or not, and what the round adds.
	Objects []PlanObject
	// Issues are ordered by N.
	Issues []PlanIssue
	// Choices are choices.md's lines, list markers dropped.
	Choices []string
	// NeedsInput is needs-input.md's sentence; a plan that has one is not applied.
	NeedsInput string
	// NeedsTemplate is needs-template.yaml's: the Framework the round lacks, nil
	// when the plan names none. Only a plan with NeedsInput has one.
	NeedsTemplate *TemplateNeed
	// Answers are the plan's answers to reviewers' suggestions.
	Answers []SuggestionAnswer
	// FailedAnswers are the plan's answers to failed issues.
	FailedAnswers []FailedAnswer
	// Requests are the plan's answers to the requests its round took.
	Requests []RequestAnswer
	// Summary is summary.md's text: what the round does for the person's app,
	// in a sentence or two.
	Summary string
	// Releases are the Units releases.yaml says ship releases, sorted,
	// each once (plans/done/problem-releases.md, R1).
	Releases []string
	// Parallel is parallel.yaml's say on how many issues the Problem's Crews
	// build at once, relayed from a new prompt; nil when the file is absent
	// (plans/done/brief-parallel.md, decision 4).
	Parallel *PlanParallel
	// Domains are domains.yaml's: the installed Domains the Problem is
	// about, which a round may set only while the Problem has none (#1760).
	Domains []string
	// Context are the context files the round adds or rewrites, from
	// plan/context/ (opencontext.go).
	Context []ContextFile
	// ContextChanges are changes.yaml's: what the round takes out of the
	// context, renames or edits in place (context_change.go).
	ContextChanges []ontology.Proposal
	// Reshapes are reshape.yaml's: the splits, merges and moves the round
	// proposes (reshape.go).
	Reshapes []Reshape
	// Proposals are the preferences the round proposes, and
	// PreferenceAnswers its answers to waiting ones, from
	// plan/preferences.yaml (preferences.go).
	Proposals         []Preference
	PreferenceAnswers []PreferenceAnswer
}

// PlanParallel is plan/parallel.yaml: the number a new prompt asked for, and
// the planner's quote of it.
type PlanParallel struct {
	N   int32
	Why string
}

// maxRoundSummary is the most of a round's summary a Problem's history keeps.
const maxRoundSummary = 1000

// RoundSummary is what a Problem's history says the plan's round did, for the
// person: the planner's summary.md, or else what the plan holds. It ends on a
// whole sentence and fits the history.
func RoundSummary(plan Plan) string { return roundSummary(plan, maxRoundSummary) }

// roundSummary is RoundSummary in at most n bytes of the planner's summary.
func roundSummary(plan Plan, n int) string {
	if plan.NeedsInput != "" {
		return "Asked for input before planning."
	}
	if plan.Summary != "" {
		return ClipSentences(strings.Join(strings.Fields(plan.Summary), " "), n)
	}
	units := 0
	for _, o := range plan.Objects {
		if o.Kind == KindUnit {
			units++
		}
	}
	return fmt.Sprintf("The model has %s; the round files %s.", count(units, "Unit"),
		count(len(plan.Issues), "issue"))
}

// count says n things, such as "one issue" or "3 issues".
func count(n int, thing string) string {
	switch n {
	case 0:
		return "no " + thing + "s"
	case 1:
		return "one " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

var issueFile = regexp.MustCompile(`^plan/issues/(\d+)-([a-z0-9]([-a-z0-9]*[a-z0-9])?)\.md$`)

// ParsePlan reads a plan from the files of its branch, by path. Files outside
// the plan are ignored. Malformed input gives an error naming the file.
func ParsePlan(files map[string]string) (Plan, error) { return parsePlan(files, true) }

// parsePlan is ParsePlan; a plan without needModel may leave plan/model.yaml out.
func parsePlan(files map[string]string, needModel bool) (Plan, error) {
	var plan Plan
	var err error
	if plan.NeedsInput, plan.NeedsTemplate, err = planNeeds(files); err != nil {
		return Plan{}, err
	}
	if s, ok := files[PlanModelFile]; ok {
		objects, err := parsePlanModel(s)
		if err != nil {
			return Plan{}, fmt.Errorf("%s: %w", PlanModelFile, err)
		}
		plan.Objects = objects
	} else if plan.NeedsInput == "" && needModel {
		return Plan{}, fmt.Errorf("%s is missing: a plan writes the whole story model there", PlanModelFile)
	}
	plan.Summary = strings.TrimSpace(files[PlanSummaryFile])
	releases, err := parsePlanReleases(files[PlanReleasesFile])
	if err != nil {
		return Plan{}, fmt.Errorf("%s: %w", PlanReleasesFile, err)
	}
	plan.Releases = releases
	domains, err := parsePlanDomains(files[PlanDomainsFile])
	if err != nil {
		return Plan{}, fmt.Errorf("%s: %w", PlanDomainsFile, err)
	}
	plan.Domains = domains
	if err := parsePlanContextAndPreferences(files, &plan); err != nil {
		return Plan{}, err
	}
	if plan.Reshapes, err = parseReshapes(files[PlanReshapeFile]); err != nil {
		return Plan{}, fmt.Errorf("%s: %w", PlanReshapeFile, err)
	}
	if s, ok := files[PlanParallelFile]; ok {
		parallel, err := parsePlanParallel(s)
		if err != nil {
			return Plan{}, fmt.Errorf("%s: %w", PlanParallelFile, err)
		}
		plan.Parallel = &parallel
	}
	for line := range strings.SplitSeq(files[PlanChoicesFile], "\n") {
		line = strings.TrimSpace(line)
		for _, marker := range []string{"-", "*", "[ ]", "[x]"} {
			line = strings.TrimSpace(strings.TrimPrefix(line, marker))
		}
		if line != "" && !strings.HasPrefix(line, "#") {
			plan.Choices = append(plan.Choices, line)
		}
	}
	if s, ok := files[PlanSuggestionsFile]; ok {
		answers, err := parseAnswers(s)
		if err != nil {
			return Plan{}, fmt.Errorf("%s: %w", PlanSuggestionsFile, err)
		}
		plan.Answers = answers
	}
	if s, ok := files[PlanFailedFile]; ok {
		answers, err := parseFailedAnswers(s)
		if err != nil {
			return Plan{}, fmt.Errorf("%s: %w", PlanFailedFile, err)
		}
		plan.FailedAnswers = answers
	}
	if s, ok := files[PlanRequestsFile]; ok {
		answers, err := parseRequestAnswers(s)
		if err != nil {
			return Plan{}, fmt.Errorf("%s: %w", PlanRequestsFile, err)
		}
		plan.Requests = answers
	}
	paths := make([]string, 0, len(files))
	for path := range files {
		if strings.HasPrefix(path, planIssuesDir) && !strings.HasPrefix(strings.TrimPrefix(path, planIssuesDir), ".") {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	for _, path := range paths {
		issue, err := parsePlanIssue(path, files[path])
		if err != nil {
			return Plan{}, fmt.Errorf("%s: %w", path, err)
		}
		plan.Issues = append(plan.Issues, issue)
	}
	slices.SortStableFunc(plan.Issues, func(a, b PlanIssue) int { return a.N - b.N })
	for i := 1; i < len(plan.Issues); i++ {
		if a, b := plan.Issues[i-1], plan.Issues[i]; a.N == b.N {
			return Plan{}, fmt.Errorf("%s: number %d is also %s's; give each issue its own number", b.File, b.N, a.File)
		}
	}
	return plan, nil
}

// parsePlanContextAndPreferences reads plan/context/, plan/changes.yaml and
// plan/preferences.yaml into plan.
func parsePlanContextAndPreferences(files map[string]string, plan *Plan) error {
	var err error
	if plan.Context, err = ParseContextDir(files, PlanContextDir); err != nil {
		return err
	}
	if plan.ContextChanges, err = ontology.ParseProposals(PlanChangesFile, files[PlanChangesFile]); err != nil {
		return err
	}
	if s, ok := files[PlanPreferencesFile]; ok {
		if plan.Proposals, plan.PreferenceAnswers, err = parsePlanPreferences(s); err != nil {
			return fmt.Errorf("%s: %w", PlanPreferencesFile, err)
		}
	}
	return nil
}

// parsePlanReleases reads releases.yaml, `containers: [name, ...]`, strictly.
// An absent or empty file releases nothing.
func parsePlanReleases(s string) ([]string, error) {
	var releases struct {
		Units []string `yaml:"units"`
	}
	dec := yaml.NewDecoder(strings.NewReader(s))
	dec.KnownFields(true)
	if err := dec.Decode(&releases); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%w; the file holds only units: [name, ...]", err)
	}
	names := slices.Clone(releases.Units)
	slices.Sort(names)
	return slices.Compact(names), nil
}

// parsePlanParallel reads parallel.yaml, `parallel: N` and `why:`, strictly.
// Whether N is one the Problem takes is CheckPlan's to say.
func parsePlanParallel(s string) (PlanParallel, error) {
	const shape = "the file holds only parallel: N and why: quoting the prompt that asks"
	var parallel struct {
		Parallel *int32 `yaml:"parallel"`
		Why      string `yaml:"why"`
	}
	dec := yaml.NewDecoder(strings.NewReader(s))
	dec.KnownFields(true)
	if err := dec.Decode(&parallel); err != nil && !errors.Is(err, io.EOF) {
		return PlanParallel{}, fmt.Errorf("%w; %s", err, shape)
	}
	if err := checkCutText(s); err != nil {
		return PlanParallel{}, err
	}
	if parallel.Parallel == nil {
		return PlanParallel{}, fmt.Errorf("parallel: is missing; %s, or leave the file out", shape)
	}
	why := strings.Join(strings.Fields(parallel.Why), " ")
	if why == "" {
		return PlanParallel{}, fmt.Errorf("why: is empty; %s", shape)
	}
	return PlanParallel{N: *parallel.Parallel, Why: why}, nil
}

// parsePlanDomains reads domains.yaml, `domains: [name, ...]`, strictly. An
// absent or empty file sets no Domains.
func parsePlanDomains(s string) ([]string, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	var file struct {
		Domains []string `yaml:"domains"`
	}
	dec := yaml.NewDecoder(strings.NewReader(s))
	dec.KnownFields(true)
	if err := dec.Decode(&file); err != nil {
		return nil, fmt.Errorf("write `domains: [name, ...]`: %w", err)
	}
	return file.Domains, nil
}

type planManifest struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Metadata   struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Spec yaml.Node `yaml:"spec"`
}

type planText struct {
	DisplayName string `yaml:"displayName"`
	Description string `yaml:"description"`
}

type planLocalRef struct {
	Name string `yaml:"name"`
}

type planUnitSpec struct {
	planText       `yaml:",inline"`
	ProblemRef     *planLocalRef   `yaml:"problemRef"`
	Type           string          `yaml:"type"`
	GitProviderRef planLocalRef    `yaml:"gitProviderRef"`
	BundleRef      *planLocalRef   `yaml:"bundleRef"`
	FrameworkRef   planLocalRef    `yaml:"frameworkRef"`
	StandardRef    *planLocalRef   `yaml:"standardRef"`
	ComputeRef     *planLocalRef   `yaml:"computeRef"`
	DeploymentRef  *planLocalRef   `yaml:"deploymentRef"`
	Checks         string          `yaml:"checks"`
	Operations     *planOperations `yaml:"operations"`
	ConnectorRefs  []string        `yaml:"connectorRefs"`
	Uses           []PlanUse       `yaml:"uses"`
	Place          *PlanPlace      `yaml:"place"`
}

type planOperations struct {
	Backups *struct {
		RetentionDays *int32 `yaml:"retentionDays"`
		CopyToRegion  string `yaml:"copyToRegion"`
	} `yaml:"backups"`
	Recovery *struct {
		RPO string `yaml:"rpo"`
		RTO string `yaml:"rto"`
	} `yaml:"recovery"`
	Alerts *struct {
		Email string `yaml:"email"`
	} `yaml:"alerts"`
}

// choices is the block as model reads it.
func (p *planOperations) choices() *OperationsChoices {
	if p == nil {
		return nil
	}
	var c OperationsChoices
	if b := p.Backups; b != nil {
		c.RetentionDays, c.CopyToRegion = b.RetentionDays, b.CopyToRegion
	}
	if r := p.Recovery; r != nil {
		c.RPO, c.RTO = r.RPO, r.RTO
	}
	if a := p.Alerts; a != nil {
		c.Email = a.Email
	}
	return &c
}

// errPlanTier refuses a tier on a plan's Unit: where the app runs, and so
// its tier, is a deploy target's (plans/aws-production.md, decision 1).
var errPlanTier = errors.New("a Unit has no tier: production or development is the deploy target's to " +
	"say, never the plan's; leave tier out, and write in operations only what the idea states")

// hasTier reports whether a Unit's spec node writes a tier, in spec or
// in spec.operations.
func hasTier(spec *yaml.Node) bool {
	value := func(n *yaml.Node, key string) *yaml.Node {
		if n == nil || n.Kind != yaml.MappingNode {
			return nil
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == key {
				return n.Content[i+1]
			}
		}
		return nil
	}
	return value(spec, "tier") != nil || value(value(spec, "operations"), "tier") != nil
}

func (r *planLocalRef) name() string {
	if r == nil {
		return ""
	}
	return r.Name
}

// parsePlanModel reads model.yaml's documents. A kind outside B6 keeps only its
// kind and name, for CheckPlan to refuse; the story kinds' specs are strict.
func parsePlanModel(s string) ([]PlanObject, error) {
	dec := yaml.NewDecoder(strings.NewReader(s))
	var objects []PlanObject
	for doc := 1; ; doc++ {
		var m planManifest
		err := dec.Decode(&m)
		if errors.Is(err, io.EOF) {
			return objects, nil
		}
		if err != nil {
			return nil, fmt.Errorf("document %d: %w", doc, err)
		}
		if m.Kind == "" && m.Metadata.Name == "" && m.Spec.Kind == 0 {
			continue
		}
		o := PlanObject{APIVersion: m.APIVersion, Kind: m.Kind, Name: m.Metadata.Name}
		if o.Kind == "" || o.Name == "" {
			return nil, fmt.Errorf("document %d needs a kind and a metadata.name", doc)
		}
		if err := decodePlanSpec(&m.Spec, &o); err != nil {
			return nil, fmt.Errorf("document %d (%s): spec: %w", doc, o.Ref(), err)
		}
		objects = append(objects, o)
	}
}

func decodePlanSpec(node *yaml.Node, o *PlanObject) error {
	strict := func(into any) error {
		if node.Kind == 0 {
			return nil
		}
		raw, err := yaml.Marshal(node)
		if err != nil {
			return err
		}
		dec := yaml.NewDecoder(bytes.NewReader(raw))
		dec.KnownFields(true)
		return dec.Decode(into)
	}
	if o.Kind != KindUnit {
		return nil
	}
	if hasTier(node) {
		return errPlanTier
	}
	var spec planUnitSpec
	if err := strict(&spec); err != nil {
		return err
	}
	o.DisplayName, o.Description = spec.DisplayName, spec.Description
	o.Problem, o.Type, o.GitProvider = spec.ProblemRef.name(), spec.Type, spec.GitProviderRef.Name
	o.Bundle, o.Framework, o.Standard = spec.BundleRef.name(), spec.FrameworkRef.Name, spec.StandardRef.name()
	o.Compute, o.Deployment = spec.ComputeRef.name(), spec.DeploymentRef.name()
	o.Checks, o.Operations = spec.Checks, spec.Operations.choices()
	o.Connectors, o.Uses, o.Place = spec.ConnectorRefs, spec.Uses, spec.Place
	return nil
}

// parsePlanIssue reads an issue file: front matter with a title and labels
// between --- lines, then the body.
func parsePlanIssue(path, s string) (PlanIssue, error) {
	m := issueFile.FindStringSubmatch(path)
	if m == nil {
		return PlanIssue{}, errors.New("an issue file is named plan/issues/<nn>-<unit>.md, such as 01-web.md")
	}
	// The number lands in a Problem's status as an int32: a larger one would wrap.
	n, err := strconv.ParseInt(m[1], 10, 32)
	if err != nil {
		return PlanIssue{}, fmt.Errorf("the issue number %s is past %d", m[1], math.MaxInt32)
	}
	issue := PlanIssue{File: path, N: int(n), Unit: m[2]}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	rest, ok := strings.CutPrefix(s, "---\n")
	if !ok {
		return PlanIssue{}, errors.New("an issue starts with front matter: a --- line, title: and labels:, another --- line")
	}
	front, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		front, ok = strings.CutSuffix(rest, "\n---")
		if !ok {
			return PlanIssue{}, errors.New("the front matter has no closing --- line")
		}
	}
	var meta struct {
		Title   string   `yaml:"title"`
		Labels  []string `yaml:"labels"`
		After   []string `yaml:"after"`
		Uses    []string `yaml:"uses"`
		About   []string `yaml:"about"`
		Check   string   `yaml:"check"`
		Release string   `yaml:"release"`
	}
	dec := yaml.NewDecoder(strings.NewReader(front))
	dec.KnownFields(true)
	if err := dec.Decode(&meta); err != nil && !errors.Is(err, io.EOF) {
		return PlanIssue{}, fmt.Errorf("front matter: %w", err)
	}
	issue.Title, issue.Labels, issue.Body = strings.TrimSpace(meta.Title), meta.Labels, strings.TrimSpace(body)
	// Read each number as written, base 10 like the file name: YAML would
	// read 010 as octal 8 and refuse 08.
	for _, a := range meta.After {
		n, err := strconv.Atoi(strings.TrimSpace(a))
		if err != nil || n < 0 {
			return PlanIssue{}, fmt.Errorf("after: has %q; list the nn of the issues it waits for, such as after: [2, 3]", a)
		}
		issue.After = append(issue.After, n)
	}
	for _, u := range meta.Uses {
		issue.Uses = append(issue.Uses, strings.TrimSpace(u))
	}
	for _, a := range meta.About {
		if a = strings.TrimSpace(a); !slices.Contains(issue.About, a) {
			issue.About = append(issue.About, a)
		}
	}
	issue.Check = strings.TrimSpace(meta.Check)
	switch strings.TrimSpace(meta.Release) {
	case "":
	case ReleaseNowValue:
		issue.ReleaseNow = true
	default:
		return PlanIssue{}, fmt.Errorf("release: has %q; the only value is %s, for work that ships at once",
			meta.Release, ReleaseNowValue)
	}
	if issue.Title == "" {
		return PlanIssue{}, errors.New("the front matter has no title")
	}
	return issue, nil
}

// CurrentModel is what a plan is checked against: the namespace now, the
// installed catalog and the Problem.
type CurrentModel struct {
	// Namespace is the Problem's.
	Namespace string
	// Problem is the Problem's name: every Unit of the plan is its.
	Problem string
	// Objects are the Problem's Units.
	Objects []PlanObject
	// OtherUnits are the names of the namespace's Units of other Problems,
	// which a new Unit may not take.
	OtherUnits []string
	// Domains are the Problem's Domains, from its spec or an earlier round;
	// a round sets them only while there are none.
	Domains []string
	// Catalog is every installed catalog entry.
	Catalog []CatalogEntry
	// Bundles are the namespace's Bundles.
	Bundles []Bundle
	// GitProvider is the Problem's; every new Unit names it.
	GitProvider string
	// PersonPaths are the paths its Git host takes from no agent
	// (CI.PersonPaths): only a by-hand issue asks for a change to them.
	PersonPaths []string
	// Said is what the person wrote: the idea and every prompt still kept. A
	// choice may quote it; what somebody else asked for isn't in it.
	Said []string
	// AWSAccount says a DeployTarget of the project ships to an AWS account, so
	// that the person said yes to one.
	AWSAccount bool
	// ClusterPeople is how many people at the same moment the cluster is good
	// for (--cluster-people); 0 means DefaultClusterPeople.
	ClusterPeople int
	// Released are the existing Units whose Crew has made a release.
	Released []string
	// NewPrompt says the round takes a new prompt, or the idea no round
	// planned yet: only then may the plan say how much is built at once.
	NewPrompt bool
	// SpecParallel is the Problem's spec.parallel, 0 when unset; set, it wins
	// over a prompt, so a plan may not write parallel.yaml.
	SpecParallel int32
	// ProblemUnits are the existing Units the Problem made: a plan
	// sets the checks of only these.
	ProblemUnits []string
	// Context is the Problem's open context on main, context/: a round's
	// files are checked over it.
	Context []ContextFile
	// InPasses says the round's first plan was accepted: what a pass adds to it
	// asks for no choice about software, as nobody would look any more (#925).
	InPasses bool
	// Confirmed are the facts of this round that an expert found and another
	// agent confirmed, as AnswerLookup writes them: the only files a plan may
	// newly have as checked. The operator takes them from the lookup's result,
	// never from the plan.
	Confirmed []ContextFile
	// Unplanned are the ids of what was seen and is in no plan (#819), which a
	// plan's rule or question may close.
	Unplanned []string
	// Autopilot is the Problem's mode, which gates a reshape.
	Autopilot string
	// Round is the number of the round the plan is for.
	Round int
	// Reshapes are the reshapes earlier rounds proposed or carry out, from
	// the Problem's status.
	Reshapes []ReshapeRecord
	// Layout is the layout the Problem's new Units follow: monorepo,
	// multirepo, or "" for the default, monorepo (preferences.go).
	Layout string
	// Preferences are the Problem's learned, waiting and refused
	// preferences and the stated ones, which a plan's proposals and answers
	// are checked against.
	Preferences Preferences
}

// Refusal is one reason a plan can't be applied, for the planner's next round.
type Refusal struct {
	// Subject is the object (Kind/name) or the file the reason is about.
	Subject string
	Reason  string
}

func (r Refusal) String() string { return r.Subject + ": " + r.Reason }

// PlanDiff splits a plan's objects into the ones it creates and the ones that
// exist and it changes; unchanged ones are in neither.
func PlanDiff(plan Plan, current CurrentModel) (created, changed []PlanObject) {
	for _, o := range plan.Objects {
		before, ok := findObject(current.Objects, o.Ref())
		switch {
		case !ok:
			created = append(created, o)
		case !sameObject(before, o) || checksChange(before, o) || placeChange(before, o):
			changed = append(changed, o)
		}
	}
	return created, changed
}

// CheckPlan returns every reason the plan can't be applied, or nil when it can
// (B7). Check a plan only when it has no NeedsInput.
func CheckPlan(plan Plan, current CurrentModel) []Refusal {
	var out []Refusal
	refuse := func(subject, format string, args ...any) {
		out = append(out, Refusal{subject, fmt.Sprintf(format, args...)})
	}
	created, changed := PlanDiff(plan, current)
	if n := len(created) + len(changed); n > MaxPlanObjects {
		refuse(PlanModelFile, "creates or changes %d objects; a round does at most %d, so leave the rest for a later round",
			n, MaxPlanObjects)
	}
	if n := len(plan.Issues); n > MaxPlanIssues {
		refuse(planIssuesDir, "has %d issues; a round files at most %d, so keep the most important ones", n, MaxPlanIssues)
	}
	if len(plan.Choices) == 0 {
		refuse(PlanChoicesFile, "is empty: write one line per choice you made, in plain words")
	}

	seen := map[Ref]bool{}
	for _, o := range plan.Objects {
		subject := o.Ref().String()
		if seen[o.Ref()] {
			refuse(subject, "is in the plan twice; write each object once")
			continue
		}
		seen[o.Ref()] = true
		if !slices.Contains(planKinds, o.Kind) || !slices.Contains(planAPIVersions, o.APIVersion) {
			refuse(subject, "a plan writes only %s objects of %s; "+
				"anything else (a Project, GitProvider, Secret, Agent, Crew, catalog entry, Task or Problem) is the "+
				"person's to make",
				joinAnd(planKinds), PlanAPIVersion)
			continue
		}
		if reason := CheckDNSLabel(o.Name); reason != "" {
			refuse(subject, "%s", reason)
		}
		checkSpecLimits(o, refuse)
		if o.Problem != "" && o.Problem != current.Problem {
			refuse(subject, "problemRef names %q; the plan's Units are Problem %s's, so leave problemRef out "+
				"or name it", o.Problem, current.Problem)
		}
		checkUnitUses(plan, o, refuse)
	}
	away := mergingAway(plan, current)
	for _, o := range current.Objects {
		if !seen[o.Ref()] && !slices.Contains(away, o.Name) {
			refuse(o.Ref().String(), "is a Unit of the Problem but not in %s; a plan deletes nothing, so keep it "+
				"there unchanged", PlanModelFile)
		}
	}
	for _, o := range changed {
		before, _ := findObject(current.Objects, o.Ref())
		for _, field := range lockedFields(o) {
			was := lockedField(before, field[0])
			if was != field[1] {
				refuse(o.Ref().String(), "%s can't change (from %q to %q): a plan changes only a Unit's displayName, "+
					"description and checks, and adds to its connectorRefs and uses; to change it, file an "+
					"issue in its repository",
					field[0], was, field[1])
			}
		}
		checkGrown(current, GoingReshapes(plan, current), before, o, refuse)
	}
	for _, o := range created {
		checkCreated(plan, current, o, refuse)
	}
	for _, issue := range plan.Issues {
		checkPlanIssue(plan, current, issue, refuse)
		checkAfter(plan, issue, refuse)
		checkUses(plan, current, issue, refuse)
	}
	checkOrderCycle(plan, refuse)
	for _, name := range plan.Releases {
		if _, ok := findObject(plan.Objects, Ref{KindUnit, name}); !ok {
			refuse(PlanReleasesFile, "names %q, which is not a Unit of %s; release only the plan's Units",
				name, PlanModelFile)
		}
	}
	checkParallel(plan, current, refuse)
	checkChecks(plan, current, refuse)
	checkOperations(plan, current, refuse)
	checkDomains(plan, current, refuse)
	if after, ok := checkPlanContext(plan, current, refuse); ok {
		checkChoices(plan, current, after, refuse)
	}
	checkLayout(plan, current, refuse)
	checkPreferences(plan, current, refuse)
	checkReshapes(plan, current, refuse)
	return out
}

// checkGrown checks what a plan adds to an existing Unit: connectorRefs and
// uses only grow, a use keeps whether it bundles, and each Connector added
// is one the Unit could take.
func checkGrown(current CurrentModel, goes []Reshape, before, o PlanObject, refuse func(string, string, ...any)) {
	subject := o.Ref().String()
	if placeChange(before, o) && !slices.ContainsFunc(goes, func(r Reshape) bool {
		return r.Kind == ReshapeMove && r.Unit == o.Name && *r.To == UnitPlaceOf(o)
	}) {
		refuse(subject, "place can't change: a Unit keeps the repository and the folder it was made in, so "+
			"write it as it is or leave it out, or move it in %s", PlanReshapeFile)
	}
	for _, name := range before.Connectors {
		if !slices.Contains(o.Connectors, name) {
			refuse(subject, "connectorRefs drops %q; a plan takes nothing away, so keep it", name)
		}
	}
	for _, use := range before.Uses {
		i := slices.IndexFunc(o.Uses, func(u PlanUse) bool { return u.Unit == use.Unit })
		switch {
		case i < 0:
			refuse(subject, "uses drops %q; a plan takes nothing away, so keep it", use.Unit)
		case o.Uses[i].Bundles != use.Bundles:
			refuse(subject, "uses: whether it bundles %q can't change; file an issue in its repository", use.Unit)
		}
	}
	for _, name := range o.Connectors {
		if !slices.Contains(before.Connectors, name) {
			checkConnector(current, o, name, refuse)
		}
	}
}

// checkConnector checks a Connector a plan's Unit names: installed,
// supporting the Unit's type and wired to its Framework, as the operator
// checks it, so the round fails with the message the Unit would show.
func checkConnector(current CurrentModel, o PlanObject, name string, refuse func(string, string, ...any)) {
	subject := o.Ref().String()
	entry, reason := catalogEntry(current.Catalog, SideConnector, name, o.Type)
	if reason != "" {
		refuse(subject, "connectorRefs %s", reason)
		return
	}
	// #1958: the operator's NotWired check. An empty Framework is refused
	// on the Unit itself.
	framework := planFramework(o, current.Bundles)
	if framework == "" {
		return
	}
	if err := CheckWiring(framework, []CatalogEntry{entry}); err != nil {
		refuse(subject, "connectorRefs: Connector %v, the Unit's Framework", err)
	}
}

// checkUnitUses checks a plan's Unit's uses: each names another Unit of the
// plan, once.
func checkUnitUses(plan Plan, o PlanObject, refuse func(string, string, ...any)) {
	subject := o.Ref().String()
	seen := map[string]bool{}
	for _, use := range o.Uses {
		switch {
		case seen[use.Unit]:
			refuse(subject, "uses names %q twice; name each Unit once", use.Unit)
		case use.Unit == o.Name:
			refuse(subject, "uses names itself; a Unit uses other Units")
		default:
			if _, ok := findObject(plan.Objects, Ref{KindUnit, use.Unit}); !ok {
				refuse(subject, "uses names %q, which is not a Unit of %s", use.Unit, PlanModelFile)
			}
		}
		seen[use.Unit] = true
	}
}

// checkParallel checks parallel.yaml (plans/done/problem-parallel.md, decisions 4
// and 5): a number of 1 to 5, a new prompt that asks for it, and no
// spec.parallel that wins over it.
func checkParallel(plan Plan, current CurrentModel, refuse func(string, string, ...any)) {
	if plan.Parallel == nil {
		return
	}
	if n := plan.Parallel.N; n < 1 || n > 5 {
		refuse(PlanParallelFile, "says parallel: %d; a Crew builds 1 to 5 issues at once, so write the number "+
			"the prompt asks for within that, and say so in %s", n, PlanChoicesFile)
	}
	if !current.NewPrompt {
		refuse(PlanParallelFile, "is written in a round with no new prompt; how much the Crews build at once "+
			"is the person's say, so write it only when a new prompt asks, and leave the file out")
	}
	if current.SpecParallel > 0 {
		refuse(PlanParallelFile, "is written, but the Problem's spec.parallel sets it to %d, which wins over a "+
			"prompt; leave the file out and say in %s that the number is set on the Problem",
			current.SpecParallel, PlanChoicesFile)
	}
}

func checkCreated(_ Plan, current CurrentModel, o PlanObject, refuse func(string, string, ...any)) {
	if o.Kind != KindUnit {
		return
	}
	if slices.Contains(current.OtherUnits, o.Name) {
		refuse(o.Ref().String(), "is the name of a Unit of another Problem in the namespace; pick another name")
	}
	checkCreatedUnit(current, o, refuse)
	for _, name := range o.Connectors {
		checkConnector(current, o, name, refuse)
	}
}

// specLimit is one of the CRDs' limits on a story object's spec: at most max
// characters, or max items when items is set. The API server refuses an object
// over one, so the plan check does first, naming the field (#382).
type specLimit struct {
	field string
	max   int
	items bool
	value func(PlanObject) any
}

// The JSON names of the fields every kind's spec may have.
const (
	fieldDisplayName = "displayName"
	fieldDescription = "description"
)

// specLimits are the limits of kind's spec, as its CRD's markers in
// api/v1beta1 set them; a test holds the two together.
func specLimits(kind string) []specLimit {
	displayName := specLimit{fieldDisplayName, 100, false, func(o PlanObject) any { return o.DisplayName }}
	description := specLimit{fieldDescription, 1000, false, func(o PlanObject) any { return o.Description }}
	if kind != KindUnit {
		return nil
	}
	return []specLimit{displayName, description,
		{"connectorRefs", 10, true, func(o PlanObject) any { return o.Connectors }},
		{"uses", 20, true, func(o PlanObject) any { return useNames(o.Uses) }}}
}

// useNames are the Units of uses.
func useNames(uses []PlanUse) []string {
	out := make([]string, len(uses))
	for i, u := range uses {
		out[i] = u.Unit
	}
	return out
}

func checkSpecLimits(o PlanObject, refuse func(string, string, ...any)) {
	for _, limit := range specLimits(o.Kind) {
		switch v := limit.value(o).(type) {
		case string:
			if n := utf8.RuneCountInString(v); n > limit.max {
				refuse(o.Ref().String(), "spec.%s is %d characters; it may be at most %d, so shorten it",
					limit.field, n, limit.max)
			}
		case []string:
			if n := len(v); n > limit.max {
				refuse(o.Ref().String(), "spec.%s has %d items; it may have at most %d, so keep the most important ones",
					limit.field, n, limit.max)
			}
		}
	}
}

func checkCreatedUnit(current CurrentModel, o PlanObject, refuse func(string, string, ...any)) {
	subject := o.Ref().String()
	if strings.HasPrefix(o.Name, ProblemRepository("")) {
		refuse(subject, "a Unit may not be named problem-*: that name is a Problem's repository")
	}
	if !slices.Contains(unitTypes, o.Type) {
		refuse(subject, "type %q is not a Unit type; one of %s", o.Type, joinAnd(unitTypes))
		return
	}
	if o.GitProvider != current.GitProvider {
		refuse(subject, "gitProviderRef names %q; a Problem's Units use its GitProvider, %q", o.GitProvider, current.GitProvider)
	}
	if o.Bundle != "" {
		checkCreatedBundle(current, o, refuse)
		return
	}
	if o.Framework == "" {
		refuse(subject, "names no bundleRef and no frameworkRef; a Unit names a Bundle of %s or its sides", WorkspaceCatalogFile)
		return
	}
	for _, side := range []struct{ side, field, name string }{
		{SideFramework, "frameworkRef", o.Framework},
		{SideStandard, "standardRef", o.Standard},
		{SideCompute, "computeRef", o.Compute},
		{SideDeployment, "deploymentRef", o.Deployment},
	} {
		if side.name == "" && side.side != SideFramework {
			continue
		}
		entry, reason := catalogEntry(current.Catalog, side.side, side.name, o.Type)
		if reason != "" {
			refuse(subject, "%s %s", side.field, reason)
			continue
		}
		switch side.side {
		case SideFramework:
			if err := CheckDeploysItself(entry, o.Type, o.Compute, o.Deployment); err != nil {
				refuse(subject, "frameworkRef: %v", err)
			}
		case SideStandard:
			if err := CheckStandard(o.Framework, &entry); err != nil {
				refuse(subject, "standardRef: %v", err)
			}
		}
	}
}

// checkCreatedBundle checks a Unit that names a Bundle: no side beside
// it, a Bundle of the namespace whose entries are installed, and the entries
// checked as the operator checks them, so the round fails with the message
// the Unit would show.
func checkCreatedBundle(current CurrentModel, o PlanObject, refuse func(string, string, ...any)) {
	subject := o.Ref().String()
	if o.Framework != "" || o.Standard != "" || o.Compute != "" || o.Deployment != "" {
		refuse(subject, "bundleRef replaces frameworkRef, standardRef, computeRef and deploymentRef: name the "+
			"Bundle or the sides, never both")
		return
	}
	bundle, ok := findBundle(current.Bundles, o.Bundle)
	if !ok {
		names := []string{}
		for _, b := range current.Bundles {
			names = append(names, b.Name)
		}
		slices.Sort(names)
		refuse(subject, "bundleRef names %q, which is not a Bundle of the namespace; installed: %s",
			o.Bundle, cmp.Or(joinAnd(names), "none"))
		return
	}
	entries, missing := BundleEntries(bundle, current.Catalog)
	if missing != "" {
		refuse(subject, "bundleRef: bundle %s names %s, which is not installed; fix the Bundle or name another",
			bundle.Name, missing)
		return
	}
	if err := CheckBundle(bundle, o.Type, entries); err != nil {
		refuse(subject, "bundleRef: %v", err)
	}
}

func findBundle(bundles []Bundle, name string) (Bundle, bool) {
	for _, b := range bundles {
		if b.Name == name {
			return b, true
		}
	}
	return Bundle{}, false
}

// planFramework is the Framework a plan's Unit is on: its frameworkRef,
// or its Bundle's; empty when the Bundle isn't the namespace's.
func planFramework(o PlanObject, bundles []Bundle) string {
	if o.Bundle == "" {
		return o.Framework
	}
	b, _ := findBundle(bundles, o.Bundle)
	return b.Framework
}

var unitTypes = []string{TypeStaticSite, TypeService, TypeJob, TypeWorker, TypeMobileApp, TypeCLI, TypeExtension, TypeOperator, TypeFunction}

func checkPlanIssue(plan Plan, current CurrentModel, issue PlanIssue, refuse func(string, string, ...any)) {
	checkNeverPaths(issue, refuse)
	checkPersonPaths(issue, current.PersonPaths, refuse)
	_, ok := findObject(plan.Objects, Ref{KindUnit, issue.Unit})
	if !ok && slices.Contains(mergingAway(plan, current), issue.Unit) {
		_, ok = findObject(current.Objects, Ref{KindUnit, issue.Unit})
	}
	if !ok {
		refuse(issue.File, "is for Unit %q, which is not in the namespace or the plan", issue.Unit)
		return
	}
	if MissingAcceptanceCriteria(issue.Body) != "" {
		refuse(issue.File, "MissingAcceptanceCriteria: the body needs an \"## Acceptance criteria\" heading with "+
			"a checklist (\"- [ ] ...\") under it, one check a reviewer can verify per item")
	}
}

// checkNeverPaths refuses an issue whose title or acceptance criteria name a
// path under AgentNeverPaths: no change may make it, so its Task could only end
// Blocked. The rest of the body may name one ("as AGENTS.md says").
func checkNeverPaths(issue PlanIssue, refuse func(string, string, ...any)) {
	for _, field := range askedIn(issue) {
		if path := NeverPathNamed(field[1]); path != "" {
			refuse(issue.File, "names %s in its %s, a path no change may make: %s are the agents' rules and "+
				"the platform's settings. File no issue for it; say what wasn't planned in %s and why in %s. "+
				"Notes for the agents go in %s in the Unit's folder, which an issue may write", path, field[0], neverPathsCode(),
				PlanSummaryFile, PlanChoicesFile, ProjectNotesPath)
			return
		}
	}
}

// askedIn is what an issue asks for: its title, its acceptance criteria and
// the check that proves it, each after its name.
func askedIn(issue PlanIssue) [][2]string {
	criteria, _ := criteriaSection(issue.Body)
	return [][2]string{{"title", issue.Title}, {"acceptance criteria", criteria}, {"check", issue.Check}}
}

// checkPersonPaths refuses an agents' issue whose title or acceptance
// criteria name a path the Git host takes from no agent (#756): its Task
// could only end Blocked. A by-hand issue may name one: a person does it.
func checkPersonPaths(issue PlanIssue, person []string, refuse func(string, string, ...any)) {
	if IsByHand(issue.Labels) {
		return
	}
	for _, field := range askedIn(issue) {
		if path := PersonPathNamed(field[1], person); path != "" {
			refuse(issue.File, "names %s in its %s, a file the Git host lets no agent change: ask for it in an "+
				"issue of its own labelled %s, for the person, and plan this one to work without it",
				path, field[0], LabelByHand)
			return
		}
	}
}

// checkAfter refuses an after: that names no issue of the plan, the issue
// itself, a number two issues share, a by-hand issue, a number twice or more
// than MaxPlanIssues issues. A by-hand issue goes to a person, not a Crew's
// Task, so no merge closes it. It may itself wait on agents' work: the
// screenshot of a screen once the screen is built.
func checkAfter(plan Plan, issue PlanIssue, refuse func(string, string, ...any)) {
	if len(issue.After) == 0 {
		return
	}
	if len(issue.After) > MaxPlanIssues {
		refuse(issue.File, "after: names %d issues; it may name at most %d", len(issue.After), MaxPlanIssues)
		return
	}
	seen := map[int]bool{}
	for _, n := range issue.After {
		if seen[n] {
			refuse(issue.File, "after: names %d twice; name each issue once", n)
			continue
		}
		seen[n] = true
		if n == issue.N {
			refuse(issue.File, "after: names %d, the issue itself; an issue can't wait for itself", n)
			continue
		}
		blockers := issuesNumbered(plan.Issues, n)
		switch {
		case len(blockers) == 0:
			refuse(issue.File, "after: names %d, which is no issue of the plan; name the nn of a plan/issues/<nn>-<unit>.md", n)
		case len(blockers) > 1:
			refuse(issue.File, "after: names %d, which %d issues share; give each issue its own number", n, len(blockers))
		case IsByHand(blockers[0].Labels):
			refuse(issue.File, "after: names %d, a person's work (%s); nothing waits on it, "+
				"since no Task merges it", n, LabelByHand)
		}
	}
}

// checkUses refuses a uses: that names the issue's own Unit, a Unit twice, one not in the plan, one the issue's
// Unit's spec.uses doesn't name, or one with neither a release made nor
// one the round makes: released in releases.yaml, with an issue of the round
// to release, since a release with no work is never made (R7).
func checkUses(plan Plan, current CurrentModel, issue PlanIssue, refuse func(string, string, ...any)) {
	if len(issue.Uses) == 0 {
		return
	}
	seen := map[string]bool{}
	for _, name := range issue.Uses {
		if seen[name] {
			refuse(issue.File, "uses: names %q twice; name each Unit once", name)
			continue
		}
		seen[name] = true
		if name == issue.Unit {
			refuse(issue.File, "uses: names %q, the issue's own Unit; it builds on its own code without a release", name)
			continue
		}
		if _, ok := findObject(plan.Objects, Ref{KindUnit, name}); !ok {
			refuse(issue.File, "uses: names %q, which is not a Unit of %s", name, PlanModelFile)
			continue
		}
		if own, _ := findObject(plan.Objects, Ref{KindUnit, issue.Unit}); !own.UsesUnit(name) {
			refuse(issue.File, "uses: names %q, but Unit %s's spec.uses doesn't; add it there in %s",
				name, issue.Unit, PlanModelFile)
			continue
		}
		if slices.Contains(current.Released, name) {
			continue
		}
		switch {
		case !slices.Contains(plan.Releases, name):
			refuse(issue.File, "uses: names %q, which has made no release and gets none this round; "+
				"name it in %s so the round releases its module", name, PlanReleasesFile)
		case len(IssuesFor(plan.Issues, name)) == 0:
			refuse(issue.File, "uses: names %q, which has made no release, and the round files no issue for it; "+
				"a release with no work is never made, so file its work in this round", name)
		}
	}
}

// checkOrderCycle refuses a plan whose after: lines make a cycle, once per
// cycle, on the file of its lowest-numbered issue.
func checkOrderCycle(plan Plan, refuse func(string, string, ...any)) {
	const (
		unvisited = iota
		visiting
		done
	)
	state := map[int]int{}
	var stack []int
	var visit func(n int)
	visit = func(n int) {
		state[n] = visiting
		stack = append(stack, n)
		for _, m := range IssueBlockers(plan.Issues, n) {
			switch state[m] {
			case unvisited:
				visit(m)
			case visiting:
				cycle := append(slices.Clone(stack[slices.Index(stack, m):]), m)
				first := issuesNumbered(plan.Issues, slices.Min(cycle))[0]
				names := make([]string, len(cycle))
				for i, c := range cycle {
					names[i] = strconv.Itoa(c)
				}
				refuse(first.File, "after: makes a cycle (%s); an issue can't wait, through others, for itself",
					strings.Join(names, " after "))
			}
		}
		stack = stack[:len(stack)-1]
		state[n] = done
	}
	for _, issue := range plan.Issues {
		if state[issue.N] == unvisited {
			visit(issue.N)
		}
	}
}

// IssueBlockers is the after: of the one issue numbered n, keeping only numbers
// of exactly one other issue; checkAfter refuses the rest.
func IssueBlockers(issues []PlanIssue, n int) []int {
	own := issuesNumbered(issues, n)
	if len(own) != 1 {
		return nil
	}
	var out []int
	for _, m := range own[0].After {
		if m != n && len(issuesNumbered(issues, m)) == 1 && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

func issuesNumbered(issues []PlanIssue, n int) []PlanIssue {
	var out []PlanIssue
	for _, issue := range issues {
		if issue.N == n {
			out = append(out, issue)
		}
	}
	return out
}

// FilingOrder returns a checked plan's issues blockers-first: each issue after
// every issue its after: names, across Units, and otherwise by N. Issues
// left in a cycle, which CheckPlan refuses, come last by N.
func FilingOrder(issues []PlanIssue) []PlanIssue {
	sorted := slices.Clone(issues)
	slices.SortStableFunc(sorted, func(a, b PlanIssue) int { return a.N - b.N })
	filed := map[int]bool{}
	out := make([]PlanIssue, 0, len(sorted))
	for len(sorted) > 0 {
		i := slices.IndexFunc(sorted, func(issue PlanIssue) bool {
			for _, m := range IssueBlockers(issues, issue.N) {
				if !filed[m] {
					return false
				}
			}
			return true
		})
		if i < 0 {
			return append(out, sorted...)
		}
		filed[sorted[i].N] = true
		out = append(out, sorted[i])
		sorted = slices.Delete(sorted, i, i+1)
	}
	return out
}

// catalogEntry finds the entry of side named name, and says why it can't be
// used: missing, or not supporting unitType (when that is set).
func catalogEntry(catalog []CatalogEntry, side, name, unitType string) (CatalogEntry, string) {
	var installed, supporting []string
	var found *CatalogEntry
	for i, entry := range catalog {
		if entry.Side != side {
			continue
		}
		installed = append(installed, entry.Name)
		if unitType == "" || entry.Supports(unitType) {
			supporting = append(supporting, entry.Name)
		}
		if entry.Name == name {
			found = &catalog[i]
		}
	}
	list := func(names []string) string {
		if len(names) == 0 {
			return "none"
		}
		return joinAnd(names)
	}
	switch {
	case found == nil:
		return CatalogEntry{}, fmt.Sprintf("names %q, which is not an installed %s; installed: %s", name, side, list(installed))
	case unitType != "" && !found.Supports(unitType):
		return CatalogEntry{}, fmt.Sprintf("names %s, which does not support %s; %ss that do: %s",
			name, unitType, side, list(supporting))
	}
	return *found, ""
}

func findObject(objects []PlanObject, ref Ref) (PlanObject, bool) {
	for _, o := range objects {
		if o.Ref() == ref {
			return o, true
		}
	}
	return PlanObject{}, false
}

// lockedFields are an object's fields besides its story text, by API name.
// A Unit on a Bundle locks the Bundle, not the sides it expanded to:
// the namespace's carries both, a plan's only the Bundle (#1622).
func lockedFields(o PlanObject) [][2]string {
	if o.Kind != KindUnit {
		return nil
	}
	fields := make([][2]string, 0, 8)
	fields = append(fields, [2]string{"type", o.Type},
		[2]string{"gitProviderRef", o.GitProvider}, [2]string{"bundleRef", o.Bundle})
	if o.Bundle != "" {
		return fields
	}
	return append(fields, [2]string{"frameworkRef", o.Framework}, [2]string{"standardRef", o.Standard},
		[2]string{"computeRef", o.Compute}, [2]string{"deploymentRef", o.Deployment})
}

func lockedField(o PlanObject, name string) string {
	for _, field := range lockedFields(o) {
		if field[0] == name {
			return field[1]
		}
	}
	return ""
}

// placeChange reports whether a plan's Unit writes a place other than the
// one it has; a plan may leave its place out.
func placeChange(before, o PlanObject) bool {
	return o.Place != nil && UnitPlaceOf(o) != UnitPlaceOf(before)
}

func sameObject(a, b PlanObject) bool {
	return a.DisplayName == b.DisplayName && a.Description == b.Description &&
		slices.Equal(sortedDomains(a.Connectors), sortedDomains(b.Connectors)) && slices.Equal(a.Uses, b.Uses) &&
		slices.Equal(lockedFields(a), lockedFields(b))
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// CheckDNSLabel says why name isn't a DNS label, or returns "": the rule the
// CRDs hold a Project's, a Software System's and a Unit's name to, which
// hack/render applies to its -project, -system and -container (#273).
func CheckDNSLabel(name string) string {
	if len(name) > 63 || !dnsLabel.MatchString(name) {
		return fmt.Sprintf("name %q is not a DNS label: at most 63 lowercase letters, digits and '-', "+
			"starting and ending with a letter or digit", name)
	}
	return ""
}

// RoundPrompts returns the prompts a new round takes: those after the
// promptsPlanned the last applied round took. The round records how many it
// took when it started, so one appended while it runs waits for the next round.
func RoundPrompts(prompts []string, promptsPlanned int) []string {
	if promptsPlanned < 0 || promptsPlanned >= len(prompts) {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(prompts[promptsPlanned:]), func(p string) bool { return p == "" })
}

// KeptPlannedPrompts is how many of the prompts rounds have planned a Problem
// keeps in spec.prompts when a prompt is appended to a full list; the writer
// that appends retires older ones in the same write, so a Problem takes prompts
// for as long as its project runs (#835). The operator never writes the spec
// (#855).
const KeptPlannedPrompts = 10

// PromptsToRetire returns how many of the oldest of listed prompts a writer
// appending to a full list retires, given how many were retired before and
// how many prompts, retired ones included, the last applied round planned:
// the planned ones past the newest KeptPlannedPrompts. A prompt no round
// planned stays. The UI server's append (ui/server.mjs) follows the same rule.
func PromptsToRetire(retired, listed, promptsPlanned int) int {
	return max(min(promptsPlanned-retired-KeptPlannedPrompts, listed), 0)
}

// PlacedPrompts returns a Problem's prompts where the status counts them: every
// prompt ever written, oldest first, the retired ones empty.
func PlacedPrompts(retired int, prompts []string) []string {
	return append(make([]string, max(retired, 0), max(retired, 0)+len(prompts)), prompts...)
}

// IssueMarker is the line that ties an issue to the Problem's round and the
// plan's issue number n (B11).
func IssueMarker(problem string, round, n int) string {
	return fmt.Sprintf("<!-- c4-problem: %s/%d/%d -->", problem, round, n)
}

// HasIssueMarker reports whether body carries the marker on a line of its own,
// as ProblemIssueBody writes it.
func HasIssueMarker(body, problem string, round, n int) bool {
	marker := IssueMarker(problem, round, n)
	for line := range strings.SplitSeq(body, "\n") {
		if strings.TrimSpace(line) == marker {
			return true
		}
	}
	return false
}

// BuildsOn is a filed issue another issue of the round builds on: its
// repository (owner/name), number and title.
type BuildsOn struct {
	Repository string
	Number     int
	Title      string
}

// ProblemIssueBody is the body the operator files for a plan's issue: the
// planner's text, in which no comment may pass for a marker, a line
// "Builds on owner/name#N (title)." for each issue it builds on, then the
// marker.
func ProblemIssueBody(issue PlanIssue, problem string, round int, buildsOn ...BuildsOn) string {
	return ProblemIssueBodyUsing(issue, problem, round, buildsOn, nil)
}

// UsedPackage is what a uses: issue builds on: one thing a used Unit's
// release published, at that release's version. Ecosystem is EcosystemGo for
// its Go module (Name is the module path, Version the tag), EcosystemNpm for
// an npm package (Name is scoped, Version the tag without its v) or
// EcosystemPyPI for a PyPI package, whose Index is the simple index it is
// installed from.
type UsedPackage struct {
	Ecosystem string
	Name      string
	Version   string
	Index     string
}

// UsesLine is the body line that pins one thing a used release published,
// with the command the app's AGENTS.md has an agent run for it.
func UsesLine(p UsedPackage) string {
	switch p.Ecosystem {
	case EcosystemNpm:
		return fmt.Sprintf("Uses npm package %s %s: npm install --save-exact %s@%s.", p.Name, p.Version, p.Name, p.Version)
	case EcosystemPyPI:
		return fmt.Sprintf("Uses PyPI package %s %s from the thopus index %s: uv add %s==%s, pinned to that index "+
			"as AGENTS.md says.", p.Name, p.Version, p.Index, p.Name, p.Version)
	}
	return fmt.Sprintf("Uses %s %s: go get it at that version.", p.Name, p.Version)
}

// UsesNothingPublished is what a uses: issue waits for when the used app's
// release settled but published nothing another app installs: neither a Go
// module (goMessage says why) nor a package (packagesMessage says why).
func UsesNothingPublished(app, tag, goMessage, packagesMessage string) string {
	return fmt.Sprintf("%s, whose release %s published nothing other apps install: %s; %s", app, tag, goMessage,
		packagesMessage)
}

// ProblemIssueBodyUsing is ProblemIssueBody with a UsesLine for each thing the
// issue uses, after the Builds on lines.
func ProblemIssueBodyUsing(issue PlanIssue, problem string, round int, buildsOn []BuildsOn, uses []UsedPackage) string {
	return ProblemIssueBodyFor(issue, problem, round, buildsOn, uses, nil)
}

// RequestedLine is the line of an issue a round filed for a request that
// links the request back (#161): its name, owner/name#N or source:key, and
// its page, where it has one.
func RequestedLine(r Request) string {
	name := strings.Join(strings.Fields(strings.ReplaceAll(r.Name(), "<!--", "&lt;!--")), " ")
	url := strings.Join(strings.Fields(strings.ReplaceAll(r.URL, "<!--", "&lt;!--")), "")
	if url == "" {
		return "Requested in " + name + "."
	}
	return "Requested in " + name + ": " + url
}

// IssueRequests are the requests a plan's answers say issue n became part of,
// in the order of the answers: the round's own, as status.requests keeps
// them.
func IssueRequests(answers []RequestAnswer, requests []Request, n int) []Request {
	var out []Request
	for _, a := range answers {
		if a.Answer != AnswerTake || !slices.Contains(a.Issues, n) {
			continue
		}
		i := slices.IndexFunc(requests, func(r Request) bool { return r.Name() == a.Request })
		if i >= 0 {
			out = append(out, requests[i])
		}
	}
	return out
}

// ProblemIssueBodyFor is ProblemIssueBodyUsing with a RequestedLine for each
// request the issue was filed for, after the UsesLines.
func ProblemIssueBodyFor(issue PlanIssue, problem string, round int, buildsOn []BuildsOn, uses []UsedPackage,
	requested []Request) string {
	var body strings.Builder
	body.WriteString(strings.ReplaceAll(issue.Body, "<!--", "&lt;!--") + "\n\n")
	for _, b := range buildsOn {
		title := strings.Join(strings.Fields(strings.ReplaceAll(b.Title, "<!--", "&lt;!--")), " ")
		fmt.Fprintf(&body, "Builds on %s#%d (%s).\n", b.Repository, b.Number, title)
	}
	if len(buildsOn) > 0 {
		body.WriteString("\n")
	}
	for _, m := range uses {
		body.WriteString(UsesLine(m) + "\n")
	}
	if len(uses) > 0 {
		body.WriteString("\n")
	}
	for _, r := range requested {
		body.WriteString(RequestedLine(r) + "\n")
	}
	if len(requested) > 0 {
		body.WriteString("\n")
	}
	return body.String() + IssueMarker(problem, round, issue.N) + "\n"
}
