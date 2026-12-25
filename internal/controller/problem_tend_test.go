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
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	. "github.com/onsi/gomega/gstruct"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// problemSkew moves the Problem's clock ahead of the real one, so a test sees a
// heal window or TendInterval pass.
var problemSkew atomic.Int64

// problemNow is the ProblemReconciler's clock in the suite.
func problemNow() time.Time { return time.Now().Add(time.Duration(problemSkew.Load())) }

// skewProblemClock moves the Problem's clock d ahead until the spec ends.
func skewProblemClock(d time.Duration) {
	problemSkew.Store(int64(d))
	DeferCleanup(func() { problemSkew.Store(0) })
}

// tendPlan is a tending round's plan: its answers to the failed issues.
func tendPlan(answers string) scaffold.Tree {
	return scaffold.Tree{model.PlanFailedFile: {Data: []byte(answers)}}
}

// autopilotProblem makes Problem cel-lens in mode, with Agents of one try, and
// plans its first round: the linter.
func autopilotProblem(ns, mode string) {
	GinkgoHelper()
	createFactory(ns)
	problemAgents(ns, 1)
	problem := newProblem(ns, "cel-lens")
	problem.Spec.Autopilot = mode
	mustCreate(problem)
	planRound(ns, 1, 1, linterPlan(0))
	Eventually(func(g Gomega) {
		b := getProblem(g, ns)
		g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		// #750: status says the mode in effect, the default when unset.
		g.Expect(b.Status.Autopilot).To(Equal(model.AutopilotMode(mode)))
	}).Should(Succeed())
}

// failedLinterIssue files a linter issue and waits for its first Task to fail
// and the Problem to list it.
func failedLinterIssue(ns string, rule int) int {
	GinkgoHelper()
	n := gitFake.AddIssue(ns, "linter", fmt.Sprintf("Lint rule %d", rule), linterIssue(rule), []string{model.LabelReady})
	failLinterTask(ns, model.IssueTaskName("linter", n, 1), n)
	return n
}

// awaitTendRound waits for the Problem to start tending round round with no new
// prompt, its Plan Task labelled so and problem.md saying so.
func awaitTendRound(ns string, round int) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		b := getProblem(g, ns)
		g.Expect(b.Status.Round).To(Equal(int32(round)))
		g.Expect(b.Status.TendRound).To(Equal(int32(round)))
		g.Expect(b.Status.LastTendTime).NotTo(BeNil())
		task := getTask(g, ns, fmt.Sprintf("cel-lens-plan-%d", round))
		g.Expect(task.Labels).To(HaveKeyWithValue(factoryv1beta1.LabelProblemRoundKind, factoryv1beta1.ProblemRoundKindTend))
		g.Expect(string(gitFake.MainFiles(ns, problemRepo)[model.ProblemFile].Data)).To(ContainSubstring(model.TendingHeading))
		// #871: the planner clones the workspace as it was when its Task was
		// made, and reads it as a tending round's.
		cloned, ok := planProblems.problemAt(key(ns, task.Name))
		g.Expect(ok).To(BeTrue())
		g.Expect(cloned).To(ContainSubstring(model.TendingHeading))
	}).Should(Succeed())
}

// problemService makes Unit orders-api for Problem cel-lens, with a Standard
// so its Tasks run, and waits until it is Ready.
func problemService(ns string) {
	GinkgoHelper()
	standard := newStandard(ns, "python-strict", "python-fastapi")
	unit := newUnit(ns, "orders-api", "cel-lens", factoryv1beta1.UnitTypeService)
	unit.Labels = map[string]string{factoryv1beta1.LabelProblem: "cel-lens"}
	unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
	mustCreate(standard, unit)
	Eventually(func(g Gomega) {
		g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
		g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
	}).Should(Succeed())
}

// serviceTask makes a Task on orders-api for the Problem's implementer.
func serviceTask(ns, name string) *factoryv1beta1.Task {
	task := &factoryv1beta1.Task{ObjectMeta: objectMeta(ns, name), Spec: factoryv1beta1.TaskSpec{
		UnitRef:  factoryv1beta1.LocalRef{Name: "orders-api"},
		AgentRef: factoryv1beta1.LocalRef{Name: "implementer"},
		Goal:     "Add crop",
	}}
	mustCreate(task)
	return task
}

