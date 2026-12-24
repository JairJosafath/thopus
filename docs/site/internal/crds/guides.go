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
	"regexp"
	"slices"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/markdown"
)

const mostGuides = 6

// first are the sections whose guides a page names before those of others.
var first = []string{"get-started", "guides"}

var manifest = regexp.MustCompile(`(?m)^\s*apiVersion: factory\.thopus\.io/\S+\n\s*kind: (\w+)`)

// readGuides finds the guides with a manifest of each kind, in a block of YAML
// or in what a command reads.
func readGuides(v generate.Version) (map[string][]string, error) {
	found := map[string][]string{}
	order := slices.Clone(v.Guides)
	slices.SortStableFunc(order, func(a, b generate.Guide) int { return rank(a) - rank(b) })
	for _, guide := range order {
		b, err := fs.ReadFile(v.Files, guide.File)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, block := range markdown.CodeBlocks(b) {
			for _, m := range manifest.FindAllStringSubmatch(block.Text, -1) {
				if kind := m[1]; len(found[kind]) < mostGuides && !slices.Contains(found[kind], guide.File) {
					found[kind] = append(found[kind], guide.File)
				}
			}
		}
	}
	return found, nil
}

func rank(g generate.Guide) int {
	if i := slices.Index(first, g.Section); i >= 0 {
		return i
	}
	return len(first)
}
