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

// Package drawings holds the committed pictures of docs/drawings to their
// sources: browser/draw draws them, in a browser, and refuses a bad one. This
// check needs neither npm nor a browser. Each file the kit writes says what it
// was made of, as hashes, and one of itself.
package drawings

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
	"github.com/JairJosafath/thopus/docs/site/internal/markdown"
)

// Where things are, from the repository's root.
const (
	Dir     = "docs/drawings"
	kit     = "docs/site/browser/draw"
	statics = "docs/site/static"
)

const redraw = "run `go run . draw %s` in docs/site, and commit what it writes"

// stamp is what draw.mjs writes into each file.
type stamp struct {
	Drawing string   `json:"drawing"`
	Of      string   `json:"of"` // the drawing it shows again
	Source  string   `json:"source"`
	Kit     string   `json:"kit"`
	Look    string   `json:"look"` // of the logos and icons in it
	Self    string   `json:"self"`
	Files   []string `json:"files"`
	Art     []string `json:"art"` // the logos and icons

	alt string // the source's, which the kit puts in the picture's title
}

var stampRE = regexp.MustCompile(`\{"drawing":"[^{}]*"art":\[[^\]{}]*\]\}`)

var titleRE = regexp.MustCompile(`<title[^>]*>([^<]*)</title>`)

