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

import "slices"

// Approaches by Agent.spec.approach: how a harness is run for its role
// (docs/plans/done/harness-choice.md, decision 1).
const (
	// ApproachDefault is what the harness does on its own: every tool, every
	// setting source and MCP server it finds.
	ApproachDefault = "default"
	// ApproachLean narrows each role's tools to what the role needs, and
	// loads the repository's project settings and no MCP server (#546).
	ApproachLean = "lean"
)

// The roles of a Spec Task's runs, as an approach tells them apart from a
// build's: the implement run writes the spec, the review run reviews it.
const (
	RoleSpecWriter   = "spec"
	RoleSpecReviewer = "spec-review"
)

// ApproachRole is the role an approach's recipe has for a run of role, a
// Spec Task's (spec) or another's.
func ApproachRole(role string, spec bool) string {
	switch {
	case spec && role == RoleImplementer:
		return RoleSpecWriter
	case spec && role == RoleReviewer:
		return RoleSpecReviewer
	}
	return role
}

// ToolClass is a kind of tool, harness-neutral: each harness's runner turns
// a class into its own tools' names.
type ToolClass string

// Tool classes.
const (
	// ToolsRead reads and searches files.
	ToolsRead ToolClass = "read"
	// ToolsWrite edits and writes files.
	ToolsWrite ToolClass = "write"
	// ToolsShell runs commands.
	ToolsShell ToolClass = "shell"
	// ToolsWeb searches and fetches the web.
	ToolsWeb ToolClass = "web"
	// ToolsSubagents hands work to the repository's own subagents and skills.
	ToolsSubagents ToolClass = "subagents"
)

// ToolClasses is every tool class, in the order a recipe lists them.
var ToolClasses = []ToolClass{ToolsRead, ToolsWrite, ToolsShell, ToolsWeb, ToolsSubagents}

// Approach is a named recipe for running a harness, per role and
// harness-neutral. The zero recipe is the harness's own way.
type Approach struct {
	// Name is the approach's value in Agent.spec.approach.
	Name string
	// Tools are the tool classes each role is offered; nil offers every
	// role the harness's own tools. A role a non-nil map lacks gets
	// ToolsRead alone.
	Tools map[string][]ToolClass
	// ProjectSettingsOnly loads the repository's project settings and none
	// of the user's or the machine's local ones.
	ProjectSettingsOnly bool
	// NoMCP loads no MCP server, the repository's own included.
	NoMCP bool
	// ResumeSessions has a later session of a round, a fix of the check or
	// a send-back, resume the round's session with only what it is for,
	// instead of a fresh session told the round's prompt again. The runner
	// resumes only a session it can (one with an ID, not handed off for
	// size, in the same sandbox run); else it starts a fresh one.
	ResumeSessions bool
	// SplitPlannerGuide gives the planner only the parts of its guide its
	// round needs (PlannerGuideFor): a tending round gets the core and the
	// failed-issue part.
	SplitPlannerGuide bool
	// InlineAgentsGuide puts the repository's AGENTS.md, as on the base
	// branch and trimmed to the role's sections (TrimAgentsGuide), in the
	// prompt, instead of asking the agent to read it.
	InlineAgentsGuide bool
	// SliceLimits caps, per role, how many bytes of the Unit's slice of its
	// Problem's open context the prompt quotes; the agent reads the rest in
	// the file. A role it lacks gets the runner's own cap.
	SliceLimits map[string]int
}

// LeanSliceLimit is how much of the open-context slice lean quotes to the
// roles that judge a change, which rarely need it (#546, recommendation 11).
const LeanSliceLimit = 4 << 10

// leanSliceLimits are lean's slice caps per role: the reviewer, verifier
// and judge judge a change against its issue, so the slice's start and its
// path are enough. The implementer, spec writer, spec reviewer and triager
// decide what to build, or whether, and get the whole slice.
var leanSliceLimits = map[string]int{
	RoleReviewer: LeanSliceLimit,
	RoleVerifier: LeanSliceLimit,
	RoleScorer:   LeanSliceLimit,
}

// leanTools are lean's tools per role: the tools #337 gave the lead
// runtime's subagents, and the read-only roles held to reading. A verdict
// changes nothing, so the reviewers, the verifier and the judge write no
// file; the triager only reads; the planner writes its plan and runs
// nothing. No role searches or fetches the web.
var leanTools = map[string][]ToolClass{
	RoleImplementer:  {ToolsRead, ToolsWrite, ToolsShell, ToolsSubagents},
	RoleSpecWriter:   {ToolsRead, ToolsWrite, ToolsShell, ToolsSubagents},
	RoleReviewer:     {ToolsRead, ToolsShell, ToolsSubagents},
	RoleSpecReviewer: {ToolsRead, ToolsShell, ToolsSubagents},
	RoleVerifier:     {ToolsRead, ToolsShell, ToolsSubagents},
	RoleScorer:       {ToolsRead, ToolsShell, ToolsSubagents},
	RolePlanner:      {ToolsRead, ToolsWrite, ToolsSubagents},
	RoleTriager:      {ToolsRead},
}

// Approaches is every approach, the default first. A new one is an entry
// here and a value in Agent.spec.approach's enum; a test holds the two to
// each other.
var Approaches = []Approach{
	{Name: ApproachDefault},
	{Name: ApproachLean, Tools: leanTools, ProjectSettingsOnly: true, NoMCP: true, SplitPlannerGuide: true,
		InlineAgentsGuide: true, SliceLimits: leanSliceLimits, ResumeSessions: true},
}

// ApproachOf returns the approach of that name; "" is the default.
func ApproachOf(name string) (Approach, bool) {
	if name == "" {
		return Approaches[0], true
	}
	for _, a := range Approaches {
		if a.Name == name {
			return a, true
		}
	}
	return Approach{}, false
}

// ApproachNames returns every approach's name, the default first.
func ApproachNames() []string {
	names := make([]string, 0, len(Approaches))
	for _, a := range Approaches {
		names = append(names, a.Name)
	}
	return names
}

// ToolsFor returns the tool classes role is offered, and false when the
// approach leaves the harness its own tools.
func (a Approach) ToolsFor(role string) ([]ToolClass, bool) {
	if a.Tools == nil {
		return nil, false
	}
	tools, ok := a.Tools[role]
	if !ok {
		return []ToolClass{ToolsRead}, true
	}
	return slices.Clone(tools), true
}

// SliceLimit returns the most bytes of the open-context slice role's prompt
// quotes under the approach; 0 leaves it to the runner.
func (a Approach) SliceLimit(role string) int {
	return a.SliceLimits[role]
}
