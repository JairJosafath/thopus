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
	"k8s.io/apimachinery/pkg/api/equality"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// personFor is one rule: a person approves what is under paths, or everything.
func personFor(paths ...string) []factoryv1beta1.ApprovalRule {
	return []factoryv1beta1.ApprovalRule{{Paths: paths, Require: factoryv1beta1.ApprovalPerson}}
}

// #736 (docs/plans/done/crew-defaults.md): the approval rules and the task budget a
// person sets on the Problem are those of the Crews it makes.
var _ = Describe("Problem crew defaults", func() {
	var ns string
	BeforeEach(func() {
		ns = newProjectNamespace()
		createFactory(ns)
		problemAgents(ns, 3)
	})

	setDefaults := func(d factoryv1beta1.ProblemCrewDefaults) {
		GinkgoHelper()
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.CrewDefaults = d })).To(Succeed())
	}
	editCrew := func(change func(*factoryv1beta1.Crew)) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			crew := linterCrew(g, ns)
			change(crew)
			g.Expect(k8sClient.Update(ctx, crew)).To(Succeed())
		}).Should(Succeed())
	}
	crewHas := func(rules []factoryv1beta1.ApprovalRule, budget int32) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			crew := linterCrew(g, ns)
			g.Expect(equality.Semantic.DeepEqual(crew.Spec.Approval, rules)).To(BeTrue(),
				"the Crew's rules are %+v, want %+v", crew.Spec.Approval, rules)
			g.Expect(crew.Spec.TaskBudgetUSD).To(Equal(budget))
		}).Should(Succeed())
	}
	// reconciled waits until the Problem has acted on its newest spec: the
	// parallel it writes in the same patch as the defaults is on the Crew.
	reconciled := func(parallel int32) {
		GinkgoHelper()
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Parallel = parallel })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(linterCrew(g, ns).Spec.Parallel).To(Equal(parallel))
		}).Should(Succeed())
	}

	It("makes a Crew with the Problem's rules and budget", func() {
		problem := newProblem(ns, "cel-lens")
		problem.Spec.CrewDefaults = factoryv1beta1.ProblemCrewDefaults{Approval: personFor(), TaskBudgetUSD: 20}
		mustCreate(problem)
		var created *factoryv1beta1.Crew
		planRound(ns, 1, 1, linterPlan(1))
		Eventually(func(g Gomega) { created = linterCrew(g, ns) }).Should(Succeed())
		Expect(created.Spec.Approval).To(Equal(personFor()), "from its first moment, not a reconcile later")
		Expect(created.Spec.TaskBudgetUSD).To(Equal(int32(20)))
	})

	It("leaves the Crews of a Problem without defaults as they were", func() {
		mustCreate(newProblem(ns, "cel-lens"))
		planRoundOf(ns, 1, "", linterPlan(1))
		crewHas(nil, 0)
		editCrew(func(c *factoryv1beta1.Crew) { c.Spec.Approval, c.Spec.TaskBudgetUSD = personFor("docs/"), 5 })
		reconciled(2)
		crewHas(personFor("docs/"), 5)
		Expect(linterCrew(Default, ns).Annotations).NotTo(HaveKey(factoryv1beta1.AnnotationProblemCrewDefaults))
	})

	It("reaches the Crews that follow it, and keeps what a person set on one", func() {
		mustCreate(newProblem(ns, "cel-lens"))
		planRoundOf(ns, 1, "", linterPlan(1))

		By("giving a Crew made earlier, with none of its own, the Problem's")
		setDefaults(factoryv1beta1.ProblemCrewDefaults{Approval: personFor(), TaskBudgetUSD: 20})
		crewHas(personFor(), 20)
		setDefaults(factoryv1beta1.ProblemCrewDefaults{Approval: personFor("*migrations/*"), TaskBudgetUSD: 30})
		crewHas(personFor("*migrations/*"), 30)

		By("keeping a budget set by hand while the rules go on following")
		editCrew(func(c *factoryv1beta1.Crew) { c.Spec.TaskBudgetUSD = 5 })
		reconciled(2)
		setDefaults(factoryv1beta1.ProblemCrewDefaults{Approval: personFor(), TaskBudgetUSD: 40})
		crewHas(personFor(), 5)

		By("keeping rules set by hand, even looser ones")
		own := []factoryv1beta1.ApprovalRule{{Require: factoryv1beta1.ApprovalReviewer}}
		editCrew(func(c *factoryv1beta1.Crew) { c.Spec.Approval = own })
		reconciled(3)
		crewHas(own, 5)
		Expect(linterCrew(Default, ns).Annotations).NotTo(HaveKey(factoryv1beta1.AnnotationProblemCrewDefaults))

		By("giving a Crew cleared by hand the Problem's again")
		editCrew(func(c *factoryv1beta1.Crew) { c.Spec.Approval, c.Spec.TaskBudgetUSD = nil, 0 })
		crewHas(personFor(), 40)

		By("taking them off once the Problem has none")
		setDefaults(factoryv1beta1.ProblemCrewDefaults{})
		crewHas(nil, 0)
	})

	// #994: whatever a person chose on a Crew's page, no round undoes.
	It("leaves what a person chose for a Crew as it was, round after round", func() {
		mustCreate(newProblem(ns, "cel-lens"))
		setDefaults(factoryv1beta1.ProblemCrewDefaults{Approval: personFor(), TaskBudgetUSD: 20})
		planRoundOf(ns, 1, "", linterPlan(1))
		crewHas(personFor(), 20)
		named := func(name string) *factoryv1beta1.LocalRef { return &factoryv1beta1.LocalRef{Name: name} }
		var chosen factoryv1beta1.CrewSpec
		editCrew(func(c *factoryv1beta1.Crew) {
			c.Spec.Triager, c.Spec.Verifier = named("reviewer"), named("reviewer")
			c.Spec.SpecWriter, c.Spec.SpecApproval = named("planner"), factoryv1beta1.SpecApprovalReviewer
			c.Spec.Routes = []factoryv1beta1.CrewRoute{{Label: "hard", Implementer: named("planner")}}
			c.Spec.Approval, c.Spec.TaskBudgetUSD = personFor("docs/"), 5
			c.Spec.Schedules = []factoryv1beta1.CrewSchedule{{Name: "docs", Cron: "30 7 * * 1",
				TimeZone: "Europe/Amsterdam", Goal: "Read the docs against the code."}}
			chosen = *c.Spec.DeepCopy()
		})
		planRoundOf(ns, 2, "Lint VAPs too.", linterPlan(2))
		reconciled(3)
		chosen.Parallel = 3
		Expect(linterCrew(Default, ns).Spec).To(Equal(chosen))
	})

	It("never touches a Crew it didn't make", func() {
		mustCreate(&factoryv1beta1.Crew{ObjectMeta: objectMeta(ns, "other"), Spec: factoryv1beta1.CrewSpec{
			UnitRef:     factoryv1beta1.LocalRef{Name: "other"},
			Implementer: factoryv1beta1.LocalRef{Name: "implementer"}, Reviewer: factoryv1beta1.LocalRef{Name: "reviewer"}}})
		problem := newProblem(ns, "cel-lens")
		problem.Spec.CrewDefaults = factoryv1beta1.ProblemCrewDefaults{Approval: personFor(), TaskBudgetUSD: 20}
		mustCreate(problem)
		planRoundOf(ns, 1, "", linterPlan(1))
		other := &factoryv1beta1.Crew{}
		Expect(k8sClient.Get(ctx, key(ns, "other"), other)).To(Succeed())
		Expect(other.Spec.Approval).To(BeEmpty())
		Expect(other.Spec.TaskBudgetUSD).To(BeZero())
	})

	DescribeTable("refuses",
		func(d factoryv1beta1.ProblemCrewDefaults, message string) {
			problem := newProblem(ns, "cel-lens")
			problem.Spec.CrewDefaults = d
			Expect(k8sClient.Create(ctx, problem)).To(MatchError(ContainSubstring(message)))
		},
		Entry("a path from the root", factoryv1beta1.ProblemCrewDefaults{Approval: personFor("/migrations/")}, "no leading /"),
		Entry("an empty path", factoryv1beta1.ProblemCrewDefaults{Approval: personFor("")},
			"spec.crewDefaults.approval[0].paths[0]"),
		Entry("a rule that asks nothing", factoryv1beta1.ProblemCrewDefaults{
			Approval: []factoryv1beta1.ApprovalRule{{Paths: []string{"docs/"}}}}, "spec.crewDefaults.approval[0].require"),
		Entry("a word it doesn't know", factoryv1beta1.ProblemCrewDefaults{
			Approval: []factoryv1beta1.ApprovalRule{{Require: "Team"}}}, "spec.crewDefaults.approval[0].require"),
		Entry("a size below one line", factoryv1beta1.ProblemCrewDefaults{
			Approval: []factoryv1beta1.ApprovalRule{{ChangedLinesOver: -1, Require: factoryv1beta1.ApprovalPerson}}},
			"spec.crewDefaults.approval[0].changedLinesOver"),
		Entry("17 rules", factoryv1beta1.ProblemCrewDefaults{Approval: make([]factoryv1beta1.ApprovalRule, 17)},
			"must have at most 16 items"),
		Entry("a budget below one dollar", factoryv1beta1.ProblemCrewDefaults{TaskBudgetUSD: -1},
			"spec.crewDefaults.taskBudgetUSD"),
	)
})
