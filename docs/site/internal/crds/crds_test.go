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
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JairJosafath/thopus/docs/site/internal/generate"
)

const crew = `
spec:
  group: factory.thopus.io
  names: {kind: Crew, plural: crews}
  versions:
    - name: v1beta1
      served: true
      schema:
        openAPIV3Schema:
          type: object
          properties:
            metadata: {type: object, properties: {generation: {type: integer, maximum: 9}}}
            status: {type: object, properties: {rounds: {type: integer, maximum: 9, description: rounds is the count. More.}, last: {type: string}}}
            spec:
              type: object
              required: [parts, type, unitRef]
              properties:
                type: {type: string, description: type is its shape. More., maxLength: 9}
                unitRef:
                  type: object
                  description: unitRef names the Unit (docs/plans/x.md, step 2). More.
                  required: [name]
                  properties: {name: {type: string, description: name of the object.}}
                optional: {type: object, required: [inner], properties: {inner: {type: string}}}
                parts:
                  type: array
                  minItems: 1
                  maxItems: 4
                  items:
                    type: object
                    required: [size]
                    properties:
                      size: {type: integer, minimum: 1, default: 2, description: "size is a | b."}
                      count: {type: integer, minimum: 1}
                parallel: {type: integer, minimum: 1, maximum: 5, default: 1, description: parallel is how many.}
                least: {type: number, minimum: 1.5}
                labels: {type: object, maxProperties: 8, additionalProperties: {type: string}}
                counts: {type: object, additionalProperties: {type: integer, maximum: 7}}
                prompts:
                  type: array
                  maxItems: 51
                  items: {type: string}
                  x-kubernetes-validations: [{rule: "size(self)\n<= 50", message: at most 50}]
                tolerations:
                  type: array
                  maxItems: 9
                  items: {type: object, properties: {effect: {}, key: {}, operator: {}, tolerationSeconds: {type: integer, minimum: 3}, value: {}}}
                types: {type: array, minItems: 1, items: {type: string}}
                preset: {type: string, default: "7"}
`

func pages(t *testing.T, g generate.Generator, files map[string]string, guides ...generate.Guide) []generate.Page {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, text := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(text)}
	}
	made, err := g.Pages(generate.Version{Files: fsys, Guides: guides})
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func TestLimits(t *testing.T) {
	t.Parallel()
	made := pages(t, Limits{}, map[string]string{
		Dir + "/crews.yaml":    crew,
		Dir + "/projects.yaml": "spec: {names: {kind: Project}, versions: [{name: v1beta1, served: true}]}", // without numbers
	})
	if len(made) != 1 || made[0].Slug != "limits" {
		t.Fatalf("the pages are %+v", made)
	}
	_, table, _ := strings.Cut(made[0].Body, "\n## ")
	const link = "](/" + Dir + "/crews.yaml#spec-"
	want := "Crew {#crew}\n\n| Field | Default | Range | What it is |\n| --- | --- | --- | --- |\n" +
		"| [`spec.counts.<name>`" + link + "counts) |  | at most 7 |  |\n" +
		"| [`spec.labels`" + link + "labels) |  | at most 8 entries |  |\n" +
		"| [`spec.least`" + link + "least) |  | at least 1.5 |  |\n" +
		"| [`spec.parallel`" + link + "parallel) | 1 | from 1 to 5 | parallel is how many. |\n" +
		"| [`spec.parts`" + link + "parts) |  | 1 to 4 items |  |\n" +
		"| [`spec.parts[].count`" + link + "parts-count) |  | at least 1 |  |\n" +
		"| [`spec.parts[].size`" + link + "parts-size) | 2 | at least 1 | size is a \\| b. |\n" +
		// The schema has room for 51, and a rule for 50.
		"| [`spec.prompts`" + link + "prompts) |  | at most 50 items |  |\n" +
		// Kubernetes' own type, without a row for its tolerationSeconds.
		"| [`spec.tolerations`" + link + "tolerations) |  | at most 9 items |  |\n" +
		"| [`spec.types`" + link + "types) |  | at least 1 item |  |\n"
	if table != want {
		t.Errorf("the table is\n%s\nwant\n%s", table, want)
	}
}

// A version from before the custom resources has none of their pages.
func TestLimitsOfNothing(t *testing.T) {
	t.Parallel()
	if made := pages(t, Limits{}, map[string]string{"go.mod": ""}); made != nil {
		t.Errorf("the pages are %+v", made)
	}
}

