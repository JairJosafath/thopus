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
	"strings"

	"go.yaml.in/yaml/v3"
)

// What the parts of a plan need, against what is installed: the first
// question of the template agent (docs/plans/done/template-agent.md, #814).

// Part is one part of a plan as the check reads it. A plan's Unit fills all
// but Environments and Tools; what chooses the parts may name those too
// (#812). A name that isn't installed is a need, not an error.
type Part struct {
	Name       string   `yaml:"name"`
	Type       string   `yaml:"type"`
	Bundle     string   `yaml:"bundle,omitempty"`
	Framework  string   `yaml:"framework,omitempty"`
	Standard   string   `yaml:"standard,omitempty"`
	Compute    string   `yaml:"compute,omitempty"`
	Deployment string   `yaml:"deployment,omitempty"`
	Connectors []string `yaml:"connectors,omitempty"`
	Domains    []string `yaml:"domains,omitempty"`
	// Environments are the TestEnvironments its tests need, such as godot.
	Environments []string `yaml:"environments,omitempty"`
	// Tools are the commands its check and build run, such as node.
	Tools []string `yaml:"tools,omitempty"`
}

// Installed is what a project has to build parts from.
type Installed struct {
	Catalog      []CatalogEntry
	Bundles      []Bundle
	Environments []string
}

// NeedStatus is how one need of a part stands.
type NeedStatus string

// The states of a need.
const (
	// NeedExists: installed, and it fits the part.
	NeedExists NeedStatus = "exists"
	// NeedMissing: something would have to be made.
	NeedMissing NeedStatus = "missing"
	// NeedOpen: the part names none, and installed ones fit.
	NeedOpen NeedStatus = "to choose"
	// NeedUnknown: nothing installed says it.
	NeedUnknown NeedStatus = "unknown"
	// NeedNone: the part asks for none.
	NeedNone NeedStatus = "not needed"
)

// Need is one row of a part's report.
type Need struct {
	// For is what the part needs it for, a row of #814's table.
	For    string     `json:"for"`
	Status NeedStatus `json:"status"`
	// What is what exists, or what is wrong.
	What string `json:"what"`
	// Make is what would have to be made; empty unless Status is NeedMissing.
	Make string `json:"make,omitempty"`
}

// PartReport is what a part needs, in the order of #814's table.
type PartReport struct {
	Part  string `json:"part"`
	Type  string `json:"type"`
	Needs []Need `json:"needs"`
}

// The rows of a report.
const (
	needCode    = "first code"
	needRules   = "rules and make check"
	needTools   = "tools in CI and the sandbox"
	needTests   = "special ways to test"
	needRelease = "a way to run and to release"
	needData    = "data"
	needField   = "knowledge of the field"
)

// ToolchainTools are the commands in each toolchain image, on which the CI
// runner and agent images are built (hack/toolchain-base, hack/toolchain-go).
var ToolchainTools = map[string][]string{
	"base": {"bash", "curl", "git", "make", "node", "npm", "uv"},
	"go": {"bash", "controller-gen", "curl", "git", "go", "golangci-lint", "jq", "kubebuilder", "kustomize",
		"make", "node", "npm", "unzip", "uv", "xz", "zip"},
}

// UnitTypes are the types a Unit may have.
func UnitTypes() []string { return slices.Clone(unitTypes) }

// IsAgentGuide reports whether p, a file of a repository, tells agents what
// to do or sets up their harness.
func IsAgentGuide(p string) bool {
	return p != "" && !coveredByAny([]string{identityFile}, p) &&
		(neverPath(p) || strings.HasPrefix(p, "docs/style/") || strings.Contains(p, "/docs/style/"))
}

