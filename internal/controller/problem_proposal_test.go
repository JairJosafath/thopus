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
	"crypto/rand"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// outsideAgent is the Agent the specs record an outside run of.
const outsideAgent = "my-ai"

// ranOutside records an outside run on a Plan Task whose planner runs, as the
// operator does for one it offered (problem_outside_test.go).
func ranOutside(ns, name string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		task := getTask(g, ns, name)
		g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskImplementing))
		orig := task.DeepCopy()
		task.Status.Runs = append(task.Status.Runs, factoryv1beta1.TaskAgentRun{Round: task.Status.Round,
			Role: model.RolePlanner, Agent: outsideAgent, Harness: model.HarnessExternal,
			EndedAt: metav1.Now()})
		g.Expect(k8sClient.Status().Patch(ctx, task,
			client.MergeFromWithOptions(orig, client.MergeFromWithOptimisticLock{}))).To(Succeed())
	}, orderWait).Should(Succeed())
}

// A round whose plan an agent outside the cluster wrote (#962;
// docs/plans/done/plan-with-your-own-ai.md, step 5). problem_outside_test.go has the
// offer; here the specs write the run's record themselves, beside the inside run of an Agent
// that is no external one, so what holds a plan is the record and never the Agent.
var _ = Describe("An outside plan (#962)", func() {
	const first = "cel-lens-plan-1"
	var ns, person string
	BeforeEach(func() {
		ns = newProjectNamespace()
		createFactory(ns)
		person = "ada-" + ns + "@example.com"
		grant(person, roleTaskWord)
	})

	// started makes the Problem and its Agents, whose planner has tries.
	started := func(tries int32, change func(*factoryv1beta1.Problem)) {
		GinkgoHelper()
		problemAgents(ns, tries)
		problem := newProblem(ns, "cel-lens")
		if change != nil {
			change(problem)
		}
		mustCreate(problem)
	}
	// planned plays the first try of the round, with an outside run in its record.
	planned := func(files scaffold.Tree) string {
		GinkgoHelper()
		ranOutside(ns, first)
		return planRound(ns, 1, 1, files)
	}
	// waits is the Task once the plan at commit waits for a person, with the
	// proposal of it in the Problem's status.
	waits := func(commit string) *factoryv1beta1.Task {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			task := getTask(g, ns, first)
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskAwaitingApproval))
			g.Expect(task.Status.Commit).To(Equal(commit))
			g.Expect(getProblem(g, ns).Status.Proposal).To(HaveValue(HaveField("Commit", commit)))
		}, orderWait).Should(Succeed())
		return getTask(Default, ns, first)
	}
	// says is a person's word on the Task that waits, written as themselves.
	says := func(annotation, value string) {
		GinkgoHelper()
		Eventually(func() error { return wordAs(asUser(person), getTask(Default, ns, first), annotation, value, person) }).
			Should(Succeed())
	}
	approves := func(commit string) { GinkgoHelper(); says(model.ChatAnnotationApproveSpec, commit) }
	nothingMade := func(g Gomega) {
		var units factoryv1beta1.UnitList
		g.Expect(k8sClient.List(ctx, &units, client.InNamespace(ns))).To(Succeed())
		g.Expect(units.Items).To(BeEmpty())
		for p := range gitFake.MainFiles(ns, problemRepo) {
			g.Expect(p).NotTo(Or(HavePrefix("plan/"), HavePrefix("context/")))
		}
	}
	// roundFails waits for the round's end, with nothing made, and why.
	roundFails := func(why string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(condition(status.Conditions, factoryv1beta1.ConditionPlanned)).To(And(
				HaveField("Reason", model.ReasonRoundFailed), HaveField("Message", ContainSubstring(why))))
			g.Expect(status.Proposal).To(BeNil())
		}, orderWait).Should(Succeed())
		nothingMade(Default)
	}
	applied := func() {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			// Not the phase: with the autopilot On, a tending round may follow at once.
			g.Expect(getProblem(g, ns).Status.History).To(ContainElement(And(HaveField("Round", int32(1)),
				HaveField("Outcome", model.ReasonApplied))))
		}, orderWait).Should(Succeed())
	}
	// asking is the linter's plan with a question about the world, which a pass
	// inside would have looked up.
	asking := func() scaffold.Tree {
		return with(typedPlan(), scaffold.Tree{"plan/context/how-long.md": typed("how-long",
			"kind: Question\ncore: question\nask: world\nabout: [lint]\nassume: 30 days\ndecides: [unit linter]\notherwise: another limit")})
	}

	It("waits for a person, whatever the autopilot, and is applied as it was approved, with no pass", func() {
		started(3, func(p *factoryv1beta1.Problem) { p.Spec.Autopilot = model.AutopilotOn })
		sha := planned(asking())
		task := waits(sha)

		By("saying on the Task and the Problem what waits, and for whom")
		Expect(task.Status.Approval).To(HaveValue(And(HaveField("Require", factoryv1beta1.ApprovalPerson),
			HaveField("Commit", sha), HaveField("ApprovedBy", ""), HaveField("Reason", ContainSubstring("outside the cluster")))))
		Expect(condition(task.Status.Conditions, factoryv1beta1.ConditionNeedsYou)).To(And(
			HaveField("Status", metav1.ConditionTrue), HaveField("Reason", model.ReasonAwaitingApproval),
			HaveField("Message", And(ContainSubstring("Problem cel-lens"), Not(ContainSubstring("pull request"))))))
		Expect(condition(task.Status.Conditions, ConditionProgressing)).To(HaveField("Reason", model.ReasonAwaitingApproval))
		proposal := getProblem(Default, ns).Status.Proposal
		Expect(proposal).To(HaveValue(And(HaveField("Round", int32(1)), HaveField("Task", first), HaveField("Agent", outsideAgent),
			HaveField("URL", HaveSuffix("/src/commit/"+sha+"/plan")), HaveField("Waits", ""), HaveField("MergedAs", ""))))
		Expect(proposal.Since.Time).To(Equal(task.Status.PhaseChangedAt.Time))
		Expect(proposal.Parts).To(ConsistOf(And(HaveField("Name", "linter"), HaveField("Change", "New"),
			HaveField("BuiltOn", "python-fastapi"))))
		Expect(proposal.Issues).To(ConsistOf(And(HaveField("N", int32(1)), HaveField("Unit", "linter"),
			HaveField("Criteria", ConsistOf("The linter reports rule 1")))))
		Expect(proposal.Choices).To(HaveLen(2))
		Expect(proposal.Questions).To(ConsistOf(And(HaveField("Name", "how-long"), HaveField("Why", HavePrefix("Not looked up")))))
		Expect(proposal.Context).To(ContainElement(And(HaveField("Name", "rule-file"), HaveField("Core", "thing"))))

		By("taking no approval of another commit, nor one by the operator, and making nothing meanwhile")
		approves("0123456789abcdef0123456789abcdef01234567")
		Expect(wordAs(asUser(managerUser), getTask(Default, ns, first), model.ChatAnnotationApproveSpec, sha, managerUser)).
			To(MatchError(ContainSubstring("a person writes them")))
		Eventually(func(g Gomega) {
			g.Expect(condition(getTask(g, ns, first).Status.Conditions, ConditionProgressing)).To(
				HaveField("Message", ContainSubstring("is of commit 0123456")))
		}).Should(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(getTask(g, ns, first).Status.Phase).To(Equal(factoryv1beta1.TaskAwaitingApproval))
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanning))
			nothingMade(g)
		}, "2s").Should(Succeed())

		By("applying it once a person approves its commit")
		approves(sha)
		applied()
		task = getTask(Default, ns, first)
		Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskMerged))
		Expect(task.Status.Approval).To(HaveValue(And(HaveField("ApprovedBy", person), HaveField("ApprovedInChat", true),
			HaveField("Commit", sha))))
		Expect(condition(task.Status.Conditions, factoryv1beta1.ConditionNeedsYou)).To(BeNil())
		status := getProblem(Default, ns).Status
		Expect(status.Proposal).To(BeNil())
		Expect(status.Passes).To(BeNil())
		var tasks factoryv1beta1.TaskList
		Expect(k8sClient.List(ctx, &tasks, client.InNamespace(ns), client.HasLabels{factoryv1beta1.LabelProblemStep})).To(Succeed())
		Expect(tasks.Items).To(BeEmpty(), "no pass was made")
		Expect(gitFake.OpenIssues(ns, "linter")).To(HaveLen(1))

		By("writing what the proposal showed: the question says that nobody looked it up")
		main := gitFake.MainFiles(ns, problemRepo)
		Expect(string(main["context/how-long.md"].Data)).To(ContainSubstring("Not looked up"))
		Expect(string(main["context/rule-file.md"].Data)).To(Equal(string(typedPlan()["plan/context/rule-file.md"].Data)))
	})

	It("starts the tries again at a person's request, and needs a new approval for the new plan", func() {
		started(2, nil)
		one := planned(linterPlan(1))
		waits(one)
		says(model.ChatAnnotationSpecChanges, one+" Two issues, please.")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, first)
			g.Expect(task.Status.Round).To(Equal(int32(2)))
			g.Expect(task.Status.Feedback).To(And(ContainSubstring(person), ContainSubstring("Two issues, please.")))
			g.Expect(task.Status.ChangesAsked).To(Equal(&factoryv1beta1.TaskChangesAsked{Round: 1, Commit: one, By: person}))
			g.Expect(condition(task.Status.Conditions, factoryv1beta1.ConditionNeedsYou)).To(BeNil())
			g.Expect(getProblem(g, ns).Status.Proposal).To(BeNil())
		}, orderWait).Should(Succeed())

		By("refusing the same plan handed in again, which costs a try")
		finishSandbox(ns, first+"-r2-plan", first, &agentrunner.Result{Role: model.RolePlanner, Commit: one}, "")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, first)
			g.Expect(task.Status.Round).To(Equal(int32(3)), "the third try of two, as the request started the count again")
			g.Expect(task.Status.Feedback).To(ContainSubstring("the plan is the same as when " + person + " asked for changes"))
		}, orderWait).Should(Succeed())

		By("waiting again with the new plan, whose approval is its own")
		says(model.ChatAnnotationSpecChanges, one+" Two issues, please. And soon.")
		approves(one)
		two := planRound(ns, 1, 3, linterPlan(2))
		waits(two)
		Expect(getProblem(Default, ns).Status.Proposal.Issues).To(HaveLen(2))
		Consistently(func(g Gomega) {
			g.Expect(getTask(g, ns, first).Status.Phase).To(Equal(factoryv1beta1.TaskAwaitingApproval))
			nothingMade(g)
		}, "1s").Should(Succeed())
		approves(two)
		applied()
		Expect(gitFake.OpenIssues(ns, "linter")).To(HaveLen(2))
	})

	It("applies nothing without the recorded approval, though the Task says that the plan was accepted", func() {
		started(3, nil)
		waits(planned(linterPlan(1)))
		Eventually(func(g Gomega) {
			task := getTask(g, ns, first)
			orig := task.DeepCopy()
			task.Status.Phase = factoryv1beta1.TaskMerged
			g.Expect(k8sClient.Status().Patch(ctx, task, client.MergeFrom(orig))).To(Succeed())
		}).Should(Succeed())
		roundFails("no person's approval of its commit")
	})

	It("still needs the approval when the outside run has left the record, and the last run was inside", func() {
		inside := []factoryv1beta1.TaskAgentRun{{Round: 9, Harness: "claude-code"}}
		task := &factoryv1beta1.Task{Status: factoryv1beta1.TaskStatus{Runs: inside}}
		Expect(plannedOutside(task)).To(BeFalse())
		task.Status.Approval = &factoryv1beta1.TaskApproval{Require: factoryv1beta1.ApprovalPerson, Commit: "a"}
		Expect(plannedOutside(task)).To(BeTrue())
	})

	It("applies nothing when the branch moved on after the plan that was approved", func() {
		started(3, nil)
		sha := planned(linterPlan(1))
		waits(sha)
		gitFake.PushPlan(ns, problemRepo, 1, linterPlan(3))
		approves(sha)
		roundFails("moved on")
	})

	It("goes on with the approved plan when the branch moves while it is applied", func() {
		started(3, nil)
		var framework factoryv1beta1.Framework
		Expect(k8sClient.Get(ctx, key(ns, "python-fastapi"), &framework)).To(Succeed())
		pinned := framework.Spec.Template.Ref
		Expect(patch(&framework, func() { framework.Spec.Template.Ref = "main" })).To(Succeed())
		sha := planned(asking())
		waits(sha)
		approves(sha)
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Proposal).To(HaveValue(HaveField("MergedAs", Not(BeEmpty()))))
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemApplying))
		}, orderWait).Should(Succeed())
		gitFake.PushPlan(ns, problemRepo, 1, linterPlan(3))
		Expect(k8sClient.Get(ctx, key(ns, "python-fastapi"), &framework)).To(Succeed())
		Expect(patch(&framework, func() { framework.Spec.Template.Ref = pinned })).To(Succeed())
		applied()
		Expect(gitFake.OpenIssues(ns, "linter")).To(HaveLen(1), "the approved plan's, and not the later one's")
		Expect(string(gitFake.MainFiles(ns, problemRepo)["context/how-long.md"].Data)).To(ContainSubstring("Not looked up"))
	})

	It("ends a round that only asks with its question, and writes nothing", func() {
		started(3, nil)
		planned(with(typedPlan(), scaffold.Tree{model.PlanNeedsInputFile: {Data: []byte("Which rules matter most?\n")}}))
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
			g.Expect(status.History).To(ConsistOf(And(HaveField("Outcome", model.ReasonPlannerNeedsInput),
				HaveField("NeedsInput", "Which rules matter most?"))))
			g.Expect(status.Parts).To(BeEmpty())
			g.Expect(status.Context).To(BeEmpty())
			g.Expect(status.Proposal).To(BeNil())
		}, orderWait).Should(Succeed())
		nothingMade(Default)
		Expect(getTask(Default, ns, first).Annotations).To(HaveKey(factoryv1beta1.AnnotationPlanAsks))
	})

	It("has no template drafted for it", func() {
		started(3, nil)
		planned(needsShell())
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(status.History).To(ConsistOf(And(HaveField("Outcome", model.ReasonPlannerNeedsInput),
				HaveField("NeedsInput", And(ContainSubstring("No Framework makes a command."), ContainSubstring("No template is drafted"))))))
			g.Expect(status.Draft).To(BeNil())
			g.Expect(status.Parts).To(BeEmpty())
		}, orderWait).Should(Succeed())
		Expect(planTasks(Default, ns)).To(ConsistOf(first))
	})

	It("can't call a fact checked", func() {
		started(3, nil)
		planned(with(asking(), scaffold.Tree{"plan/context/how-long-fact.md": {Data: []byte("---\nkind: Fact\ncore: fact\nname: how-long-fact\n" +
			"standing: checked\nabout: [how-long]\nquote: within 30 days\nsource: https://law.example/213\ndate: \"2026-12-25\"\nwhere: England\n" +
			"---\nIt has to be done within 30 days.\n")}}))
		Eventually(func(g Gomega) {
			task := getTask(g, ns, first)
			g.Expect(task.Status.Round).To(Equal(int32(2)))
			g.Expect(task.Status.Feedback).To(ContainSubstring("nobody can say that of their own work"))
		}, orderWait).Should(Succeed())
	})

	It("says what won't start after the approval", func() {
		started(3, nil)
		empty := &corev1.Secret{ObjectMeta: objectMeta(ns, "model-key")}
		mustCreate(empty)
		var reviewer factoryv1beta1.Agent
		Expect(k8sClient.Get(ctx, key(ns, "reviewer"), &reviewer)).To(Succeed())
		Expect(patch(&reviewer, func() {
			reviewer.Spec.CredentialsSecretRef = &factoryv1beta1.LocalRef{Name: "model-key"}
		})).To(Succeed())
		waits(planned(linterPlan(1)))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Proposal).To(HaveValue(HaveField("Waits", And(ContainSubstring("Agent reviewer"),
				ContainSubstring("model-key")))))
		}, orderWait).Should(Succeed())

		By("saying it no more once the Secret holds a key")
		Expect(patch(empty, func() { empty.StringData = map[string]string{"key": rand.Text()} })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Proposal).To(HaveValue(HaveField("Waits", "")))
		}, orderWait).Should(Succeed())
	})
})

var _ = Describe("A tending round planned outside (#962)", func() {
	It("is refused, as no person stands after it", func() {
		ns := newProjectNamespace()
		autopilotProblem(ns, model.AutopilotOn)
		n := failedLinterIssue(ns, 2)
		awaitTendRound(ns, 2)
		ranOutside(ns, "cel-lens-plan-2")
		planRound(ns, 2, 1, tendPlan(fmt.Sprintf("- {unit: linter, issue: %d, answer: retry, why: It works now.}\n", n)))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.History).To(ContainElement(And(HaveField("Round", int32(2)),
				HaveField("Outcome", model.ReasonRoundFailed))))
			task := getTask(g, ns, "cel-lens-plan-2")
			g.Expect(task.Annotations[factoryv1beta1.AnnotationPlanRefusals]).To(ContainSubstring("tend"))
		}, orderWait).Should(Succeed())
		Expect(gitFake.Issue(ns, "linter", n).Body).NotTo(ContainSubstring("Clarification"))
	})
})
