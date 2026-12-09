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
	"reflect"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/controller"
	"github.com/JairJosafath/thopus/internal/model"
)

const examplePrices = "../../deploy/dedicated/prices.example.yaml"

var (
	usageFrom = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	usageTo   = usageFrom.Add(73 * time.Hour) // a tenth of a month
)

func usageAt(hours float64) metav1.Time {
	return metav1.NewTime(usageFrom.Add(time.Duration(hours * float64(time.Hour))))
}

func requests(cpu, memory string) corev1.ResourceRequirements {
	return corev1.ResourceRequirements{Requests: corev1.ResourceList{
		corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse(memory)}}
}

// usageCluster is an install of one project, webshop: two nodes, the
// release's pods, a CI runner, a Task with two ended runs and one going now
// in its sandbox, a volume and a load balancer.
func usageCluster(t *testing.T) *cluster {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := factoryv1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cost := int64(2500)
	task := &factoryv1beta1.Task{ObjectMeta: metav1.ObjectMeta{Namespace: "webshop", Name: "add-crop"},
		Status: factoryv1beta1.TaskStatus{Sandbox: "add-crop-r2-implement", Runs: []factoryv1beta1.TaskAgentRun{
			{Round: 1, StartedAt: new(usageAt(1)), EndedAt: usageAt(3), CostMilliUSD: &cost},
			// Recorded before starts were: its cost, and no hour.
			{Round: 1, EndedAt: usageAt(4)},
		}}}
	pod := func(ns, name string, since metav1.Time, labels map[string]string, r corev1.ResourceRequirements,
		phase corev1.PodPhase) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, CreationTimestamp: since,
			Labels: labels}, Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "c", Resources: r}}},
			Status: corev1.PodStatus{Phase: phase}}
	}
	// The chart's Git host's namespace, the second of the default baseline.
	gitNS := baselineNamespaces(defaultBaselineNamespaces)[1]
	objects := []client.Object{task,
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "a", CreationTimestamp: usageAt(-100),
			Labels: map[string]string{corev1.LabelInstanceTypeStable: "example.large"}}},
		&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "b", CreationTimestamp: usageAt(63),
			Labels: map[string]string{corev1.LabelInstanceTypeStable: "example.odd"}}},
		pod("thopus-system", "manager", usageAt(-5), nil, requests("100m", "512Mi"), corev1.PodRunning),
		pod(gitNS, "git", usageAt(-5), nil, requests("500m", "512Mi"), corev1.PodRunning),
		pod(gitNS, "seed", usageAt(-5), nil, requests("1", "1Gi"), corev1.PodSucceeded),
		pod("webshop", "add-crop-r2-implement", usageAt(70), nil, requests("2", "4Gi"), corev1.PodRunning),
		pod("webshop", "runner-0", usageAt(53), map[string]string{labelCIRunner: "true"}, requests("1", "1Gi"),
			corev1.PodRunning),
		&corev1.PersistentVolume{ObjectMeta: metav1.ObjectMeta{Name: "git-data", CreationTimestamp: usageAt(-5)},
			Spec: corev1.PersistentVolumeSpec{Capacity: corev1.ResourceList{
				corev1.ResourceStorage: resource.MustParse("100Gi")}}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: "ingress", Name: "edge", CreationTimestamp: usageAt(-5)},
			Spec: corev1.ServiceSpec{Type: corev1.ServiceTypeLoadBalancer}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: gitNS, Name: "git", CreationTimestamp: usageAt(-5)}},
	}
	return &cluster{reader: fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()}
}

