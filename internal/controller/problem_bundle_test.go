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
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// bundledLinterPlan is linterPlan with the linter on bundle instead of its sides.
func bundledLinterPlan(ns, bundle string) scaffold.Tree {
	GinkgoHelper()
	files := linterPlan(ns, 1)
	sides := "  frameworkRef: {name: python-fastapi}\n  computeRef: {name: small}\n  deploymentRef: {name: k8s-manifests}\n"
	docs := string(files[model.PlanModelFile].Data)
	Expect(docs).To(ContainSubstring(sides))
	files[model.PlanModelFile] = scaffold.File{Data: []byte(strings.Replace(docs, sides, "  bundleRef: {name: "+bundle+"}\n", 1))}
	return files
}

// #1622: the planner may name a Bundle instead of the four sides.
var _ = Describe("Problem rounds on a Bundle", func() {
	It("lists the Bundles in catalog.yaml, refuses one that doesn't support the type, and applies one that does", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		problemAgents(ns, 2)
		mustCreate(newBundle(ns, "python-service", "python-fastapi", "small", "k8s-manifests"),
			newBundle(ns, "go-operator", "go-kubebuilder", "", ""))
		mustCreate(newProblem(ns, "cel-lens"))

		By("listing each Bundle with its entries and the types they all support")
		Eventually(func(g Gomega) {
			getTask(g, ns, "cel-lens-plan-1")
			catalog := string(gitFake.MainFiles(ns, problemRepo)[model.WorkspaceCatalogFile].Data)
			g.Expect(catalog).To(ContainSubstring("bundles:\n    - name: go-operator\n      framework: go-kubebuilder\n" +
				"      supportedTypes:\n        - operator\n    - name: python-service\n      framework: python-fastapi\n" +
				"      compute: small\n      deployment: k8s-manifests\n      supportedTypes:\n        - service\n"))
		}).Should(Succeed())

		By("refusing a service on a Bundle whose Framework doesn't support it, as the Unit would")
		planRound(ns, 1, 1, bundledLinterPlan(ns, "go-operator"))
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(task.Status.Round).To(Equal(int32(2)))
			g.Expect(task.Status.Feedback).To(ContainSubstring(
				"Unit/linter: bundleRef: bundle go-operator: go-kubebuilder does not support service"))
		}).Should(Succeed())
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "linter"), &factoryv1beta1.Unit{}))).To(BeTrue())

		By("making the Unit on the Bundle, with none of the sides, and expanding it")
		planRound(ns, 1, 2, bundledLinterPlan(ns, "python-service"))
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionPlanned)).To(And(
				HaveField("Status", metav1.ConditionTrue), HaveField("Reason", model.ReasonApplied)))
		}).Should(Succeed())
		unit := &factoryv1beta1.Unit{}
		Expect(k8sClient.Get(ctx, key(ns, "linter"), unit)).To(Succeed())
		Expect(unit.Spec.BundleRef).To(Equal(&factoryv1beta1.LocalRef{Name: "python-service"}))
		Expect(unit.Spec.FrameworkRef.Name).To(BeEmpty())
		Expect(unit.Spec.ComputeRef).To(BeNil())
		Expect(unit.Spec.DeploymentRef).To(BeNil())
		Expect(unit.Status.Bundle).To(Equal(&factoryv1beta1.UnitBundleStatus{Name: "python-service",
			Framework: "python-fastapi", Compute: "small", Deployment: "k8s-manifests"}))
		Expect(getProblem(Default, ns).Status.Created).To(ContainElement(
			factoryv1beta1.ProblemObject{Kind: "Unit", Name: "linter"}))
	})
})