// CheckParts says for each part what exists, what is missing and what would
// have to be made.
func CheckParts(parts []Part, have Installed) []PartReport {
	out := make([]PartReport, 0, len(parts))
	for _, p := range parts {
		needs := make([]Need, 0, 9)
		if p.Bundle != "" {
			if b, ok := findBundle(have.Bundles, p.Bundle); ok {
				p.Framework, p.Standard, p.Compute, p.Deployment = b.Framework, b.Standard, b.Compute, b.Deployment
			} else {
				needs = append(needs, Need{"its set of templates", NeedMissing, "Bundle " + p.Bundle + " is not installed",
					"a Bundle " + p.Bundle + ", or a choice of its sides"})
			}
		}
		needs = append(needs, codeNeed(p, have), rulesNeed(p, have), toolsNeed(p), testsNeed(p, have))
		needs = append(needs, releaseNeeds(p, have)...)
		needs = append(needs, dataNeeds(p, have)...)
		out = append(out, PartReport{p.Name, p.Type, append(needs, fieldNeeds(p, have)...)})
	}
	return out
}

// entry finds the installed entry name of side.
func (i Installed) entry(side, name string) (CatalogEntry, bool) {
	n := slices.IndexFunc(i.Catalog, func(e CatalogEntry) bool { return e.Side == side && e.Name == name })
	if n < 0 {
		return CatalogEntry{}, false
	}
	return i.Catalog[n], true
}

// fitting are the names of side's entries that ok takes, sorted.
func (i Installed) fitting(side string, ok func(CatalogEntry) bool) []string {
	var out []string
	for _, e := range i.Catalog {
		if e.Side == side && ok(e) {
			out = append(out, e.Name)
		}
	}
	slices.Sort(out)
	return out
}

// named is the need for the entry name of side: installed, for the part's
// type, and right for the rest of the part, as fits says.
func named(p Part, have Installed, row, side, name string, fits func(CatalogEntry) error) Need {
	e, ok := have.entry(side, name)
	if !ok {
		return Need{row, NeedMissing, fmt.Sprintf("%s %s is not installed", side, name),
			fmt.Sprintf("a %s %s for a %s", side, name, p.Type)}
	}
	err := CheckChoices(p.Type, []CatalogEntry{e})
	if err == nil && fits != nil {
		err = fits(e)
	}
	if err != nil {
		return Need{row, NeedMissing, err.Error(), fmt.Sprintf("a %s that fits, or another choice", side)}
	}
	return Need{For: row, Status: NeedExists, What: side + " " + name}
}

// unnamed is the need for an entry of side the part doesn't name: a choice
// between those that fit, or a missing one.
func unnamed(row, side, what string, fit []string) Need {
	if len(fit) == 0 {
		return Need{row, NeedMissing, "no " + side + " is " + what, "a " + side + " " + what}
	}
	return Need{For: row, Status: NeedOpen, What: side + " " + strings.Join(fit, " or ")}
}

func codeNeed(p Part, have Installed) Need {
	if p.Framework != "" {
		return named(p, have, needCode, SideFramework, p.Framework, nil)
	}
	return unnamed(needCode, SideFramework, "for a "+p.Type,
		have.fitting(SideFramework, func(e CatalogEntry) bool { return e.Supports(p.Type) }))
}

func rulesNeed(p Part, have Installed) Need {
	if p.Standard != "" {
		return named(p, have, needRules, SideStandard, p.Standard,
			func(e CatalogEntry) error { return CheckStandard(p.Framework, &e) })
	}
	if p.Framework == "" {
		return Need{For: needRules, Status: NeedUnknown, What: "a Standard fits the Frameworks it lists, and none is chosen"}
	}
	return unnamed(needRules, SideStandard, "for "+p.Framework, have.fitting(SideStandard, func(e CatalogEntry) bool {
		return e.Supports(p.Type) && CheckStandard(p.Framework, &e) == nil
	}))
}

func toolsNeed(p Part) Need {
	if len(p.Tools) == 0 {
		return Need{For: needTools, Status: NeedUnknown,
			What: "the catalog doesn't say which tools a template runs; the part names none"}
	}
	var lacks []string
	for _, image := range slices.Sorted(maps.Keys(ToolchainTools)) {
		var missing []string
		for _, t := range p.Tools {
			if !slices.Contains(ToolchainTools[image], t) {
				missing = append(missing, t)
			}
		}
		if len(missing) == 0 {
			return Need{For: needTools, Status: NeedExists, What: "the " + image + " images have " + joinAnd(p.Tools)}
		}
		lacks = append(lacks, "the "+image+" images lack "+joinAnd(missing))
	}
	return Need{needTools, NeedMissing, strings.Join(lacks, "; "),
		"a CI runner image and an agent image with " + joinAnd(p.Tools)}
}

