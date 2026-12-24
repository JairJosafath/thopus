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

package manifests

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JairJosafath/thopus/docs/site/internal/crds"
	"github.com/JairJosafath/thopus/docs/site/internal/generate"
)

const crd = `
spec:
  names: {kind: Unit}
  versions:
    - name: v1beta1
      served: true
      schema:
        openAPIV3Schema:
          type: object
          properties:
            apiVersion: {type: string}
            kind: {type: string}
            metadata: {type: object}
            spec:
              type: object
              required: [language]
              properties:
                language: {type: string, enum: [go, python]}
                replicas: {type: integer, minimum: 1}
                labels: {type: object, additionalProperties: {type: string}}
                parts:
                  type: array
                  items: {type: object, properties: {name: {type: string}}}
`

const head = "apiVersion: factory.thopus.io/v1beta1\nkind: Unit\n"

func TestCheck(t *testing.T) {
	t.Parallel()
	check, err := Check(generate.Version{Files: fstest.MapFS{crds.Dir + "/units.yaml": {Data: []byte(crd)}}})
	if err != nil {
		t.Fatal(err)
	}
	yaml := func(text string) string { return "Text.\n\n```yaml\n" + text + "```\n" }
	for name, c := range map[string]struct {
		body string
		want []string // "line: what it says"
	}{
		"right":                   {yaml(head + "metadata: {name: a}\nspec: {language: go, labels: {any: thing}}\n"), nil},
		"a wrong field":           {yaml(head + "spec:\n  language: go\n  replica: 1\n"), []string{"8: spec.replica is no field"}},
		"a wrong field in a list": {yaml(head + "spec:\n  language: go\n  parts:\n    - name: a\n    - nam: b\n"), []string{"10: spec.parts.1.nam is no field"}},
		"a wrong choice":          {yaml(head + "spec:\n  language: rust\n"), []string{"7: spec.language: "}},
		"a wrong type":            {yaml(head + "spec:\n  language: go\n  replicas: two\n"), []string{"8: spec.replicas: "}},
		"too small":               {yaml(head + "spec:\n  language: go\n  replicas: 0\n"), []string{"8: spec.replicas: "}},
		"a field missing":         {yaml(head + "spec:\n  replicas: 1\n"), []string{"6: spec: "}},
		"two at once":             {yaml(head + "spec:\n  language: rust\n  size: 1\n"), []string{"7: spec.language: ", "8: spec.size is no field"}},
		"the second object":       {yaml("kind: Secret\napiVersion: v1\nany: thing\n---\n" + head + "spec: {}\n"), []string{"10: spec: "}},
		"no such kind":            {yaml("apiVersion: factory.thopus.io/v1beta1\nkind: Container\n"), []string{"4: there is no kind Container at factory.thopus.io/v1beta1"}},
		"no such version":         {yaml("apiVersion: factory.thopus.io/v1\nkind: Unit\n"), []string{"4: there is no kind Unit at factory.thopus.io/v1"}},
		"no YAML":                 {yaml(head + "spec: [\n"), []string{"4: yaml: "}},
		"no manifest":             {yaml("spec: {any: thing}\n"), nil},
		"a block with lit lines":  {"```yaml {filename=\"a.yaml\",hl_lines=[\"3-4\"]}\n" + head + "spec:\n  size: 1\n```\n", []string{"4: spec: ", "5: spec.size is no field"}},
		"another language":        {"```text\n" + head + "spec: {}\n```\n", nil},
		"what a command reads": {
			"```sh\necho\nkubectl apply -f - <<'EOF'\n" + head + "spec: {language: go, size: 1}\nEOF\necho\n```\n",
			[]string{"6: spec.size is no field"},
		},
		"a list's block": {"- An item:\n\n  ```yaml\n  apiVersion: factory.thopus.io/v1beta1\n  kind: Unit\n  spec: {}\n  ```\n", []string{"6: spec: "}},
	} {
		faults := check(c.body)
		got := make([]string, 0, len(faults))
		for _, f := range faults {
			got = append(got, fmt.Sprintf("%d: %s", f.Line, strings.TrimPrefix(f.What, "manifest: ")))
		}
		ok := len(got) == len(c.want)
		for i := 0; ok && i < len(got); i++ {
			ok = strings.Contains(strings.Join(got, "\n"), c.want[i])
		}
		if !ok {
			t.Errorf("%s: the faults are %q, want %q", name, got, c.want)
		}
	}
}
