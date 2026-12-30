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
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// standInTitleRunes is how much of a prompt the stand-in planner puts in an
// issue's title; the body has all of it.
const standInTitleRunes = 80

var (
	problemHeading     = regexp.MustCompile(`(?m)^# Problem (\S+)$`)
	problemGitProvider = regexp.MustCompile("`gitProviderRef: \\{name: (\\S+)\\}`")
	problemNewPrompt   = regexp.MustCompile(`(?m)^\d+\. \(\*\*new\*\*\) (.+)$`)
	problemDomains     = regexp.MustCompile(`(?m)^` + DomainsLine + ` `)
)

// StandInFindings is what the stand-in reader writes: it is told everything and
// finds nothing, so a round on the stand-in ends after one reading (#809).
const StandInFindings = `{"told": {"what": "the stand-in's software", "people": "whoever tries the factory", "cost": "nothing",
"place": "the factory's own cluster", "address": "none"}, "findings": []}
`

// StandInTendSummary is the stand-in planner's summary of a tending round.
const StandInTendSummary = "The stand-in planner decides no failed issue: each waits for the person."

// StandInPlan is the stand-in planner's plan for the workspace the operator
// wrote (ProblemWorkspaceFiles), by path. It plans from the catalog alone: a
// round that plans the idea starts lean (#502), with one Unit named after the
// Problem, on the catalog's first Framework and type a Deployment ships and a
// Standard fits, with both, else on its first Framework and that Framework's
// first type, with the first Standard that fits both (on the first Bundle
// that supports that type instead, when there is one, #1622). It adds a Unit
// more only for a part of the idea that needs a deployable of its own
// (standInParts: a screen, work with an outside system) and that the catalog
// can build as another type, and files one issue for each Unit; a Unit with a
// Deployment is released (plan/releases.yaml), so its Crew prepares, tags and
// ships a release once the issue is merged. Each new prompt is one issue for
// the Problem's Unit, else the model's first, and so is each request of
// model/requests.yaml, taken in plan/requests.yaml (a request it has no room
// or no Unit for is skipped). It changes nothing that exists, so CheckPlan
// takes it; with no Framework to plan the idea on, it asks for one. It runs the
// whole loop without a model, for tests and demos (plans/done/problem.md,
// step 8).
func StandInPlan(workspace map[string]string) (map[string]string, error) {
	problem := workspace[ProblemFile]
	m, provider := problemHeading.FindStringSubmatch(problem), problemGitProvider.FindStringSubmatch(problem)
	if m == nil || provider == nil {
		return nil, fmt.Errorf("%s names no Problem or no Git provider", ProblemFile)
	}
	name := m[1]
	if IsTendingProblem(problem) {
		// It decides nothing (plans/done/problem-autopilot.md, decision 12): every
		// due issue counts as an ask.
		return map[string]string{PlanSummaryFile: StandInTendSummary + "\n"}, nil
	}
	objects, err := parsePlanModel(workspace[WorkspaceModelFile])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", WorkspaceModelFile, err)
	}
	var catalog catalogOut
	if err := yaml.Unmarshal([]byte(workspace[WorkspaceCatalogFile]), &catalog); err != nil {
		return nil, fmt.Errorf("%s: %w", WorkspaceCatalogFile, err)
	}
	ideaText, ideaNew, prompts := standInProblem(problem)

	files := map[string]string{}
	var choices []string
	var issues []standInIssue
	// The Problem's Unit is named after the Problem, without the prefix of
	// the Problem's own repository.
	base := strings.TrimPrefix(name, ProblemRepository(""))
	unit := standInUnit(objects, base)
	// domains are the Domains the round picks, if any (#1760).
	var domains []string
	if ideaNew {
		framework, kind, standard, deployment := standInCatalog(catalog)
		if framework == "" {
			return map[string]string{PlanNeedsInputFile: "The catalog has no Framework with a Unit type, " +
				"so the stand-in planner can't add a Unit: install one.\n"}, nil
		}
		if !problemDomains.MatchString(problem) {
			domains = standInDomains(catalog, ideaText)
		}
		if len(domains) > 0 {
			files[PlanDomainsFile] = fmt.Sprintf("domains: [%s]\n", strings.Join(domains, ", "))
			choices = append(choices, fmt.Sprintf("The stand-in planner says the Problem is about the %s: each "+
				"is a word of the idea.", count(len(domains), "Domain")+" "+strings.Join(domains, ", ")))
		}
		unit = standInName(objects, base)
		var started []string
		var released [][2]string // the Unit, and the Deployment that ships it
		problemName := name
		add := func(unitName, kind, framework, standard, deployment string) {
			added := PlanObject{APIVersion: PlanAPIVersion, Kind: KindUnit, Name: unitName,
				Problem: problemName, Type: kind, GitProvider: provider[1], Framework: framework, Standard: standard,
				Deployment: deployment}
			bundle, onBundle := standInBundle(catalog, kind)
			if onBundle {
				// #1622: a Bundle that supports the type comes before the sides, as
				// the guide tells the planner (rule 2).
				added.Bundle, added.Framework, added.Standard, added.Deployment = bundle.Name, "", "", ""
				deployment = bundle.Deployment
			}
			objects = append(objects, added)
			with := ""
			if standard != "" {
				with = " with the Standard " + standard
			}
			choices = append(choices, standInUnitChoice(unitName, kind, framework+with, deployment, bundle.Name))
			if deployment != "" {
				released = append(released, [2]string{unitName, deployment})
			}
			started = append(started, unitName)
			issues = append(issues, standInIssue{unit: unitName, title: "start " + problemName,
				goal: fmt.Sprintf("Start %s as Problem %s's idea says.", unitName, problemName)})
		}
		maps.Copy(files, standInMore(objects, unit, ideaText))
		add(unit, kind, framework, standard, deployment)
		// #502: the setup starts lean. A part the idea names that needs a
		// deployable of its own gets a Unit; anything else is the first Unit's.
		for _, part := range standInParts(ideaText) {
			if part.kind == kind {
				choices = append(choices, fmt.Sprintf("The stand-in planner keeps %s in %s: %s is a %s already.",
					part.what, unit, unit, kind))
				continue
			}
			framework, standard, deployment := standInCatalogFor(catalog, part.kind)
			if framework == "" {
				choices = append(choices, fmt.Sprintf("The stand-in planner keeps %s in %s: "+
					"the catalog has no Framework for a %s.", part.what, unit, part.kind))
				continue
			}
			name := standInName(objects, base+"-"+part.suffix)
			choices = append(choices, fmt.Sprintf("The stand-in planner gives %s a Unit of its own, %s: "+
				"the idea names %q.", part.what, name, part.word))
			files[choiceFile(name+standInWhy)] = standInReason(name, "it is "+part.what+", a "+part.kind+", and "+unit+" is a "+kind, part.word)
			add(name, part.kind, framework, standard, deployment)
		}
		if len(started) > 1 {
			choices = append(choices, fmt.Sprintf("The stand-in planner starts the Problem with %d Units, %s.",
				len(started), strings.Join(started, ", ")))
		} else {
			choices = append(choices, fmt.Sprintf("The stand-in planner starts the Problem lean, with one Unit, %s.", unit))
		}
		var releases []string
		for _, r := range released {
			releases = append(releases, r[0])
			choices = append(choices,
				fmt.Sprintf("The stand-in planner releases %s: once its issue is merged, its Crew prepares and tags "+
					"the release, and %s ships it.", r[0], r[1]))
		}
		if len(releases) > 0 {
			files[PlanReleasesFile] = fmt.Sprintf("units: [%s]\n", strings.Join(releases, ", "))
		}
	}
	switch {
	case len(prompts) == 0:
	case unit == "":
		choices = append(choices, "The stand-in planner files no issue: the namespace has no Unit to file it for.")
	default:
		for _, p := range prompts {
			issues = append(issues, standInIssue{unit: unit, title: shortTitle(p), goal: oneParagraph(p)})
		}
		choices = append(choices, fmt.Sprintf("The stand-in planner files each new prompt as an issue for %s.", unit))
	}
	if len(issues) > MaxPlanIssues {
		issues = issues[:MaxPlanIssues]
	}
	answers, err := standInRequests(workspace[WorkspaceRequestsFile], unit, &issues)
	if err != nil {
		return nil, err
	}
	if len(answers) > 0 {
		data, err := yaml.Marshal(answers)
		if err != nil {
			return nil, err
		}
		files[PlanRequestsFile] = string(data)
		choices = append(choices, "The stand-in planner files each request it can as an issue.")
	}
	for n, issue := range issues {
		files[fmt.Sprintf("%s%02d-%s.md", planIssuesDir, n+1, issue.unit)] = fmt.Sprintf(
			"---\ntitle: %q\nlabels: []\n---\n## Goal\n\n%s\n\n## Acceptance criteria\n\n- [ ] A change for it is merged to main\n",
			"Stand-in: "+issue.title, issue.goal)
	}
	if len(choices) == 0 {
		choices = append(choices, "The stand-in planner keeps the model as it is.")
	}

	story, err := RenderWorkspaceModel(objects)
	if err != nil {
		return nil, err
	}
	_, story, _ = strings.Cut(story, "\n") // the workspace's "copy it" header
	files[PlanModelFile] = story
	files[PlanChoicesFile] = "- " + strings.Join(choices, "\n- ") + "\n"
	summary := fmt.Sprintf("The stand-in planner files %s.", count(len(issues), "issue"))
	if len(domains) > 0 {
		summary += fmt.Sprintf(" Problem %s is about the %s.", name, count(len(domains), "Domain")+" "+
			strings.Join(domains, ", "))
	}
	files[PlanSummaryFile] = summary + "\n"
	return files, nil
}

