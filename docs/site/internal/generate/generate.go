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

// Package generate is how a program adds pages to the site that nobody
// writes by hand: a reference made from the version's own files.
//
// A generator is registered in main.go and given its place by a line in a
// navigation file (docs/site/nav):
//
//   - generated: resources
//
// The build then calls it once for each version, with that version's files, so
// the reference for v0.33 comes from what v0.33 shipped. A version that lacks
// the files returns no pages, and the line in the navigation then shows
// nothing. A generator that no navigation file names fails the build of next.
package generate

import "io/fs"

// Generator makes pages for one version.
type Generator interface {
	// Name is what a navigation file calls it.
	Name() string
	// Pages returns the pages in the order of the menu. The same version must
	// give the same pages each time.
	Pages(v Version) ([]Page, error)
}

// Version is what a generator makes pages of.
type Version struct {
	Name  string // as the version menu has it: next, or v0.33
	Ref   string // the tag or branch, as in a link to GitHub
	Files fs.FS  // the repository at that version, from its root
	// Guides are what the navigation lists, in its order. A version may lack
	// the file of one.
	Guides []Guide
}

// Guide is a guide of the navigation.
type Guide struct {
	File    string // from the repository's root
	Section string // the first part of its section's addresses, such as get-started
}

// Page is a generated page.
type Page struct {
	// Slug is the last part of the address, after the section's:
	// "resources/crew" in the section reference is /reference/resources/crew/.
	Slug string
	// Title is the page's heading, in plain text. Menu is its shorter title
	// in the menu, when it needs one.
	Title, Menu string
	// Description is a sentence for search engines, llms.txt and the page of
	// the section.
	Description string
	// Body is GitHub's Markdown without the title. It holds no HTML: write
	// <name> as &lt;name&gt; or in backticks. A heading takes an id of its
	// own with {#id} at its end. A message about the page, "generated
	// NAME/SLUG:7: ...", counts lines from the first of Body.
	//
	// Links are those of a file in the repository: relative to Source's
	// folder, or from the root with a slash in front. The build checks them
	// and leads each one to the page that stands for the file, or to the file
	// on GitHub. So a page links to another generated page by a file that one
	// stands for: [Crew](/config/crd/bases/factory.thopus.io_crews.yaml#spec).
	Body string
	// Source is the file the page is made from, from the repository's root.
	// "View source" leads there.
	Source string
	// StandsFor lists the files of the repository that this page explains. A
	// link to one of them, from a guide or another generated page, leads here
	// instead of to GitHub. Two pages can't stand for one file.
	StandsFor []string
	// Folded is the ids of the headings of the second level that have many
	// below them, which the site shows only once a reader opens them. The text
	// right under such a heading, best with a table that leads to what is
	// folded, stays in view. The page's Markdown is the same.
	Folded []string
}

// Check looks for what is wrong in the pages of a version, besides the links
// and the HTML that the build itself looks at. It is called once for a version
// and returns what is called for each page's Markdown, guides and generated
// pages alike. Like every problem, what it finds fails the build of next; the
// pages of a tag aren't checked.
type Check func(v Version) (func(body string) []Fault, error)

// Fault is what a Check found on a line of the Markdown.
type Fault struct {
	Line int
	What string
}
