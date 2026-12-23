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
	"slices"
	"strings"
	"time"
)

// A Unit's place: the repository its code lives in and the folder of it, ""
// for the root (docs/plans/done/ontology.md, step 2; #270). Units that share a
// repository each have a folder, none inside another's, and one stack: the
// same Problem, GitProvider, Standard and Deployment, as the repository has
// one CI and one branch rule.

// Reasons a Unit can't have its place.
const (
	// PlaceOverlaps: the Unit's folder is, holds or is inside the folder of
	// a Unit that took the repository first.
	PlaceOverlaps = "PlaceOverlaps"
	// StackDiffers: the Unit shares a repository with a Unit that took it
	// first, and names another Problem, GitProvider, Standard or Deployment.
	StackDiffers = "StackDiffers"
)

// PlacedUnit is a Unit as its place's rules read it.
type PlacedUnit struct {
	Name       string
	Repository string
	// Path is the Unit's folder, "" for the repository's root.
	Path string
	// Scaffolded says the Unit is scaffolded into its place; a scaffolded
	// Unit took its repository before every Unit that is not.
	Scaffolded bool
	// Created orders the Units of a repository otherwise: the first keeps it.
	Created time.Time
	// The stack every Unit of a repository shares.
	Problem, GitProvider, Standard, Deployment string
}

// before says u took its repository before o: scaffolded where o is not,
// else created earlier, or at the same second with a name that sorts first.
func (u PlacedUnit) before(o PlacedUnit) bool {
	if u.Scaffolded != o.Scaffolded {
		return u.Scaffolded
	}
	if !u.Created.Equal(o.Created) {
		return u.Created.Before(o.Created)
	}
	return u.Name < o.Name
}

// TookFirst says a took its repository before b.
func TookFirst(a, b PlacedUnit) bool { return a.before(b) }

// PlaceConflict is why self can't have its place, given the other Units of
// its namespace: a reason, PlaceOverlaps or StackDiffers, and a message
// naming both Units; "" when it can. Only a Unit that took the repository
// before self counts, so the first keeps its place and the later one fails.
func PlaceConflict(self PlacedUnit, others []PlacedUnit) (reason, message string) {
	var earlier []PlacedUnit
	for _, o := range others {
		if o.Name != self.Name && o.Repository == self.Repository && o.before(self) {
			earlier = append(earlier, o)
		}
	}
	slices.SortFunc(earlier, func(a, b PlacedUnit) int {
		if a.before(b) {
			return -1
		}
		return 1
	})
	for _, o := range earlier {
		if placesOverlap(self.Path, o.Path) {
			return PlaceOverlaps, fmt.Sprintf("Unit %s's place %s overlaps Unit %s's place %s in repository %s, "+
				"which it took first: units that share a repository each need a folder, none inside another's",
				self.Name, placeName(self.Path), o.Name, placeName(o.Path), self.Repository)
		}
	}
	for _, o := range earlier {
		if what := stackDifference(self, o); what != "" {
			return StackDiffers, fmt.Sprintf("Unit %s shares repository %s with Unit %s, which took it first, "+
				"and %s: units that share a repository share one stack",
				self.Name, self.Repository, o.Name, what)
		}
	}
	return "", ""
}

// WaitsFor names the Unit sharing self's repository that took it first and
// is not scaffolded yet, "" when there is none: a later Unit's scaffold
// waits for it, so the first Unit makes the repository and the others
// join it in the order they took it. A Unit at a repository's root waits
// for none, and others that can't have their place are left out by the
// caller.
func WaitsFor(self PlacedUnit, others []PlacedUnit) string {
	first := ""
	var at PlacedUnit
	for _, o := range others {
		if o.Name == self.Name || o.Repository != self.Repository || o.Scaffolded || !o.before(self) {
			continue
		}
		if first == "" || o.before(at) {
			first, at = o.Name, o
		}
	}
	return first
}

// placeName is how a message names a folder of a repository.
func placeName(path string) string {
	if path == "" {
		return "the root"
	}
	return "folder " + path
}

// placesOverlap says two folders of one repository are equal, or one holds
// the other; the root, "", holds every folder.
func placesOverlap(a, b string) bool {
	if a == "" || b == "" {
		return true
	}
	return FoldersOverlap(a, b)
}

// stackDifference says how a's stack differs from b's, "" when it doesn't.
func stackDifference(a, b PlacedUnit) string {
	for _, d := range []struct{ what, a, b string }{
		{KindProblem, a.Problem, b.Problem},
		{"GitProvider", a.GitProvider, b.GitProvider},
		{"Standard", a.Standard, b.Standard},
		{"Deployment", a.Deployment, b.Deployment},
	} {
		if d.a != d.b {
			return fmt.Sprintf("names %s %s where %s names %s", d.what, orNone(d.a), b.Name, orNone(d.b))
		}
	}
	return ""
}

// sharedStandardPaths are a Standard's files that a shared repository keeps
// at its root, once for its Units, besides the CI system's: what an agent's
// harness reads only there.
var sharedStandardPaths = []string{".thopus.yaml", ".claude/", "CLAUDE.md", ".mcp.json"}

