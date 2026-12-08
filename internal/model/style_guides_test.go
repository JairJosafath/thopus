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
	"slices"
	"testing"
)

// StyleGuides names the style files of AGENTS.md's "Style guides" list, in
// its order, without the sources and without what other sections name
// (#555).
func TestStyleGuides(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, agents string
		want         []string
	}{
		{"none", "", nil},
		{"no section", "# Rules\n\n## Workflow\n\n- read `docs/style/go.md`\n", nil},
		{"ts react", "# Rules\n\n## Lints\n\n- see `docs/style/typescript.md` here\n\n## Style guides\n\n" +
			"Offline digests (read the one for what you are touching):\n\n" +
			"- `docs/style/typescript.md`: Google's TypeScript style\n  and `docs/style/node.md` wrapped\n" +
			"- `docs/style/react.md`: components\n- `docs/style/principles.md`: principles\n" +
			"- `docs/style/SOURCES.md`: every source URL\n\nOnline: `docs/style/vscode.md`\n\n## Next\n\n" +
			"- `docs/style/vscode.md`\n",
			[]string{"docs/style/typescript.md", "docs/style/react.md", "docs/style/principles.md"}},
		{"aws go, twice", "## Style guides\r\n\r\n- `docs/style/go.md`: Go\r\n- `docs/style/typescript.md`: CDK\r\n" +
			"- `docs/style/aws.md`: Lambda\n- `docs/well-architected.md`: pillars\n- `docs/style/go.md` again\n",
			[]string{"docs/style/go.md", "docs/style/typescript.md", "docs/style/aws.md"}},
	}
	for _, c := range cases {
		if got := StyleGuides(c.agents); !slices.Equal(got, c.want) {
			t.Errorf("%s: StyleGuides() = %q, want %q", c.name, got, c.want)
		}
	}
}
