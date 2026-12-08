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
	"slices"
	"strings"
	"testing"

	"github.com/JairJosafath/thopus/internal/model"
)

// roleGuideSize bounds each of the newer role guides, rendered: short enough
// that the prompt that quotes it stays small, long enough to say what the
// role needs to know of the stack (#546, recommendation 6).
const (
	minRoleGuideBytes = 1024
	maxRoleGuideBytes = 3 * 1024
)

// stackRoleGuides are the guides each guided Standard writes beside the
// implementer's and the reviewer's, one per role the operator runs, each
// under the heading it starts with (#554).
var stackRoleGuides = []struct{ path, heading string }{
	{"docs/agents/triager.md", "# Triager guide\n"},
	{"docs/agents/verifier.md", "# Verifier guide\n"},
	{"docs/agents/spec-writer.md", "# Spec writer guide\n"},
	{"docs/agents/spec-reviewer.md", "# Spec reviewer guide\n"},
}

// Every guided Standard, with every Framework it is rendered with, writes a
// guide for the triager, the verifier, the spec writer and the spec reviewer:
// written by the Standard, 1-3 KB, under its heading, naming the Unit, with
// no template text left and no Framework's text for another (#554). The
// verifier's says how to start the Unit, since no Standard has a
// `make verify`.
func TestStandardsWriteEveryRoleGuide(t *testing.T) {
	t.Parallel()
	for _, standard := range guidedStandards {
		var combos []int
		for i, c := range templateCombos {
			if slices.Contains(c.layers, side{model.SideStandard, standard}) {
				combos = append(combos, i)
			}
		}
		if len(combos) == 0 {
			t.Fatalf("no row of templateCombos picks %s", standard)
		}
		for _, i := range combos {
			c := templateCombos[i]
			t.Run(standard+"/"+c.name, func(t *testing.T) {
				t.Parallel()
				layers, result := renderCombo(t, c.typ, c.layers)
				for _, g := range stackRoleGuides {
					file, ok := result.Files[g.path]
					if !ok {
						t.Errorf("%s writes no %s", standard, g.path)
						continue
					}
					if owner := ownerOf(layers, g.path); owner != standard {
						t.Errorf("%s is written by %s, want the Standard %s", g.path, owner, standard)
					}
					text := string(file.Data)
					if n := len(file.Data); n < minRoleGuideBytes || n > maxRoleGuideBytes {
						t.Errorf("%s is %d bytes, want %d to %d:\n%s", g.path, n, minRoleGuideBytes,
							maxRoleGuideBytes, text)
					}
					if !strings.HasPrefix(text, g.heading) {
						t.Errorf("%s doesn't start with %q:\n%s", g.path, g.heading, text)
					}
					if !strings.Contains(text, "`sample-app`") {
						t.Errorf("%s doesn't name the Unit:\n%s", g.path, text)
					}
					for _, stray := range []string{"{{", "}}", "<no value>", "\n\n\n"} {
						if strings.Contains(text, stray) {
							t.Errorf("%s has %q:\n%s", g.path, stray, text)
						}
					}
				}
				if verifier := string(result.Files["docs/agents/verifier.md"].Data); !strings.Contains(verifier,
					"## Start it") {
					t.Errorf("the verifier's guide doesn't say how to start the Unit:\n%s", verifier)
				}
			})
		}
	}
}
