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
	"maps"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// typed is a typed context file of a plan, for the linter.
func typed(name, front string) scaffold.File {
	return scaffold.File{Data: []byte("---\nname: " + name + "\nunits: [linter]\n" + front + "\n---\nAbout " + name + ".\n")}
}

// typedPlan is the linter's plan with typed files that leave something unsaid.
func typedPlan() scaffold.Tree {
	plan := linterPlan(1)
	plan["plan/context/clean-rules.md"] = typed("clean-rules", "kind: Goal\ncore: goal")
	plan["plan/context/rule-file.md"] = typed("rule-file", "kind: Record\ncore: thing")
	plan["plan/context/lint.md"] = typed("lint", "kind: Step\ncore: action\nlinks: [{to: rule-file, as: changes}]")
	return plan
}

// with is a plan with other files, or files written anew.
func with(plan scaffold.Tree, files scaffold.Tree) scaffold.Tree {
	out := maps.Clone(plan)
	maps.Copy(out, files)
	return out
}

// foundMissing is foundBy of a reader who says that something is missing, not wrong.
func foundMissing(story string) scaffold.Tree {
	found := foundBy(story)
	text := strings.Replace(string(found[model.PlanFindingsFile].Data), `"kind": "wrong"`, `"kind": "missing"`, 1)
	return scaffold.Tree{model.PlanFindingsFile: {Data: []byte(text)}}
}

// foundBy is the findings.json of a reader who finds story and is told all but the cost.
func foundBy(story string) scaffold.Tree {
	return scaffold.Tree{model.PlanFindingsFile: {Data: []byte(fmt.Sprintf(`{"told": {"what": "a linter", "people": "ten",
"place": "our cluster", "address": "none"}, "findings": [{"places": ["rule-file"], "kind": "wrong", "story": %q,
"change": "Keep it for a year."}]}`, story))}}
}

// passRun plays a step of round 1's passes on its try, and returns the Task's name.
func passRun(ns string, step model.PassStep, try int, files scaffold.Tree) string {
	GinkgoHelper()
	return passRunOf(ns, 1, step, try, files)
}

// passRunOf is passRun in another round.
func passRunOf(ns string, round int, step model.PassStep, try int, files scaffold.Tree) string {
	GinkgoHelper()
	task := fmt.Sprintf("cel-lens-plan-%d-%s", round, step)
	sandbox := fmt.Sprintf("%s-r%d-plan", task, try)
	Eventually(func(g Gomega) { sandboxExists(g, ns, sandbox) }).Should(Succeed())
	result := &agentrunner.Result{Role: "plan", Summary: "Done.", CostMilliUSD: new(planCost), Tokens: new(planTokens)}
	if files == nil {
		result.Error = "the agent gave up"
	} else {
		result.Commit = gitFake.PushPlanTo(ns, problemRepo, model.PassBranch(round, step), files)
	}
	finishSandbox(ns, sandbox, task, result, "")
	return task
}

// planTasks are the names of the Problem's Plan Tasks.
func planTasks(g Gomega, ns string) []string {
	var tasks factoryv1beta1.TaskList
	g.Expect(k8sClient.List(ctx, &tasks, client.InNamespace(ns))).To(Succeed())
	var out []string
	for _, t := range tasks.Items {
		if t.Spec.Kind == factoryv1beta1.TaskPlan {
			out = append(out, t.Name)
		}
	}
	return out
}

