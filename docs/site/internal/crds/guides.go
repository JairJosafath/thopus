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

package crds

import (
	"errors"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/JairJosafath/thopus/docs/site/internal/content"
	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/markdown"
)

const mostGuides = 6

// glossary links to every kind, and is a guide to none.
const glossary = "docs/concepts/glossary.md"

// first are the sections whose guides a page names before those of others.
var first = []string{"get-started", "guides"}

var manifest = regexp.MustCompile(`(?m)^\s*apiVersion: factory\.thopus\.io/\S+\n\s*kind: (\w+)`)

// applied is a file or a folder of samples in a command.
var applied = regexp.MustCompile(samples + `/[\w./-]+`)

// readGuides finds the guides to each kind: those with a manifest of it, in a
// block of YAML, in what a command reads or in a sample that one applies, and
// those that link to its file.
func readGuides(v generate.Version, crds map[string]*CRD) (map[string][]string, error) {
	found := map[string][]string{}
	add := func(kind string, guide generate.Guide) {
		if len(found[kind]) < mostGuides && !slices.Contains(found[kind], guide.File) {
			found[kind] = append(found[kind], guide.File)
		}
	}
	order := slices.Clone(v.Guides)
	slices.SortStableFunc(order, func(a, b generate.Guide) int { return rank(a) - rank(b) })
	for _, guide := range order {
		if guide.File == glossary {
			continue
		}
		b, err := fs.ReadFile(v.Files, guide.File)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, block := range markdown.CodeBlocks(b) {
			texts := []string{block.Text}
			for _, name := range applied.FindAllString(block.Text, -1) {
				texts = append(texts, readSample(v.Files, path.Clean(name)))
			}
			for _, m := range manifest.FindAllStringSubmatch(strings.Join(texts, "\n"), -1) {
				add(m[1], guide)
			}
		}
		for _, link := range markdown.Links(b) {
			file, _, _ := strings.Cut(link.Dest, "#")
			if crd := crds[content.Resolve(guide.File, file)]; crd != nil {
				add(crd.Spec.Names.Kind, guide)
			}
		}
	}
	return found, nil
}

// readSample is the YAML of a sample, or of a folder of them. It is empty for
// one that isn't there.
func readSample(files fs.FS, name string) string {
	var b strings.Builder
	_ = fs.WalkDir(files, name, func(file string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && path.Ext(file) == ".yaml" {
			if text, err := fs.ReadFile(files, file); err == nil {
				b.WriteString("\n" + string(text))
			}
		}
		return nil
	})
	return b.String()
}

func rank(g generate.Guide) int {
	if i := slices.Index(first, g.Section); i >= 0 {
		return i
	}
	return len(first)
}