func TestResourcePage(t *testing.T) {
	t.Parallel()
	const manifest = "# A\n\n```yaml\napiVersion: factory.thopus.io/v1beta1\nkind: Crew\n```\n"
	files := map[string]string{
		Dir + "/crews.yaml": crew, "go.mod": "require (\n\tk8s.io/api v0.37.0\n)\n",
		"docs/other.md": "# Other\n\n`kind: Crew`\n",
	}
	names := []string{"concepts/1", "guides/1", "guides/2", "guides/3", "guides/4", "guides/5", "get-started/1"}
	guides := make([]generate.Guide, len(names), len(names)+3)
	for i, name := range names {
		files["docs/"+name+".md"] = manifest
		section, _, _ := strings.Cut(name, "/")
		guides[i] = generate.Guide{File: "docs/" + name + ".md", Section: section}
	}
	guides = append(guides, generate.Guide{File: "docs/other.md", Section: "guides"}, generate.Guide{File: "docs/gone.md", Section: "guides"})
	files["docs/guides/4.md"] = "# A\n\n```sh\nkubectl apply -k config/samples/app\nkubectl apply -f config/samples/gone.yaml\n```\n"
	files["config/samples/app/crew.yaml"] = "apiVersion: factory.thopus.io/v1beta1\nkind: Crew\n"
	files["docs/guides/3.md"] = "# A\n\nA [Crew](../../" + Dir + "/crews.yaml#spec-parallel).\n"
	guides = append(guides, generate.Guide{File: glossary, Section: "get-started"})
	files[glossary] = files["docs/guides/3.md"]
	files["docs/guides/2.md"] = "# A\n\n```sh\nkubectl apply -f - <<'EOF'\napiVersion: factory.thopus.io/v1beta1\nkind: Crew\nEOF\n```\n"
	body := pages(t, Generator{}, files, guides...)[0].Body

	var links []string
	for line := range strings.Lines(section(t, body, "guides")) {
		if _, link, ok := strings.Cut(line, "](/docs/"); ok {
			links = append(links, strings.TrimSuffix(link, ".md)\n"))
		}
	}
	if want := []string{"get-started/1", "guides/1", "guides/2", "guides/3", "guides/4", "guides/5"}; !slices.Equal(links, want) {
		t.Errorf("the guides are %q, want %q", links, want)
	}

	// The shape of a field in the table, and no column for defaults without one.
	for part, want := range map[string]string{
		"spec":   "| Field | Type | Default | What it is |\n| --- | --- | --- | --- |\n| [`counts`]",
		"status": "| Field | Type | What it is |\n| --- | --- | --- |\n| [`last`](#status-last) | string |  |\n| [`rounds`](#status-rounds) | integer | rounds is the count. |\n",
	} {
		if text := section(t, body, part); !strings.Contains(text, want) {
			t.Errorf("the table of %s is\n%s\nwant\n%s", part, text, want)
		}
	}
	if row := "| [`parallel`](#spec-parallel) | integer | `1` | parallel is how many. |\n"; !strings.Contains(body, row) {
		t.Errorf("the table of spec lacks %s", row)
	}

	_, table, _ := strings.Cut(section(t, body, "required"), "| --- | --- | --- |\n")
	want := "| [`spec.parts[].size`](#spec-parts-size) | integer | size is a \\| b. |\n" +
		"| [`spec.type`](#spec-type) | string | type is its shape. |\n" +
		"| [`spec.unitRef.name`](#spec-unitref-name) | string | unitRef names the Unit. |\n\n"
	if table != want {
		t.Errorf("the required fields are\n%s\nwant\n%s", table, want)
	}
}

// The glossary says what a kind is, in the place of its comment's first
// sentence, which speaks to who works on the code.
func TestDefinition(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"go.mod": "require (\n\tk8s.io/api v0.37.0\n)\n",
		Dir + "/crews.yaml": strings.Replace(crew, "          type: object\n",
			"          type: object\n          description: |-\n            Crew is a type of\n            ours. It has a Unit (docs/plans/x.md).\n\n            And more.\n", 1),
	}
	page := pages(t, Generator{}, files)[0]
	if page.Description != "Crew is a type of ours." || !strings.HasPrefix(page.Body, "Crew is a type of ours. It has a Unit.\n\nAnd more.\n\n| Property |") {
		t.Errorf("without a glossary the page is %q:\n%s", page.Description, page.Body)
	}
	files[glossary] = "# Glossary\n\n## Kinds\n\n### Crew\n\nThe [Agents](#agent) of\none app. See [Crews](crews.md#who).\n[Fields](../../x.yaml).\n\n## Words\n\n### Agent\n\nNo kind.\n"
	page = pages(t, Generator{}, files)[0]
	if page.Description != "The Agents of one app." || !slices.Equal(page.Folded, []string{"status"}) {
		t.Errorf("the page is %q, folded at %q", page.Description, page.Folded)
	}
	if want := "The [Agents](/docs/concepts/glossary.md#agent) of\none app. See [Crews](/docs/concepts/crews.md#who).\n\nIt has a Unit.\n\nAnd more.\n\n| Property |"; !strings.HasPrefix(page.Body, want) {
		t.Errorf("the page starts\n%.300s\nwant\n%s", page.Body, want)
	}
}

// section is the text under the heading of an id.
func section(t *testing.T, body, id string) string {
	t.Helper()
	_, text, ok := strings.Cut(body, " {#"+id+"}\n")
	if !ok {
		t.Fatalf("no heading #%s in\n%s", id, body)
	}
	text, _, _ = strings.Cut(text, "\n## ")
	return text + "\n"
}