func testsNeed(p Part, have Installed) Need {
	var missing []string
	for _, e := range p.Environments {
		if !slices.Contains(have.Environments, e) {
			missing = append(missing, e)
		}
	}
	installed := slices.Sorted(slices.Values(have.Environments))
	switch {
	case len(missing) > 0:
		return Need{needTests, NeedMissing, "TestEnvironment " + joinAnd(missing) + " is not installed",
			"a TestEnvironment " + joinAnd(missing)}
	case len(p.Environments) > 0:
		return Need{For: needTests, Status: NeedExists, What: "TestEnvironment " + joinAnd(p.Environments)}
	case p.Type != TypeMobileApp:
		return Need{For: needTests, Status: NeedNone, What: "the part names no TestEnvironment"}
	case len(installed) > 0:
		return Need{For: needTests, Status: NeedOpen, What: "a phone or an emulator, if one of these has it: " +
			joinAnd(installed)}
	}
	return Need{needTests, NeedMissing, "no TestEnvironment is installed, and a " + TypeMobileApp +
		" runs on a phone or an emulator", "a TestEnvironment with a phone or an emulator"}
}

func releaseNeeds(p Part, have Installed) []Need {
	framework, known := have.entry(SideFramework, p.Framework)
	fits := func(e CatalogEntry) error {
		if !known {
			return nil
		}
		if e.Side == SideCompute {
			return CheckDeploysItself(framework, p.Type, e.Name, "")
		}
		return CheckDeploysItself(framework, p.Type, "", e.Name)
	}
	var out []Need
	if p.Compute != "" {
		out = append(out, named(p, have, needRelease, SideCompute, p.Compute, fits))
	}
	switch {
	case p.Deployment != "":
		out = append(out, named(p, have, needRelease, SideDeployment, p.Deployment, fits))
	case known && framework.DeploysItself:
		out = append(out, Need{For: needRelease, Status: NeedExists, What: "Framework " + p.Framework + " deploys itself"})
	default:
		out = append(out, unnamed(needRelease, SideDeployment, "for a "+p.Type,
			have.fitting(SideDeployment, func(e CatalogEntry) bool { return e.Supports(p.Type) && fits(e) == nil })))
	}
	return out
}

func dataNeeds(p Part, have Installed) []Need {
	if len(p.Connectors) == 0 {
		return []Need{{For: needData, Status: NeedNone, What: "the part names no Connector"}}
	}
	out := make([]Need, 0, len(p.Connectors))
	for _, c := range p.Connectors {
		out = append(out, named(p, have, needData, SideConnector, c,
			func(e CatalogEntry) error { return CheckWiring(p.Framework, []CatalogEntry{e}) }))
	}
	return out
}

func fieldNeeds(p Part, have Installed) []Need {
	if len(p.Domains) == 0 {
		return []Need{{For: needField, Status: NeedNone, What: "the plan names no Domain"}}
	}
	out := make([]Need, 0, len(p.Domains))
	for _, d := range p.Domains {
		if _, ok := have.entry(SideDomain, d); ok {
			out = append(out, Need{For: needField, Status: NeedExists, What: "Domain " + d})
		} else {
			out = append(out, Need{needField, NeedMissing, "Domain " + d + " is not installed", "a Domain " + d})
		}
	}
	return out
}

// PartsOf are the parts of a plan's Units, all of them about domains.
func PartsOf(units []PlanObject, domains []string) []Part {
	var out []Part
	for _, u := range units {
		if u.Kind != KindUnit {
			continue
		}
		p := Part{Name: u.Name, Type: u.Type, Bundle: u.Bundle, Framework: u.Framework, Standard: u.Standard,
			Compute: u.Compute, Deployment: u.Deployment, Connectors: u.Connectors, Domains: domains}
		out = append(out, p)
	}
	return out
}

// ParseParts reads a YAML list of parts.
func ParseParts(data []byte) ([]Part, error) {
	var parts []Part
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&parts); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return parts, CheckPartNames(parts)
}