// FolderProtectedPaths are the paths no agent changes in the folder of a Unit
// that shares its repository, whatever its Standard protects: those it can't
// change at the root and the style guides, all of which were out of its reach
// while they rendered there (#660).
func FolderProtectedPaths() []string { return append(slices.Clone(AgentNeverPaths), "docs/style/") }

// StandardAtRoot reports whether a shared repository keeps its Standard's
// file, or protected path, p at its root. Every other one is in each Unit's
// folder: the Makefile, the linters' settings and code such as a CDK app's,
// where its tools run and look for them (#659), and the agents' guides, which
// differ by Framework (#660).
func StandardAtRoot(ci CI, p string) bool {
	return coveredByAny(sharedStandardPaths, p) || coveredByAny(ci.ProtectedPaths, p)
}

// UnitTagPrefix is what goes before the version in a Unit's release tags:
// "<path>/" for a Unit in a folder, Go's tags for a module in a folder, and
// nothing for a Unit at its repository's root.
func UnitTagPrefix(path string) string {
	if path == "" {
		return ""
	}
	return path + "/"
}

// UnitTag is the tag of a Unit's release version, such as v1.2.0, for the
// Unit in folder path.
func UnitTag(path, version string) string { return UnitTagPrefix(path) + version }

// UnitTagVersion is the version of a Unit's release tag, and whether tag is
// one of the Unit in folder path: services/orders/v1.2.0 is v1.2.0 of the
// Unit in services/orders, and of no other.
func UnitTagVersion(path, tag string) (string, bool) {
	version, ok := strings.CutPrefix(tag, UnitTagPrefix(path))
	if !ok || strings.Contains(version, "/") {
		return "", false
	}
	return version, true
}

// UnitReleaseTags is the pattern of the release tags of the Unit in folder
// path, which only the operator may push: ReleaseTags under its prefix.
func UnitReleaseTags(path string) string { return UnitTagPrefix(path) + ReleaseTags }

// LabelUnitPrefix starts the label an issue for one Unit of a shared
// repository carries: unit/<name>.
const LabelUnitPrefix = "unit/"

// UnitLabel is the label of the issues of the Unit named name in a shared
// repository; its Crew takes only those.
func UnitLabel(name string) string { return LabelUnitPrefix + name }

// unitLabelColor is the colour of the unit/<name> labels.
const unitLabelColor = "#bfd4f2"

// UnitIssueLabel is the label of the Unit named name's issues in a shared
// repository, for the Git host. It is not exclusive: an issue may be two
// Units' work.
func UnitIssueLabel(name string) IssueLabel {
	return IssueLabel{UnitLabel(name), unitLabelColor, "An issue of Unit " + name +
		", which shares this repository: its Crew takes only these", false}
}

// IssueUnits are the Units an issue's labels name.
func IssueUnits(labels []string) []string {
	var out []string
	for _, l := range labels {
		if name, ok := strings.CutPrefix(l, LabelUnitPrefix); ok && name != "" {
			out = append(out, name)
		}
	}
	return out
}

// ForUnit says a Crew of the Unit unit takes an issue with labels: in a
// repository of its own every issue is the Unit's; in a shared one, shared,
// only those labelled unit/<unit>.
func ForUnit(unit string, shared bool, labels []string) bool {
	return !shared || slices.Contains(labels, UnitLabel(unit))
}

// OutsidePlace are the changed paths outside the folder path, the fence of an
// agent working a Unit in a folder of a shared repository: it may change only
// files under its folder, besides the paths allowed, which a Standard change
// allows. A Unit at the root has no such fence.
func OutsidePlace(changed []string, path string, allowed []string) []string {
	if path == "" {
		return nil
	}
	var out []string
	for _, p := range changed {
		if !strings.HasPrefix(p, path+"/") && !coveredByAny(allowed, p) {
			out = append(out, p)
		}
	}
	return out
}

// PlaceRefusal is a round's error when the change touches files outside the
// Unit's folder.
func PlaceRefusal(outside []string, path string) string {
	return fmt.Sprintf("%sthe change touches %s, outside %s/, the folder of the Unit this Task works on; "+
		"another Unit's folder and the repository's root are not this Task's to change",
		ScopePrefix, strings.Join(outside, ", "), path)
}

// UnitsAtPaths are the Units a change touches, by the paths it changes: each
// Unit whose folder holds one of them. A path at the root, outside every
// folder, touches every Unit, as the root holds what they share.
func UnitsAtPaths(units map[string]string, paths []string) []string {
	var out []string
	for name, folder := range units {
		for _, p := range paths {
			if folder == "" || strings.HasPrefix(p, folder+"/") || !insideAny(units, p) {
				out = append(out, name)
				break
			}
		}
	}
	slices.Sort(out)
	return out
}

// insideAny says p is inside one Unit's folder.
func insideAny(units map[string]string, p string) bool {
	for _, folder := range units {
		if folder != "" && strings.HasPrefix(p, folder+"/") {
			return true
		}
	}
	return false
}
