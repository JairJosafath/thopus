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
	"testing"
	"testing/synctest"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlfake "sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/JairJosafath/thopus/internal/model"
)

// The pool's sweep gives a pod's place back when it never starts, or when the
// Git host dropped its runner, and touches none it can't tell of (#1023).
func TestPoolPlacesComeBack1023(t *testing.T) {
	t.Parallel()
	running := corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{
		Name: ciRunnerContainer, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}
	pulling := corev1.PodStatus{Phase: corev1.PodPending, InitContainerStatuses: []corev1.ContainerStatus{{
		Name: "register", State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff"}}}}}
	const pod = "ci-forge-go-1"
	idle, busy, none := map[string]bool{pod: false}, map[string]bool{pod: true}, map[string]bool{}
	for name, tc := range map[string]struct {
		status     corev1.PodStatus
		registered map[string]bool
		blind      bool
		// gone is when the pool gives the place back, zero for never, and why.
		gone  time.Duration
		why   string
		waits string
	}{
		"an image that never comes": {status: pulling, registered: none, gone: 30 * time.Minute, why: model.RunnerNotStarted,
			waits: "forge/go waits for pod " + pod + ", not started since 00:00Z: ImagePullBackOff"},
		"a runner the host doesn't list": {status: running, registered: none, gone: 5 * time.Minute, why: model.RunnerNotListed},
		"an idle runner":                 {status: running, registered: idle},
		"a runner with a job":            {status: running, registered: busy},
		"a list that wasn't read":        {status: running, registered: none, blind: true},
		"a pod with none read":           {status: pulling, registered: none, blind: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				scheme := runtime.NewScheme()
				if err := corev1.AddToScheme(scheme); err != nil {
					t.Fatal(err)
				}
				obj := &corev1.Pod{ObjectMeta: objectMeta("shop", pod), Status: tc.status}
				obj.CreationTimestamp = metav1.Now()
				obj.Finalizers = []string{CIRunnerRecordFinalizer}
				obj.Labels = map[string]string{LabelCIRunner: ciRunnerValue, LabelCIGitProvider: "forge", LabelCILabel: "go"}
				c := ctrlfake.NewClientBuilder().WithScheme(scheme).WithObjects(obj).Build()
				r := &ProjectReconciler{Client: c}
				start, said := time.Now(), ""
				for time.Since(start) < 2*time.Hour {
					pool := &ciPool{blind: tc.blind}
					pool.in.provider, pool.in.runner.Label = "forge", "go"
					next, err := r.sweepRunnerPods(t.Context(), "shop", map[poolKey]*ciPool{{"forge", "go"}: pool}, tc.registered)
					if err != nil {
						t.Fatal(err)
					}
					for _, w := range pool.waits {
						said = w
					}
					if pool.live == 0 {
						break
					}
					if next == 0 {
						if !tc.blind {
							t.Fatal("nothing looks at the pod again")
						}
						next = time.Minute
					}
					time.Sleep(next)
				}
				var got corev1.Pod
				if err := c.Get(t.Context(), client.ObjectKeyFromObject(obj), &got); err != nil {
					t.Fatal(err)
				}
				if said != tc.waits {
					t.Errorf("the pool says it waits for %q, want %q", said, tc.waits)
				}
				if tc.gone == 0 {
					if got.DeletionTimestamp != nil || got.Annotations[AnnotationRunnerFate] != "" {
						t.Errorf("the pod went after %s, want it kept: %v", time.Since(start), got.Annotations)
					}
					return
				}
				if got.DeletionTimestamp == nil || got.Annotations[AnnotationRunnerFate] != RunnerFateLost ||
					got.Annotations[AnnotationRunnerFailure] != tc.why || time.Since(start) != tc.gone {
					t.Errorf("after %s the pod has %v, want it lost for %s after %s", time.Since(start), got.Annotations, tc.why, tc.gone)
				}
			})
		})
	}
}