// standInWhy ends the name of the file that says why the stand-in makes a part more.
const standInWhy = "-part"

// standInReason is that file: a choice, as a second part needs a reason (#812).
func standInReason(unit, why, said string) string {
	return fmt.Sprintf("---\nkind: Choice\ncore: rule\nname: %s%s\ndecides: [unit %s]\npicks: a part of its own\n"+
		"over: [%q]\nsaid: %q\nunits: [%s]\n---\n%s is a part of its own: %s.\n",
		unit, standInWhy, unit, "no part more: "+why, said, unit, unit, why)
}

// standInMore is the reason for the idea's Unit when there are others already.
func standInMore(objects []PlanObject, unit, idea string) map[string]string {
	if len(objects) == 0 {
		return nil
	}
	return map[string]string{choiceFile(unit + standInWhy): standInReason(unit,
		"the idea is new, and what is there was made for something else", firstWords(idea, 8))}
}

// firstWords are the first n words of a text.
func firstWords(s string, n int) string {
	words := strings.Fields(s)
	return strings.Join(words[:min(n, len(words))], " ")
}

// standInProblem reads the Problem: the idea's text and whether it is new, and
// the new prompts. The idea comes first, then the prompts, one line each,
// then the Git provider; the idea's own text can't fake the later headings.
func standInProblem(problem string) (ideaText string, ideaNew bool, prompts []string) {
	idea := strings.Index(problem, "\n## Idea")
	ideaNew = idea >= 0 && strings.HasPrefix(problem[idea:], "\n## Idea (**new**)\n")
	end := strings.LastIndex(problem, "\n## Git provider\n")
	if idea < 0 || end < idea {
		return "", ideaNew, nil
	}
	if i := strings.LastIndex(problem, "\n## Prompts\n"); i > idea && end > i {
		for _, p := range problemNewPrompt.FindAllStringSubmatch(problem[i:end], -1) {
			prompts = append(prompts, p[1])
		}
	}
	// Without the heading line, and up to the next heading (the Prompts, the
	// Requests, the Namespace...): their words aren't the idea's (#1760).
	_, ideaText, _ = strings.Cut(problem[idea:end], "\n\n")
	if i := strings.Index(ideaText, "\n## "); i >= 0 {
		ideaText = ideaText[:i]
	}
	return ideaText, ideaNew, prompts
}

