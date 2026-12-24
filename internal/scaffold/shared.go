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

package scaffold

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/internal/model"
)

// A shared repository holds several Units, each in a folder of its own
// (docs/plans/done/ontology.md, step 2; #270). Its root is one layer: the
// CI files and the harness settings (.claude/) of the Standard, which every
// Unit of it names, rendered once, the dev container, the license, and the
// operator's repository files, the root's .thopus.yaml naming the Units, the
// GNUmakefile that runs the Standard's targets in each Unit's folder and an
// AGENTS.md that sends an agent to its Unit's own.
// The Standard's other files, its Makefile, what its tools read and the
// agents' guides (model.StandardAtRoot), and the Domains render in each
// Unit's folder for that Unit, as at a root of its own (#659, #660), with its Framework, Compute, Deployment and
// Connectors and its own .thopus.yaml. A layer's CI files are CI's only where CI reads them,
// at the root: the Deployment's, which every Unit of the repository shares,
// are the root's like the Standard's, rendered once with the first Unit,
// so one workflow ships every Unit's release from the folder its tag names;
// another layer's workflows land there as <unit>-<name>.

// SharedMakefilePath is the GNUmakefile at a shared repository's root. GNU
// make runs each target of the Standard's Makefile in each Unit's folder with
// it, so `make check` at the root, as the
// Standard's CI and agents run it, checks every Unit.
const SharedMakefilePath = "GNUmakefile"

// sharedAgentsGuide is the AGENTS.md at a shared repository's root, for what
// looks for one only there: a harness that loads it by itself, a subagent of
// .claude/agents/, a person. It names no Unit, so it never changes (#660).
const sharedAgentsGuide = `# Agent guide

This repository holds several Units, each in a folder of its own, which
` + "`.thopus.yaml`" + ` lists. Each has its own guide, written for its framework.
There are no rules for the code here.

Before you read or change a Unit's code, read ` + "`AGENTS.md`" + ` in that Unit's folder,
and follow it. Whatever names ` + "`AGENTS.md`, `docs/agents/` or `docs/style/`" + `
means the ones in that folder, and the paths and commands in them are from that
folder. Another folder's guides are not for your Unit.

` + "`make check`" + ` here checks every Unit; ` + "`make check UNITS=<name>`" + ` checks one.
`

// RepositoryUnit is one Unit of a shared repository, as the root's
// .thopus.yaml names it.
type RepositoryUnit struct {
	Name string `yaml:"name"`
	Path string `yaml:"path"`
	// OwnStandard says the Unit's folder has the Standard's Makefile and
	// tool files. A Unit scaffolded before #659 runs the root's.
	OwnStandard bool `yaml:"ownStandard,omitempty"`
}

// StandardFiles is which of its Standard's files a Unit of a shared
// repository keeps, and where.
type StandardFiles string

const (
	// StandardAsRendered is every file where the Standard renders it, at the
	// repository's root: a Unit there, and the keeper of a shared repository
	// scaffolded before #659.
	StandardAsRendered StandardFiles = ""
	// StandardRootAndFolder is the root's files at the root and the others in
	// the Unit's folder: the Unit that keeps the repository's root.
	StandardRootAndFolder StandardFiles = "RootAndFolder"
	// StandardFolder is the folder's files alone: every other Unit.
	StandardFolder StandardFiles = "Folder"
)

// PlaceStandard is files, a Standard's render for in's Unit, where the
// Unit's repository holds them, without those another Unit keeps.
func PlaceStandard(in Input, files Tree) Tree {
	if in.StandardFiles == StandardAsRendered {
		return files
	}
	out := Tree{}
	for p, f := range files {
		switch {
		case !model.StandardAtRoot(in.CI, p):
			out[in.Path+"/"+p] = f
		case in.StandardFiles == StandardRootAndFolder:
			out[p] = f
		}
	}
	return out
}

// standardFile is where in's Unit has its Standard's tool file p.
func standardFile(in Input, p string) string {
	if in.StandardFiles == StandardAsRendered {
		return p
	}
	return in.Path + "/" + p
}

// UnitIdentityPath is the .thopus.yaml of the Unit in folder dir.
func UnitIdentityPath(dir string) string {
	if dir == "" {
		return IdentityPath
	}
	return dir + "/" + IdentityPath
}

