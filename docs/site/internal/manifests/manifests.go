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
// Package manifests checks the examples of the guides: a manifest of ours in a
// fenced block must be one that the version's own schemas take.
package manifests

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"go.yaml.in/yaml/v3"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"github.com/JairJosafath/thopus/docs/site/internal/crds"
	"github.com/JairJosafath/thopus/docs/site/internal/generate"
	"github.com/JairJosafath/thopus/docs/site/internal/markdown"
)

const group = "factory.thopus.io/"

// Check is a generate.Check. It knows a schema's types, names, choices and
// limits, and not its CEL rules, which take an API server.
func Check(v generate.Version) (func(body string) []generate.Fault, error) {
	schemas, err := compile(v.Files)
	if err != nil {
		return nil, err
	}
	return func(body string) []generate.Fault {
		var faults []generate.Fault
		for _, block := range markdown.CodeBlocks([]byte(body)) {
			for _, text := range yamls(block) {
				faults = append(faults, schemas.check(text)...)
			}
		}
		return faults
	}, nil
}

// snippet is YAML, and the line of the page it starts on.
type snippet struct {
	line int
	text string
}

var heredoc = regexp.MustCompile(`<<-?\s*['"]?(\w+)['"]?`)

// yamls finds the YAML of a block: all of it, or what a command reads in place
// of a file.
func yamls(block markdown.Code) []snippet {
	switch block.Language {
	case "yaml", "yml":
		return []snippet{{block.Line, block.Text}}
	case "sh", "bash", "shell", "console":
	default:
		return nil
	}
	var found []snippet
	lines := strings.Split(block.Text, "\n")
	for i := 0; i < len(lines); i++ {
		m := heredoc.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		start := i + 1
		for i++; i < len(lines) && strings.TrimSpace(lines[i]) != m[1]; i++ {
		}
		found = append(found, snippet{block.Line + start, strings.Join(lines[start:min(i, len(lines))], "\n")})
	}
	return found
}

type schemas map[string]*jsonschema.Schema // by apiVersion and kind

func compile(files fs.FS) (schemas, error) {
	names, err := fs.Glob(files, crds.Dir+"/*.yaml")
	if err != nil {
		return nil, err
	}
	all := schemas{}
	for _, name := range names {
		b, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		var crd struct {
			Spec struct {
				Names    struct{ Kind string }
				Versions []struct {
					Name   string
					Served bool
					Schema struct {
						Root map[string]any `yaml:"openAPIV3Schema"`
					}
				}
			}
		}
		if err := yaml.Unmarshal(b, &crd); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for _, v := range crd.Spec.Versions {
			if !v.Served {
				continue
			}
			id := group + v.Name + " " + crd.Spec.Names.Kind
			closeObjects(v.Schema.Root)
			doc, err := plain(v.Schema.Root)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			c := jsonschema.NewCompiler()
			if err := c.AddResource("schema.json", doc); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if all[id], err = c.Compile("schema.json"); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return all, nil
}

// closeObjects makes a field that a schema doesn't have an error, as kubectl
// has it. JSON Schema alone lets it pass.
func closeObjects(schema any) {
	switch s := schema.(type) {
	case map[string]any:
		properties, ok := s["properties"].(map[string]any)
		if _, open := s["additionalProperties"]; ok && !open && s["x-kubernetes-preserve-unknown-fields"] != true {
			s["additionalProperties"] = false
		}
		for name, child := range s {
			if name != "properties" && name != "default" && name != "enum" {
				closeObjects(child)
			}
		}
		for _, child := range properties {
			closeObjects(child)
		}
	case []any:
		for _, child := range s {
			closeObjects(child)
		}
	}
}

// plain is a value of YAML as JSON has it.
func plain(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return jsonschema.UnmarshalJSON(bytes.NewReader(b))
}

func (all schemas) check(s snippet) []generate.Fault {
	if !strings.Contains(s.text, group) {
		return nil
	}
	var faults []generate.Fault
	fault := func(line int, format string, args ...any) {
		faults = append(faults, generate.Fault{Line: s.line + max(line, 1) - 1, What: "manifest: " + fmt.Sprintf(format, args...)})
	}
	dec := yaml.NewDecoder(strings.NewReader(s.text))
	for {
		var node yaml.Node
		if err := dec.Decode(&node); err != nil {
			if !errors.Is(err, io.EOF) {
				fault(1, "%v", err)
			}
			return faults
		}
		var object map[string]any
		if err := node.Decode(&object); err != nil {
			fault(node.Line, "%v", err)
			continue
		}
		version, _ := object["apiVersion"].(string)
		if !strings.HasPrefix(version, group) {
			continue
		}
		schema := all[fmt.Sprintf("%s %v", version, object["kind"])]
		if schema == nil {
			fault(node.Line, "there is no kind %v at %s", object["kind"], version)
			continue
		}
		value, err := plain(object)
		if err != nil {
			fault(node.Line, "%v", err)
			continue
		}
		var invalid *jsonschema.ValidationError
		if err := schema.Validate(value); errors.As(err, &invalid) {
			report(invalid, &node, fault)
		}
	}
}

var english = message.NewPrinter(language.English)

func report(e *jsonschema.ValidationError, root *yaml.Node, fault func(int, string, ...any)) {
	if len(e.Causes) > 0 {
		for _, cause := range e.Causes {
			report(cause, root, fault)
		}
		return
	}
	at := e.InstanceLocation
	if unknown, ok := e.ErrorKind.(*kind.AdditionalProperties); ok {
		slices.Sort(unknown.Properties)
		for _, name := range unknown.Properties {
			full := append(slices.Clone(at), name)
			fault(lineOf(root, full), "%s is no field of the schema", strings.Join(full, "."))
		}
		return
	}
	fault(lineOf(root, at), "%s: %s", strings.Join(at, "."), e.ErrorKind.LocalizedString(english))
}

// lineOf is the line of the value at a path of names and numbers.
func lineOf(n *yaml.Node, path []string) int {
	line := n.Line
	if n.Kind == yaml.DocumentNode {
		n = n.Content[0]
	}
	for _, step := range path {
		if n.Kind == yaml.SequenceNode {
			i, err := strconv.Atoi(step)
			if err != nil || i >= len(n.Content) {
				return line
			}
			n = n.Content[i]
			line = n.Line
			continue
		}
		found := false
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == step {
				line, n, found = n.Content[i].Line, n.Content[i+1], true
				break
			}
		}
		if !found {
			return line
		}
	}
	return line
}
