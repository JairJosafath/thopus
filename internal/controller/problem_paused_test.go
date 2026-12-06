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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// runningLinterTask makes a Task of the linter's Crew that stays running: its
// Agent doesn't exist, so it waits for one.
func runningLinterTask(ns, name string) {
	GinkgoHelper()
	task := newTask(ns, name, "Add a lint rule.")
	task.Labels = map[string]string{LabelCrew: "linter"}
	task.Spec.UnitRef = factoryv1beta1.LocalRef{Name: "linter"}
	task.Spec.AgentRef = factoryv1beta1.LocalRef{Name: "nobody"}
	mustCreate(task)
}

// endLinterTask sets the Task's phase to a final one, as its round would.
func endLinterTask(ns, name string, phase factoryv1beta1.TaskPhase) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		task := getTask(g, ns, name)
		task.Status.Phase, task.Status.CompletedAt = phase, &metav1.Time{Time: time.Now()}
		g.Expect(k8sClient.Status().Update(ctx, task)).To(Succeed())
	}).Should(Succeed())
}

// pausedMessage waits for the Problem's Paused condition to be True with message.
func pausedMessage(ns, message string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		cond := condition(getProblem(g, ns).Status.Conditions, factoryv1beta1.ConditionPaused)
		g.Expect(cond).NotTo(BeNil())
		g.Expect(cond.Status).To(Equal(metav1.ConditionTrue))
		g.Expect(cond.Message).To(Equal(message))
	}).Should(Succeed())
}

// Decisions 4 and 5 of docs/plans/done/upgrade-in-place.md (#683).
var _ = Describe("Problem paused", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("pauses and marks its Crews, holds a prompt, counts down its Tasks and resumes only what it paused", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, linterPlan(ns, 0))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())

		By("a person pausing one of the Problem's Crews by hand, and keeping a Crew of their own")
		crewOf := func(name string, labels map[string]string, paused bool) *factoryv1beta1.Crew {
			om := objectMeta(ns, name)
			om.Labels = labels
			return &factoryv1beta1.Crew{ObjectMeta: om, Spec: factoryv1beta1.CrewSpec{
				UnitRef:     factoryv1beta1.LocalRef{Name: name},
				Implementer: factoryv1beta1.LocalRef{Name: "implementer"}, Reviewer: factoryv1beta1.LocalRef{Name: "reviewer"},
				Paused: paused}}
		}
		mustCreate(crewOf("by-hand", map[string]string{factoryv1beta1.LabelProblem: "cel-lens"}, true))
		mustCreate(crewOf("other", nil, false))
		runningLinterTask(ns, "linter-a")
		runningLinterTask(ns, "linter-b")

		By("pausing the Problem")
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Paused = true })).To(Succeed())
		getCrew := func(g Gomega, name string) *factoryv1beta1.Crew {
			crew := &factoryv1beta1.Crew{}
			g.Expect(k8sClient.Get(ctx, key(ns, name), crew)).To(Succeed())
			return crew
		}
		Eventually(func(g Gomega) {
			linter := getCrew(g, "linter")
			g.Expect(linter.Spec.Paused).To(BeTrue())
			g.Expect(linter.Annotations).To(HaveKeyWithValue(factoryv1beta1.AnnotationPausedBy, factoryv1beta1.PausedByProblem))
		}).Should(Succeed())
		byHand := getCrew(Default, "by-hand")
		Expect(byHand.Spec.Paused).To(BeTrue())
		Expect(byHand.Annotations).NotTo(HaveKey(factoryv1beta1.AnnotationPausedBy))
		Expect(getCrew(Default, "other").Spec.Paused).To(BeFalse())
		pausedMessage(ns, "Paused; 2 Tasks still running: linter-a, linter-b")

		By("setting a hand unpause of a Crew it paused back")
		linter := getCrew(Default, "linter")
		Expect(patch(linter, func() { linter.Spec.Paused = false })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(getCrew(g, "linter").Spec.Paused).To(BeTrue())
		}).Should(Succeed())

		By("holding a new prompt")
		problem = getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Add a rule."} })).To(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Round).To(Equal(int32(1)))
		}, "2s").Should(Succeed())

		By("counting the running Tasks down to nothing")
		endLinterTask(ns, "linter-a", factoryv1beta1.TaskMerged)
		pausedMessage(ns, "Paused; 1 Task still running: linter-b")
		endLinterTask(ns, "linter-b", factoryv1beta1.TaskFailed)
		pausedMessage(ns, "Paused; nothing is running")

		By("resuming: the Crew it paused goes on, the one paused by hand stays paused")
		problem = getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Paused = false })).To(Succeed())
		Eventually(func(g Gomega) {
			linter := getCrew(g, "linter")
			g.Expect(linter.Spec.Paused).To(BeFalse())
			g.Expect(linter.Annotations).NotTo(HaveKey(factoryv1beta1.AnnotationPausedBy))
			b := getProblem(g, ns)
			cond := condition(b.Status.Conditions, factoryv1beta1.ConditionPaused)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(b.Status.Round).To(Equal(int32(2)))
		}).Should(Succeed())
		Expect(getCrew(Default, "by-hand").Spec.Paused).To(BeTrue())
		Expect(getCrew(Default, "other").Spec.Paused).To(BeFalse())
	})

	It("lets a planner Task already started run to its end and makes its Crews paused", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Round).To(Equal(int32(1)))
		}).Should(Succeed())

		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Paused = true })).To(Succeed())
		pausedMessage(ns, "Paused; 1 Task still running: cel-lens-plan-1")

		planRound(ns, 1, 1, linterPlan(ns, 0))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		crew := linterCrew(Default, ns)
		Expect(crew.Spec.Paused).To(BeTrue())
		Expect(crew.Annotations).To(HaveKeyWithValue(factoryv1beta1.AnnotationPausedBy, factoryv1beta1.PausedByProblem))
		pausedMessage(ns, "Paused; nothing is running")
	})

	It("starts no planner for a Problem made paused, until it resumes", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		problem.Spec.Paused = true
		mustCreate(problem)
		pausedMessage(ns, "Paused; nothing is running")
		Consistently(func(g Gomega) {
			var tasks factoryv1beta1.TaskList
			g.Expect(k8sClient.List(ctx, &tasks, client.InNamespace(ns))).To(Succeed())
			g.Expect(tasks.Items).To(BeEmpty())
			g.Expect(getProblem(g, ns).Status.Round).To(BeZero())
		}, "2s").Should(Succeed())

		problem = getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Paused = false })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, "cel-lens-plan-1")).NotTo(BeNil())
		}).Should(Succeed())
	})
})
