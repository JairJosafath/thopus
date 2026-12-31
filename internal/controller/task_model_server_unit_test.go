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
	"context"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

const sharedKeys, proxyURL = "claude-credentials", "http://model-proxy:8080"

// serverAgent is an Agent of harness on the install's shared keys, that names
// upstream.
func serverAgent(harness factoryv1beta1.AgentHarness, upstream string) *factoryv1beta1.Agent {
	return &factoryv1beta1.Agent{ObjectMeta: objectMeta("apps", "implementer"), Spec: factoryv1beta1.AgentSpec{
		Harness: harness, Upstream: upstream, CredentialsSecretRef: &factoryv1beta1.LocalRef{Name: sharedKeys}}}
}

// #994: a run's upstream is the one its pod was given, so its cost is counted
// at the price of the server it called, and only when it went through the
// model proxy.
func TestRunCostsWhatItsModelServerAsks994(t *testing.T) {
	t.Parallel()
	servers := ModelServers(func(name string) (*model.Price, bool) {
		if name == "local" || name == "openai" {
			return &model.Price{Input: 2, Output: 20}, true
		}
		return nil, false
	})
	for _, tt := range []struct {
		name     string
		agent    *factoryv1beta1.Agent
		proxy    string
		upstream string
		milli    int64
		without  int32
	}{
		{"on a server of the list", serverAgent(factoryv1beta1.HarnessOpenCode, "local"), proxyURL, "local", 4000, 0},
		{"on its harness's own upstream", serverAgent(factoryv1beta1.HarnessCodex, ""), proxyURL, "openai", 4000, 0},
		{"on an upstream that is not on the list", serverAgent(factoryv1beta1.HarnessOpenCode, "other"), proxyURL,
			"other", 0, 1},
		{"on a key of its own", serverAgent(factoryv1beta1.HarnessOpenCode, "local"), "", "", 0, 1},
		{"Claude Code on Anthropic's service", serverAgent(factoryv1beta1.HarnessClaudeCode, ""), proxyURL, "", 0, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			const name = "add-crop-r1-implement"
			sandbox, err := buildSandbox(sandboxRun{
				task:   &factoryv1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")},
				status: &factoryv1beta1.TaskStatus{Round: 1, Branch: "task/add-crop"},
				unit:   &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", "image-shrink")},
				agent:  tt.agent, name: name, role: model.RoleImplementer, modelProxyURL: tt.proxy,
			}, checkpointScheme(t), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			run := model.RunState{Started: true, Done: true, Config: runConfigOf(sandbox),
				Result: &model.RunResult{Tokens: &model.TokenUsage{Input: 1_000_000, Output: 100_000}}}
			if run.Config.Upstream != tt.upstream {
				t.Errorf("the run's upstream is %q, want %q", run.Config.Upstream, tt.upstream)
			}
			status := &factoryv1beta1.TaskStatus{Round: 1, Sandbox: name}
			(&TaskReconciler{ModelServers: servers}).countRun(status, run)
			if status.CostMilliUSD != tt.milli || status.RunsWithoutCost != tt.without {
				t.Errorf("the Task costs %d with %d runs without a cost, want %d and %d", status.CostMilliUSD,
					status.RunsWithoutCost, tt.milli, tt.without)
			}
		})
	}
}

// #994: a server of the list without a price holds the runs a budget limits,
// and no others.
func TestNotPriced994(t *testing.T) {
	t.Parallel()
	servers := ModelServers(func(name string) (*model.Price, bool) {
		if name == "free" {
			return &model.Price{}, true
		}
		return nil, name == "unpriced"
	})
	capped := model.TaskFacts{BudgetMilliUSD: 1000}
	openCode := factoryv1beta1.HarnessOpenCode
	unpriced := func() *factoryv1beta1.Agent { return serverAgent(openCode, "unpriced") }
	ownKey := unpriced()
	ownKey.Spec.CredentialsSecretRef.Name = "my-key"
	pricedModel := unpriced()
	pricedModel.Spec.Model = testPricedModel
	scoreOf := func(scorer string) factoryv1beta1.TaskSpec {
		return factoryv1beta1.TaskSpec{Score: &factoryv1beta1.TaskScoreSpec{ScorerRef: factoryv1beta1.LocalRef{Name: scorer}}}
	}
	for _, tt := range []struct {
		name     string
		servers  ModelServers
		agent    *factoryv1beta1.Agent
		reviewer *factoryv1beta1.Agent
		facts    model.TaskFacts
		spec     factoryv1beta1.TaskSpec
		want     string
	}{
		{name: "under the Crew's cap", servers: servers, agent: unpriced(), facts: capped, want: "unpriced"},
		{name: "under a day's budget", servers: servers, agent: unpriced(),
			facts: model.TaskFacts{Daily: model.DailyBudget{BudgetMilliUSD: 1}}, want: "unpriced"},
		{name: "in a Benchmark", servers: servers, agent: unpriced(),
			spec: factoryv1beta1.TaskSpec{Benchmark: &factoryv1beta1.TaskBenchmarkSpec{}}, want: "unpriced"},
		{name: "under its Scorer's budget", servers: servers, agent: unpriced(), spec: scoreOf("capped"), want: "unpriced"},
		{name: "a Scorer without a budget", servers: servers, agent: unpriced(), spec: scoreOf("free")},
		{name: "a Scorer that is gone", servers: servers, agent: unpriced(), spec: scoreOf("gone")},
		{name: "the reviewer's server counts too", servers: servers, agent: serverAgent(openCode, "free"),
			reviewer: unpriced(), facts: capped, want: "unpriced"},
		{name: "no budget", servers: servers, agent: unpriced()},
		{name: "a price of 0 is a price", servers: servers, agent: serverAgent(openCode, "free"), facts: capped},
		{name: "its model has a price", servers: servers, agent: pricedModel, facts: capped},
		{name: "an upstream of the install", servers: servers, agent: serverAgent(openCode, "openai"), facts: capped},
		{name: "a key of its own", servers: servers, agent: ownKey, facts: capped},
		{name: "Claude Code says what it costs", servers: servers,
			agent: serverAgent(factoryv1beta1.HarnessClaudeCode, "unpriced"), facts: capped},
		{name: "no list", agent: unpriced(), facts: capped},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			reviewer := tt.reviewer
			if reviewer == nil {
				reviewer = tt.agent
			}
			c := fake.NewClientBuilder().WithScheme(checkpointScheme(t)).WithObjects(
				&factoryv1beta1.Scorer{ObjectMeta: objectMeta("apps", "capped"), Spec: factoryv1beta1.ScorerSpec{BudgetUSD: 1}},
				&factoryv1beta1.Scorer{ObjectMeta: objectMeta("apps", "free")}).Build()
			turn := &taskTurn{
				r: &TaskReconciler{Client: c, SharedSecrets: []string{sharedKeys}, ModelProxyURL: proxyURL,
					ModelServers: tt.servers, Prices: model.Prices{testPricedModel: {Input: 1}}},
				task:   &factoryv1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop"), Spec: tt.spec},
				agents: taskAgents{implementer: tt.agent, reviewer: reviewer},
			}
			got, err := turn.notPriced(context.Background(), tt.facts)
			if err != nil || got != tt.want {
				t.Errorf("notPriced() = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}
