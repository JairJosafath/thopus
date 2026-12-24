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

// Package releases makes the page that leads to the release notes. They are on
// GitHub: written when a release is made, after the version's own files, so no
// build of the site from those files can have them.
package releases

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/versions"
)

const (
	notes   = "https://github.com/JairJosafath/thopus/releases"
	upgrade = "docs/install/upgrade.md"
)

// Generator is the page.
type Generator struct{}

// Name implements generate.Generator.
func (Generator) Name() string { return "releases" }

// Pages implements generate.Generator.
func (Generator) Pages(v generate.Version) ([]generate.Page, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "What each release of thopus added, changed and fixed is on GitHub, the newest first:\n"+
		"**[Releases of thopus](%s)**.\n\n", notes)
	if versions.IsRelease(v.Ref) {
		fmt.Fprintf(&b, "These docs are of [%[1]s](%[2]s/tag/%[1]s).\n", v.Ref, notes)
	} else {
		b.WriteString("These docs are of the main branch, and also tell of changes that no release has yet.\n")
	}
	// The headings and the mark are those of hack/release-notes.sh.
	b.WriteString(`
## What the notes have

| Heading | What is under it |
| --- | --- |
| Added | What is new |
| Changed | What works in another way. A change that breaks something is marked **Breaking** |
| Deprecated | What still works, and will go |
| Removed | What is gone |
| Fixed | What was wrong |
| Security | Repairs of weaknesses, and other changes for security |

A heading without changes is left out, and so are changes that touch only the docs or the project's own tools.
Below the list are the names of the release's images and the commands that install it.

## Before you upgrade

Read the notes of every release between yours and the new one, not only of the last. Look under *Changed* for
**Breaking**.
`)
	if _, err := fs.Stat(v.Files, upgrade); err == nil {
		fmt.Fprintf(&b, "[Upgrade](/%s) lists the releases that no install can upgrade past, and has the steps.\n", upgrade)
	}
	b.WriteString(`
## Hear of a new release

On [the repository's page](https://github.com/JairJosafath/thopus), signed in to GitHub, choose **Watch**,
**Custom** and **Releases**.
`)
	return []generate.Page{{
		Slug: "release-notes", Title: "Release notes",
		Description: "What each release added, changed, fixed or broke, and what to read before you upgrade.",
		Body:        b.String(),
	}}, nil
}