// standInDomains are the catalog's Domains whose name is a word of the idea
// (lowercased, split on anything but letters and digits), sorted: the stand-in
// reads nothing else to say what a new system is about (#1760).
func standInDomains(catalog catalogOut, idea string) []string {
	words := strings.FieldsFunc(strings.ToLower(idea), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var out []string
	for _, d := range catalog.Domains {
		if slices.Contains(words, d.Name) {
			out = append(out, d.Name)
		}
	}
	slices.Sort(out)
	return out
}

// standInRequests answers each request of model/requests.yaml: an issue for
// container, appended to issues, while the round has room for one, else a skip.
func standInRequests(file, unit string, issues *[]standInIssue) ([]RequestAnswer, error) {
	var requests []requestOut
	if err := yaml.Unmarshal([]byte(file), &requests); err != nil {
		return nil, fmt.Errorf("%s: %w", WorkspaceRequestsFile, err)
	}
	var answers []RequestAnswer
	for _, req := range requests {
		switch {
		case unit == "":
			answers = append(answers, RequestAnswer{Request: req.Request, Answer: AnswerSkip,
				Why: "The stand-in planner files no issue: the app has no Unit to file it for."})
		case len(*issues) >= MaxPlanIssues:
			answers = append(answers, RequestAnswer{Request: req.Request, Answer: AnswerSkip,
				Why: fmt.Sprintf("The round files %d issues already, as many as one round may.", MaxPlanIssues)})
		default:
			goal := oneParagraph(req.Body)
			if goal == "" {
				goal = oneParagraph(req.Title)
			}
			*issues = append(*issues, standInIssue{unit: unit, title: shortTitle(req.Title), goal: goal})
			answers = append(answers, RequestAnswer{Request: req.Request, Answer: AnswerTake, Issues: []int{len(*issues)}})
		}
	}
	return answers, nil
}

// standInCatalog picks the catalog's first Framework and type a Deployment
// ships: a Framework that doesn't deploy itself, its first type a Deployment
// supports and a Standard fits (gitea-release builds with the Standard's
// make dist), the first such Deployment and Standard. With none, it picks the
// first Framework that has a Unit type, its first type, the first
// Standard that fits both, if any, and no Deployment.
func standInCatalog(catalog catalogOut) (framework, kind, standard, deployment string) {
	for _, f := range catalog.Frameworks {
		if f.DeploysItself {
			continue
		}
		for _, t := range f.SupportedTypes {
			standard := standInStandard(catalog, f.Name, t)
			if standard == "" {
				continue
			}
			if ship := standInDeployment(catalog, f, t); ship != "" {
				return f.Name, t, standard, ship
			}
		}
	}
	for _, f := range catalog.Frameworks {
		// One that deploys itself takes an account, which the person has to say yes to.
		if len(f.SupportedTypes) > 0 && !f.DeploysItself {
			kind = f.SupportedTypes[0]
			return f.Name, kind, standInStandard(catalog, f.Name, kind), ""
		}
	}
	return "", "", "", ""
}

// standInUnitChoice says why the stand-in put container, a kind, on
// bundle when that is set, else on framework and its Deployment.
func standInUnitChoice(unit, kind, framework, deployment, bundle string) string {
	switch {
	case bundle != "":
		return fmt.Sprintf("The stand-in planner adds Unit %s, a %s on the Bundle %s: "+
			"it takes the first Bundle that supports the type and reads nothing else.", unit, kind, bundle)
	case deployment == "":
		return fmt.Sprintf("The stand-in planner adds Unit %s, a %s on %s: "+
			"no Deployment ships a Framework of the catalog, so it takes the first and reads nothing else.",
			unit, kind, framework)
	default:
		return fmt.Sprintf("The stand-in planner adds Unit %s, a %s on %s and the "+
			"Deployment %s: it takes the catalog's first Framework a Deployment ships and reads nothing else.",
			unit, kind, framework, deployment)
	}
}

// standInBundle is the catalog's first Bundle that supports kind, if any: the
// stand-in names it in place of the sides (#1622).
func standInBundle(catalog catalogOut, kind string) (bundleOut, bool) {
	for _, b := range catalog.Bundles {
		if slices.Contains(b.SupportedTypes, kind) {
			return b, true
		}
	}
	return bundleOut{}, false
}

// standInStandard is the catalog's first Standard that fits framework and
// kind, or none.
func standInStandard(catalog catalogOut, framework, kind string) string {
	for _, s := range catalog.Standards {
		if slices.Contains(s.SupportedFrameworks, framework) && slices.Contains(s.SupportedTypes, kind) {
			return s.Name
		}
	}
	return ""
}

// standInDeployment is the catalog's first Deployment that ships framework as
// a kind, or none: one that supports kind and that CheckDeploysItself takes,
// as CheckPlan asks (#820).
func standInDeployment(catalog catalogOut, framework catalogEntryOut, kind string) string {
	entry := CatalogEntry{Name: framework.Name, DeploysItself: framework.DeploysItself,
		ReleasesFiles: framework.ReleasesFiles}
	for _, d := range catalog.Deployments {
		if slices.Contains(d.SupportedTypes, kind) && CheckDeploysItself(entry, kind, "", d.Name) == nil {
			return d.Name
		}
	}
	return ""
}

// standInUnit is the Unit named base, the Problem's, else the model's
// first, else none.
func standInUnit(objects []PlanObject, base string) string {
	first := ""
	for _, o := range objects {
		if o.Kind != KindUnit {
			continue
		}
		if o.Name == base {
			return o.Name
		}
		if first == "" {
			first = o.Name
		}
	}
	return first
}

// standInName is base, or base-2, base-3, ... when a Unit has that name.
func standInName(objects []PlanObject, base string) string {
	name := base
	for n := 2; slices.ContainsFunc(objects, func(o PlanObject) bool {
		return o.Kind == KindUnit && o.Name == name
	}); n++ {
		name = fmt.Sprintf("%s-%d", base, n)
	}
	return name
}

// shortTitle is s on one line, cut at a word to standInTitleRunes, naming no
// path under AgentNeverPaths, so the plan check takes it.
func shortTitle(s string) string {
	s = oneParagraph(withoutNeverPaths(s))
	if r := []rune(s); len(r) > standInTitleRunes {
		cut := string(r[:standInTitleRunes])
		if i := strings.LastIndex(cut, " "); i > 0 {
			cut = cut[:i]
		}
		return strings.TrimRight(cut, " ,.;:") + "…"
	}
	return s
}

// standInIssue is an issue the stand-in files: its Unit, its title after
// "Stand-in: ", and its goal.
type standInIssue struct {
	unit, title, goal string
}

// standInPart is a part of an idea that needs a deployable of its own: what it
// is, the Unit type that builds it, the suffix of its Unit's name, and the word
// of the idea that named it.
type standInPart struct {
	what, kind, suffix string
	words              []string
	word               string
}

// standInPartWords are the parts the stand-in looks for in an idea, in the
// order it adds their Units (#502): a screen people use, and work in the
// background against a system another company runs. An idea that names
// neither is one Unit; the first-app sample's is.
var standInPartWords = []standInPart{
	{what: "the screen people use", kind: TypeStaticSite, suffix: "web",
		words: []string{"browse", "browses", "storefront", "website", "web", "page", "pages", "screen", "screens"}},
	{what: "the work with the outside system", kind: TypeWorker, suffix: "worker",
		words: []string{"external", "provider", "webhook", "webhooks", "queue"}},
}

// standInParts are the parts of standInPartWords whose words the idea uses
// (lowercased, split on anything but letters and digits), each with the first
// word that named it. The stand-in reads nothing else to size a setup: it
// starts lean, as PLANNER.md's "Start lean" asks (#502).
func standInParts(idea string) []standInPart {
	words := strings.FieldsFunc(strings.ToLower(idea), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var out []standInPart
	for _, part := range standInPartWords {
		for _, w := range words {
			if slices.Contains(part.words, w) {
				part.word = w
				out = append(out, part)
				break
			}
		}
	}
	return out
}

// standInCatalogFor picks a Framework for kind that doesn't deploy itself (the
// idea named no cloud): the first a Standard fits and a Deployment ships kind
// with, else the first a Standard fits, else the first. A Deployment comes
// only with a Standard, as in standInCatalog. None when no such Framework
// supports kind.
func standInCatalogFor(catalog catalogOut, kind string) (framework, standard, deployment string) {
	best := -1
	for _, f := range catalog.Frameworks {
		if f.DeploysItself || !slices.Contains(f.SupportedTypes, kind) {
			continue
		}
		s, ship, rank := standInStandard(catalog, f.Name, kind), standInDeployment(catalog, f, kind), 0
		if s != "" {
			rank = 1
			if ship != "" {
				rank = 2
			}
		}
		if rank > best {
			best, framework, standard, deployment = rank, f.Name, s, ""
			if rank == 2 {
				deployment = ship
			}
		}
	}
	return framework, standard, deployment
}
