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

// Package versions picks the releases that the site has docs for.
package versions

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

// The two versions that are not a release's own.
const (
	Next   = "next"   // the branch that is not released yet
	Latest = "latest" // the newest release, under an address that never changes
)

// Version is one build of the docs.
type Version struct {
	Folder string // its folder on the site: next, latest or v0.33
	Name   string // what the version menu calls it
	Tag    string // the release's tag, "" for next
	Newest bool   // of the newest release: latest, and the folder of its minor
}

// Minor is a release line such as v0.33.
type Minor struct{ Major, Minor int }

func (m Minor) String() string { return fmt.Sprintf("v%d.%d", m.Major, m.Minor) }

func (m Minor) compare(o Minor) int {
	return cmp.Or(cmp.Compare(m.Major, o.Major), cmp.Compare(m.Minor, o.Minor))
}

var (
	minorRE   = regexp.MustCompile(`^v(\d+)\.(\d+)$`)
	releaseRE = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)
)

// ParseMinor reads a release line such as v0.33.
func ParseMinor(s string) (Minor, bool) {
	m := minorRE.FindStringSubmatch(s)
	if m == nil {
		return Minor{}, false
	}
	return Minor{number(m[1]), number(m[2])}, true
}

// IsRelease reports whether tag names a release. A pre-release is none.
func IsRelease(tag string) bool { return releaseRE.MatchString(tag) }

type release struct {
	Minor
	patch int
	tag   string
}

// Pick returns the versions to build, next first and then from the newest
// down, and the tags of the older minors, each minor by its newest patch. Of
// releases it takes the ones named vX.Y.Z: a pre-release is no release.
func Pick(releases []string, keep int, oldest Minor) (built []Version, older []string) {
	var rs []release
	for _, tag := range releases {
		if m := releaseRE.FindStringSubmatch(tag); m != nil {
			rs = append(rs, release{Minor{number(m[1]), number(m[2])}, number(m[3]), tag})
		}
	}
	slices.SortFunc(rs, func(a, b release) int {
		return cmp.Or(b.compare(a.Minor), cmp.Compare(b.patch, a.patch))
	})
	rs = slices.CompactFunc(rs, func(a, b release) bool { return a.Minor == b.Minor })

	built = []Version{{Folder: Next, Name: Next}}
	for i, r := range rs {
		if i >= keep || r.compare(oldest) < 0 {
			older = append(older, r.tag)
			continue
		}
		if i == 0 {
			built = append(built, Version{Folder: Latest, Name: r.String() + " (latest)", Tag: r.tag, Newest: true})
		}
		built = append(built, Version{Folder: r.String(), Name: r.String(), Tag: r.tag, Newest: i == 0})
	}
	return built, older
}

func number(s string) int {
	n, _ := strconv.Atoi(s) // the expressions let only digits through
	return n
}
