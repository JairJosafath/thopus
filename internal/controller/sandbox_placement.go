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
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/klog/v2"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// SandboxPlacement is where agent sandboxes run (#123): the install's, from
// the operator's --sandbox-placement, which an Agent's own fields replace one
// by one.
type SandboxPlacement struct {
	NodeSelector     map[string]string   `json:"nodeSelector,omitempty"`
	Tolerations      []corev1.Toleration `json:"tolerations,omitempty"`
	Affinity         *corev1.Affinity    `json:"affinity,omitempty"`
	RuntimeClassName string              `json:"runtimeClassName,omitempty"`
}

// ParseSandboxPlacement reads --sandbox-placement: a JSON object with any of
// nodeSelector, tolerations, affinity and runtimeClassName, as a pod spec
// spells them. Empty is no placement; an unknown field is an error, so a typo
// doesn't put every sandbox anywhere.
func ParseSandboxPlacement(text string) (SandboxPlacement, error) {
	var p SandboxPlacement
	if len(bytes.TrimSpace([]byte(text))) == 0 {
		return p, nil
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return SandboxPlacement{}, fmt.Errorf("want a JSON object of nodeSelector, tolerations, affinity and runtimeClassName: %w", err)
	}
	if dec.More() {
		return SandboxPlacement{}, fmt.Errorf("want one JSON object, found more after it")
	}
	return p, nil
}

// forAgent is the placement of agent's sandboxes: each of the Agent's fields
// that is set replaces the install's.
func (p SandboxPlacement) forAgent(agent *factoryv1beta1.Agent) SandboxPlacement {
	out := p
	if agent == nil {
		return out
	}
	spec := agent.Spec
	if len(spec.NodeSelector) > 0 {
		out.NodeSelector = spec.NodeSelector
	}
	if len(spec.Tolerations) > 0 {
		out.Tolerations = spec.Tolerations
	}
	if spec.Affinity != nil {
		out.Affinity = spec.Affinity
	}
	if spec.RuntimeClassName != "" {
		out.RuntimeClassName = spec.RuntimeClassName
	}
	return out
}

// apply puts the placement on a sandbox's pod.
func (p SandboxPlacement) apply(pod *corev1.PodSpec) {
	pod.NodeSelector = maps.Clone(p.NodeSelector)
	pod.Tolerations = slices.Clone(p.Tolerations)
	if p.Affinity != nil {
		pod.Affinity = p.Affinity.DeepCopy()
	}
	if p.RuntimeClassName != "" {
		pod.RuntimeClassName = new(p.RuntimeClassName)
	}
}

// fits reports whether a sandbox of this placement may run on node, as far as
// counting the install's agent slots goes: the node is ready and not cordoned,
// has the nodeSelector's labels, and every NoSchedule or NoExecute taint on it
// is tolerated. Affinity and the RuntimeClass aren't weighed.
func (p SandboxPlacement) fits(node *corev1.Node) bool {
	if node.Spec.Unschedulable || !nodeReady(node) {
		return false
	}
	for k, v := range p.NodeSelector {
		if got, ok := node.Labels[k]; !ok || got != v {
			return false
		}
	}
	for i := range node.Spec.Taints {
		taint := &node.Spec.Taints[i]
		if taint.Effect == corev1.TaintEffectPreferNoSchedule {
			continue
		}
		if !slices.ContainsFunc(p.Tolerations, func(t corev1.Toleration) bool {
			return t.ToleratesTaint(klog.Background(), taint, true)
		}) {
			return false
		}
	}
	return true
}

// nodeReady reports whether node's Ready condition is True.
func nodeReady(node *corev1.Node) bool {
	for _, c := range node.Status.Conditions {
		if c.Type == corev1.NodeReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}
