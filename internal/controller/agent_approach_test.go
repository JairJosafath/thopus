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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
)

// leanRefused is the Agent's CEL message for lean on a harness that can't
// honour it (docs/plans/done/harness-choice.md, decision 3).
const leanRefused = "approach lean is for harness claude-code or stand-in"

var _ = Describe("An Agent's approach (#550)", func() {
	It("is default unless told, and lean only on claude-code or stand-in", func() {
		ns := newProjectNamespace()
		plain := newAgent(ns, 3)
		mustCreate(plain)
		Expect(plain.Spec.Approach).To(Equal(factoryv1beta1.ApproachDefault))

		for _, h := range []factoryv1beta1.AgentHarness{factoryv1beta1.HarnessClaudeCode, factoryv1beta1.HarnessStandIn} {
			lean := newAgent(ns, 3)
			lean.Name, lean.Spec.Harness, lean.Spec.Approach = "lean-"+string(h), h, factoryv1beta1.ApproachLean
			Expect(k8sClient.Create(ctx, lean)).To(Succeed(), "lean on %s", h)
		}

		codex := newAgent(ns, 3)
		codex.Name, codex.Spec.Harness = "codex", factoryv1beta1.HarnessCodex
		mustCreate(codex)
		Expect(codex.Spec.Approach).To(Equal(factoryv1beta1.ApproachDefault))
		Expect(patch(codex, func() { codex.Spec.Approach = factoryv1beta1.ApproachLean })).To(
			MatchError(ContainSubstring(leanRefused)))

		leanCodex := newAgent(ns, 3)
		leanCodex.Name, leanCodex.Spec.Harness = "lean-codex", factoryv1beta1.HarnessCodex
		leanCodex.Spec.Approach = factoryv1beta1.ApproachLean
		Expect(k8sClient.Create(ctx, leanCodex)).To(MatchError(ContainSubstring(leanRefused)))

		for _, h := range []factoryv1beta1.AgentHarness{factoryv1beta1.HarnessOpenCode, factoryv1beta1.HarnessGeminiCLI} {
			lean := newAgent(ns, 3)
			lean.Name, lean.Spec.Harness, lean.Spec.Model = "lean-"+string(h), h, "some-model"
			lean.Spec.Approach = factoryv1beta1.ApproachLean
			Expect(k8sClient.Create(ctx, lean)).To(MatchError(ContainSubstring(leanRefused)), "lean on %s", h)
			lean.Spec.Approach = ""
			mustCreate(lean)
			Expect(lean.Spec.Approach).To(Equal(factoryv1beta1.ApproachDefault))
		}

		external := externalAgentNamed(ns, "laptop", factoryv1beta1.ExternalImplementer)
		external.Spec.Approach = factoryv1beta1.ApproachLean
		Expect(k8sClient.Create(ctx, external)).To(MatchError(ContainSubstring(leanRefused)))

		bad := newAgent(ns, 3)
		bad.Name, bad.Spec.Approach = "fast", "fast"
		Expect(k8sClient.Create(ctx, bad)).To(MatchError(ContainSubstring("spec.approach")))
	})

	It("reaches the sandbox, and the run keeps the approach it ran on after the Agent changes", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		agent := newAgent(ns, 3)
		agent.Spec.Approach = factoryv1beta1.ApproachLean
		mustCreate(agent, newTask(ns, "add-crop", "Add crop"))

		var sandbox *unstructured.Unstructured
		Eventually(func(g Gomega) { sandbox = sandboxExists(g, ns, "add-crop-r1-implement") }).Should(Succeed())
		Expect(sandbox.GetAnnotations()).To(HaveKeyWithValue(annotationRunApproach, "lean"))
		spec, _, _ := unstructured.NestedMap(sandbox.Object, "spec", "podTemplate", "spec")
		var pod corev1.PodSpec
		Expect(runtime.DefaultUnstructuredConverter.FromUnstructured(spec, &pod)).To(Succeed())
		Expect(pod.Containers[0].Env).To(ContainElement(corev1.EnvVar{Name: agentrunner.EnvApproach, Value: "lean"}))

		By("changing the Agent while the run is out")
		Expect(patch(agent, func() { agent.Spec.Approach = factoryv1beta1.ApproachDefault })).To(Succeed())
		gitFake.PushBranchHead(ns, "orders-api", "task/add-crop", "sha-r1")
		finishSandbox(ns, "add-crop-r1-implement", "add-crop",
			&agentrunner.Result{Role: "implement", Commit: "sha-r1"}, "")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "add-crop")
			g.Expect(task.Status.Runs).To(HaveLen(1))
			g.Expect(task.Status.Runs[0].Approach).To(Equal("lean"))
		}).Should(Succeed())

		By("running the next one on the Agent as it is now")
		gitFake.SetChecks(ns, "orders-api", "sha-r1", "success")
		Eventually(func(g Gomega) {
			review := sandboxExists(g, ns, "add-crop-r1-review-a1")
			g.Expect(review.GetAnnotations()).To(HaveKeyWithValue(annotationRunApproach, "default"))
		}).Should(Succeed())
	})
})
