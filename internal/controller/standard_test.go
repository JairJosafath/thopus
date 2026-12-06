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
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// newStandard returns a Standard that fits the named Frameworks, served by the
// fake Git host with an AGENTS.md and a Makefile.
func newStandard(ns, name string, frameworks ...string) *factoryv1beta1.Standard {
	gitFake.AddTemplate(templatesURL+name, "v1.0.0", scaffold.Tree{
		"AGENTS.md.tmpl": {Data: []byte("Rules for {{ .Unit }}, checked by {{ .Standard }}\n")},
		"Makefile":       {Data: []byte("check:\n\ttrue\n")},
	})
	return &factoryv1beta1.Standard{
		ObjectMeta: objectMeta(ns, name),
		Spec: factoryv1beta1.StandardSpec{
			CatalogEntrySpec:    newCatalogSpec(templatesURL+name, "v1.0.0", factoryv1beta1.UnitTypeService),
			SupportedFrameworks: frameworks,
		},
	}
}

var _ = Describe("Unit Standard", func() {
	It("fails a Unit whose Standard does not list its Framework", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "strict"}
		mustCreate(newHandProblem(ns, "webshop-core"), newStandard(ns, "strict", "go-cli"), unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitFailed))
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionChoicesValid)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonUnsupportedFramework))
			g.Expect(cond.Message).To(Equal("strict does not support python-fastapi"))
		}).Should(Succeed())
	})

	It("waits for a missing Standard", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		mustCreate(newHandProblem(ns, "webshop-core"), unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitPending))
			g.Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionReferencesResolved)).
				To(HaveField("Message", "Standard python-strict not found"))
		}).Should(Succeed())

		mustCreate(newStandard(ns, "python-strict", "python-fastapi"))
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
		}).Should(Succeed())
	})

	It("scaffolds a fitting Standard as the second layer", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		mustCreate(newHandProblem(ns, "webshop-core"), newStandard(ns, "python-strict", "python-fastapi"), unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
			g.Expect(unit.Status.ScaffoldedFrom).To(HaveLen(4))
			g.Expect(unit.Status.ScaffoldedFrom[1]).To(Equal("python-strict@v1.0.0"))
		}).Should(Succeed())
		files := gitFake.Repo(ns, "orders-api").Files
		Expect(string(files["AGENTS.md"].Data)).To(Equal("Rules for orders-api, checked by python-strict\n"))
	})

	It("protects main and reports its checks when the Unit has a Standard", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		plain := newUnit(ns, "orders-worker", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(newHandProblem(ns, "webshop-core"), newStandard(ns, "python-strict", "python-fastapi"), unit, plain)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-worker"), plain)).To(Succeed())
			g.Expect(plain.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
		}).Should(Succeed())
		Expect(gitFake.ProtectedBranches(ns, "orders-api")).To(Equal([]string{"main"}))
		Expect(gitFake.ProtectedBranches(ns, "orders-worker")).To(BeEmpty())

		// Checks are polled, from the scaffold on, with nothing else touching the
		// Unit (a nudge here once hid that polling never started).
		gitFake.SetChecks(ns, "orders-api", "main", "success")
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Checks).NotTo(BeNil())
			g.Expect(unit.Status.Checks.State).To(Equal("success"))
		}).Should(Succeed())
		Expect(plain.Status.Checks).To(BeNil())
	})

	It("is adopted by the Project, like the other catalog entries", func() {
		ns := newProjectNamespace()
		standard := newStandard(ns, "python-strict", "python-fastapi")
		agent := &factoryv1beta1.Agent{ObjectMeta: objectMeta(ns, "claude"),
			Spec: factoryv1beta1.AgentSpec{Image: "thopus/agent-go:dev"}}
		mustCreate(standard, agent)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "python-strict"), standard)).To(Succeed())
			g.Expect(standard.OwnerReferences).To(ContainElement(HaveField("Kind", "Project")))
			g.Expect(k8sClient.Get(ctx, key(ns, "claude"), agent)).To(Succeed())
			g.Expect(agent.OwnerReferences).To(ContainElement(HaveField("Kind", "Project")))
			g.Expect(agent.Spec.MaxRounds).To(Equal(int32(3)))
		}).Should(Succeed())
	})
})

var _ = Describe("Agent network fence", func() {
	It("gives each project a NetworkPolicy for its agent sandboxes", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		var policy networkingv1.NetworkPolicy
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, AgentNetworkPolicyName), &policy)).To(Succeed())
			g.Expect(policy.Spec.Egress).To(HaveLen(5))
		}).Should(Succeed())
		Expect(policy.Spec.PodSelector.MatchLabels).To(HaveKeyWithValue(LabelAgentSandbox, "true"))
		Expect(policy.Spec.Ingress).To(BeEmpty())
		Expect(policy.Spec.Egress[1].To[0].IPBlock.Except).To(ContainElement("10.0.0.0/8"))
		Expect(policy.Spec.Egress[2].To[0].NamespaceSelector.MatchLabels).
			To(HaveKeyWithValue("kubernetes.io/metadata.name", "forge"))
		// The project's own test environment pods, on thopus-env's port
		// (docs/plans/done/test-environments.md, T5).
		envs := policy.Spec.Egress[3]
		Expect(envs.To).To(HaveLen(1))
		Expect(envs.To[0].NamespaceSelector).To(BeNil())
		Expect(envs.To[0].PodSelector.MatchLabels).To(Equal(map[string]string{
			"app.kubernetes.io/component": model.TestEnvComponent}))
		Expect(envs.Ports).To(HaveLen(1))
		Expect(envs.Ports[0].Port.IntValue()).To(Equal(model.TestEnvPort))
		// The model proxy (#1136): the sandboxes reach it, and nothing else in
		// the release namespace.
		proxy := policy.Spec.Egress[4]
		Expect(proxy.To).To(HaveLen(1))
		Expect(proxy.To[0].NamespaceSelector.MatchLabels).
			To(Equal(map[string]string{"kubernetes.io/metadata.name": operatorNamespace}))
		Expect(proxy.To[0].PodSelector.MatchLabels).To(Equal(map[string]string{"app.kubernetes.io/name": ModelProxyAppName}))
		Expect(proxy.Ports).To(HaveLen(1))
		Expect(proxy.Ports[0].Port.IntValue()).To(Equal(ModelProxyPort))
		Expect(policy.OwnerReferences).To(ContainElement(HaveField("Kind", "Project")))
	})
})
