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

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// #617, tier 4: on an API server with the CRDs, the report with --usage reads
// the Tasks' runs as the API serves them, their recorded starts included,
// and gives the sandbox hours and, with the example prices, an estimate.
func TestReportUsageOnAnAPIServer617(t *testing.T) {
	t.Parallel()
	if os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("KUBEBUILDER_ASSETS not set; run with make test")
	}
	env := &envtest.Environment{
		CRDDirectoryPaths:     []string{filepath.Join("..", "..", "config", "crd", "bases")},
		ErrorIfCRDPathMissing: true,
	}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := factoryv1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	c, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := c.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "webshop"}}); err != nil {
		t.Fatal(err)
	}

	// The period is the last ten hours, to the second; the API server keeps
	// times to the second.
	to := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
	from := to.Add(-10 * time.Hour)
	at := func(hours float64) *metav1.Time {
		return new(metav1.NewTime(from.Add(time.Duration(hours * float64(time.Hour)))))
	}
	cost := int64(800)
	for name, runs := range map[string][]factoryv1beta1.TaskAgentRun{
		"add-crop": {
			{Round: 1, Role: "implement", StartedAt: at(1), EndedAt: *at(2.5), CostMilliUSD: &cost},
			{Round: 1, Role: "review", StartedAt: at(3), EndedAt: *at(3.5)},
		},
		"fix-cart": {
			// Began before the period: its half hour in it counts.
			{Round: 1, Role: "implement", StartedAt: at(-1), EndedAt: *at(0.5)},
			// Recorded before starts were.
			{Round: 2, Role: "implement", EndedAt: *at(6)},
		},
	} {
		task := &factoryv1beta1.Task{ObjectMeta: metav1.ObjectMeta{Namespace: "webshop", Name: name},
			Spec: factoryv1beta1.TaskSpec{UnitRef: factoryv1beta1.LocalRef{Name: "shop"}, Goal: "a change",
				AgentRef: factoryv1beta1.LocalRef{Name: "implementer"}}}
		if err := c.Create(ctx, task); err != nil {
			t.Fatal(err)
		}
		task.Status.Runs = runs
		if err := c.Status().Update(ctx, task); err != nil {
			t.Fatalf("writing %s's runs: %v", name, err)
		}
	}

	dir := t.TempDir()
	f := reportFlags{name: "usage", dir: dir, from: from.Format(time.RFC3339), to: to.Format(time.RFC3339),
		usage: usageFlags{on: true, prices: examplePrices, baselineNamespaces: defaultBaselineNamespaces}}
	open := func() (client.Reader, error) { return c, nil }
	if err := report(ctx, f, open, time.Now(), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	_, document := written(t, dir, "usage")
	var r model.Report
	if err := json.Unmarshal(document, &r); err != nil {
		t.Fatal(err)
	}
	if r.Usage == nil {
		t.Fatalf("no usage in the report:\n%s", document)
	}
	if want := (model.UsageSandbox{Runs: 3, Hours: 2.5, WithoutStart: 1}); r.Usage.Sandbox != want {
		t.Errorf("sandbox %+v; want %+v", r.Usage.Sandbox, want)
	}
	if r.Usage.ModelMilliUSD != 800 || r.Usage.RunsWithoutCost != 3 {
		t.Errorf("model spend %d milli-USD, %d runs without; want 800 and 3", r.Usage.ModelMilliUSD,
			r.Usage.RunsWithoutCost)
	}
	// envtest has no node, volume or load balancer: an estimate of nothing,
	// with nothing missing.
	if e := r.Usage.Estimate; e == nil || e.Currency != "USD" || e.Total != 0 || len(e.Missing) != 0 {
		t.Errorf("estimate %+v; want 0 USD with nothing missing", e)
	}
}