// The passes over a round's typed files (docs/design.md, "At most three passes").
var _ = Describe("Problem passes", func() {
	var ns string
	BeforeEach(func() {
		ns = newProjectNamespace()
		createFactory(ns)
	})

	applied := func() *factoryv1beta1.Problem {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}, orderWait).Should(Succeed())
		return getProblem(Default, ns)
	}

	It("stops after the third pass with an agent that always finds something, and goes on with assumptions (#809)", func() {
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		plan := typedPlan()
		planRound(ns, 1, 1, plan)

		By("having the planner close what is missing first, from the accepted plan")
		Eventually(func(g Gomega) {
			g.Expect(sandboxEnv(g, ns, "cel-lens-plan-1-close-r1-plan")).To(ContainElements(
				map[string]any{"name": agentrunner.EnvPlanStep, "value": "close"},
				map[string]any{"name": agentrunner.EnvPlanFrom, "value": "plan/1"},
				map[string]any{"name": agentrunner.EnvBranch, "value": "plan/1-close"}))
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanning))
		}).Should(Succeed())
		Expect(k8sClient.Get(ctx, key(ns, "linter"), &factoryv1beta1.Unit{})).To(Satisfy(apierrors.IsNotFound), "nothing is applied yet")
		state, err := model.ReadPassState(planFiles(plan))
		Expect(err).NotTo(HaveOccurred())
		Expect(state.Gaps()).NotTo(BeEmpty())
		gap := state.Gaps()[0]
		plan = with(plan, scaffold.Tree{"plan/context/who-lints.md": typed("who-lints", fmt.Sprintf(
			"kind: Question\ncore: question\nabout: [%q]\nassume: Everybody.\ncloses: [%q]", gap.About, gap.Key))})
		passRun(ns, model.StepClose, 1, plan)

		By("having it read afresh, and refusing a reader who changes the plan")
		found := with(plan, foundBy("Ann loses her rule."))
		passRun(ns, model.StepRead, 1, with(found, scaffold.Tree{"plan/issues/01-linter.md": {Data: []byte(linterIssue(2))}}))
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, "cel-lens-plan-1-read").Status.Feedback).To(ContainSubstring("a reader changes no file"))
		}).Should(Succeed())
		passRun(ns, model.StepRead, 2, found)

		By("refusing a last pass that leaves something out")
		fixed := with(found, scaffold.Tree{
			"plan/context/rule-file.md": {Data: append(typed("rule-file", "kind: Record\ncore: thing").Data, "Kept for a year.\n"...)},
			"plan/issues/01-linter.md":  {Data: []byte(linterIssue(1) + "- [ ] A rule is kept for a year\n")},
			model.PlanAnswersFile:       {Data: []byte("- {to: \"1\", did: fixed, in: [plan/context/rule-file.md, plan/issues/01-linter.md]}\n")}})
		passRun(ns, model.StepAsk, 1, fixed)
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, "cel-lens-plan-1-ask").Status.Feedback).To(ContainSubstring("cost: has no answer"))
		}).Should(Succeed())
		fixed[model.PlanAnswersFile] = scaffold.File{Data: append(fixed[model.PlanAnswersFile].Data, "- {to: cost, did: no, why: it is free}\n"...)}
		passRun(ns, model.StepAsk, 2, fixed)

		By("reading once more what that changed, and stopping there though the reader finds something again")
		passRun(ns, model.StepReadAgain, 1, with(fixed, foundMissing("Bob loses his rule.")))
		problem := applied()
		Expect(problem.Status.Passes.Over).To(Equal("three passes are the most"))
		Expect(problem.Status.Passes.Steps).To(HaveLen(4))
		Expect(problem.Status.Passes.Steps[0]).To(And(HaveField("Step", "close"), HaveField("Closed", int32(1))))
		Expect(problem.Status.Passes.Steps[3]).To(And(HaveField("Step", "read-again"), HaveField("Pass", int32(model.MaxPasses)),
			HaveField("Found", int32(2))))
		Expect(planTasks(Default, ns)).To(ConsistOf("cel-lens-plan-1", "cel-lens-plan-1-close", "cel-lens-plan-1-read",
			"cel-lens-plan-1-ask", "cel-lens-plan-1-read-again"))

		By("counting every pass in the round's cost")
		Expect(problem.Status.History).To(HaveLen(1))
		Expect(problem.Status.History[0]).To(And(HaveField("Passes", int32(3)), HaveField("CostMilliUSD", 7*planCost)))
		Expect(problem.Status.CostMilliUSD).To(Equal(7 * planCost))

		By("building what the passes left, with the last finding as a question on an assumption")
		main := gitFake.MainFiles(ns, problemRepo)
		Expect(string(main["context/rule-file.md"].Data)).To(ContainSubstring("Kept for a year."))
		Expect(string(main["context/read-1-1.md"].Data)).To(And(ContainSubstring("standing: assumed"),
			ContainSubstring("assume: Keep it for a year."), ContainSubstring("Bob loses his rule.")))
		Expect(string(main["slices/linter.md"].Data)).To(ContainSubstring("Bob loses his rule."))
		Expect(gitFake.OpenIssues(ns, "linter")).To(ConsistOf(HaveField("Body", ContainSubstring("A rule is kept for a year"))))

		By("listing the open questions for the person, while the round is over and nothing waits")
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.NeedsYou).To(ContainElements(
				And(HaveField("Kind", model.AttentionQuestion), HaveField("Name", "who-lints"), HaveField("Recommend", "We go on with: Everybody.")),
				And(HaveField("Kind", model.AttentionQuestion), HaveField("Name", "read-1-1"))))
		}).Should(Succeed())

		By("no longer asking what the person settled with a change to the context")
		problem = getProblem(Default, ns)
		Expect(patch(problem, func() {
			problem.Spec.ContextChanges = append(problem.Spec.ContextChanges, contextChange("ch-1", problem.Status.ContextCommit,
				"- {remove: read-1-1, why: a year is fine}"))
		})).To(Succeed())
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(status.Questions).To(ConsistOf(HaveField("Name", "who-lints")))
			g.Expect(status.NeedsYou).NotTo(ContainElement(HaveField("Name", "read-1-1")))
		}).Should(Succeed())
	})

	It("has the questions looked up whose answer changes the build, and lets no other pass call a fact checked (#810)", func() {
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		question := "kind: Question\ncore: question\nask: world\nabout: [lint]\nassume: 30 days\ndecides: [unit linter]\notherwise: another limit"
		plan := with(typedPlan(), scaffold.Tree{
			"plan/context/how-long.md": typed("how-long", question),
			// Nothing of the build depends on it, so nobody is called for it.
			"plan/context/curious.md": typed("curious", "kind: Question\ncore: question\nask: world\nabout: [lint]\nassume: blue"),
		})
		fact := scaffold.Tree{"plan/context/how-long-fact.md": {Data: []byte("---\nkind: Fact\ncore: fact\nname: how-long-fact\n" +
			"standing: checked\nabout: [how-long]\nfield: law\nprofessional: nobody yet\nquote: within the period of 30 days\n" +
			"source: https://law.example/213\ndate: \"2026-12-25\"\nwhere: England\n---\nIt has to be done within 30 days.\n")}}
		planRound(ns, 1, 1, plan)

		By("refusing a planner who calls its own fact checked")
		state, err := model.ReadPassState(planFiles(plan))
		Expect(err).NotTo(HaveOccurred())
		gap := state.Gaps()[0]
		plan = with(plan, scaffold.Tree{"plan/context/who-lints.md": typed("who-lints", fmt.Sprintf(
			"kind: Question\ncore: question\nabout: [%q]\nassume: Everybody.\ncloses: [%q]", gap.About, gap.Key))})
		passRun(ns, model.StepClose, 1, with(plan, fact))
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, "cel-lens-plan-1-close").Status.Feedback).To(ContainSubstring("nobody can say that of their own work"))
		}).Should(Succeed())
		passRun(ns, model.StepClose, 2, plan)

		By("having it looked up, and refusing a look-up that changes more than the context")
		Eventually(func(g Gomega) {
			g.Expect(sandboxEnv(g, ns, "cel-lens-plan-1-look-up-r1-plan")).To(ContainElements(
				map[string]any{"name": agentrunner.EnvPlanStep, "value": "look-up"},
				map[string]any{"name": agentrunner.EnvPlanFrom, "value": "plan/1-close"}))
		}).Should(Succeed())
		answered := with(plan, with(fact, scaffold.Tree{
			"plan/context/how-long.md": typed("how-long", question+"\nanswer: It has to be done within 30 days.")}))
		passRun(ns, model.StepLookUp, 1, with(answered, scaffold.Tree{"plan/issues/01-linter.md": {Data: []byte(linterIssue(2))}}))
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, "cel-lens-plan-1-look-up").Status.Feedback).To(ContainSubstring("changes only the context"))
		}).Should(Succeed())
		passRun(ns, model.StepLookUp, 2, answered)

		By("keeping the confirmed fact through the reading and the merge, and its cost in the round's")
		passRun(ns, model.StepRead, 1, with(answered, scaffold.Tree{model.PlanFindingsFile: {Data: []byte(`{"told": {"what": "a linter",
"people": "ten", "cost": "nothing", "place": "our cluster", "address": "none"}, "findings": []}`)}}))
		problem := applied()
		Expect(problem.Status.Passes.Steps).To(HaveLen(3))
		Expect(problem.Status.Passes.Steps[1]).To(And(HaveField("Step", "look-up"), HaveField("Pass", int32(2)),
			HaveField("CostMilliUSD", 2*planCost)))
		Expect(problem.Status.CostMilliUSD).To(Equal(6 * planCost))
		main := gitFake.MainFiles(ns, problemRepo)
		Expect(string(main["context/how-long-fact.md"].Data)).To(And(ContainSubstring("standing: checked"),
			ContainSubstring("professional: nobody yet")))
		Expect(string(main["context/how-long.md"].Data)).To(ContainSubstring("answer: It has to be done within 30 days."))
	})

	It("tells the person of a whole product before anything is built, and once (#925)", func() {
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		mustCreate(problem)
		question := "kind: Question\ncore: question\nask: world\nabout: [linter]\ncloses: [work]\nassume: Lintkeep does it\n" +
			"decides: [unit linter]\notherwise: we write it\nwhole: true"
		choice := func(more string) scaffold.File {
			return typed("linter-software", "kind: Choice\ncore: rule\ndecides: [software linter]\npicks: built on Lintkeep\n"+
				"over: [\"our own: more to keep\"]\n"+more)
		}
		// Nothing is unsaid, so the first pass has nothing to do and the look-up comes first.
		plan := with(linterPlan(1), scaffold.Tree{
			"plan/context/lint.md":            typed("lint", "kind: Rule\ncore: rule\nabout: [linter]\nok: a clean file\nno: a wrong one"),
			"plan/context/is-there-one.md":    typed("is-there-one", question),
			"plan/context/linter-software.md": choice("assumes: [is-there-one]"),
			"plan/issues/01-linter.md": {Data: []byte(strings.Replace(linterIssue(1), "\n---\n",
				"\nabout: [linter]\ncheck: make check passes\n---\n", 1))},
		})
		planRound(ns, 1, 1, plan)
		looked := with(plan, scaffold.Tree{
			"plan/context/is-there-one.md": typed("is-there-one", question+"\nanswer: Lintkeep checks files."),
			"plan/context/is-there-one-fact.md": {Data: []byte("---\nkind: Fact\ncore: fact\nname: is-there-one-fact\nstanding: checked\n" +
				"about: [is-there-one]\nquote: Released under the MIT License\nsource: https://lintkeep.example/licence\n" +
				"date: \"2026-12-30\"\nwhere: anywhere\n---\nLintkeep is under the MIT licence.\n")}})
		passRun(ns, model.StepLookUp, 1, looked)

		By("stopping before the reader, with what was read and where")
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
			g.Expect(status.Passes.Over).To(Equal(model.OverWhole))
			g.Expect(status.History).To(ConsistOf(And(HaveField("Outcome", model.ReasonPlannerNeedsInput),
				HaveField("CostMilliUSD", 2*planCost), HaveField("NeedsInput", And(HavePrefix(model.WholeAsked),
					ContainSubstring("Lintkeep is under the MIT licence. (https://lintkeep.example/licence, read on 2026-12-30)"),
					ContainSubstring("linter: built on Lintkeep"))))))
		}, orderWait).Should(Succeed())
		Expect(planTasks(Default, ns)).To(ConsistOf("cel-lens-plan-1", "cel-lens-plan-1-look-up"))
		Expect(k8sClient.Get(ctx, key(ns, "linter"), &factoryv1beta1.Unit{})).To(Satisfy(apierrors.IsNotFound), "nothing is built yet")

		By("planning on with the person's answer, and asking no second time")
		answered := getProblem(Default, ns)
		Expect(patch(answered, func() {
			answered.Spec.Prompts = append(answered.Spec.Prompts, "Build on Lintkeep.")
		})).To(Succeed())
		again := with(looked, scaffold.Tree{"plan/context/linter-software.md": choice("said: Build on Lintkeep\nassumes: [is-there-one]")})
		delete(again, "plan/context/is-there-one-fact.md")
		again["plan/context/is-there-one.md"] = plan["plan/context/is-there-one.md"]
		planRound(ns, 2, 1, again)
		again = with(again, scaffold.Tree{"plan/context/is-there-one-fact.md": looked["plan/context/is-there-one-fact.md"],
			"plan/context/is-there-one.md": looked["plan/context/is-there-one.md"]})
		passRunOf(ns, 2, model.StepLookUp, 1, again)
		again = with(again, scaffold.Tree{model.PlanFindingsFile: {Data: []byte(`{"told": {"what": "a linter",
"people": "ten", "cost": "nothing", "place": "our cluster", "address": "none"}, "findings": []}`)}})
		passRunOf(ns, 2, model.StepRead, 1, again)

		By("having the last pass weigh the choice again with what was looked up")
		Eventually(func(g Gomega) {
			g.Expect(planTasks(g, ns)).To(ContainElement("cel-lens-plan-2-ask"))
			g.Expect(getProblem(g, ns).Status.History).To(HaveLen(1), "it asks no second time")
		}, orderWait).Should(Succeed())
	})

	It("corrects only what the last reading found wrong, and marks what nobody looked up (#820)", func() {
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		plan := typedPlan()
		planRound(ns, 1, 1, plan)
		state, err := model.ReadPassState(planFiles(plan))
		Expect(err).NotTo(HaveOccurred())
		gap := state.Gaps()[0]
		plan = with(plan, scaffold.Tree{"plan/context/who-lints.md": typed("who-lints", fmt.Sprintf(
			"kind: Question\ncore: question\nabout: [%q]\nassume: Everybody.\ncloses: [%q]", gap.About, gap.Key))})
		passRun(ns, model.StepClose, 1, plan)
		found := with(plan, foundBy("Ann loses her rule."))
		passRun(ns, model.StepRead, 1, found)

		By("having a last pass write a question for the world, after the look-ups")
		rule := func(text string) scaffold.File {
			return scaffold.File{Data: append(typed("rule-file", "kind: Record\ncore: thing").Data, text...)}
		}
		fixed := with(found, scaffold.Tree{
			"plan/context/rule-file.md": rule("Kept for a year. Kept for a day.\n"),
			"plan/context/how-long.md":  typed("how-long", "kind: Question\ncore: question\nask: world\nabout: [rule-file]\nassume: a year"),
			model.PlanAnswersFile: {Data: []byte("- {to: \"1\", did: fixed, in: [plan/context/rule-file.md], why: no issue is on it}\n" +
				"- {to: cost, did: no, why: it is free}\n")}})
		passRun(ns, model.StepAsk, 1, fixed)
		again := with(fixed, foundBy("A year and a day can't both be."))
		passRun(ns, model.StepReadAgain, 1, again)

		By("giving the correction two tries, not the Agent's three")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, "cel-lens-plan-1-correct").Annotations).
				To(HaveKeyWithValue(factoryv1beta1.AnnotationPlanTries, "2"))
		}).Should(Succeed())

		By("refusing a correction that writes something new")
		corrected := with(again, scaffold.Tree{"plan/context/rule-file.md": rule("Kept for a year.\n"),
			model.PlanAnswersFile: {Data: []byte("- {to: \"1\", did: fixed, in: [plan/context/rule-file.md]}\n")}})
		passRun(ns, model.StepCorrect, 1, with(corrected, scaffold.Tree{"plan/context/more.md": typed("more", "kind: Record\ncore: thing")}))
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, "cel-lens-plan-1-correct").Status.Feedback).To(ContainSubstring("adds no file"))
		}).Should(Succeed())
		passRun(ns, model.StepCorrect, 2, corrected)

		problem := applied()
		Expect(problem.Status.Passes.Over).To(Equal("three passes are the most"))
		Expect(problem.Status.Passes.Steps).To(HaveLen(5))
		Expect(problem.Status.Passes.Steps[4]).To(And(HaveField("Step", "correct"), HaveField("Pass", int32(model.MaxPasses))))
		main := gitFake.MainFiles(ns, problemRepo)
		Expect(string(main["context/rule-file.md"].Data)).NotTo(ContainSubstring("a day"))
		Expect(main).NotTo(HaveKey("context/read-1-1.md"), "what was corrected is no question")
		Expect(string(main["context/how-long.md"].Data)).To(ContainSubstring("Not looked up"))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Questions).To(ConsistOf(HaveField("Name", "who-lints")))
		}).Should(Succeed())
	})

	It("takes no pass for a plan without a typed file (#809)", func() {
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		plan := linterPlan(1)
		plan["plan/context/rules.md"] = scaffold.File{Data: []byte(rulesContext)}
		planRound(ns, 1, 1, plan)
		problem := applied()
		Expect(problem.Status.Passes).To(BeNil())
		Expect(problem.Status.Questions).To(BeEmpty())
		Expect(problem.Status.CostMilliUSD).To(Equal(planCost))
		Expect(planTasks(Default, ns)).To(ConsistOf("cel-lens-plan-1"))
	})

	It("goes on with the plan as it was when a pass fails (#809)", func() {
		problemAgents(ns, 1)
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, typedPlan())
		passRun(ns, model.StepClose, 1, nil)
		problem := applied()
		Expect(problem.Status.Passes).To(And(HaveField("Branch", "plan/1"), HaveField("Over", ContainSubstring("pass 1 failed"))))
		Expect(problem.Status.History[0]).To(And(HaveField("Outcome", model.ReasonApplied), HaveField("CostMilliUSD", 2*planCost)))
		Expect(gitFake.MainFiles(ns, problemRepo)).To(HaveKey("context/clean-rules.md"))
	})

	It("doesn't wait for the next day with a pass that is refused as the budget runs out (#809)", func() {
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		problem.Spec.DailyBudgetUSD = 1
		mustCreate(problem)
		planRoundCosting(ns, 1, 1, typedPlan(), new(int64(900)))
		broken := typedPlan()
		delete(broken, model.PlanModelFile)
		task := passRun(ns, model.StepClose, 1, broken)
		problem = applied()
		Expect(problem.Status.Passes).To(And(HaveField("Branch", "plan/1"), HaveField("Over", "the day's budget is spent")))
		Expect(problem.Status.History[0].CostMilliUSD).To(Equal(900 + planCost))
		Eventually(func(g Gomega) { g.Expect(planTasks(g, ns)).NotTo(ContainElement(task)) }).Should(Succeed())

		By("still counting the pass whose Task is gone in the day's spend, so nothing else starts today")
		Eventually(func(g Gomega) {
			spend := getProblem(g, ns).Status.DailySpend
			g.Expect(spend).NotTo(BeNil())
			g.Expect(spend.DeletedCostMilliUSD).To(Equal(planCost))
			g.Expect(spend.CostMilliUSD).To(Equal(900 + planCost))
		}).Should(Succeed())
	})

	It("starts no pass once the day's budget is spent, and applies the plan (#809)", func() {
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		problem.Spec.DailyBudgetUSD = 1
		mustCreate(problem)
		planRoundCosting(ns, 1, 1, typedPlan(), new(int64(1500)))
		problem = applied()
		Expect(problem.Status.Passes.Over).To(Equal("the day's budget is spent"))
		Expect(planTasks(Default, ns)).To(ConsistOf("cel-lens-plan-1"))
	})
})
