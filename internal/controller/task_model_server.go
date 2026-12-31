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
	"cmp"
	"context"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
)

// ModelServers looks up a server on the install's list of model servers
// (docs/design.md, "Model servers"): whether the list has one called name,
// and its price, nil when it has none that can be read. A name of the
// install's own upstreams is not on the list.
type ModelServers func(name string) (price *model.Price, listed bool)

// price is the price of the server called name; nil when there is none, or no
// list.
func (s ModelServers) price(name string) *model.Price {
	if s == nil || name == "" {
		return nil
	}
	price, _ := s(name)
	return price
}

// ownUpstream is the model proxy's upstream a harness calls when its Agent
// names none, as internal/agentrunner has it; Claude Code calls the proxy's
// path for Anthropic's own service, which has no name.
var ownUpstream = map[string]string{
	string(factoryv1beta1.HarnessCodex):     "openai",
	string(factoryv1beta1.HarnessOpenCode):  "openai",
	string(factoryv1beta1.HarnessGeminiCLI): "gemini",
}

// sandboxUpstream is the model proxy's upstream the sandbox's run calls on
// harness; empty when it doesn't go through the proxy, or calls Anthropic's
// own service. The pod's env says it, as it was when the run started: the
// Agent may have changed since.
func sandboxUpstream(sandbox *unstructured.Unstructured, harness string) string {
	containers, _, _ := unstructured.NestedSlice(sandbox.Object, fieldSpec, "podTemplate", fieldSpec, "containers")
	proxied, upstream := false, ""
	for _, c := range containers {
		container, _ := c.(map[string]any)
		env, _, _ := unstructured.NestedSlice(container, "env")
		for _, e := range env {
			entry, _ := e.(map[string]any)
			value, _ := entry["value"].(string)
			switch entry["name"] {
			case agentrunner.EnvModelBaseURL:
				proxied = value != ""
			case agentrunner.EnvModelUpstream:
				upstream = value
			}
		}
	}
	if !proxied {
		return ""
	}
	return cmp.Or(upstream, ownUpstream[harness])
}

// notPriced is the model server without a price that one of the Task's agents
// calls while a budget limits what its runs cost; empty when there is none.
// Its runs would report tokens that nothing turns into money, so they would
// count as free (#994). Claude Code reports a cost of its own, which counts.
// An upstream of the install itself is not on the list, and is priced by
// model as before.
func (t *taskTurn) notPriced(ctx context.Context, facts model.TaskFacts) (string, error) {
	if t.r.ModelServers == nil {
		return "", nil
	}
	for _, agent := range []*factoryv1beta1.Agent{t.agents.implementer, t.agents.reviewer, t.agents.verifier} {
		if agent == nil || harness(agent) == string(factoryv1beta1.HarnessClaudeCode) ||
			!onSharedToken(agent, t.r.SharedSecrets, t.r.ModelProxyURL) {
			continue
		}
		if _, priced := t.r.Prices[agent.Spec.Model]; priced {
			continue
		}
		upstream := cmp.Or(agent.Spec.Upstream, ownUpstream[harness(agent)])
		if price, listed := t.r.ModelServers(upstream); !listed || price != nil {
			continue
		}
		limited, err := t.limited(ctx, facts)
		if err != nil || !limited {
			return "", err
		}
		return upstream, nil
	}
	return "", nil
}

// limited reports whether a budget limits what the Task's runs cost: its
// Crew's, its app's or project's daily one, its Benchmark's or its Scorer's.
func (t *taskTurn) limited(ctx context.Context, facts model.TaskFacts) (bool, error) {
	if facts.BudgetMilliUSD > 0 || facts.Daily.BudgetMilliUSD > 0 || t.task.Spec.Benchmark != nil {
		return true, nil
	}
	if t.task.Spec.Score == nil {
		return false, nil
	}
	var scorer factoryv1beta1.Scorer
	err := t.r.Get(ctx, client.ObjectKey{Namespace: t.task.Namespace, Name: t.task.Spec.Score.ScorerRef.Name}, &scorer)
	return scorer.Spec.BudgetUSD > 0, client.IgnoreNotFound(err)
}
