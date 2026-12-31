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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
)

// #943 (docs/plans/done/settings-in-the-ui.md, step 12): once the agent runs of all
// apps of a project cost its dailyBudgetUSD in a UTC day, none starts until the
// next day or a higher budget.
var _ = Describe("Project daily budget", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	getProject := func(g Gomega) *factoryv1beta1.Project {
		project := &factoryv1beta1.Project{}
		g.Expect(k8sClient.Get(ctx, key(ns, ns), project)).To(Succeed())
		return project
	}
	setBudget := func(usd int32) {
		GinkgoHelper()
		project := getProject(Default)
		Expect(patch(project, func() { project.Spec.DailyBudgetUSD = usd })).To(Succeed())
	}
	// secondApp adds the app billing, with the ready Unit billing-api.
	secondApp := func() {
		GinkgoHelper()
		unit := newUnit(ns, "billing-api", "billing", factoryv1beta1.UnitTypeService)
		unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		mustCreate(newHandProblem(ns, "billing"), unit)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "billing-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
		}).Should(Succeed())
	}
	taskOn := func(unit, name string) *factoryv1beta1.Task {
		task := newTask(ns, name, "Do "+name)
		task.Spec.UnitRef.Name = unit
		return task
	}
	starts := func(sandbox string) {
		GinkgoHelper()
		Eventually(func(g Gomega) { sandboxExists(g, ns, sandbox) }).Should(Succeed())
	}
	// ends ends the first run of Task name on unit, which cost milliUSD; nil
	// is a cost nobody knows.
	ends := func(unit, name string, milliUSD *int64) {
		GinkgoHelper()
		gitFake.PushBranchHead(ns, unit, "task/"+name, "sha-"+name)
		finishSandbox(ns, name+"-r1-implement", name,
			&agentrunner.Result{Role: "implement", Commit: "sha-" + name, CostMilliUSD: milliUSD}, "")
		Eventually(func(g Gomega) { g.Expect(getTask(g, ns, name).Status.Runs).To(HaveLen(1)) }).Should(Succeed())
	}
	waits := func(name, spent, budget string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			cond := condition(getTask(g, ns, name).Status.Conditions, ConditionProgressing)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(model.ReasonOverProjectDailyBudget))
			g.Expect(cond.Message).To(MatchRegexp(`^The agents of project Test story cost \$` + spent +
				` today, at the project's daily budget of \$` + budget + `; no run starts until ` +
				`\d{4}-\d\d-\d\d 00:00 UTC, or until you raise the project's budget`))
		}).Should(Succeed())
	}
	noSandbox := func(name string) {
		GinkgoHelper()
		Consistently(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, name), newSandbox()))
		}).Should(BeTrue())
	}
	spendIs := func(matchers ...OmegaMatcher) {
		GinkgoHelper()
		Eventually(func(g Gomega) { g.Expect(getProject(g).Status.DailySpend).To(And(matchers...)) }).Should(Succeed())
	}

	// lookAgain changes the Task, so that it looks now: a wait for the next day
	// is on the real clock, and nothing wakes a Task when another budget is spent.
	lookAgain := func(name string) {
		GinkgoHelper()
		task := getTask(Default, ns, name)
		Expect(patch(task, func() { task.Annotations = map[string]string{"look": "again"} })).To(Succeed())
	}

	It("holds every app once their runs together cost it, stops none under way, and goes on when it is raised", func() {
		readyUnit(ns)
		secondApp()
		mustCreate(newAgent(ns, 3))
		setBudget(2)

		By("starting a run of each app at the same moment: neither sees the other's")
		mustCreate(taskOn("orders-api", "add-crop"), taskOn("billing-api", "add-tax"))
		starts("add-crop-r1-implement")
		starts("add-tax-r1-implement")

		By("starting nothing more, while the other app's run goes on to its end")
		ends("orders-api", "add-crop", new(int64(2500)))
		gitFake.SetChecks(ns, "orders-api", "sha-add-crop", "success")
		waits("add-crop", `2\.50`, `2\.00`)
		noSandbox("add-crop-r1-review-a1")
		sandboxExists(Default, ns, "add-tax-r1-implement")
		ends("billing-api", "add-tax", new(int64(1500)))
		gitFake.SetChecks(ns, "billing-api", "sha-add-tax", "success")
		waits("add-tax", `4\.00`, `2\.00`)
		noSandbox("add-tax-r1-review-a1")

		By("saying so once, on the Project")
		spendIs(HaveField("CostMilliUSD", int64(4000)), HaveField("WaitingTasks", int32(2)), HaveField("Tasks", HaveLen(2)))
		Expect(condition(getProject(Default).Status.Conditions, factoryv1beta1.ConditionWithinDailyBudget)).To(And(
			HaveField("Status", metav1.ConditionFalse), HaveField("Reason", model.ReasonOverProjectDailyBudget),
			HaveField("Message", HavePrefix("The agents of project Test story cost $4.00 today"))))
		for _, app := range []string{"webshop-core", "billing"} {
			problem := &factoryv1beta1.Problem{}
			Expect(k8sClient.Get(ctx, key(ns, app), problem)).To(Succeed())
			Expect(problem.Status.NeedsYou).To(BeEmpty())
			Expect(problem.Status.DailySpend).To(BeNil())
		}

		By("raising the budget, and nothing else")
		setBudget(5)
		starts("add-crop-r1-review-a1")
		starts("add-tax-r1-review-a1")
		Eventually(func(g Gomega) {
			status := getProject(g).Status
			g.Expect(condition(status.Conditions, factoryv1beta1.ConditionWithinDailyBudget)).
				To(HaveField("Reason", model.ReasonWithinBudget))
			g.Expect(status.DailySpend).To(HaveField("WaitingTasks", BeZero()))
		}).Should(Succeed())

		By("taking the budget off, which leaves nothing of it")
		setBudget(0)
		Eventually(func(g Gomega) {
			status := getProject(g).Status
			g.Expect(status.DailySpend).To(BeNil())
			g.Expect(condition(status.Conditions, factoryv1beta1.ConditionWithinDailyBudget)).To(BeNil())
		}).Should(Succeed())
	})

	It("counts a run without a cost as free, keeps a deleted Task counted, and starts again the next day", func() {
		readyUnit(ns)
		mustCreate(newAgent(ns, 3))
		setBudget(1)
		mustCreate(taskOn("orders-api", "add-logo"))
		starts("add-logo-r1-implement")
		ends("orders-api", "add-logo", nil)
		spendIs(HaveField("CostMilliUSD", BeZero()), HaveField("RunsWithoutCost", int32(1)))
		Expect(k8sClient.Delete(ctx, getTask(Default, ns, "add-logo"))).To(Succeed())
		spendIs(HaveField("DeletedRunsWithoutCost", int32(1)))
		mustCreate(taskOn("orders-api", "add-crop"))
		starts("add-crop-r1-implement")
		ends("orders-api", "add-crop", new(int64(1000)))
		spendIs(HaveField("CostMilliUSD", int64(1000)))
		Expect(k8sClient.Delete(ctx, getTask(Default, ns, "add-crop"))).To(Succeed())
		spendIs(HaveField("CostMilliUSD", int64(1000)), HaveField("DeletedCostMilliUSD", int64(1000)))
		mustCreate(taskOn("orders-api", "add-frame"))
		waits("add-frame", `1\.00`, `1\.00`)
		noSandbox("add-frame-r1-implement")

		By("the next day")
		skewTaskClock(24 * time.Hour)
		lookAgain("add-frame")
		starts("add-frame-r1-implement")
	})

	It("stops an app at its own budget while that is spent alone, and at the project's once both are", func() {
		readyUnit(ns)
		secondApp()
		mustCreate(newAgent(ns, 3))
		setBudget(2)
		problem := &factoryv1beta1.Problem{}
		Expect(k8sClient.Get(ctx, key(ns, "webshop-core"), problem)).To(Succeed())
		Expect(patch(problem, func() { problem.Spec.DailyBudgetUSD = 1 })).To(Succeed())
		mustCreate(taskOn("orders-api", "add-crop"))
		starts("add-crop-r1-implement")
		ends("orders-api", "add-crop", new(int64(1000)))
		gitFake.SetChecks(ns, "orders-api", "sha-add-crop", "success")
		Eventually(func(g Gomega) {
			g.Expect(condition(getTask(g, ns, "add-crop").Status.Conditions, ConditionProgressing)).
				To(HaveField("Reason", model.ReasonOverDailyBudget))
		}).Should(Succeed())
		mustCreate(taskOn("billing-api", "add-tax"))
		starts("add-tax-r1-implement")

		By("spending the project's too")
		ends("billing-api", "add-tax", new(int64(1000)))
		spendIs(HaveField("CostMilliUSD", int64(2000)))
		lookAgain("add-crop")
		waits("add-crop", `2\.00`, `2\.00`)
		noSandbox("add-crop-r1-review-a1")
	})

	It("holds the planner too, and records a pass's cost before its Task goes (#809)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		setBudget(1)
		mustCreate(newProblem(ns, "cel-lens"))
		planRoundCosting(ns, 1, 1, typedPlan(), new(int64(900)))
		broken := typedPlan()
		delete(broken, model.PlanModelFile)
		task := passRun(ns, model.StepClose, 1, broken)
		Eventually(func(g Gomega) {
			problem := getProblem(g, ns)
			g.Expect(problem.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
			g.Expect(problem.Status.Passes).To(HaveField("Over", "the day's budget is spent"))
			g.Expect(planTasks(g, ns)).NotTo(ContainElement(task))
		}).Should(Succeed())
		spendIs(HaveField("CostMilliUSD", 900+planCost), HaveField("DeletedCostMilliUSD", planCost))

		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Lint status rules too."} })).To(Succeed())
		waits("cel-lens-plan-2", `\d+\.\d\d`, `1\.00`)
		noSandbox("cel-lens-plan-2-r1-plan")
		setBudget(100)
		starts("cel-lens-plan-2-r1-plan")
	})

	It("records nothing without a budget, and refuses one below a dollar", func() {
		readyUnit(ns)
		mustCreate(newAgent(ns, 3), taskOn("orders-api", "add-crop"))
		starts("add-crop-r1-implement")
		ends("orders-api", "add-crop", new(int64(250_000)))
		gitFake.SetChecks(ns, "orders-api", "sha-add-crop", "success")
		starts("add-crop-r1-review-a1")
		project := getProject(Default)
		Expect(project.Status.DailySpend).To(BeNil())
		Expect(condition(project.Status.Conditions, factoryv1beta1.ConditionWithinDailyBudget)).To(BeNil())
		Expect(patch(project, func() { project.Spec.DailyBudgetUSD = -1 })).
			To(MatchError(ContainSubstring("spec.dailyBudgetUSD")))
	})
})
