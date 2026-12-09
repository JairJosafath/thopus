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
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// baselineGuide is the page that states the release's requests, and
// baselineSaid how it says them.
const baselineGuide = "../../docs/getting-started.md"

var baselineSaid = regexp.MustCompile(`requests about ([0-9.]+) CPU and ([0-9.]+) GiB of memory`)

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

// #617: the baseline the guide states, what the release's pods request with
// no work, is the default chart's own: its Deployments' and StatefulSets'
// requests times their replicas, within half a tenth ("about"). thopus-session report --usage
// reads the same requests off a running install, and the hosted cost is set
// from them; a change to a request that moves the total fails here until the
// guide says the new one.
func TestBaselineRequestsAreTheGuides617(t *testing.T) {
	t.Parallel()
	objs := objects(t, mustRender(t, helmBinary(t)))
	var cpu, memory resource.Quantity
	var counted []string
	add := func(key string, replicas *int32, spec corev1.PodSpec) {
		n := int64(1)
		if replicas != nil {
			n = int64(*replicas)
		}
		c, m := podRequests(spec)
		for range n {
			cpu.Add(c)
			memory.Add(m)
		}
		counted = append(counted, fmt.Sprintf("%s ×%d: %s CPU, %s", key, n, c.String(), m.String()))
	}
	for key, obj := range objs {
		switch o := obj.(type) {
		case *appsv1.Deployment:
			add(key, o.Spec.Replicas, o.Spec.Template.Spec)
		case *appsv1.StatefulSet:
			add(key, o.Spec.Replicas, o.Spec.Template.Spec)
		case *appsv1.DaemonSet:
			t.Errorf("%s runs on every node, which a baseline per install doesn't hold", key)
		}
	}
	slices.Sort(counted)

	guide, err := os.ReadFile(baselineGuide)
	if err != nil {
		t.Fatal(err)
	}
	said := baselineSaid.FindSubmatch(guide)
	if said == nil {
		t.Fatalf("%s no longer says %q", baselineGuide, baselineSaid)
	}
	saidCPU, _ := strconv.ParseFloat(string(said[1]), 64)
	saidGiB, _ := strconv.ParseFloat(string(said[2]), 64)
	gotCPU := cpu.AsApproximateFloat64()
	gotGiB := memory.AsApproximateFloat64() / (1 << 30)
	about := func(got, said float64) bool { return math.Abs(got-said) <= 0.05+1e-9 }
	if !about(gotCPU, saidCPU) || !about(gotGiB, saidGiB) {
		t.Errorf("the default chart requests %.3f CPU and %.3f GiB; %s says %s CPU and %s GiB. Its pods:\n%s",
			gotCPU, gotGiB, baselineGuide, said[1], said[2], counted)
	}
	t.Logf("the default chart's pods:\n%v", counted)
}
