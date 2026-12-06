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

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// checksPlan is linterPlan with the linter Unit's checks set.
func checksPlan(ns string, checks factoryv1beta1.ChecksMode) scaffold.Tree {
	files := linterPlan(ns, 1)
	const anchor = "  deploymentRef: {name: k8s-manifests}\n"
	files[model.PlanModelFile] = scaffold.File{Data: []byte(strings.Replace(
		string(files[model.PlanModelFile].Data), anchor, anchor+"  checks: "+string(checks)+"\n", 1))}
	return files
}

func linterContainer(g Gomega, ns string) *factoryv1beta1.Unit {
	c := &factoryv1beta1.Unit{}
	g.Expect(k8sClient.Get(ctx, key(ns, "linter"), c)).To(Succeed())
	return c
}

// A prompt sets when an app's CI runs the full check (#977).
var _ = Describe("Problem checks", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("sets a prompt's checks on its Unit and leaves a hand-set one alone when the plan says nothing", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, linterPlan(ns, 1))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		Expect(linterContainer(Default, ns).Spec.Checks).To(Equal(factoryv1beta1.ChecksEveryChange))

		By("showing the planner each Unit's checks")
		Eventually(func(g Gomega) {
			g.Expect(string(gitFake.MainFiles(ns, problemRepo)[model.WorkspaceUnitsFile].Data)).
				To(ContainSubstring("checks: EveryChange"))
		}).Should(Succeed())

		By("setting BeforeRelease when round 2's prompt asks")
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() {
			problem.Spec.Prompts = []string{"Run the linter's heavy checks only when a release is prepared."}
		})).To(Succeed())
		planRound(ns, 2, 1, checksPlan(ns, factoryv1beta1.ChecksBeforeRelease))
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Round).To(Equal(int32(2)))
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		Expect(linterContainer(Default, ns).Spec.Checks).To(Equal(factoryv1beta1.ChecksBeforeRelease))

		By("saying in the round's summary that it can't take effect without a Standard")
		history := getProblem(Default, ns).Status.History
		Expect(history[len(history)-1].Summary).To(ContainSubstring(
			"linter asks for checks BeforeRelease, but has no Standard"))

		By("leaving a hand-set value alone when round 3's plan leaves checks out")
		unit := linterContainer(Default, ns)
		Expect(patch(unit, func() { unit.Spec.Checks = factoryv1beta1.ChecksEveryChange })).To(Succeed())
		problem = getProblem(Default, ns)
		Expect(patch(problem, func() {
			problem.Spec.Prompts = append(problem.Spec.Prompts, "Lint one more rule.")
		})).To(Succeed())
		planRound(ns, 3, 1, linterPlan(ns, 1))
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Round).To(Equal(int32(3)))
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		Expect(linterContainer(Default, ns).Spec.Checks).To(Equal(factoryv1beta1.ChecksEveryChange))
	})

	It("refuses a plan that sets the checks of a Unit the Problem didn't make", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, linterPlan(ns, 1))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		unit := linterContainer(Default, ns)
		Expect(patch(unit, func() { delete(unit.Labels, factoryv1beta1.LabelProblem) })).To(Succeed())

		problem := getProblem(Default, ns)
		Expect(patch(problem, func() {
			problem.Spec.Prompts = []string{"Run the heavy checks only before a release."}
		})).To(Succeed())
		planRound(ns, 2, 1, checksPlan(ns, factoryv1beta1.ChecksBeforeRelease))
		Eventually(func(g Gomega) {
			g.Expect(problemEventNotes(g, ns, eventPlanRefused)).To(ContainElement(And(
				ContainSubstring("Unit/linter"), ContainSubstring("the Problem didn't make this Unit"))))
		}).Should(Succeed())
		Expect(linterContainer(Default, ns).Spec.Checks).To(Equal(factoryv1beta1.ChecksEveryChange))
	})
})