// RepositoryFiles are the operator's files at a shared repository's root,
// which each later Unit's pull request brings again with the Units it
// names: the root's .thopus.yaml and the GNUmakefile. units are every Unit
// of the repository; scaffoldedFrom are the root's layers as name@ref.
func RepositoryFiles(in Input, units []RepositoryUnit, scaffoldedFrom []string) (Tree, error) {
	units = sortedUnits(units)
	identity, err := Identity{
		Project:        in.Project,
		Problem:        in.Problem,
		Units:          units,
		ScaffoldedFrom: scaffoldedFrom,
		Checks:         scaffoldedChecks(in),
		License:        in.License.ID,
	}.Marshal()
	if err != nil {
		return nil, err
	}
	return Tree{
		IdentityPath:       File{Data: identity},
		SharedMakefilePath: File{Data: []byte(sharedMakefile(units))},
	}, nil
}

// sortedUnits is units by folder, then name, without duplicates.
func sortedUnits(units []RepositoryUnit) []RepositoryUnit {
	out := slices.Clone(units)
	slices.SortFunc(out, func(a, b RepositoryUnit) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return slices.Compact(out)
}

// sharedMakefile is the GNUmakefile of a shared repository holding units.
func sharedMakefile(units []RepositoryUnit) string {
	var b strings.Builder
	b.WriteString(`# Written by thopus, which updates it as Units join this repository.
# This repository holds several Units, each in its own folder with its
# Standard's Makefile. make <target> here runs that Makefile's <target> in
# each Unit's folder, the way CI and agents run make check. UNITS=<names>
# picks some.
`)
	names := make([]string, 0, len(units))
	for _, u := range units {
		names = append(names, u.Name)
	}
	fmt.Fprintf(&b, "UNITS ?= %s\n", strings.Join(names, " "))
	for _, u := range units {
		fmt.Fprintf(&b, "path.%s := %s\n", u.Name, u.Path)
	}
	b.WriteString("ROOT := $(dir $(abspath $(lastword $(MAKEFILE_LIST))))\n")
	for _, u := range units {
		dir := ""
		if u.OwnStandard {
			dir = u.Path + "/"
		}
		fmt.Fprintf(&b, "makefile.%s := $(ROOT)%sMakefile\n", u.Name, dir)
	}
	b.WriteString(`
.DEFAULT_GOAL := help

# Neither makefile is remade by the rule below.
GNUmakefile Makefile: ;

help: FORCE
	@$(MAKE) --no-print-directory -f $(makefile.$(firstword $(UNITS))) help

%: FORCE
	@$(foreach u,$(UNITS),echo "== $(u) ($(path.$(u))): make $@" && \
		$(MAKE) --no-print-directory -C $(path.$(u)) -f $(makefile.$(u)) $@ &&) true

FORCE: ;
`)
	return b.String()
}

// BuildInFolder renders the Unit of in, whose in.Path is not empty, into
// its folder of a shared repository. units are every Unit of the
// repository, this one among them, as the root's files name them after.
// With root, the repository is new and the result is its first commit: the
// root's layer with the Unit's folder. Without, it is what the Unit's pull
// request brings: its folder and the root's .thopus.yaml and GNUmakefile;
// the root's files of the Standard, its AGENTS.md, the dev container and the
// license are on main already, as the first Unit's scaffold wrote them. ScaffoldedFrom lists
// the Unit's own layers, the Standard and Domains among them, as Build does.
func BuildInFolder(in Input, layers []Layer, opts Options, units []RepositoryUnit, root bool) (Result, error) {
	if in.Path == "" {
		return Result{}, fmt.Errorf("unit %s has no folder: Build renders a Unit at its repository's root", in.Unit)
	}
	if err := checkLayers(in, layers); err != nil {
		return Result{}, err
	}
	in.StandardFiles = StandardFolder
	if root {
		in.StandardFiles = StandardRootAndFolder
	}
	units = slices.Clone(units)
	for i := range units {
		if units[i].Name == in.Unit && units[i].Path == in.Path {
			units[i].OwnStandard = in.Standard != ""
		}
	}
	out := Tree{}
	owner := map[string]string{}
	result := Result{Files: out}
	var rootFrom []string
	add := func(p string, f File, layer string) error {
		if first, taken := owner[p]; taken {
			return &ConflictError{Path: p, Owners: [2]string{first, layer}}
		}
		owner[p], out[p] = layer, f
		return nil
	}
	for _, layer := range layers {
		files, err := RenderLayer(in, layer)
		if err != nil {
			return Result{}, err
		}
		result.ScaffoldedFrom = append(result.ScaffoldedFrom, layer.Pinned())
		switch layer.Side {
		case model.SideStandard:
			rootFrom = append(rootFrom, layer.Pinned())
		case model.SideFramework:
			in.FrameworkFiles = files.Paths()
		}
		placed := placeLayer(in, layer.Side, files, root)
		for _, p := range placed.Paths() {
			if err := add(p, placed[p], layer.Name); err != nil {
				return Result{}, err
			}
		}
	}

	id, err := Identity{
		Project:        in.Project,
		Problem:        in.Problem,
		Unit:           in.Unit,
		Type:           in.Type,
		ScaffoldedFrom: result.ScaffoldedFrom,
		Checks:         scaffoldedChecks(in),
		License:        in.License.ID,
		Connectors:     in.Connectors,
		Image:          model.BuildsImage(in.Deployment, in.Framework, in.Type, result.ScaffoldedFrom),
	}.Marshal()
	if err != nil {
		return Result{}, err
	}
	if err := add(UnitIdentityPath(in.Path), File{Data: id}, operatorOwner); err != nil {
		return Result{}, err
	}
	repoFiles, err := RepositoryFiles(in, units, rootFrom)
	if err != nil {
		return Result{}, err
	}
	for _, p := range repoFiles.Paths() {
		if err := add(p, repoFiles[p], operatorOwner); err != nil {
			return Result{}, err
		}
	}
	if !root {
		return result, nil
	}
	if _, ok := out[in.Path+"/"+model.AgentsGuidePath]; ok {
		if err := add(model.AgentsGuidePath, File{Data: []byte(sharedAgentsGuide)}, operatorOwner); err != nil {
			return Result{}, err
		}
	}
	devcontainer, err := assembleDevcontainer(in, layers, opts)
	if err != nil {
		return Result{}, err
	}
	maps.Copy(out, devcontainer)
	if entry, ok := ciEntry(in, out); ok {
		out[in.CI.Entry] = entry
	}
	if in.License.ID != "" {
		text, err := licenseText(in.License)
		if err != nil {
			return Result{}, err
		}
		out[LicensePath] = File{Data: text}
	}
	return result, nil
}

// placeLayer is where the files a layer of side renders land in a shared
// repository. The first Unit's scaffold, root, brings what the root holds once:
// the Deployment's CI files, beside the Standard's own.
func placeLayer(in Input, side string, files Tree, root bool) Tree {
	if side == model.SideStandard {
		return PlaceStandard(in, files)
	}
	out := make(Tree, len(files))
	for p, f := range files {
		ciFile := in.CI.Dir() != "" && strings.HasPrefix(p, in.CI.Dir())
		switch {
		case !ciFile || side != model.SideDeployment:
			out[placeInFolder(in, p)] = f
		case root:
			out[p] = f
		}
	}
	return out
}

// placeInFolder is where a file a Unit's own layer renders at p lands in a
// shared repository: under the Unit's folder, but for its CI system's files,
// which CI reads only at the root: there, a workflow named after the Unit
// too, so each Unit's workflows stand beside the others'.
func placeInFolder(in Input, p string) string {
	dir := in.CI.Dir()
	if dir == "" || !strings.HasPrefix(p, dir) {
		return in.Path + "/" + p
	}
	if workflows := dir + "workflows/"; strings.HasPrefix(p, workflows) && !strings.Contains(p[len(workflows):], "/") {
		return workflows + in.Unit + "-" + path.Base(p)
	}
	return p
}

// SharedRoot reads the root's .thopus.yaml of a shared repository from
// onMain, main's files: an error when there is none, or it is no shared
// repository's of project and problem.
func SharedRoot(onMain Tree, project, problem string) (Identity, error) {
	f, ok := onMain[IdentityPath]
	if !ok {
		return Identity{}, fmt.Errorf("main has no %s", IdentityPath)
	}
	id, err := ParseIdentity(f.Data)
	if err != nil {
		return Identity{}, err
	}
	switch {
	case id.Unit != "":
		return Identity{}, fmt.Errorf("it is Unit %s's own", id.Unit)
	case id.Project != project || id.Problem != problem:
		return Identity{}, fmt.Errorf("it holds the Units of project %s, Problem %s, not of %s, %s",
			id.Project, id.Problem, project, problem)
	}
	return id, nil
}

// ScaffoldPullRequest is the title and description of the pull request
// that brings a later Unit into its folder of a shared repository, which
// the operator merges at once.
func ScaffoldPullRequest(in Input) (title, body string) {
	title = fmt.Sprintf("Scaffold %s in %s/", in.Unit, in.Path)
	body = fmt.Sprintf("thopus scaffolds Unit %s of Problem %s into its folder %s/ of this shared repository, "+
		"and names it in the root's %s and %s. It merges this at once, as it pushes a first commit: "+
		"scaffolding happens once, and CI checks main after it.", in.Unit, in.Problem, in.Path, IdentityPath,
		SharedMakefilePath)
	return title, body
}

// ScaffoldBranch is the branch a later Unit's scaffold pull request comes
// from.
func ScaffoldBranch(unit string) string { return "thopus/scaffold-" + unit }
