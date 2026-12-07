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

package chart

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestVerifyReleaseReadsKindsTheChartServes holds every resource Verify
// Release gets, waits for or describes by name to a kind main's CRDs serve
// (by plural, singular, short name or category) or one Kubernetes and Agent
// Sandbox serve; a kind named by a variable, as the Unit kind is, is the
// workflow's to pick. v0.33.0 replaced the Container with the Unit, and the
// check of it failed at once on `get container`, a kind its chart no longer
// serves (#477).
func TestVerifyReleaseReadsKindsTheChartServes(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..")
	served := map[string]bool{}
	for _, k := range []string{"pod", "pods", "secret", "secrets", "deployment", "deployments", "statefulsets",
		"jobs", "events", "nodes", "node", "crd", "namespace", "namespaces", "sandbox", "sandboxes"} {
		served[k] = true
	}
	crds, err := filepath.Glob(filepath.Join(root, "config", "crd", "bases", "*.yaml"))
	if err != nil || len(crds) == 0 {
		t.Fatalf("no CRDs in config/crd/bases: %v", err)
	}
	for _, path := range crds {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var crd struct {
			Spec struct {
				Names struct {
					Kind       string   `yaml:"kind"`
					Plural     string   `yaml:"plural"`
					Singular   string   `yaml:"singular"`
					ShortNames []string `yaml:"shortNames"`
					Categories []string `yaml:"categories"`
				} `yaml:"names"`
			} `yaml:"spec"`
		}
		if err := yaml.Unmarshal(data, &crd); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		n := crd.Spec.Names
		for _, name := range append(append([]string{strings.ToLower(n.Kind), n.Plural, n.Singular},
			n.ShortNames...), n.Categories...) {
			served[name] = true
		}
	}
	if !served["unit"] || served["container"] {
		t.Fatalf("main's CRDs serve unit %v and container %v; this test expects the Unit alone",
			served["unit"], served["container"])
	}

	workflow := readFile(t, root, ".github", "workflows", "verify-release.yml")
	for _, step := range workflowSteps(t, workflow, "verify-release") {
		for line := range strings.SplitSeq(strings.ReplaceAll(step.Run, "\\\n", " "), "\n") {
			for _, resource := range kubectlReads(line) {
				for part := range strings.SplitSeq(strings.Trim(resource, `"'`), ",") {
					kind, _, _ := strings.Cut(part, "/")
					if kind == "" || strings.Contains(kind, "$") {
						continue
					}
					if !served[kind] {
						t.Errorf("step %q reads %q, a kind main's chart doesn't serve (#477): %s",
							step.Name, kind, strings.TrimSpace(line))
					}
				}
			}
		}
	}
}

// kubectlReads are the resources each $KUBECTL get, wait or describe on line
// names.
func kubectlReads(line string) []string {
	var resources []string
	_, after, found := strings.Cut(line, "$KUBECTL")
	for found {
		fields := strings.Fields(after)
		verb := ""
		for j := 0; j < len(fields); j++ {
			f := strings.Trim(fields[j], `"'`)
			if strings.HasPrefix(f, "-") {
				if slices.Contains([]string{"-n", "--namespace", "--context", "-l", "--selector"}, f) {
					j++
				}
				continue
			}
			if verb == "" {
				verb = f
				if !slices.Contains([]string{"get", "wait", "describe"}, verb) {
					break
				}
				continue
			}
			resources = append(resources, fields[j])
			break
		}
		_, after, found = strings.Cut(after, "$KUBECTL")
	}
	return resources
}