// #504: a Problem whose autopilot is Ask or On tends its failed issues.
var _ = Describe("Problem autopilot", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("in On, starts a tending round with no new prompt, applies its retry, and the Crew starts the next Task", func() {
		autopilotProblem(ns, model.AutopilotOn)
		n := failedLinterIssue(ns, 1)

		By("starting a tending round on its own")
		awaitTendRound(ns, 2)
		Expect(getProblem(Default, ns).Spec.Prompts).To(BeEmpty())

		By("applying the planner's retry with its clarification")
		planRound(ns, 2, 1, tendPlan(fmt.Sprintf(`
- unit: linter
  issue: %d
  answer: retry
  why: The checker it needs is merged now.
  clarify: |
    Import the checker from the engine.
`, n)))
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.History).To(HaveLen(2))
			last := b.Status.History[1]
			g.Expect(last.Outcome).To(Equal(model.ReasonTended))
			g.Expect(last.Summary).To(Equal(fmt.Sprintf("Tried linter#%d again: The checker it needs is merged now.", n)))
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
			g.Expect(b.Status.Tended).To(ConsistOf(And(HaveField("Number", int32(n)),
				HaveField("Answer", model.AnswerRetry), HaveField("Round", int32(2)), HaveField("Tries", int32(1)))))
		}).Should(Succeed())
		issue := gitFake.Issue(ns, "linter", n)
		Expect(issue.State).To(Equal("open"))
		// #823: no check of the issue's labels here. The Crew starts the next
		// Task once the issue is status/ready, and the linter has no Standard,
		// so that Task can fail and label it status/needs-human before a
		// check sees status/ready. The next Task below shows it was readied.
		Expect(issue.Body).To(HaveSuffix("\n\n## Clarification (Problem round 2)\n\nImport the checker from the engine.\n"))
		Expect(issue.Comments).To(ContainElement(And(
			ContainSubstring("Tried again by Problem `cel-lens` in tending round 2, with no prompt"),
			ContainSubstring("The planner: The checker it needs is merged now."))))
		Eventually(func(g Gomega) { // The Event follows the status write.
			g.Expect(problemEventNotes(g, ns, eventTended)).To(ContainElement(
				ContainSubstring("Tending round 2 retried 1, closed 0, waits on 0 and asks you about 0 failed issues")))
		}).Should(Succeed())
		Expect(getProblem(Default, ns).Status.PromptsPlanned).To(BeZero(), "a tending round plans no prompt")

		By("the Crew starting the issue's next Task, which it does only for a status/ready issue")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, model.IssueTaskName("linter", n, 2)).Spec.Issue).To(Equal(int32(n)))
		}).Should(Succeed())
	})

	// #506: a Problem that sets no autopilot is in Ask.
	for mode, set := range map[string]string{"in Ask": model.AutopilotAsk, "with no autopilot set": ""} {
		It(mode+", lists the answer under Needs you and applies nothing until a prompt answers it", func() {
			autopilotProblem(ns, set)
			n := failedLinterIssue(ns, 1)
			awaitTendRound(ns, 2)
			// #630: a why longer than a line, with a comma and a " #", reaches status whole.
			why := "The checker it needs is merged now, #2 on the engine, and the engine released it as v0.3.0 " +
				"an hour after this issue's last try stopped, so the import that failed then resolves now; " +
				"nothing else in its acceptance criteria changed, and no other Task touches the linter's files."
			plan := tendPlan(fmt.Sprintf("- {unit: linter, issue: %d, answer: retry, why: %q}\n", n, why))
			// #872: the planner's summary says the issue goes back, as if the
			// Problem acted; in Ask the history says it proposes and waits.
			plan[model.PlanSummaryFile] = scaffold.File{Data: []byte("The linter goes back to its Crew.\n")}
			planRound(ns, 2, 1, plan)

			By("listing it under Needs you with the recommendation, and leaving the issue handed back")
			name := fmt.Sprintf("linter#%d", n)
			Eventually(func(g Gomega) {
				b := getProblem(g, ns)
				g.Expect(b.Status.History).To(HaveLen(2))
				g.Expect(b.Status.History[1].Outcome).To(Equal(model.ReasonTended))
				g.Expect(b.Status.History[1].Summary).To(And(
					HavePrefix("Autopilot is Ask, so each proposal waits for your answer. Proposes trying "+name+" again: "),
					Not(ContainSubstring("goes back"))))
				g.Expect(b.Status.NeedsYou).To(ConsistOf(And(HaveField("Kind", model.AttentionIssue),
					HaveField("Name", name), HaveField("Recommend", "Try it again."),
					HaveField("Why", why))))
				g.Expect(b.Status.NeedsYouWaiting).To(Equal(int32(1)))
				cond := condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsYou)
				g.Expect(cond).NotTo(BeNil())
				g.Expect(cond.Status).To(Equal(metav1.ConditionTrue))
				g.Expect(cond.Message).To(And(ContainSubstring(name), ContainSubstring("Try it again.")))
				g.Expect(problemEventNotes(g, ns, eventNeedsYou)).To(ConsistOf(ContainSubstring(name)))
				g.Expect(problemEventNotes(g, ns, eventTended)).To(ContainElement(ContainSubstring("asks you about 1")))
			}).Should(Succeed())
			Consistently(func(g Gomega) {
				issue := gitFake.Issue(ns, "linter", n)
				g.Expect(issue.Labels).To(ContainElement(model.LabelNeedsHuman))
				g.Expect(issue.Comments).NotTo(ContainElement(ContainSubstring("Tried again")))
				g.Expect(getProblem(g, ns).Status.Round).To(Equal(int32(2)), "an asked issue starts no other round")
			}, "3s").Should(Succeed())
			Expect(string(gitFake.MainFiles(ns, problemRepo)[model.WorkspaceFailedFile].Data)).To(
				And(ContainSubstring("asked:"), ContainSubstring("recommend:")))

			By("a prompt answering it")
			problem := getProblem(Default, ns)
			Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Do what you suggest."} })).To(Succeed())
			planRound(ns, 3, 1, failedPlan(
				fmt.Sprintf("- {unit: linter, issue: %d, answer: retry, why: The prompt says do what you suggest.}\n", n)))
			Eventually(func(g Gomega) {
				b := getProblem(g, ns)
				g.Expect(b.Status.PromptsPlanned).To(Equal(int32(1)))
				g.Expect(b.Status.NeedsYou).To(BeEmpty())
				g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsYou)).To(
					HaveField("Status", metav1.ConditionFalse))
			}).Should(Succeed())
			Expect(gitFake.Issue(ns, "linter", n).Comments).To(ContainElement(
				ContainSubstring("Tried again for Problem `cel-lens` in round 3")))
		})
	}

	// #892: a Unit's Standard files left out of an update wait on the
	// person, whatever the autopilot says.
	for _, mode := range []string{model.AutopilotOff, model.AutopilotAsk, model.AutopilotOn} {
		It("in "+mode+", lists a Unit whose Standard files are behind under Needs you until they aren't", func() {
			autopilotProblem(ns, mode)
			standardUnit(ns, map[string]string{factoryv1beta1.LabelProblem: "cel-lens"})
			gitFake.CommitToMain(ns, "orders-api", scaffold.Tree{makefile: {Data: []byte("check:\n\tpytest\n")}})
			bumpStandard(ns, "v1.2.0")
			gitFake.SetChecks(ns, "orders-api", openedUpdate(ns, "v1.2.0").Commit, "success")
			eventuallyAt(ns, "v1.2.0", makefile)

			Eventually(func(g Gomega) {
				b := getProblem(g, ns)
				g.Expect(b.Status.NeedsYou).To(ContainElement(MatchFields(IgnoreExtras, Fields{
					"Kind": Equal(model.AttentionUnit), "Name": Equal("orders-api"),
					"Question": Equal("Unit `orders-api` is at python-strict v1.2.0, but its updates left out " +
						"Makefile (at v1.0.0): the repository changed them in lines the Standard changed too."),
					"Recommend": Equal("Take the Standard's version: annotate the Unit " +
						"`factory.thopus.io/standard-take=v1.2.0`."),
					"Why":   HavePrefix("The Standard's fix (python-strict v1.2.0) reaches the app"),
					"Since": Not(BeNil()),
				})))
				g.Expect(b.Status.NeedsYouWaiting).To(BeNumerically(">=", 1))
				g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsYou)).To(PointTo(
					HaveField("Status", metav1.ConditionTrue)))
				g.Expect(problemEventNotes(g, ns, eventNeedsYou)).To(ContainElement(ContainSubstring("orders-api")))
			}).Should(Succeed())

			By("dropping it once an update brings the file up to date")
			bumpStandard(ns, "v1.4.0")
			gitFake.SetChecks(ns, "orders-api", openedUpdate(ns, "v1.4.0").Commit, "success")
			eventuallyAt(ns, "v1.4.0")
			Eventually(func(g Gomega) {
				b := getProblem(g, ns)
				g.Expect(b.Status.NeedsYou).NotTo(ContainElement(HaveField("Name", "orders-api")))
				if mode == model.AutopilotOff {
					g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsYou)).To(PointTo(
						HaveField("Status", metav1.ConditionFalse)))
				}
			}).Should(Succeed())
			Expect(getProblem(Default, ns).Status.Round).To(Equal(int32(1)), "no autopilot mode takes it")
		})
	}

	It("leaves a Task waiting for its agent alone inside its window and lists it under Needs you past it", func() {
		autopilotProblem(ns, model.AutopilotOn)
		problemService(ns)
		serviceTask(ns, "add-crop")
		Eventually(func(g Gomega) { sandboxExists(g, ns, "add-crop-r1-implement") }).Should(Succeed())
		back := time.Now().Add(30 * time.Minute).UTC().Truncate(time.Second)
		finishSandbox(ns, "add-crop-r1-implement", "add-crop", &agentrunner.Result{Role: "implement",
			Error: "claude ended with an error: usage limit reached", Unavailable: true, RetryAt: &back}, "")

		By("listing it as healing until an hour past when its agent is back")
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Attention).To(ContainElement(And(HaveField("Kind", model.AttentionTask),
				HaveField("Name", "add-crop"), HaveField("ActsAt.Time", BeTemporally("~", back.Add(time.Hour), time.Second)))))
			g.Expect(b.Status.NeedsYou).To(BeEmpty())
		}).Should(Succeed())

		By("listing it under Needs you once the window passed")
		skewProblemClock(2 * time.Hour)
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.NeedsYou).To(ContainElement(And(HaveField("Kind", model.AttentionTask),
				HaveField("Name", "add-crop"), HaveField("Question", ContainSubstring("waited")),
				HaveField("Recommend", "Check the Agent's credentials and its plan's usage limit."))))
			g.Expect(b.Status.Attention).NotTo(ContainElement(HaveField("Name", "add-crop")))
			g.Expect(problemEventNotes(g, ns, eventNeedsYou)).To(ContainElement(ContainSubstring("add-crop")))
		}).Should(Succeed())
		Expect(getProblem(Default, ns).Status.Round).To(Equal(int32(1)), "only a failed issue starts a tending round")
	})

	It("starts no second tending round after a wait until a Task merges", func() {
		autopilotProblem(ns, model.AutopilotOn)
		problemService(ns)
		n := failedLinterIssue(ns, 1)
		awaitTendRound(ns, 2)
		planRound(ns, 2, 1, tendPlan(fmt.Sprintf(
			"- {unit: linter, issue: %d, answer: wait, why: The engine has no release yet.}\n", n)))
		name := fmt.Sprintf("linter#%d", n)
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.History).To(HaveLen(2))
			g.Expect(b.Status.Attention).To(ContainElement(And(HaveField("Kind", model.AttentionIssue),
				HaveField("Name", name))))
			g.Expect(b.Status.NeedsYou).To(BeEmpty())
		}).Should(Succeed())
		Expect(gitFake.Issue(ns, "linter", n).Labels).To(ContainElement(model.LabelNeedsHuman))

		By("starting none past TendInterval while nothing changed")
		skewProblemClock(2 * time.Hour)
		Consistently(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Round).To(Equal(int32(2)))
		}, "3s").Should(Succeed())

		By("starting one once a Task of the Problem's Units merged")
		merged := serviceTask(ns, "merged-one")
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, merged.Name), merged)).To(Succeed())
			merged.Status.Phase = factoryv1beta1.TaskMerged
			merged.Status.PhaseChangedAt = &metav1.Time{Time: time.Now()}
			g.Expect(k8sClient.Status().Update(ctx, merged)).To(Succeed())
		}).Should(Succeed())
		awaitTendRound(ns, 3)
	})

	It("never retries an exhausted issue, and refuses a tending round that changes the story", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, linterPlan(0))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())

		By("an issue failing three Tasks while autopilot is Off")
		tired := gitFake.AddIssue(ns, "linter", "Lint rule 1", linterIssue(1), []string{model.LabelReady})
		failLinterTask(ns, model.IssueTaskName("linter", tired, 1), tired)
		for attempt := 2; attempt <= model.MaxIssueAttempts; attempt++ {
			Expect(gitFake.LabelIssue(ns, "linter", tired, model.LabelReady)).To(Succeed())
			failLinterTask(ns, model.IssueTaskName("linter", tired, attempt), tired)
		}
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Failed).To(ConsistOf(HaveField("Kind", model.FailedExhausted)))
			g.Expect(b.Status.NeedsYou).To(BeEmpty(), "Off lists nothing")
		}).Should(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Round).To(Equal(int32(1)), "Off tends nothing")
		}, "2s").Should(Succeed())

		By("turning autopilot On")
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Autopilot = model.AutopilotOn })).To(Succeed())
		awaitTendRound(ns, 2)

		By("refusing a retry of the exhausted issue")
		planRound(ns, 2, 1, tendPlan(fmt.Sprintf(
			"- {unit: linter, issue: %d, answer: retry, why: Try it all again.}\n", tired)))
		Eventually(func(g Gomega) {
			g.Expect(problemEventNotes(g, ns, eventPlanRefused)).To(ContainElement(And(
				ContainSubstring(fmt.Sprintf("retries linter#%d", tired)), ContainSubstring("agents tried 3 times"))))
		}).Should(Succeed())

		By("refusing a plan that changes the story")
		story := linterPlan(0)
		story[model.PlanFailedFile] = scaffold.File{Data: []byte(fmt.Sprintf(
			"- {unit: linter, issue: %d, answer: close, why: Split it.}\n", tired))}
		commit := planRound(ns, 2, 2, story)
		// The Events of one Problem's refusals are a series: the Task holds each.
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-2")
			g.Expect(task.Annotations).To(HaveKeyWithValue(factoryv1beta1.AnnotationPlanChecked, commit))
			g.Expect(task.Annotations[factoryv1beta1.AnnotationPlanRefusals]).To(And(
				ContainSubstring("a tending round writes only"), ContainSubstring(model.PlanModelFile)))
		}).Should(Succeed())

		By("closing it and filing it again, split")
		planRound(ns, 2, 3, scaffold.Tree{
			model.PlanFailedFile: {Data: []byte(fmt.Sprintf(
				"- {unit: linter, issue: %d, answer: close, why: Agents tried it three times; split it in two.}\n",
				tired))},
			model.PlanSummaryFile:      {Data: []byte("Split rule 1 in two.\n")},
			"plan/issues/01-linter.md": {Data: []byte(linterIssue(11))},
			"plan/issues/02-linter.md": {Data: []byte(linterIssue(12))},
		})
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.History).To(HaveLen(2))
			g.Expect(b.Status.History[1]).To(And(HaveField("Outcome", model.ReasonTended),
				HaveField("Summary", "Split rule 1 in two.")))
			g.Expect(b.Status.Issues).To(ContainElement(HaveField("Title", "Lint rule 11")))
		}).Should(Succeed())
		closed := gitFake.Issue(ns, "linter", tired)
		Expect(closed.State).To(Equal("closed"))
		Expect(closed.Comments).To(ContainElement(ContainSubstring("Closed by Problem `cel-lens` in tending round 2")))
		fourth := model.IssueTaskName("linter", tired, model.MaxIssueAttempts+1)
		Consistently(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, fourth), &factoryv1beta1.Task{})).NotTo(Succeed())
		}, "1s").Should(Succeed(), "the exhausted issue gets no fourth Task")
	})
})
