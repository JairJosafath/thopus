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
	"errors"
	"fmt"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	eventsv1 "k8s.io/api/events/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	recordevents "k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

const problemRepo = "problem-cel-lens"

// problemAgents makes the Agents a Problem names by default: the planner with
// rounds tries, the implementer and the reviewer.
func problemAgents(ns string, rounds int32) {
	GinkgoHelper()
	for _, name := range []string{"planner", "implementer", "reviewer"} {
		mustCreate(&factoryv1beta1.Agent{ObjectMeta: objectMeta(ns, name),
			Spec: factoryv1beta1.AgentSpec{Image: "thopus/agent-go:dev", MaxRounds: rounds}})
	}
}

// projectDoc is a Project as a plan might write one: a plan writes Units
// only, so it is refused.
func projectDoc(ns string) string {
	return fmt.Sprintf(`apiVersion: factory.thopus.io/v1beta1
kind: Project
metadata:
  name: %s
spec:
  displayName: Test story
`, ns)
}

// linterDocs are the Units of the cel-lens plan: the Unit linter, on the
// Connector postgres.
const linterDocs = `---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata:
  name: linter
spec:
  problemRef: {name: cel-lens}
  displayName: Linter
  type: service
  gitProviderRef: {name: forge}
  frameworkRef: {name: python-fastapi}
  computeRef: {name: small}
  deploymentRef: {name: k8s-manifests}
  connectorRefs: [postgres]
`

// linterIssue is issue n of the plan, for the linter.
func linterIssue(n int) string {
	return fmt.Sprintf(`---
title: Lint rule %d
labels: [kind/feature, status/proposed]
---
## Goal

Rule %d is linted.

## Acceptance criteria

- [ ] The linter reports rule %d
`, n, n, n)
}

// linterPlan is the plan that makes the linter with issues issues.
func linterPlan(issues int) scaffold.Tree {
	files := scaffold.Tree{
		model.PlanModelFile:   {Data: []byte(linterDocs)},
		model.PlanChoicesFile: {Data: []byte("- A service lints the rules\n- Postgres keeps them\n")},
		model.PlanSummaryFile: {Data: []byte("Planned cel-lens, a linter for CEL rules:\none Unit and its first issues.\n")},
	}
	for n := 1; n <= issues; n++ {
		files[fmt.Sprintf("plan/issues/%02d-linter.md", n)] = scaffold.File{Data: []byte(linterIssue(n))}
	}
	return files
}

// quietPlan is a plan that changes nothing, with one choice.
func quietPlan() scaffold.Tree {
	return scaffold.Tree{
		model.PlanModelFile:   {Data: []byte("")},
		model.PlanChoicesFile: {Data: []byte("- Nothing to change\n")},
	}
}

func getProblem(g Gomega, ns string) *factoryv1beta1.Problem {
	problem := &factoryv1beta1.Problem{}
	g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
	return problem
}

// planRound plays the planner of Problem cel-lens's round on its try: it pushes
// files to plan/<round> and ends the try's sandbox with the commit.
func planRound(ns string, round, try int, files scaffold.Tree) string {
	GinkgoHelper()
	return planRoundCosting(ns, round, try, files, new(planCost))
}

// planCost is what planRound's planner says each try cost, and planTokens
// what it used.
const planCost int64 = 120

var planTokens = model.TokenUsage{Input: 6, Output: 900, CacheRead: 40000, CacheWrite: 12000, LargestSession: 35000}

// planRoundCosting is planRound with a planner that says the try cost
// milliUSD and used planTokens, or says neither when milliUSD is nil.
func planRoundCosting(ns string, round, try int, files scaffold.Tree, milliUSD *int64) string {
	GinkgoHelper()
	task := fmt.Sprintf("cel-lens-plan-%d", round)
	sandbox := fmt.Sprintf("%s-r%d-plan", task, try)
	// The plan's Sandbox comes at the end of a chain of reconciles (the Problem's
	// repo, its plan Task, the Task's Sandbox): give it a whole round, as the
	// Problem specs do, not the suite's 10s default, which a loaded device ran out (#942).
	Eventually(func(g Gomega) { sandboxExists(g, ns, sandbox) }).Should(Succeed())
	sha := gitFake.PushPlan(ns, problemRepo, round, files)
	result := &agentrunner.Result{Role: "plan", Commit: sha,
		Summary:      "I've rewritten the plan in `plan/` with the refusal fixed. Nothing is committed or pushed.",
		CostMilliUSD: milliUSD}
	if milliUSD != nil {
		result.Tokens = new(planTokens)
	}
	finishSandbox(ns, sandbox, task, result, "")
	return sha
}

// problemEvents returns the reasons of the Events about Problem cel-lens.
func problemEvents(g Gomega, ns string) []string {
	var events eventsv1.EventList
	g.Expect(k8sClient.List(ctx, &events, client.InNamespace(ns))).To(Succeed())
	var out []string
	for _, e := range events.Items {
		if e.Regarding.Kind == "Problem" && e.Regarding.Name == "cel-lens" {
			out = append(out, e.Reason)
		}
	}
	return out
}

// problemEventNotes returns the notes of the Events about Problem cel-lens with reason.
func problemEventNotes(g Gomega, ns, reason string) []string {
	var events eventsv1.EventList
	g.Expect(k8sClient.List(ctx, &events, client.InNamespace(ns))).To(Succeed())
	var out []string
	for _, e := range events.Items {
		if e.Regarding.Kind == "Problem" && e.Regarding.Name == "cel-lens" && e.Reason == reason {
			out = append(out, e.Note)
		}
	}
	return out
}

