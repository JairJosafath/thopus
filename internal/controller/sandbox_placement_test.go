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
	"reflect"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

func TestParseSandboxPlacement(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, text string
		want       SandboxPlacement
		wantErr    bool
	}{
		{name: "empty is none"},
		{name: "spaces are none", text: "  "},
		{name: "every field", text: `{"nodeSelector":{"pool":"agents"},"tolerations":[{"key":"spot","operator":"Exists"}],` +
			`"runtimeClassName":"gvisor"}`, want: SandboxPlacement{
			NodeSelector:     map[string]string{"pool": "agents"},
			Tolerations:      []corev1.Toleration{{Key: "spot", Operator: corev1.TolerationOpExists}},
			RuntimeClassName: "gvisor",
		}},
		{name: "a typo is refused", text: `{"nodeSelecter":{"pool":"agents"}}`, wantErr: true},
		{name: "not JSON", text: `pool=agents`, wantErr: true},
		{name: "two objects", text: `{} {}`, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseSandboxPlacement(tt.text)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err %v, want error %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestBuildSandboxPlacement: the sandbox pod carries where it runs, the
// install's unless the Agent says, field by field (#123).
func TestBuildSandboxPlacement(t *testing.T) {
	t.Parallel()
	scheme := runtime.NewScheme()
	if err := factoryv1beta1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	install := SandboxPlacement{
		NodeSelector:     map[string]string{"pool": "agents"},
		Tolerations:      []corev1.Toleration{{Key: "agents", Operator: corev1.TolerationOpExists}},
		RuntimeClassName: "gvisor",
	}
	away := &corev1.Affinity{PodAntiAffinity: &corev1.PodAntiAffinity{
		RequiredDuringSchedulingIgnoredDuringExecution: []corev1.PodAffinityTerm{{
			TopologyKey:   "kubernetes.io/hostname",
			LabelSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"app.kubernetes.io/name": "git-host"}},
		}},
	}}
	spot := []corev1.Toleration{{Key: "spot", Operator: corev1.TolerationOpEqual, Value: "true",
		Effect: corev1.TaintEffectNoSchedule}}
	for _, tt := range []struct {
		name    string
		install SandboxPlacement
		agent   factoryv1beta1.AgentSpec
		want    corev1.PodSpec
	}{
		{name: "anywhere by default"},
		{name: "the install's", install: install, want: corev1.PodSpec{NodeSelector: install.NodeSelector,
			Tolerations: install.Tolerations, RuntimeClassName: new("gvisor")}},
		{name: "the Agent's alone", agent: factoryv1beta1.AgentSpec{NodeSelector: map[string]string{"pool": "spot"},
			Tolerations: spot, Affinity: away, RuntimeClassName: "kata"},
			want: corev1.PodSpec{NodeSelector: map[string]string{"pool": "spot"}, Tolerations: spot, Affinity: away,
				RuntimeClassName: new("kata")}},
		{name: "the Agent's fields replace the install's one by one", install: install,
			agent: factoryv1beta1.AgentSpec{Tolerations: spot, Affinity: away},
			want: corev1.PodSpec{NodeSelector: install.NodeSelector, Tolerations: spot, Affinity: away,
				RuntimeClassName: new("gvisor")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			agent := &factoryv1beta1.Agent{ObjectMeta: objectMeta("apps", "claude"), Spec: tt.agent}
			agent.Spec.Image = "thopus/agent-go:dev"
			run := sandboxRun{
				task:   &factoryv1beta1.Task{ObjectMeta: objectMeta("apps", "add-crop")},
				status: &factoryv1beta1.TaskStatus{Round: 1},
				unit:   &factoryv1beta1.Unit{ObjectMeta: objectMeta("apps", "image-shrink")},
				agent:  agent,
				name:   "add-crop-r1-implement", role: "implement",
				placement: tt.install,
			}
			sandbox, err := buildSandbox(run, scheme, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			var pod corev1.PodSpec
			spec := sandbox.Object["spec"].(map[string]any)["podTemplate"].(map[string]any)["spec"].(map[string]any)
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(spec, &pod); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(pod.NodeSelector, tt.want.NodeSelector) {
				t.Errorf("nodeSelector %v, want %v", pod.NodeSelector, tt.want.NodeSelector)
			}
			if !reflect.DeepEqual(pod.Tolerations, tt.want.Tolerations) {
				t.Errorf("tolerations %v, want %v", pod.Tolerations, tt.want.Tolerations)
			}
			if !reflect.DeepEqual(pod.Affinity, tt.want.Affinity) {
				t.Errorf("affinity %v, want %v", pod.Affinity, tt.want.Affinity)
			}
			if !reflect.DeepEqual(pod.RuntimeClassName, tt.want.RuntimeClassName) {
				t.Errorf("runtimeClassName %v, want %v", pod.RuntimeClassName, tt.want.RuntimeClassName)
			}
		})
	}
}

func TestSandboxPlacementFits(t *testing.T) {
	t.Parallel()
	node := func(labels map[string]string, taints ...corev1.Taint) *corev1.Node {
		return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "n", Labels: labels},
			Spec: corev1.NodeSpec{Taints: taints}, Status: corev1.NodeStatus{
				Conditions: []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}}}
	}
	controlPlane := corev1.Taint{Key: "node-role.kubernetes.io/control-plane", Effect: corev1.TaintEffectNoSchedule}
	spot := corev1.Taint{Key: "spot", Value: "true", Effect: corev1.TaintEffectNoSchedule}
	placement := SandboxPlacement{NodeSelector: map[string]string{"pool": "agents"},
		Tolerations: []corev1.Toleration{{Key: "spot", Operator: corev1.TolerationOpEqual, Value: "true"}}}
	agents := map[string]string{"pool": "agents"}

	cordoned := node(nil)
	cordoned.Spec.Unschedulable = true
	notReady := node(nil)
	notReady.Status.Conditions[0].Status = corev1.ConditionFalse
	noStatus := node(nil)
	noStatus.Status = corev1.NodeStatus{}
	for _, tt := range []struct {
		name      string
		placement SandboxPlacement
		node      *corev1.Node
		want      bool
	}{
		{name: "a plain node", node: node(nil), want: true},
		{name: "a cordoned one", node: cordoned},
		{name: "one not ready", node: notReady},
		{name: "one with no Ready condition", node: noStatus},
		{name: "the control plane's taint", node: node(nil, controlPlane)},
		{name: "a PreferNoSchedule taint", node: node(nil, corev1.Taint{Key: "x",
			Effect: corev1.TaintEffectPreferNoSchedule}), want: true},
		{name: "the selector's labels", placement: placement, node: node(agents), want: true},
		{name: "not the selector's labels", placement: placement, node: node(map[string]string{"pool": "git"})},
		{name: "a tolerated taint", placement: placement, node: node(agents, spot), want: true},
		{name: "a taint not tolerated", placement: placement, node: node(agents, spot, controlPlane)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.placement.fits(tt.node); got != tt.want {
				t.Errorf("fits %v, want %v", got, tt.want)
			}
		})
	}
}
