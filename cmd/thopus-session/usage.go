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
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// What the install used over the period (#617, docs/plans/hosted-dedicated.md,
// decision 9), read from the cluster for thopus-session report --usage. The
// arithmetic is model.ComputeInstallUsage's; this reads.

// labelCIRunner marks a project's CI runner pods; it is
// internal/controller's LabelCIRunner, which a test holds this to.
const labelCIRunner = "factory.thopus.io/ci-runner"

// defaultBaselineNamespaces are the namespaces the chart puts its own pods in
// by default: the operator's, the UI's and the model proxy's, and the
// chart's Git host's with its shared runners.
const defaultBaselineNamespaces = "thopus-system,gitea"

// usageFlags are what a person says of the usage they want.
type usageFlags struct {
	on                 bool
	prices             string
	baselineNamespaces string
}

// checkUsage is the error of usage flags no report can be made with, found
// before the cluster is read; and the prices the file holds, nil without
// one.
func checkUsage(f reportFlags) (*model.UsagePrices, error) {
	u := f.usage
	if !u.on {
		if u.prices != "" {
			return nil, errors.New("--prices goes with --usage: it prices what the install used")
		}
		return nil, nil
	}
	if f.from == "" {
		return nil, errors.New("--usage needs --from: what the install used is counted over a period with a beginning")
	}
	if f.namespace != "" {
		return nil, errors.New("--usage reads the whole install, its nodes and its volumes, which no one " +
			"namespace holds: leave --namespace out")
	}
	if len(baselineNamespaces(u.baselineNamespaces)) == 0 {
		return nil, errors.New("--baseline-namespaces names no namespace: the release's own pods are in them")
	}
	if u.prices == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(u.prices)
	if err != nil {
		return nil, fmt.Errorf("--prices: %w", err)
	}
	var prices model.UsagePrices
	if err := yaml.UnmarshalStrict(raw, &prices); err != nil {
		return nil, fmt.Errorf("--prices %s is no prices file: %w", u.prices, err)
	}
	if err := prices.Check(); err != nil {
		return nil, fmt.Errorf("--prices %s: %w", u.prices, err)
	}
	return &prices, nil
}

// baselineNamespaces is the comma-separated list s as names.
func baselineNamespaces(s string) []string {
	var out []string
	for n := range strings.SplitSeq(s, ",") {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// readUsage reads what the install used from from to to: the nodes, the
// pods, the volumes and the Services of the cluster, and the runs tasks
// recorded. It changes nothing.
func readUsage(ctx context.Context, reader client.Reader, f usageFlags, from, to time.Time,
	tasks *factoryv1beta1.TaskList) (model.InstallUsageInput, error) {
	in := model.InstallUsageInput{From: from, To: to}

	var nodes corev1.NodeList
	if err := reader.List(ctx, &nodes); err != nil {
		return in, fmt.Errorf("listing the nodes: %w", err)
	}
	for _, n := range nodes.Items {
		in.Nodes = append(in.Nodes, model.UsageNode{Name: n.Name, InstanceType: n.Labels[corev1.LabelInstanceTypeStable],
			Since: n.CreationTimestamp.Time})
	}

	var pods corev1.PodList
	if err := reader.List(ctx, &pods); err != nil {
		return in, fmt.Errorf("listing the pods: %w", err)
	}
	baseline := baselineNamespaces(f.baselineNamespaces)
	running := map[client.ObjectKey]*corev1.Pod{}
	for i := range pods.Items {
		p := &pods.Items[i]
		if p.Status.Phase == corev1.PodSucceeded || p.Status.Phase == corev1.PodFailed {
			continue
		}
		running[client.ObjectKeyFromObject(p)] = p
		cpu, memory := podRequests(p.Spec)
		pod := model.UsagePod{Since: p.CreationTimestamp.Time, MilliCPU: cpu.MilliValue(), MemoryBytes: memory.Value()}
		switch {
		case p.Labels[labelCIRunner] != "":
			in.CIRunners = append(in.CIRunners, pod)
		case slices.Contains(baseline, p.Namespace):
			in.Baseline = append(in.Baseline, pod)
		}
	}

	for i := range tasks.Items {
		status := &tasks.Items[i].Status
		for _, r := range status.Runs {
			run := model.UsageRun{EndedAt: r.EndedAt.Time, CostMilliUSD: r.CostMilliUSD}
			if r.StartedAt != nil {
				run.StartedAt = r.StartedAt.Time
			}
			in.Runs = append(in.Runs, run)
		}
		// The run going now: its sandbox's pod has the sandbox's name.
		if status.Sandbox != "" {
			if p := running[client.ObjectKey{Namespace: tasks.Items[i].Namespace, Name: status.Sandbox}]; p != nil {
				in.Runs = append(in.Runs, model.UsageRun{StartedAt: p.CreationTimestamp.Time})
			}
		}
	}

	var volumes corev1.PersistentVolumeList
	if err := reader.List(ctx, &volumes); err != nil {
		return in, fmt.Errorf("listing the persistent volumes: %w", err)
	}
	for _, v := range volumes.Items {
		size := v.Spec.Capacity[corev1.ResourceStorage]
		in.Volumes = append(in.Volumes, model.UsageVolume{Since: v.CreationTimestamp.Time, Bytes: size.Value()})
	}

	var services corev1.ServiceList
	if err := reader.List(ctx, &services); err != nil {
		return in, fmt.Errorf("listing the Services, for their load balancers: %w", err)
	}
	for _, s := range services.Items {
		if s.Spec.Type == corev1.ServiceTypeLoadBalancer {
			in.LoadBalancers = append(in.LoadBalancers, s.CreationTimestamp.Time)
		}
	}
	return in, nil
}

// podRequests is what spec requests: its containers' requests summed, or its
// largest init container's where that is more, as the scheduler counts them.
func podRequests(spec corev1.PodSpec) (cpu, memory resource.Quantity) {
	for _, c := range spec.Containers {
		cpu.Add(c.Resources.Requests[corev1.ResourceCPU])
		memory.Add(c.Resources.Requests[corev1.ResourceMemory])
	}
	for _, c := range spec.InitContainers {
		if q := c.Resources.Requests[corev1.ResourceCPU]; q.Cmp(cpu) > 0 {
			cpu = q.DeepCopy()
		}
		if q := c.Resources.Requests[corev1.ResourceMemory]; q.Cmp(memory) > 0 {
			memory = q.DeepCopy()
		}
	}
	return cpu, memory
}

// usageSaid is what the command says of the usage it reported.
func usageSaid(u *model.InstallUsage) string {
	if u == nil {
		return ""
	}
	said := fmt.Sprintf("The install used %g node hours, %g agent sandbox hours and %g CI runner pod hours; "+
		"its baseline requests %g CPU and %g GiB.\n", u.NodeHours, u.Sandbox.Hours, u.CIRunners.Hours,
		u.Baseline.CPU, u.Baseline.MemoryGiB)
	if e := u.Estimate; e != nil {
		said += fmt.Sprintf("At the prices given, a month is %.2f %s", e.Total, e.Currency)
		if len(e.Missing) > 0 {
			said += ", without " + strings.Join(e.Missing, ", ") + ", which have no price"
		}
		said += ".\n"
	}
	return said
}
