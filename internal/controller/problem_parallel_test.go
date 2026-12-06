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

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// parallelPlan is linterPlan with parallel.yaml relaying a prompt's n.
func parallelPlan(ns string, issues int, n int32) scaffold.Tree {
	files := linterPlan(ns, issues)
	files[model.PlanParallelFile] = scaffold.File{Data: []byte(fmt.Sprintf(
		"parallel: %d\nwhy: The prompt says \"build up to %d at a time\".\n", n, n))}
	return files
}

// Step 1 of docs/plans/done/problem-parallel.md: the Problem sets the parallel of the
// Crews it made.
var _ = Describe("Problem parallel", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("makes its Crews with the default, follows spec.parallel and sets a hand edit back", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, linterPlan(ns, 1))

		By("making the Crew with parallel 3 when the Problem says nothing")
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		Expect(linterCrew(Default, ns).Spec.Parallel).To(Equal(model.ProblemParallelDefault))
		Eventually(func(g Gomega) {
			app := problemApp(g, ns, "linter")
			g.Expect(app.Crew).To(Equal("linter"))
			g.Expect(app.Parallel).To(Equal(model.ProblemParallelDefault))
		}).Should(Succeed())

		By("patching the earlier round's Crew once spec.parallel is set")
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Parallel = 2 })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(linterCrew(g, ns).Spec.Parallel).To(Equal(int32(2)))
			g.Expect(problemApp(g, ns, "linter").Parallel).To(Equal(int32(2)))
		}).Should(Succeed())

		By("setting a hand edit of the Crew back")
		crew := linterCrew(Default, ns)
		Expect(patch(crew, func() { crew.Spec.Parallel = 5 })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(linterCrew(g, ns).Spec.Parallel).To(Equal(int32(2)))
		}).Should(Succeed())

		By("going back to the default once spec.parallel is removed")
		problem = getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Parallel = 0 })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(linterCrew(g, ns).Spec.Parallel).To(Equal(model.ProblemParallelDefault))
		}).Should(Succeed())
	})

	It("makes new Crews with spec.parallel and leaves a Crew it didn't make alone", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(&factoryv1beta1.Crew{ObjectMeta: objectMeta(ns, "other"), Spec: factoryv1beta1.CrewSpec{
			UnitRef:     factoryv1beta1.LocalRef{Name: "other"},
			Implementer: factoryv1beta1.LocalRef{Name: "implementer"}, Reviewer: factoryv1beta1.LocalRef{Name: "reviewer"},
			Parallel: 4}})
		problem := newProblem(ns, "cel-lens")
		problem.Spec.Parallel = 2
		mustCreate(problem)
		planRound(ns, 1, 1, linterPlan(ns, 1))

		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		Expect(linterCrew(Default, ns).Spec.Parallel).To(Equal(int32(2)))
		other := &factoryv1beta1.Crew{}
		Expect(k8sClient.Get(ctx, key(ns, "other"), other)).To(Succeed())
		Expect(other.Spec.Parallel).To(Equal(int32(4)))
	})

	// Step 2: a prompt says it, and the planner relays it in parallel.yaml.
	It("applies a prompt's parallel to every Crew the Problem made, earlier rounds' too", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, linterPlan(ns, 1))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		Expect(linterCrew(Default, ns).Spec.Parallel).To(Equal(model.ProblemParallelDefault))

		By("applying round 2's parallel.yaml of 2, from its new prompt, to round 1's Crew")
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Build up to 2 at a time."} })).To(Succeed())
		planRound(ns, 2, 1, parallelPlan(ns, 1, 2))
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Round).To(Equal(int32(2)))
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
			g.Expect(b.Status.Parallel).To(Equal(int32(2)))
			g.Expect(b.Status.ParallelRound).To(Equal(int32(2)))
		}).Should(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(linterCrew(g, ns).Spec.Parallel).To(Equal(int32(2)))
			g.Expect(problemApp(g, ns, "linter").Parallel).To(Equal(int32(2)))
		}).Should(Succeed())

		By("telling the planner where the number comes from")
		Eventually(func(g Gomega) {
			g.Expect(string(gitFake.MainFiles(ns, problemRepo)[model.ProblemFile].Data)).
				To(ContainSubstring("up to 2 issues at once, as a prompt of round 2 asked"))
		}).Should(Succeed())

		By("letting spec.parallel win over the prompt's number")
		problem = getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Parallel = 4 })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(linterCrew(g, ns).Spec.Parallel).To(Equal(int32(4)))
		}).Should(Succeed())

		By("refusing a parallel.yaml while spec.parallel is set")
		problem = getProblem(Default, ns)
		Expect(patch(problem, func() {
			problem.Spec.Prompts = append(problem.Spec.Prompts, "One at a time now.")
		})).To(Succeed())
		planRound(ns, 3, 1, parallelPlan(ns, 1, 1))
		Eventually(func(g Gomega) {
			g.Expect(problemEventNotes(g, ns, eventPlanRefused)).To(ContainElement(And(
				ContainSubstring(model.PlanParallelFile), ContainSubstring("spec.parallel sets it to 4"))))
		}).Should(Succeed())
		Expect(getProblem(Default, ns).Status.Parallel).To(Equal(int32(2)))

		By("going back to the prompt's number once spec.parallel is removed")
		problem = getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Parallel = 0 })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(linterCrew(g, ns).Spec.Parallel).To(Equal(int32(2)))
		}).Should(Succeed())
	})

	It("makes the first round's Crews with the number its plan relays", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, parallelPlan(ns, 1, 1))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		Expect(linterCrew(Default, ns).Spec.Parallel).To(Equal(int32(1)))
		Expect(getProblem(Default, ns).Status.Parallel).To(Equal(int32(1)))
	})

	DescribeTable("spec.parallel",
		func(parallel int32, valid bool) {
			problem := newProblem(newProjectNamespace(), "cel-lens")
			problem.Spec.Parallel = parallel
			err := k8sClient.Create(ctx, problem)
			if valid {
				Expect(err).NotTo(HaveOccurred())
			} else {
				Expect(err).To(MatchError(ContainSubstring("spec.parallel")))
			}
		},
		Entry("takes 1", int32(1), true),
		Entry("takes 5", int32(5), true),
		Entry("refuses 6", int32(6), false),
		Entry("refuses a negative number", int32(-1), false),
	)
})