// #617: the report with --usage and the example prices reads the install's
// nodes, pods, volumes and load balancers and the Tasks' runs, and gives the
// hours and a month's estimate, in its JSON and on its page.
func TestReportUsage617(t *testing.T) {
	t.Parallel()
	c := usageCluster(t)
	dir := t.TempDir()
	var stdout bytes.Buffer
	f := reportFlags{name: "2026-11", dir: dir, from: usageFrom.Format(time.RFC3339), to: usageTo.Format(time.RFC3339),
		usage: usageFlags{on: true, prices: examplePrices, baselineNamespaces: defaultBaselineNamespaces}}
	if err := report(context.Background(), f, c.open, usageTo.Add(time.Hour), &stdout); err != nil {
		t.Fatal(err)
	}
	page, document := written(t, dir, "2026-11")
	var r model.Report
	if err := json.Unmarshal(document, &r); err != nil {
		t.Fatal(err)
	}
	u := r.Usage
	if u == nil {
		t.Fatalf("the report has no usage:\n%s", document)
	}
	want := model.InstallUsage{Hours: 73,
		Nodes: []model.UsageNodeHours{{InstanceType: "example.large", Nodes: 1, Hours: 73},
			{InstanceType: "example.odd", Nodes: 1, Hours: 10}},
		NodeHours: 83,
		// The seed's pod has finished, and the sandbox and the runner are not the release's.
		Baseline:      model.UsageRequests{Pods: 2, CPU: 0.6, MemoryGiB: 1},
		Sandbox:       model.UsageSandbox{Runs: 2, Running: 1, Hours: 5, WithoutStart: 1},
		CIRunners:     model.UsagePodHours{Pods: 1, Hours: 20},
		Volumes:       model.UsageVolumes{Count: 1, GiB: 100, GiBHours: 7300},
		LoadBalancers: model.UsageCount{Count: 1, Hours: 73},
		ModelMilliUSD: 2500, RunsWithoutCost: 1,
		// The example's made-up prices, scaled from a tenth of a month:
		// 73 hours of example.large at 0.20 is 14.60, so 146.00 a month.
		Estimate: &model.UsageEstimate{Currency: "USD", Nodes: 146, Volumes: 10, LoadBalancers: 20, Total: 176,
			Missing: []string{"instance type example.odd"}, NodeHour: new(0.2)},
	}
	if !reflect.DeepEqual(*u, want) {
		t.Errorf("usage %+v, estimate %+v;\nwant %+v, %+v", *u, u.Estimate, want, want.Estimate)
	}
	for _, s := range []string{"## What the install used", "| example.large | 1 | 73 |",
		"| Agent sandbox hours | 5, over 2 runs (1 going on) |", "### A month at the prices given",
		"| All priced | 176.00 USD |", "No price for instance type example.odd"} {
		if !strings.Contains(string(page), s) {
			t.Errorf("the page doesn't say %q:\n%s", s, page)
		}
	}
	said := "At the prices given, a month is 176.00 USD, without instance type example.odd"
	if !strings.Contains(stdout.String(), said) {
		t.Errorf("the command said %q", stdout.String())
	}
}

// #617: a report without --usage has no usage, so the report as it was is
// unchanged, and reads nothing but Tasks and Units.
func TestReportWithoutUsageHasNone617(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := reportFlags{name: "plain", dir: dir, from: usageFrom.Format(time.RFC3339), to: usageTo.Format(time.RFC3339)}
	if err := report(context.Background(), f, usageCluster(t).open, usageTo, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	page, document := written(t, dir, "plain")
	if bytes.Contains(document, []byte(`"usage"`)) || bytes.Contains(page, []byte("What the install used")) {
		t.Errorf("a report not asked for usage has it:\n%s", document)
	}
}

// #617: usage flags that can't make a report fail before the cluster is
// read.
func TestReportUsageFlagsAreCheckedFirst617(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.yaml")
	if err := os.WriteFile(broken, []byte("currency: USD\ninstanceHour: {a: -1}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	unknown := filepath.Join(dir, "unknown.yaml")
	if err := os.WriteFile(unknown, []byte("currency: USD\nnodeHour: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	from := usageFrom.Format(time.RFC3339)
	on := func(prices string) usageFlags {
		return usageFlags{on: true, prices: prices, baselineNamespaces: defaultBaselineNamespaces}
	}
	for name, c := range map[string]struct {
		f    reportFlags
		want string
	}{
		"prices without usage": {f: reportFlags{from: from, usage: usageFlags{prices: examplePrices}},
			want: "--prices goes with --usage"},
		"usage without a beginning": {f: reportFlags{usage: on("")}, want: "--usage needs --from"},
		"usage of one namespace": {f: reportFlags{from: from, namespace: "webshop", usage: on("")},
			want: "leave --namespace out"},
		"no baseline namespace": {f: reportFlags{from: from, usage: usageFlags{on: true, baselineNamespaces: " , "}},
			want: "--baseline-namespaces names no namespace"},
		"no prices file":       {f: reportFlags{from: from, usage: on(filepath.Join(dir, "none.yaml"))}, want: "--prices"},
		"a price below zero":   {f: reportFlags{from: from, usage: on(broken)}, want: "below zero"},
		"a field no price has": {f: reportFlags{from: from, usage: on(unknown)}, want: "is no prices file"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c.f.name, c.f.dir = "r", filepath.Join(t.TempDir(), "reports")
			opened := &cluster{}
			err := report(context.Background(), c.f, opened.open, usageTo, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("report() = %v; want an error saying %q", err, c.want)
			}
			if opened.opened != 0 {
				t.Error("the cluster was read before the flags were checked")
			}
		})
	}
}

// The CI runner label the command reads is the one the operator puts on the
// pool's pods.
func TestLabelCIRunnerIsTheOperators617(t *testing.T) {
	t.Parallel()
	if labelCIRunner != controller.LabelCIRunner {
		t.Errorf("the command reads %q; the operator labels its CI runners %q", labelCIRunner, controller.LabelCIRunner)
	}
}
