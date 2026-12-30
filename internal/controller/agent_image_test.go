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
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// #941: an Agent's image is its own or the one of the operator's release, and
// its status says which.
var _ = Describe("Agent image (#941)", func() {
	imageOf := func(g Gomega, ns, name string) string {
		var agent factoryv1beta1.Agent
		g.Expect(k8sClient.Get(ctx, key(ns, name), &agent)).To(Succeed())
		return agent.Status.Image
	}
	expectImages := func(ns, sandbox, image string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			pod := sandboxPodSpec(g, sandboxExists(g, ns, sandbox))
			g.Expect(append(append([]corev1.Container{}, pod.InitContainers...), pod.Containers...)).
				To(HaveEach(HaveField("Image", image)))
		}, "20s").Should(Succeed())
	}

	It("runs an Agent without an image on the operator's release", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		agent := newAgent(ns, 3)
		agent.Spec.Image = ""
		mustCreate(agent, newTask(ns, "add-crop", "Add crop"))
		expectImages(ns, "add-crop-r1-implement", testAgentImage)
		Eventually(imageOf).WithArguments(ns, "claude").Should(Equal(testAgentImage))
		var stored factoryv1beta1.Agent
		Expect(k8sClient.Get(ctx, key(ns, "claude"), &stored)).To(Succeed())
		Expect(stored.Spec.Image).To(BeEmpty(), "the operator fills in the image of a run, never the Agent's spec")
	})

	It("triages with an Agent without an image on the operator's release", func() {
		ns := newProjectNamespace()
		crew := triagingCrew(ns)
		triager := &factoryv1beta1.Agent{ObjectMeta: objectMeta(ns, "triager")}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(triager), triager)).To(Succeed())
		Expect(patch(triager, func() { triager.Spec.Image = "" })).To(Succeed())
		n := gitFake.AddIssue(ns, "orders-api", "Validate orders", "No SKU passes.", []string{model.LabelProposed})
		mustCreate(crew)
		expectImages(ns, fmt.Sprintf("orders-api-%d-triage-r1-triage", n), testAgentImage)
	})

	It("says in the status which image the next run gets", func() {
		ns := newProjectNamespace()
		agent := newAgent(ns, 3)
		external := externalAgentNamed(ns, "elsewhere", factoryv1beta1.ExternalImplementer)
		mustCreate(agent, external)
		Eventually(imageOf).WithArguments(ns, "claude").Should(Equal("thopus/agent-go:dev"))

		By("following the release once the Agent's own image is taken off")
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(agent), agent)).To(Succeed())
		Expect(patch(agent, func() { agent.Spec.Image = "" })).To(Succeed())
		Eventually(imageOf).WithArguments(ns, "claude").Should(Equal(testAgentImage))

		By("saying none for an external Agent, which the factory runs nothing for")
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(external), external)).To(Succeed())
		Expect(external.Status.Image).To(BeEmpty())
	})
})