// CheckPartNames refuses a list the check can't report on: an empty one, or a
// part with no name or a type no Unit has.
func CheckPartNames(parts []Part) error {
	if len(parts) == 0 {
		return errors.New("names no part")
	}
	for i, p := range parts {
		if p.Name == "" {
			return fmt.Errorf("part %d has no name", i+1)
		}
		if !slices.Contains(unitTypes, p.Type) {
			return fmt.Errorf("part %s: type %q is not one of %s", p.Name, p.Type, joinAnd(unitTypes))
		}
	}
	return nil
}

// ReadPlanWorkspace reads the parts of a plan and what is installed from a
// Problem's repository, files by path: plan/model.yaml, or model/model.yaml
// before a round planned, plan/domains.yaml or the Domains problem.md names,
// and the operator's model/catalog.yaml and model/test-environments.yaml.
func ReadPlanWorkspace(files map[string]string) ([]Part, Installed, error) {
	have, err := ReadInstalled(files)
	if err != nil {
		return nil, Installed{}, err
	}
	name := PlanModelFile
	if _, ok := files[name]; !ok {
		name = WorkspaceModelFile
	}
	units, err := parsePlanModel(files[name])
	if err != nil {
		return nil, Installed{}, fmt.Errorf("%s: %w", name, err)
	}
	var domains struct {
		Domains []string `yaml:"domains"`
	}
	if err := yaml.Unmarshal([]byte(files[PlanDomainsFile]), &domains); err != nil {
		return nil, Installed{}, fmt.Errorf("%s: %w", PlanDomainsFile, err)
	}
	if _, ok := files[PlanDomainsFile]; !ok {
		// A round before this one picked them (renderProblem).
		for line := range strings.Lines(files[ProblemFile]) {
			if names, ok := strings.CutPrefix(strings.TrimSpace(line), DomainsLine+" "); ok {
				domains.Domains = strings.Split(strings.TrimSuffix(names, "."), ", ")
			}
		}
	}
	parts := PartsOf(units, domains.Domains)
	if err := CheckPartNames(parts); err != nil {
		return nil, Installed{}, fmt.Errorf("%s: %w", name, err)
	}
	return parts, have, nil
}

// ReadInstalled reads what is installed from the operator's files in a
// Problem's repository.
func ReadInstalled(files map[string]string) (Installed, error) {
	text, ok := files[WorkspaceCatalogFile]
	if !ok {
		return Installed{}, fmt.Errorf("%s is missing: the operator writes it", WorkspaceCatalogFile)
	}
	var c catalogOut
	if err := yaml.Unmarshal([]byte(text), &c); err != nil {
		return Installed{}, fmt.Errorf("%s: %w", WorkspaceCatalogFile, err)
	}
	var have Installed
	for _, side := range []struct {
		name    string
		entries []catalogEntryOut
	}{{SideFramework, c.Frameworks}, {SideStandard, c.Standards}, {SideCompute, c.Computes},
		{SideDeployment, c.Deployments}, {SideConnector, c.Connectors}} {
		for _, e := range side.entries {
			have.Catalog = append(have.Catalog, CatalogEntry{Side: side.name, Name: e.Name, Description: e.Description,
				SupportedTypes: e.SupportedTypes, SupportedFrameworks: e.SupportedFrameworks, WiredBy: e.WiredBy,
				ChecksBeforeRelease: e.ChecksBeforeRelease, DeploysItself: e.DeploysItself, ReadsOperations: e.ReadsOperations,
				ReleasesFiles: e.ReleasesFiles})
		}
	}
	for _, d := range c.Domains {
		have.Catalog = append(have.Catalog, CatalogEntry{Side: SideDomain, Name: d.Name, Description: d.Description})
	}
	for _, b := range c.Bundles {
		have.Bundles = append(have.Bundles, Bundle{Name: b.Name, Description: b.Description, Framework: b.Framework,
			Standard: b.Standard, Compute: b.Compute, Deployment: b.Deployment})
	}
	var environments []environmentOut
	if err := yaml.Unmarshal([]byte(files[WorkspaceEnvironmentsFile]), &environments); err != nil {
		return Installed{}, fmt.Errorf("%s: %w", WorkspaceEnvironmentsFile, err)
	}
	for _, e := range environments {
		have.Environments = append(have.Environments, e.Name)
	}
	return have, nil
}
