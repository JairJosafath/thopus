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

package controller

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	utilyaml "k8s.io/apimachinery/pkg/util/yaml"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
)

// The harnesses are listed three times: Agent.spec.harness's enum in the
// CRD, the API's constants, and the runner's table, which is what a sandbox
// can run. A harness in the enum that the runner lacks is an Agent the API
// server takes and every run of which fails; one the enum lacks can't be
// asked for (#58). external is in the enum and not in the table: the
// operator runs nothing for it (#305).
func TestTheHarnessEnumIsTheRunnersTable(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", "config", "crd", "bases", "factory.thopus.io_agents.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var crd struct {
		Spec struct {
			Versions []struct {
				Schema struct {
					OpenAPIV3Schema struct {
						Properties struct {
							Spec struct {
								Properties struct {
									Harness struct {
										Default string   `json:"default"`
										Enum    []string `json:"enum"`
									} `json:"harness"`
								} `json:"properties"`
							} `json:"spec"`
						} `json:"properties"`
					} `json:"openAPIV3Schema"`
				} `json:"schema"`
			} `json:"versions"`
		} `json:"spec"`
	}
	if err := utilyaml.Unmarshal(data, &crd); err != nil {
		t.Fatal(err)
	}
	if len(crd.Spec.Versions) == 0 {
		t.Fatal("the Agent CRD has no version")
	}
	runner := agentrunner.Harnesses()
	if slices.Contains(runner, string(factoryv1beta1.HarnessExternal)) {
		t.Errorf("thopus-agent runs %q, which the operator never starts", factoryv1beta1.HarnessExternal)
	}
	enum := append(slices.Clone(runner), string(factoryv1beta1.HarnessExternal))
	for _, version := range crd.Spec.Versions {
		harness := version.Schema.OpenAPIV3Schema.Properties.Spec.Properties.Harness
		if !slices.Equal(slices.Sorted(slices.Values(harness.Enum)), slices.Sorted(slices.Values(enum))) {
			t.Errorf("Agent.spec.harness's enum is %q, and should be what thopus-agent runs, %q, and %q",
				harness.Enum, runner, factoryv1beta1.HarnessExternal)
		}
		if harness.Default != runner[0] {
			t.Errorf("Agent.spec.harness defaults to %q, and thopus-agent to %q", harness.Default, runner[0])
		}
	}
	// The constants a controller compares with are harnesses too, and the
	// operator's own default is the runner's.
	for _, name := range []factoryv1beta1.AgentHarness{factoryv1beta1.HarnessClaudeCode, factoryv1beta1.HarnessStandIn,
		factoryv1beta1.HarnessCodex, factoryv1beta1.HarnessOpenCode, factoryv1beta1.HarnessGeminiCLI} {
		if !slices.Contains(runner, string(name)) {
			t.Errorf("the API's harness %q is none thopus-agent runs (%q)", name, runner)
		}
	}
	if got := harness(&factoryv1beta1.Agent{}); got != runner[0] {
		t.Errorf("an Agent that names no harness gets %q from the operator, and %q from thopus-agent", got, runner[0])
	}
}

// TestTheApproachEnumIsTheModelsTable holds Agent.spec.approach to
// model.Approaches, and the CRD's rule on it to the harnesses thopus-agent
// lets take more than the default (docs/plans/done/harness-choice.md, decisions
// 1 and 3): a new approach, or a harness that takes one, fails here until
// the enum, the rule and the table agree.
func TestTheApproachEnumIsTheModelsTable(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", "config", "crd", "bases", "factory.thopus.io_agents.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var crd struct {
		Spec struct {
			Versions []struct {
				Schema struct {
					OpenAPIV3Schema struct {
						Properties struct {
							Spec struct {
								Properties struct {
									Approach struct {
										Default string   `json:"default"`
										Enum    []string `json:"enum"`
									} `json:"approach"`
								} `json:"properties"`
								Validations []struct {
									Rule string `json:"rule"`
								} `json:"x-kubernetes-validations"`
							} `json:"spec"`
						} `json:"properties"`
					} `json:"openAPIV3Schema"`
				} `json:"schema"`
			} `json:"versions"`
		} `json:"spec"`
	}
	if err := utilyaml.Unmarshal(data, &crd); err != nil {
		t.Fatal(err)
	}
	if len(crd.Spec.Versions) == 0 {
		t.Fatal("the Agent CRD has no version")
	}
	names := model.ApproachNames()
	var beyondDefault []string
	for h, approaches := range agentrunner.HarnessApproaches() {
		for _, a := range approaches {
			if !slices.Contains(names, a) {
				t.Errorf("thopus-agent's %s takes %q, which is no approach", h, a)
			}
		}
		if len(approaches) > 1 {
			beyondDefault = append(beyondDefault, h)
		}
	}
	for _, version := range crd.Spec.Versions {
		spec := version.Schema.OpenAPIV3Schema.Properties.Spec
		approach := spec.Properties.Approach
		if !slices.Equal(approach.Enum, names) {
			t.Errorf("Agent.spec.approach's enum is %q, and model.Approaches %q", approach.Enum, names)
		}
		if approach.Default != model.ApproachDefault || string(factoryv1beta1.ApproachDefault) != model.ApproachDefault {
			t.Errorf("Agent.spec.approach defaults to %q, and model.Approaches to %q", approach.Default, model.ApproachDefault)
		}
		var rule string
		for _, v := range spec.Validations {
			if strings.Contains(v.Rule, "self.approach") {
				rule = v.Rule
			}
		}
		for _, h := range agentrunner.Harnesses() {
			allowed := strings.Contains(rule, "self.harness == '"+h+"'")
			if want := slices.Contains(beyondDefault, h); allowed != want {
				t.Errorf("the rule on approach %q lets %s take more than the default: %v; thopus-agent: %v",
					rule, h, allowed, want)
			}
		}
	}
	if got := approach(&factoryv1beta1.Agent{}); got != model.ApproachDefault {
		t.Errorf("an Agent that names no approach gets %q from the operator", got)
	}
}
