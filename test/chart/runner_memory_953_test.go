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
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

// TestBaseRunnerHasRoomForAPythonCheck953 covers #953: make check of a Python
// service with common numeric packages peaks at 1087 MiB, so the base runner
// may use 2 GiB by default (docs/plans/runner-memory.md): the projects' pool,
// the chart's shared runner, and config/runner's, which mirrors it. The chart
// is rendered with the dedicated profile, which sets no limit of its own.
func TestBaseRunnerHasRoomForAPythonCheck953(t *testing.T) {
	t.Parallel()
	want := resource.MustParse("2Gi")
	manifest, err := os.ReadFile(filepath.Join("..", "..", "config", "runner", "base.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := renderFiles(helmBinary(t), []string{dedicatedProfile, dedicatedCustomer})
	if err != nil {
		t.Fatalf("helm template: %v\n%s", err, rendered)
	}
	chart := objects(t, rendered)
	for from, objs := range map[string]map[string]runtime.Object{
		"the chart": chart, "config/runner/base.yaml": objects(t, manifest),
	} {
		found := 0
		for name, o := range objs {
			d, ok := o.(*appsv1.Deployment)
			if !ok || !strings.HasSuffix(name, "-runner-base") {
				continue
			}
			for _, c := range d.Spec.Template.Spec.Containers {
				if c.Name != "runner" {
					continue
				}
				found++
				if got := c.Resources.Limits.Memory(); got.Cmp(want) != 0 {
					t.Errorf("%s: %s may use %s of memory, want %s", from, name, got, want.String())
				}
			}
		}
		if found != 1 {
			t.Errorf("%s has %d shared base runners, want 1", from, found)
		}
	}

	pools := 0
	for name, o := range chart {
		cm, ok := o.(*corev1.ConfigMap)
		if !ok || !strings.HasSuffix(name, "/"+catalogConfigMap) {
			continue
		}
		for _, gp := range decodeObjects(t, cm.Data["objects.yaml"]) {
			if gp.GetKind() == "GitProvider" {
				pools += checkBasePool(t, gp, want)
			}
		}
	}
	if pools == 0 {
		t.Error("the chart renders no GitProvider with a base runner pool")
	}
}

// checkBasePool checks the memory limit of gp's base runner pools, in
// whichever CI system's block they are, and returns how many there are.
func checkBasePool(t *testing.T, gp *unstructured.Unstructured, want resource.Quantity) int {
	t.Helper()
	pools := 0
	ci, _, _ := unstructured.NestedMap(gp.Object, "spec", "ci")
	for _, system := range ci {
		block, _ := system.(map[string]any)
		runners, _ := block["runners"].([]any)
		for _, r := range runners {
			m, _ := r.(map[string]any)
			if m["label"] != "base" {
				continue
			}
			pools++
			got, _, _ := unstructured.NestedString(m, "resources", "limits", "memory")
			if q, err := resource.ParseQuantity(got); err != nil || q.Cmp(want) != 0 {
				t.Errorf("GitProvider %s/%s: a base pool runner may use %q of memory, want %s",
					gp.GetNamespace(), gp.GetName(), got, want.String())
			}
		}
	}
	return pools
}