// ownedByProblem reports whether obj has an ownerReference to a Problem.
func ownedByProblem(obj client.Object) bool {
	for _, ref := range obj.GetOwnerReferences() {
		if ref.Kind == "Problem" {
			return true
		}
	}
	return false
}

// Step 5 of docs/plans/done/problem.md: rounds, applying and filing.
var _ = Describe("Problem rounds", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("says why a round's Unit stopped while it waits for it, and goes on once it is fixed (#1941)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		var framework factoryv1beta1.Framework
		Expect(k8sClient.Get(ctx, key(ns, "python-fastapi"), &framework)).To(Succeed())
		pinned := framework.Spec.Template.Ref
		Expect(patch(&framework, func() { framework.Spec.Template.Ref = "main" })).To(Succeed())
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, linterPlan(1))

		By("naming the linter's reason and message after its phase, and keeping the round waiting")
		Eventually(func(g Gomega) {
			cond := condition(getProblem(g, ns).Status.Conditions, factoryv1beta1.ConditionPlanned)
			g.Expect(cond).To(And(HaveField("Reason", "Applying"), HaveField("Message", And(
				ContainSubstring("Round 1 waits for Unit linter (Failed: UnpinnedRef, "),
				ContainSubstring("Framework python-fastapi")))))
		}, orderWait).Should(Succeed())
		Expect(getProblem(Default, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemApplying), "the round isn't Failed")

		By("going on once the Framework's ref is pinned again")
		Expect(k8sClient.Get(ctx, key(ns, "python-fastapi"), &framework)).To(Succeed())
		Expect(patch(&framework, func() { framework.Spec.Template.Ref = pinned })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}, orderWait).Should(Succeed())
		Expect(gitFake.OpenIssues(ns, "linter")).To(HaveLen(1))
	})

	It("plans the idea, applies the model, makes the Crew and files the issues", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		mustCreate(problem)

		By("starting Task cel-lens-plan-1, owned by the Problem")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(controlledBy(task, getProblem(g, ns))).To(BeTrue())
			g.Expect(task.Spec.Kind).To(Equal(factoryv1beta1.TaskPlan))
			g.Expect(task.Spec.AgentRef.Name).To(Equal("planner"))
			g.Expect(task.Labels).To(And(HaveKeyWithValue(factoryv1beta1.LabelProblem, "cel-lens"),
				HaveKeyWithValue(factoryv1beta1.LabelProblemRound, "1")))
			b := getProblem(g, ns)
			g.Expect(b.Status.Round).To(Equal(int32(1)))
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanning))
		}).Should(Succeed())

		sha := planRound(ns, 1, 1, linterPlan(2))

		By("applying the plan, waiting for the linter to be Ready, then making its Crew and filing its issues")
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionPlanned)).To(And(
				HaveField("Status", metav1.ConditionTrue), HaveField("Reason", model.ReasonApplied)))
		}).Should(Succeed())
		problem = getProblem(Default, ns)
		Expect(problem.Status.History).To(Equal([]factoryv1beta1.ProblemRound{{Round: 1,
			Summary: "Planned cel-lens, a linter for CEL rules: one Unit and its first issues.",
			Choices: []string{"A service lints the rules", "Postgres keeps them"}, CostMilliUSD: planCost,
			Tokens: new(factoryv1beta1.TokenUsage(planTokens)), Outcome: model.ReasonApplied}}))
		Expect(problem.Status.CostMilliUSD).To(Equal(planCost), "what the planner said the round cost")
		Expect(problem.Status.RunsWithoutCost).To(BeZero())
		Expect(problem.Status.Tokens).To(Equal(new(factoryv1beta1.TokenUsage(planTokens))), "and used")
		Expect(problem.Status.Choices).To(Equal([]string{"A service lints the rules", "Postgres keeps them"}))
		Expect(problem.Status.PromptsPlanned).To(BeZero())
		Expect(problem.Status.Created).To(ConsistOf(
			factoryv1beta1.ProblemObject{Kind: "Unit", Name: "linter"},
			factoryv1beta1.ProblemObject{Kind: "Crew", Name: "linter"},
		))
		Expect(problem.Status.Issues).To(HaveLen(2))
		for i, issue := range problem.Status.Issues {
			Expect(issue.Repository).To(Equal(ns + "/linter"))
			Expect(issue.Title).To(Equal(fmt.Sprintf("Lint rule %d", i+1)))
			filed := gitFake.Issue(ns, "linter", int(issue.Number))
			Expect(model.HasIssueMarker(filed.Body, "cel-lens", 1, i+1)).To(BeTrue())
			Expect(filed.Labels).To(ContainElement("kind/feature"))
			Expect(filed.Labels).NotTo(ContainElement("status/proposed"))
			Expect(filed.InMilestone).To(BeEmpty())
		}

		By("accepting the plan on the Task, and merging it into the repository's main")
		task := getTask(Default, ns, "cel-lens-plan-1")
		Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskMerged))
		Expect(task.Annotations).To(And(HaveKeyWithValue(factoryv1beta1.AnnotationPlanChecked, sha),
			Not(HaveKey(factoryv1beta1.AnnotationPlanRefusals))))
		main := gitFake.MainFiles(ns, problemRepo)
		Expect(main).To(HaveKey("plan/issues/02-linter.md"))
		Expect(string(main[model.PlanChoicesFile].Data)).To(ContainSubstring("Postgres keeps them"))

		By("scaffolding the linter with its Connector")
		unit := &factoryv1beta1.Unit{}
		Expect(k8sClient.Get(ctx, key(ns, "linter"), unit)).To(Succeed())
		Expect(unit.Status.AppliedConnectors).To(ConsistOf("postgres"))
		Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionApplied)).
			To(HaveField("Reason", factoryv1beta1.ReasonAppliedAtScaffold))

		By("giving the Crew the Problem's Agents, three Tasks at a time by default")
		crew := &factoryv1beta1.Crew{}
		Expect(k8sClient.Get(ctx, key(ns, "linter"), crew)).To(Succeed())
		Expect(crew.Spec.UnitRef.Name).To(Equal("linter"))
		Expect(crew.Spec.Implementer.Name).To(Equal("implementer"))
		Expect(crew.Spec.Reviewer.Name).To(Equal("reviewer"))
		Expect(crew.Spec.Parallel).To(Equal(model.ProblemParallelDefault))
		Expect(crew.Spec.TagReleases || crew.Spec.PrepareReleases).To(BeFalse())

		By("labelling what it made with the Problem and the round; the Problem owns its Unit, the Unit its Crew")
		for _, obj := range []client.Object{unit, crew} {
			Expect(obj.GetLabels()).To(And(HaveKeyWithValue(factoryv1beta1.LabelProblem, "cel-lens"),
				HaveKeyWithValue(factoryv1beta1.LabelProblemRound, "1")), obj.GetName())
		}
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "linter"), unit)).To(Succeed())
			g.Expect(ownedByProblem(unit)).To(BeTrue())
		}).Should(Succeed())
		Expect(ownedByProblem(crew)).To(BeFalse())
		project := &factoryv1beta1.Project{}
		Expect(k8sClient.Get(ctx, key(ns, ns), project)).To(Succeed())
		Expect(project.Labels).NotTo(HaveKey(factoryv1beta1.LabelProblem), "an object it didn't make")

		Eventually(func(g Gomega) { g.Expect(problemEvents(g, ns)).To(ContainElement("Planned")) }).Should(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Round).To(Equal(int32(1)), "no prompt waits")
		}, "1s").Should(Succeed())
	})

	It("takes a prompt appended during a round in the next round, and one appended while idle at once", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		mustCreate(problem)
		Eventually(func(g Gomega) { getTask(g, ns, "cel-lens-plan-1") }).Should(Succeed())

		By("leaving a prompt appended during round 1 for round 2")
		reads := gitFake.HistoryCount(ns, problemRepo)
		Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Support VAP files first."} })).To(Succeed())
		Eventually(func() int { return gitFake.HistoryCount(ns, problemRepo) }).Should(BeNumerically(">", reads),
			"the workspace was not written again")
		Consistently(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Round).To(Equal(int32(1)))
			g.Expect(b.Status.RoundPrompts).To(BeZero())
			g.Expect(string(gitFake.MainFiles(ns, problemRepo)[model.ProblemFile].Data)).NotTo(
				ContainSubstring("Support VAP"), "a try of round 1 that starts now must not plan it")
		}, "1s").Should(Succeed())
		planRound(ns, 1, 1, quietPlan())

		By("starting round 2 with it once round 1 applied")
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.History).To(HaveLen(1))
			g.Expect(b.Status.PromptsPlanned).To(BeZero())
			g.Expect(b.Status.Round).To(Equal(int32(2)))
			g.Expect(b.Status.RoundPrompts).To(Equal(int32(1)))
			g.Expect(getTask(g, ns, "cel-lens-plan-2").Labels).To(HaveKeyWithValue(factoryv1beta1.LabelProblemRound, "2"))
		}).Should(Succeed())
		planRound(ns, 2, 1, quietPlan())
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
			g.Expect(b.Status.PromptsPlanned).To(Equal(int32(1)))
		}).Should(Succeed())
		Expect(getProblem(Default, ns).Status.History).To(HaveEach(HaveField("Summary",
			"The model has no Units; the round files no issues.")), "a plan without summary.md says what it holds")
		// The status says Planned first; the next reconcile rewrites problem.md (#1293).
		Eventually(func() string { return string(gitFake.MainFiles(ns, problemRepo)[model.ProblemFile].Data) }).
			Should(ContainSubstring("1. (planned) Support VAP files first.\n"), "problem.md marks it planned")

		By("starting round 3 at once for a prompt appended while idle")
		problem = getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Prompts = append(problem.Spec.Prompts, "And a CLI.") })).To(Succeed())
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Round).To(Equal(int32(3)))
			g.Expect(b.Status.RoundPrompts).To(Equal(int32(2)))
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanning))
			getTask(g, ns, "cel-lens-plan-3")
		}).Should(Succeed())
	})

	It("leaves where a part ships, its pin and its approval as a person set them, through a round that changes the part (#994)", func() {
		createFactory(ns)
		problemAgents(ns, 2)
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, linterPlan(1))
		unit := &factoryv1beta1.Unit{}
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "linter"), unit)).To(Succeed())
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		ships := []factoryv1beta1.UnitDeploy{
			{Target: "staging", Version: "v0.1.0"},
			{Target: "production", After: "staging", Approved: "v0.1.0"},
		}
		Expect(patch(unit, func() { unit.Spec.Deploy = ships })).To(Succeed())

		By("planning a round that gives the part another description")
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Say what the linter is for."} })).To(Succeed())
		plan := quietPlan()
		plan[model.PlanModelFile] = scaffold.File{Data: []byte(strings.Replace(linterDocs, "displayName: Linter",
			"displayName: Linter\n  description: Lints every rule", 1))}
		planRound(ns, 2, 1, plan)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "linter"), unit)).To(Succeed())
			g.Expect(unit.Spec.Description).To(Equal("Lints every rule"))
			g.Expect(getProblem(g, ns).Status.History).To(HaveLen(2))
		}).Should(Succeed())
		Expect(unit.Spec.Deploy).To(Equal(ships))
	})

	It("refuses a plan with the reasons, and fails the round after the planner's rounds", func() {
		createFactory(ns)
		problemAgents(ns, 2)
		mustCreate(newProblem(ns, "cel-lens"))
		bad := linterPlan(1)
		bad[model.PlanChoicesFile] = scaffold.File{Data: []byte("\n")}
		bad["plan/issues/01-linter.md"] = scaffold.File{Data: []byte("---\ntitle: Lint\n---\nJust lint.\n")}
		bad[model.PlanModelFile] = scaffold.File{Data: []byte(strings.Replace(linterDocs, "displayName: Linter",
			"description: "+strings.Repeat("x", 1001), 1))}

		By("refusing the first try, whose planner doesn't say what it cost")
		planRoundCosting(ns, 1, 1, bad, nil)
		By("starting the Task's next try with every reason")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(task.Status.Round).To(Equal(int32(2)))
			g.Expect(task.Status.Feedback).To(And(ContainSubstring("plan/choices.md: is empty"),
				ContainSubstring("MissingAcceptanceCriteria"),
				ContainSubstring("Unit/linter: spec.description is 1001 characters; it may be at most 1000")))
		}).Should(Succeed())
		Eventually(func(g Gomega) { g.Expect(problemEvents(g, ns)).To(ContainElement("PlanRefused")) }).Should(Succeed())
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "linter"), &factoryv1beta1.Unit{}))).
			To(BeTrue(), "a refused plan applies nothing")

		By("failing the Problem when the last try is refused too")
		delete(bad, model.PlanModelFile)
		planRound(ns, 1, 2, bad)
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemFailed))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionPlanned)).To(And(
				HaveField("Status", metav1.ConditionFalse), HaveField("Reason", model.ReasonRoundFailed),
				HaveField("Message", And(HavePrefix("Round 1 failed: "), ContainSubstring("Failed after 2 rounds")))))
			tokens := factoryv1beta1.TokenUsage(planTokens)
			tokens.RunsWithout = 1
			g.Expect(b.Status.History).To(ConsistOf(And(HaveField("CostMilliUSD", planCost),
				HaveField("RunsWithoutCost", int32(1)), HaveField("Tokens", &tokens))),
				"the second try's cost and tokens, and the first's not reported")
			g.Expect(b.Status.CostMilliUSD).To(Equal(planCost))
			g.Expect(b.Status.RunsWithoutCost).To(Equal(int32(1)))
			g.Expect(b.Status.Tokens).To(Equal(&tokens))
		}).Should(Succeed())

		By("starting round 2 for a new prompt")
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Keep it simple."} })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanning))
			getTask(g, ns, "cel-lens-plan-2")
		}).Should(Succeed())
		Expect(string(gitFake.MainFiles(ns, problemRepo)[model.ProblemFile].Data)).To(And(
			ContainSubstring("## Idea (**new**)"), ContainSubstring("1. (**new**) Keep it simple.")),
			"a failed round planned nothing, the idea neither")
	})

	It("refuses a Project in a plan: a plan writes Units only", func() {
		createFactory(ns)
		problemAgents(ns, 2)
		mustCreate(newProblem(ns, "cel-lens"))
		bad := linterPlan(1)
		bad[model.PlanModelFile] = scaffold.File{Data: []byte(projectDoc("other") + linterDocs)}

		planRound(ns, 1, 1, bad)
		Expect(string(gitFake.MainFiles(ns, problemRepo)[model.ProblemFile].Data)).
			To(ContainSubstring("The Problem's namespace is `"+ns+"`"), "problem.md names the namespace")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(task.Status.Round).To(Equal(int32(2)))
			g.Expect(task.Status.Feedback).To(ContainSubstring("Project/other: a plan writes only Unit objects"))
		}).Should(Succeed())
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "other"), &factoryv1beta1.Project{}))).
			To(BeTrue(), "a refused plan applies nothing")
		Expect(getProblem(Default, ns).Status.Phase).NotTo(Equal(factoryv1beta1.ProblemApplying))
	})

	It("refuses a Unit on AWS until the person quotes a yes or the project ships there (#812)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		aws := &factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "aws-fargate"),
			Spec: newFrameworkSpec(templatesURL+"python-fastapi", "v1.9.0", factoryv1beta1.UnitTypeService)}
		aws.Spec.DeploysItself = true
		mustCreate(aws, newProblem(ns, "cel-lens"))
		onAWS := linterPlan(1)
		onAWS[model.PlanModelFile] = scaffold.File{Data: []byte(strings.NewReplacer("python-fastapi", "aws-fargate",
			"  computeRef: {name: small}\n", "", "  deploymentRef: {name: k8s-manifests}\n", "", "  connectorRefs: [postgres]\n", "").Replace(linterDocs))}

		planRound(ns, 1, 1, onAWS)
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(task.Status.Round).To(Equal(int32(2)))
			g.Expect(task.Status.Feedback).To(ContainSubstring("Unit/linter: runs on AWS, which takes an account"))
		}).Should(Succeed())

		mustCreate(newDeploySecret(ns, "aws", awsKeys()), newCloudFormationTarget(ns, "aws", "aws", ""))
		planRound(ns, 1, 2, onAWS)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "linter"), &factoryv1beta1.Unit{})).To(Succeed())
		}).Should(Succeed())
	})

	It("refuses a plan the problem repository doesn't show once the Task waited long enough", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		Eventually(func(g Gomega) { sandboxExists(g, ns, "cel-lens-plan-1-r1-plan") }).Should(Succeed())
		finishSandbox(ns, "cel-lens-plan-1-r1-plan", "cel-lens-plan-1",
			&agentrunner.Result{Role: "plan", Commit: "5a-never-pushed"}, "")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(task.Status.Round).To(Equal(int32(2)))
			g.Expect(task.Status.Feedback).To(ContainSubstring(
				"The plan isn't on plan/1 at 5a-never-pushed; push it again"))
		}, "15s").Should(Succeed())
	})

	It("asks the person when the planner needs input, applying nothing until a prompt answers", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		asks := linterPlan(1)
		asks[model.PlanNeedsInputFile] = scaffold.File{Data: []byte("Which CRDs should it lint first?\n")}
		planRound(ns, 1, 1, asks)

		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(And(
				HaveField("Status", metav1.ConditionTrue), HaveField("Reason", model.ReasonPlannerNeedsInput),
				HaveField("Message", "Which CRDs should it lint first?")))
			g.Expect(problemEvents(g, ns)).To(ContainElement("NeedsInput"))
		}).Should(Succeed())
		Expect(getTask(Default, ns, "cel-lens-plan-1").Status.Phase).To(Equal(factoryv1beta1.TaskMerged))
		Expect(getProblem(Default, ns).Status.History).To(ConsistOf(HaveField("Summary", "Asked for input before planning.")))
		Consistently(func(g Gomega) {
			err := k8sClient.Get(ctx, key(ns, "linter"), &factoryv1beta1.Unit{})
			g.Expect(apierrors.IsNotFound(err)).To(BeTrue(), "nothing is applied")
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput), "the operator keeps the planner's question")
		}, "2s").Should(Succeed())

		By("showing the operator's own wait over the question, then the question again")
		provider := &factoryv1beta1.GitProvider{}
		Expect(k8sClient.Get(ctx, key(ns, "forge"), provider)).To(Succeed())
		Expect(k8sClient.Delete(ctx, provider)).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(condition(getProblem(g, ns).Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(And(
				HaveField("Reason", factoryv1beta1.ReasonNotFound), HaveField("Message", HavePrefix("GitProvider forge"))))
		}).Should(Succeed())
		mustCreate(&factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "forge"), Spec: provider.Spec})
		Eventually(func(g Gomega) {
			g.Expect(condition(getProblem(g, ns).Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(And(
				HaveField("Status", metav1.ConditionTrue), HaveField("Reason", model.ReasonPlannerNeedsInput),
				HaveField("Message", "Which CRDs should it lint first?")))
		}).Should(Succeed())

		By("starting the next round on a prompt, which clears the question")
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Prompts = []string{"The Gateway API CRDs."} })).To(Succeed())
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanning))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).
				To(HaveField("Status", metav1.ConditionFalse))
		}).Should(Succeed())
	})

	It("waits for its planner's token Secret, and plans once the person makes it", func() {
		// claude-credentials is no Secret the suite's operator shares, so the
		// message is the one for an operator that shares nothing.
		createFactory(ns)
		for _, name := range []string{"planner", "implementer", "reviewer"} {
			mustCreate(&factoryv1beta1.Agent{ObjectMeta: objectMeta(ns, name), Spec: factoryv1beta1.AgentSpec{
				Image: "thopus/agent-go:dev", MaxRounds: 3,
				CredentialsSecretRef: &factoryv1beta1.LocalRef{Name: "claude-credentials"}}})
		}
		mustCreate(newProblem(ns, "cel-lens"))

		By("naming the missing Secret, with no round started")
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(HaveField("Message",
				Equal("Secret claude-credentials of Agent planner is missing: make it in namespace "+ns+
					" with the Agents' token, so the Problem's planner can start")))
			// The UI tells the operator's wait from the planner's question by the reason (#919).
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).
				To(HaveField("Reason", factoryv1beta1.ReasonNotFound))
			g.Expect(b.Status.Round).To(BeZero())
		}).Should(Succeed())

		By("keeping a prompt written meanwhile, which starts no round and ends no wait (#919)")
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Prompts = []string{"Make the key yourself."} })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.ObservedGeneration).To(Equal(problem.Generation))
		}).Should(Succeed())
		b := getProblem(Default, ns)
		Expect(b.Status.Round).To(BeZero())
		Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(And(
			HaveField("Status", metav1.ConditionTrue), HaveField("Reason", factoryv1beta1.ReasonNotFound)))

		By("starting round 1 once the Secret is there")
		mustCreate(&corev1.Secret{ObjectMeta: objectMeta(ns, "claude-credentials"),
			StringData: map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "test-token"}})
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Round).To(Equal(int32(1)))
			g.Expect(b.Status.RoundPrompts).To(Equal(int32(1)), "the round takes the prompt written meanwhile (#919)")
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanning))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).
				To(HaveField("Status", metav1.ConditionFalse))
		}).Should(Succeed())
	})

	It("waits by itself for the Plan Task of an earlier Problem of its name to go (#922)", func() {
		// envtest runs no garbage collector, so the spec deletes the Task as it would.
		createFactory(ns)
		problemAgents(ns, 3)
		old := &factoryv1beta1.Task{ObjectMeta: objectMeta(ns, "cel-lens-plan-1"), Spec: factoryv1beta1.TaskSpec{
			Kind: factoryv1beta1.TaskPlan, ProblemRef: &factoryv1beta1.LocalRef{Name: "cel-lens"},
			AgentRef: factoryv1beta1.LocalRef{Name: "planner"}}}
		old.OwnerReferences = []metav1.OwnerReference{{APIVersion: factoryv1beta1.GroupVersion.String(), Kind: "Problem",
			Name: "cel-lens", UID: "deleted-and-made-again", Controller: new(true)}}
		mustCreate(old)
		mustCreate(newProblem(ns, "cel-lens"))

		By("asking nobody while it is there")
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanning))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(And(
				HaveField("Status", metav1.ConditionFalse), HaveField("Reason", "WaitsForRemoval"),
				HaveField("Message", HavePrefix("Task cel-lens-plan-1"))))
			g.Expect(problemEvents(g, ns)).NotTo(ContainElement("NeedsInput"))
		}).Should(Succeed())

		By("making its own once it is gone")
		Expect(k8sClient.Delete(ctx, old)).To(Succeed())
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(metav1.IsControlledBy(task, b)).To(BeTrue())
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(And(
				HaveField("Status", metav1.ConditionFalse), HaveField("Reason", factoryv1beta1.ReasonResolved)))
		}).Should(Succeed())
	})

	It("says where to give a token the operator shares, and gets no copy of it (#1137)", func() {
		// Agents on the shared token reach Claude through the model proxy
		// (#1136): the Problem asks for the label, then for the source Secret in the
		// operator's namespace, and waits for no copy; the token never leaves the
		// operator's namespace (#1137). The source starts missing; the suite's
		// other specs use it, so it is put back as it was.
		source := &corev1.Secret{}
		if err := k8sClient.Get(ctx, key(operatorNamespace, sharedToken), source); err == nil {
			Expect(k8sClient.Delete(ctx, source)).To(Succeed())
			DeferCleanup(func() {
				mustCreate(&corev1.Secret{ObjectMeta: objectMeta(operatorNamespace, sharedToken),
					Type: source.Type, Data: source.Data})
			})
		} else {
			Expect(apierrors.IsNotFound(err)).To(BeTrue())
		}
		namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "shared-"}}
		Expect(k8sClient.Create(ctx, namespace)).To(Succeed())
		shared := namespace.Name
		DeferCleanup(stopPolling, shared)
		createFactory(shared)
		for _, name := range []string{"planner", "implementer", "reviewer"} {
			mustCreate(&factoryv1beta1.Agent{ObjectMeta: objectMeta(shared, name), Spec: factoryv1beta1.AgentSpec{
				Image: "thopus/agent-go:dev", MaxRounds: 3,
				CredentialsSecretRef: &factoryv1beta1.LocalRef{Name: sharedToken}}})
		}
		mustCreate(newProblem(shared, "cel-lens"))

		By("naming the label a namespace that hasn't opted in needs")
		Eventually(func(g Gomega) {
			b := getProblem(g, shared)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(HaveField("Message",
				Equal("Agent planner is on the factory's shared Secret "+sharedToken+": label namespace "+shared+" "+
					factoryv1beta1.LabelSharedSecrets+"=true, so its agents reach the factory's model proxy")))
		}).Should(Succeed())

		By("naming the operator's namespace once it has opted in, while the source is missing")
		Expect(k8sClient.Get(ctx, key("", shared), namespace)).To(Succeed())
		Expect(patch(namespace, func() {
			namespace.Labels = map[string]string{factoryv1beta1.LabelSharedSecrets: "true"}
		})).To(Succeed())
		Eventually(func(g Gomega) {
			b := getProblem(g, shared)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(HaveField("Message",
				Equal("Secret "+sharedToken+" of Agent planner is missing: make it in namespace "+operatorNamespace+
					" with the Agents' token, which the factory's model proxy uses for every project")))
			g.Expect(b.Status.Round).To(BeZero())
		}).Should(Succeed())

		By("starting round 1 once the source is there, copying nothing in")
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(shared, shared), &factoryv1beta1.Project{}))).To(BeTrue())
		mine := &corev1.Secret{ObjectMeta: objectMeta(operatorNamespace, sharedToken),
			Data: map[string][]byte{"token": []byte("first")}}
		Expect(k8sClient.Create(ctx, mine)).To(Succeed())
		DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, mine))).To(Succeed()) })
		Eventually(func(g Gomega) {
			b := getProblem(g, shared)
			g.Expect(b.Status.Round).To(Equal(int32(1)))
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanning))
		}).Should(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(shared, sharedToken), &corev1.Secret{}))).To(BeTrue())
		}, "2s").Should(Succeed())
	})

	It("waits for a missing Agent or catalog entry, applying nothing, and resumes once it is there", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		problem.Spec.Agents.Implementer.Name = "late-implementer"
		mustCreate(problem)
		planRound(ns, 1, 1, linterPlan(0))

		By("naming the missing implementer, with nothing applied")
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(And(
				HaveField("Reason", factoryv1beta1.ReasonNotFound),
				HaveField("Message", HavePrefix("Agent late-implementer is missing"))))
		}).Should(Succeed())
		Expect(getTask(Default, ns, "cel-lens-plan-1").Status.Phase).To(Equal(factoryv1beta1.TaskMerged))
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "linter"), &factoryv1beta1.Unit{}))).
			To(BeTrue(), "nothing is applied")

		By("naming a catalog entry the plan needs that went since it was checked")
		postgres := &factoryv1beta1.Connector{ObjectMeta: objectMeta(ns, "postgres")}
		Expect(k8sClient.Delete(ctx, postgres)).To(Succeed())
		Expect(untilCached(ctx, goneFromCache(postgres))).To(Succeed(), "the operator's cache saw the deletion (#875)")
		mustCreate(&factoryv1beta1.Agent{ObjectMeta: objectMeta(ns, "late-implementer"),
			Spec: factoryv1beta1.AgentSpec{Image: "thopus/agent-go:dev"}})
		Eventually(func(g Gomega) {
			g.Expect(condition(getProblem(g, ns).Status.Conditions, factoryv1beta1.ConditionNeedsInput)).
				To(HaveField("Message", HavePrefix("The plan of round 1 needs Connector postgres, missing")))
		}).Should(Succeed())
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "linter"), &factoryv1beta1.Unit{}))).
			To(BeTrue(), "nothing is applied")

		By("resuming the round once it is there")
		mustCreate(&factoryv1beta1.Connector{ObjectMeta: objectMeta(ns, "postgres"),
			Spec: factoryv1beta1.ConnectorSpec{CatalogEntrySpec: newCatalogSpec(templatesURL+"postgres", "v1.5.0", factoryv1beta1.UnitTypeService)}})
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionNeedsInput)).
				To(HaveField("Status", metav1.ConditionFalse))
		}).Should(Succeed())
		crew := &factoryv1beta1.Crew{}
		Expect(k8sClient.Get(ctx, key(ns, "linter"), crew)).To(Succeed())
		Expect(crew.Spec.Implementer.Name).To(Equal("late-implementer"))
	})

	It("never files a recorded issue again, even once it is closed", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		// checker's template is missing, so it never gets Ready and the round
		// keeps applying, reconcile after reconcile.
		mustCreate(&factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "broken"),
			Spec: newFrameworkSpec(templatesURL+"missing", "v1.0.0", factoryv1beta1.UnitTypeService)})
		mustCreate(newProblem(ns, "cel-lens"))
		plan := linterPlan(1)
		plan[model.PlanModelFile] = scaffold.File{Data: append(plan[model.PlanModelFile].Data, []byte(`---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata:
  name: checker
spec:
  problemRef: {name: cel-lens}
  type: service
  gitProviderRef: {name: forge}
  frameworkRef: {name: broken}
`)...)}
		planRound(ns, 1, 1, apart(plan, "checker"))

		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Issues).To(HaveLen(1))
			g.Expect(b.Status.Issues[0]).To(And(HaveField("Round", int32(1)), HaveField("N", int32(1))))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionPlanned)).To(
				HaveField("Message", ContainSubstring("Unit checker")))
		}).Should(Succeed())
		Expect(gitFake.CloseIssueByHand(ns, "linter", int(getProblem(Default, ns).Status.Issues[0].Number))).To(Succeed())

		By("a reconcile reading a cached Problem that doesn't show the recorded issue yet (#501)")
		stale := getProblem(Default, ns)
		recorded := stale.Status.Issues
		// The cached copy is from before the record, so of an older version
		// (#199): the round files nothing from it and reads the Problem again.
		stale.Status.Issues, stale.ResourceVersion = nil, "1"
		linter := &factoryv1beta1.Unit{}
		Expect(k8sClient.Get(ctx, key(ns, "linter"), linter)).To(Succeed())
		r := &ProblemReconciler{Client: k8sClient, APIReader: k8sClient, Git: fakeGitClient{gitFake}}
		run := &roundApply{problem: stale, orig: stale.DeepCopy(), round: "1"}
		Expect(r.fileIssues(ctx, run, map[string]*factoryv1beta1.Unit{"linter": linter}, []model.PlanIssue{
			{N: 1, Unit: "linter", Title: "Lint rule 1", Body: linterIssue(1)}})).To(MatchError(errStaleProblem))
		Expect(gitFake.OpenIssues(ns, "linter")).To(BeEmpty(), "the closed issue was filed again")
		Expect(getProblem(Default, ns).Status.Issues).To(Equal(recorded))

		Consistently(func(g Gomega) {
			g.Expect(gitFake.OpenIssues(ns, "linter")).To(BeEmpty(), "the closed issue was filed again")
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemApplying))
		}, "3s").Should(Succeed())
	})

	It("fails the round when the namespace changed since the plan was checked", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		problem.Spec.Agents.Implementer.Name = "late-implementer"
		mustCreate(problem)
		planRound(ns, 1, 1, linterPlan(1))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemNeedsInput))
		}).Should(Succeed())

		By("a person making a Unit of the planned name meanwhile")
		mustCreate(newUnit(ns, "linter", "cel-lens", factoryv1beta1.UnitTypeWorker))
		mustCreate(&factoryv1beta1.Agent{ObjectMeta: objectMeta(ns, "late-implementer"),
			Spec: factoryv1beta1.AgentSpec{Image: "thopus/agent-go:dev"}})
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemFailed))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionPlanned)).To(And(
				HaveField("Reason", model.ReasonRoundFailed),
				HaveField("Message", And(ContainSubstring("no longer fits the namespace"),
					ContainSubstring("Unit/linter: type can't change")))))
			g.Expect(b.Status.History).To(ConsistOf(HaveField("Outcome", model.ReasonRoundFailed)))
		}).Should(Succeed())
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "linter"), &factoryv1beta1.Crew{}))).
			To(BeTrue(), "nothing is applied")
	})

	It("says in its status and an Event why applying stopped, and stays Applying while it tries again (#371)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		By("a ResourceQuota that allows no Unit, which the plan check can't see")
		quota := &corev1.ResourceQuota{ObjectMeta: objectMeta(ns, "no-units"), Spec: corev1.ResourceQuotaSpec{
			Hard: corev1.ResourceList{"count/units.factory.thopus.io": resource.MustParse("0")}}}
		mustCreate(quota)
		quota.Status = corev1.ResourceQuotaStatus{Hard: quota.Spec.Hard,
			Used: corev1.ResourceList{"count/units.factory.thopus.io": resource.MustParse("0")}}
		Expect(k8sClient.Status().Update(ctx, quota)).To(Succeed())
		planRound(ns, 1, 1, linterPlan(1))

		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemApplying))
			g.Expect(condition(b.Status.Conditions, factoryv1beta1.ConditionPlanned)).To(And(
				HaveField("Status", metav1.ConditionFalse), HaveField("Reason", model.ReasonApplyFailed),
				HaveField("Message", And(ContainSubstring("Round 1 could not be applied at Unit/linter"),
					ContainSubstring("exceeded quota: no-units"), ContainSubstring("tries again")))))
			g.Expect(problemEventNotes(g, ns, "ApplyFailed")).To(ContainElement(
				ContainSubstring("at Unit/linter")))
		}).Should(Succeed())
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "linter"), &factoryv1beta1.Crew{}))).
			To(BeTrue(), "the Crew after the Unit waits for it")
		Consistently(func(g Gomega) {
			g.Expect(problemEventNotes(g, ns, "ApplyFailed")).To(HaveLen(1), "one Event while the message holds")
		}, "2s").Should(Succeed())

		By("a reconcile reading a cached Problem that doesn't show the ApplyFailed condition yet (#532)")
		stale := getProblem(Default, ns)
		planned := *condition(stale.Status.Conditions, factoryv1beta1.ConditionPlanned)
		meta.RemoveStatusCondition(&stale.Status.Conditions, factoryv1beta1.ConditionPlanned)
		stale.ResourceVersion = "1"
		orig := stale.DeepCopy()
		recorder := recordevents.NewFakeRecorder(10)
		r := &ProblemReconciler{Client: k8sClient, APIReader: k8sClient, Recorder: recorder}
		reconcileCtx := withProblemEvents(ctx)
		err := r.applyFailed(reconcileCtx, stale, "at Unit/linter", errors.New("exceeded quota: no-units"))
		Expect(err).To(HaveOccurred())
		_, err = r.finishReconcile(reconcileCtx, stale, orig, ctrl.Result{}, err)
		Expect(err).NotTo(HaveOccurred(), "a stale Problem is read again, not failed")
		Expect(recorder.Events).To(BeEmpty(), "the stale reconcile's status write is refused, and its Event with it")
		Expect(condition(getProblem(Default, ns).Status.Conditions, factoryv1beta1.ConditionPlanned)).
			To(HaveField("Message", planned.Message))
	})

	It("finishes a round a restart left halfway, with no duplicate issue or Crew", func() {
		createFactory(ns)
		problemAgents(ns, 3)

		By("finding two of the four issues and the Crew already there, as a restart would")
		for n := 1; n <= 2; n++ {
			issue := model.PlanIssue{N: n, Body: "Filed before the restart."}
			gitFake.AddIssue(ns, "linter", fmt.Sprintf("Lint rule %d", n), model.ProblemIssueBody(issue, "cel-lens", 1),
				[]string{"status/ready"})
		}
		mustCreate(&factoryv1beta1.Crew{ObjectMeta: objectMeta(ns, "linter"), Spec: factoryv1beta1.CrewSpec{
			UnitRef:     factoryv1beta1.LocalRef{Name: "linter"},
			Implementer: factoryv1beta1.LocalRef{Name: "implementer"}, Reviewer: factoryv1beta1.LocalRef{Name: "reviewer"},
			Parallel: 2}})
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, linterPlan(4))

		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		problem := getProblem(Default, ns)
		Expect(problem.Status.Issues).To(HaveLen(4))
		issues := gitFake.OpenIssues(ns, "linter")
		Expect(issues).To(HaveLen(4))
		for n := 1; n <= 4; n++ {
			marked := 0
			for _, issue := range issues {
				if model.HasIssueMarker(issue.Body, "cel-lens", 1, n) {
					marked++
				}
			}
			Expect(marked).To(Equal(1), "issue %d", n)
		}
		var crews factoryv1beta1.CrewList
		Expect(k8sClient.List(ctx, &crews, client.InNamespace(ns))).To(Succeed())
		Expect(crews.Items).To(HaveLen(1))
		Expect(crews.Items[0].Spec.Parallel).To(Equal(int32(2)), "the Crew there is left alone")
	})
})
