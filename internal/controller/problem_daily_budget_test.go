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
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
)

// #755 (docs/plans/done/daily-budget.md): once an app's agent runs cost its
// Problem's dailyBudgetUSD in a UTC day, none starts until the next day or a
// higher budget.
var _ = Describe("Problem daily budget", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	problemNamed := func(g Gomega, name string) *factoryv1beta1.Problem {
		problem := &factoryv1beta1.Problem{}
		g.Expect(k8sClient.Get(ctx, key(ns, name), problem)).To(Succeed())
		return problem
	}
	setBudget := func(name string, usd int32) {
		GinkgoHelper()
		problem := problemNamed(Default, name)
		Expect(patch(problem, func() { problem.Spec.DailyBudgetUSD = usd })).To(Succeed())
	}
	// spend runs a Task on orders-api whose first round cost milliUSD.
	spend := func(name string, milliUSD int64) {
		GinkgoHelper()
		mustCreate(newTask(ns, name, "Add crop"))
		finishSandboxPushing(ns, name, milliUSD)
	}
	waits := func(name string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			cond := condition(getTask(g, ns, name).Status.Conditions, ConditionProgressing)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(model.ReasonOverDailyBudget))
			g.Expect(cond.Message).To(MatchRegexp(`^The app's agent runs cost \$1\.00 today, at its daily budget of \$1\.00; ` +
				`no run starts until \d{4}-\d\d-\d\d 00:00 UTC, or until you raise the Problem's dailyBudgetUSD$`))
		}).Should(Succeed())
	}
	noSandbox := func(name string) {
		GinkgoHelper()
		Consistently(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, name), newSandbox()))
		}).Should(BeTrue())
	}

	It("starts no review once the app's runs cost it, says so once, and goes on when it is raised", func() {
		readyUnit(ns)
		mustCreate(newAgent(ns, 3), &factoryv1beta1.Agent{ObjectMeta: objectMeta(ns, "reviewer"),
			Spec: factoryv1beta1.AgentSpec{Image: "thopus/agent-go:dev", MaxRounds: 3}})
		setBudget("webshop-core", 1)
		task := newTask(ns, "add-crop", "Add crop")
		task.Spec.ReviewerRef = &factoryv1beta1.LocalRef{Name: "reviewer"}
		mustCreate(task)
		finishSandboxPushing(ns, "add-crop", 1000)
		gitFake.SetChecks(ns, "orders-api", "sha-add-crop", "success")
		waits("add-crop")
		noSandbox("add-crop-r1-review-a1")
		Eventually(func(g Gomega) {
			status := problemNamed(g, "webshop-core").Status
			g.Expect(status.DailySpend).NotTo(BeNil())
			g.Expect(status.DailySpend.CostMilliUSD).To(Equal(int64(1000)))
			g.Expect(status.DailySpend.WaitingTasks).To(Equal(int32(1)))
			cond := condition(status.Conditions, factoryv1beta1.ConditionWithinDailyBudget)
			g.Expect(cond).To(HaveField("Reason", model.ReasonOverDailyBudget))
			g.Expect(status.NeedsYou).To(ConsistOf(And(HaveField("Kind", model.AttentionProblem),
				HaveField("Name", "webshop-core"), HaveField("Question", ContainSubstring("and 1 task waits until")))))
			g.Expect(status.NeedsYouWaiting).To(Equal(int32(1)))
		}).Should(Succeed())

		By("raising the budget")
		setBudget("webshop-core", 2)
		Eventually(func(g Gomega) { sandboxExists(g, ns, "add-crop-r1-review-a1") }).Should(Succeed())
		Eventually(func(g Gomega) {
			status := problemNamed(g, "webshop-core").Status
			g.Expect(condition(status.Conditions, factoryv1beta1.ConditionWithinDailyBudget)).
				To(HaveField("Reason", model.ReasonWithinBudget))
			g.Expect(status.NeedsYou).To(BeEmpty())
		}).Should(Succeed())

		By("taking the budget off, which leaves nothing of it")
		setBudget("webshop-core", 0)
		Eventually(func(g Gomega) {
			status := problemNamed(g, "webshop-core").Status
			g.Expect(status.DailySpend).To(BeNil())
			g.Expect(condition(status.Conditions, factoryv1beta1.ConditionWithinDailyBudget)).To(BeNil())
		}).Should(Succeed())
	})

	It("keeps a deleted Task counted, and starts again the next day", func() {
		readyUnit(ns)
		mustCreate(newAgent(ns, 3))
		setBudget("webshop-core", 1)
		spend("add-crop", 1000)
		Eventually(func(g Gomega) {
			g.Expect(problemNamed(g, "webshop-core").Status.DailySpend).To(HaveField("CostMilliUSD", int64(1000)))
		}).Should(Succeed())
		Expect(k8sClient.Delete(ctx, getTask(Default, ns, "add-crop"))).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(problemNamed(g, "webshop-core").Status.DailySpend).To(And(
				HaveField("CostMilliUSD", int64(1000)), HaveField("DeletedCostMilliUSD", int64(1000)),
				HaveField("Tasks", BeEmpty())))
		}).Should(Succeed())
		mustCreate(newTask(ns, "add-frame", "Add frame"))
		waits("add-frame")
		noSandbox("add-frame-r1-implement")

		By("the next day")
		skewTaskClock(24 * time.Hour)
		// Its requeue is on the real clock: a change of the Task looks again now.
		task := getTask(Default, ns, "add-frame")
		Expect(patch(task, func() { task.Annotations = map[string]string{"look": "again"} })).To(Succeed())
		Eventually(func(g Gomega) { sandboxExists(g, ns, "add-frame-r1-implement") }).Should(Succeed())
	})

	It("holds the planner's next round too", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		problem.Spec.DailyBudgetUSD = 1
		mustCreate(problem)
		planRoundCosting(ns, 1, 1, linterPlan(0), new(int64(1000)))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		problem = getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Lint status rules too."} })).To(Succeed())
		waits("cel-lens-plan-2")
		noSandbox("cel-lens-plan-2-r1-plan")
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.NeedsYou).To(ContainElement(HaveField("Kind", model.AttentionProblem)))
		}).Should(Succeed())
		setBudget("cel-lens", 2)
		Eventually(func(g Gomega) { sandboxExists(g, ns, "cel-lens-plan-2-r1-plan") }).Should(Succeed())
	})

	It("records nothing without a budget", func() {
		readyUnit(ns)
		mustCreate(newAgent(ns, 3))
		spend("add-crop", 250_000)
		gitFake.SetChecks(ns, "orders-api", "sha-add-crop", "success")
		Eventually(func(g Gomega) { sandboxExists(g, ns, "add-crop-r1-review-a1") }).Should(Succeed())
		status := problemNamed(Default, "webshop-core").Status
		Expect(status.DailySpend).To(BeNil())
		Expect(status.NeedsYou).To(BeEmpty())
		Expect(condition(status.Conditions, factoryv1beta1.ConditionWithinDailyBudget)).To(BeNil())
	})

	It("refuses a budget below one dollar", func() {
		problem := newProblem(ns, "cel-lens")
		problem.Spec.DailyBudgetUSD = -1
		Expect(k8sClient.Create(ctx, problem)).To(MatchError(ContainSubstring("spec.dailyBudgetUSD")))
	})
})

// finishSandboxPushing ends the first round of Task name on orders-api, which
// pushed sha-<name> and cost milliUSD.
func finishSandboxPushing(ns, name string, milliUSD int64) {
	GinkgoHelper()
	sandbox := name + "-r1-implement"
	Eventually(func(g Gomega) { sandboxExists(g, ns, sandbox) }).Should(Succeed())
	gitFake.PushBranchHead(ns, "orders-api", "task/"+name, "sha-"+name)
	finishSandbox(ns, sandbox, name,
		&agentrunner.Result{Role: "implement", Commit: "sha-" + name, CostMilliUSD: &milliUSD}, "")
	Eventually(func(g Gomega) {
		g.Expect(getTask(g, ns, name).Status.CostMilliUSD).To(Equal(milliUSD))
	}).Should(Succeed())
}