// A Door is a box of a drawing that leads to a heading of the page: where the
// box is, in percent of the picture.
type Door struct {
	To    string  `json:"to"` // #anchor
	Title string  `json:"title"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
}

var doorsRE = regexp.MustCompile(`<metadata[^>]*\bclass="doors"[^>]*>([^<]*)</metadata>`)

// Doors lists the doors of a picture, none for most.
func Doors(svg []byte) ([]Door, error) {
	m := doorsRE.FindSubmatch(svg)
	if m == nil {
		return nil, nil
	}
	var doors []Door
	if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &doors); err != nil {
		return nil, fmt.Errorf("the doors of a drawing: %w", err)
	}
	return doors, nil
}

// Check looks at every drawing, and at each place in the docs that shows one.
func Check(root string) ([]content.Problem, error) {
	var problems []content.Problem
	problem := func(where, format string, args ...any) {
		problems = append(problems, content.Problem{Where: where, What: fmt.Sprintf(format, args...)})
	}
	files := os.DirFS(root)
	entries, err := fs.ReadDir(files, Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now, err := kitHash(files)
	if err != nil {
		return nil, err
	}
	alts, doors, made := map[string]string{}, map[string][]Door{}, map[string]bool{}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".yaml")
		if !ok {
			continue
		}
		source := Dir + "/" + e.Name()
		made[e.Name()] = true
		data, err := fs.ReadFile(files, source)
		if err != nil {
			return nil, err
		}
		first, what := read(files, name+".svg")
		if what != "" {
			problem(source, "%s.svg %s: "+redraw, name, what, name)
			continue
		}
		alts[Dir+"/"+name+".svg"] = first.alt
		for _, end := range first.Files {
			made[name+end] = true
			if path.Ext(end) == ".svg" {
				picture, err := fs.ReadFile(files, Dir+"/"+name+end)
				if err != nil && !errors.Is(err, fs.ErrNotExist) {
					return nil, err
				}
				found, err := Doors(picture)
				if err != nil {
					return nil, fmt.Errorf("%s%s: %w", name, end, err)
				}
				doors[Dir+"/"+name+".svg"] = append(doors[Dir+"/"+name+".svg"], found...)
			}
			s, what := read(files, name+end)
			if what == "" {
				what = stale(files, s, name, data, now)
			}
			if what != "" {
				problem(source, "%s%s %s: "+redraw, name, end, what, name)
			}
		}
	}
	for _, e := range entries {
		if !made[e.Name()] {
			problem(Dir+"/"+e.Name(), "no drawing has this file: remove it, or write its source, NAME.yaml")
		}
	}
	shown, err := places(files, alts, doors)
	return append(problems, shown...), err
}

// read is the stamp of a file, or what is wrong with the file.
func read(files fs.FS, name string) (stamp, string) {
	var s stamp
	data, err := fs.ReadFile(files, Dir+"/"+name)
	if err != nil {
		return s, "does not exist"
	}
	found := stampRE.Find(data)
	if found == nil || json.Unmarshal(found, &s) != nil {
		return s, "was not made by the kit"
	}
	// The kit hashes the text before the line's end that it adds.
	blank := strings.Replace(strings.TrimSuffix(string(data), "\n"), `"self":"`+s.Self+`"`, `"self":""`, 1)
	if sum([]byte(blank)) != s.Self {
		return s, "was changed by hand"
	}
	if m := titleRE.FindSubmatch(data); m != nil {
		s.alt = words(html.UnescapeString(string(m[1])))
	}
	return s, ""
}

func stale(files fs.FS, s stamp, name string, data []byte, now string) string {
	source := sum(data)
	if s.Of != "" {
		// draw.mjs's rule: a hash of both sources' hashes.
		under, err := fs.ReadFile(files, Dir+"/"+s.Of+".yaml")
		if err != nil {
			return "shows " + s.Of + ", which does not exist"
		}
		source = sum([]byte(source + sum(under)))
	}
	switch {
	case s.Drawing != name:
		return "is the picture of " + s.Drawing
	case s.Source != source:
		if s.Of != "" {
			return "is older than its source, or than that of " + s.Of
		}
		return "is older than its source"
	case s.Kit != now:
		return "was drawn by an older kit (" + kit + ")"
	}
	if look, err := sumOf(files, statics, s.Art); err != nil || look != s.Look {
		return "has an older version of one of its logos and icons"
	}
	return ""
}

// kitHash is draw.mjs's: the scripts that decide what a source looks like.
func kitHash(files fs.FS) (string, error) {
	scripts, err := fs.Glob(files, kit+"/*.js")
	if err != nil {
		return "", err
	}
	var names []string
	for _, script := range scripts {
		if !strings.HasSuffix(script, ".test.js") {
			names = append(names, path.Base(script))
		}
	}
	slices.Sort(names)
	return sumOf(files, kit, names)
}

// sumOf is one hash of several files of a folder, with their names.
func sumOf(files fs.FS, dir string, names []string) (string, error) {
	var all strings.Builder
	for _, name := range names {
		data, err := fs.ReadFile(files, dir+"/"+name)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&all, "%s\x00%s\n", name, sum(data))
	}
	return sum([]byte(all.String())), nil
}

// places looks at the images of every Markdown file of the docs. A drawing's
// alt text is its source's, so that it is written once and is true. Each
// of its doors leads to the heading of the page that has the door's words.
func places(files fs.FS, alts map[string]string, doors map[string][]Door) ([]content.Problem, error) {
	var problems []content.Problem
	err := fs.WalkDir(files, "docs", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && slices.Contains([]string{"docs/plans", "docs/screenshots", "docs/site/browser", "docs/site/_vendor", "docs/site/public"}, name) {
			return fs.SkipDir
		}
		if d.IsDir() || path.Ext(name) != ".md" {
			return nil
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		for _, picture := range markdown.Pictures(data) {
			where := fmt.Sprintf("%s:%d", name, picture.Line)
			alt, drawn := alts[content.Resolve(name, picture.Dest)]
			switch {
			case words(picture.Alt) == "":
				problems = append(problems, content.Problem{Where: where, What: "a picture without a text for who can't see it: ![what it shows](" + picture.Dest + ")"})
			case drawn && words(picture.Alt) != alt:
				problems = append(problems, content.Problem{Where: where, What: "the alt text is not the drawing's own: make it ![" + alt + "](" + picture.Dest + ")"})
			}
			said := map[string]bool{}
			for _, door := range doors[content.Resolve(name, picture.Dest)] {
				id, what := strings.TrimPrefix(door.To, "#"), ""
				switch {
				case !markdown.Anchors(data)[id]:
					what = fmt.Sprintf("the drawing's box %q leads to %s, and this page has no such heading", door.Title, door.To)
				case !markdown.Anchors([]byte("# " + door.Title))[id]:
					what = fmt.Sprintf("the drawing's box %q leads to %s: give it the words of that heading", door.Title, door.To)
				}
				if what != "" && !said[what] {
					said[what] = true
					problems = append(problems, content.Problem{Where: where, What: what})
				}
			}
		}
		return nil
	})
	return problems, err
}

func words(s string) string { return strings.Join(strings.Fields(s), " ") }

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// Script is the program that draws, for the command that runs it.
func Script(root string) string { return filepath.Join(root, kit, "draw.mjs") }
