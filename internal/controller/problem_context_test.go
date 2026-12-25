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
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// lintFindings is a context file of a kind thopus never saw, about the
// linter, linking to rules.
const lintFindings = `---
kind: Flibbertigibbet
name: lint-findings
links:
  - {to: rules, as: about}
  - {to: linter, as: found-by}
units: [linter]
---
Findings name the rule and the line, never the whole file.
`

const rulesContext = `---
kind: Concept
name: rules
---
A rule is one CEL expression with a message.
`

// lintAction and findingThing are typed files: an action nothing starts, and
// the thing it changes.
const lintAction = `---
kind: Step
core: action
name: lint
units: [linter]
links:
  - {to: linter, as: performed by}
  - {to: finding, as: changes, effect: "open > fixed", when: "the rule is valid"}
---
`

const findingThing = `---
kind: Thing
core: thing
name: finding
origin: made
links: [{to: linter, as: kept by}]
---
`

// The open context (docs/plans/done/ontology.md; #501).
var _ = Describe("Problem context", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("gives a Unit's agents the slice of the context that names it, of a kind thopus never saw (#501)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		// A Standard, so agents may work on the linter.
		mustCreate(newStandard(ns, "python-strict", "python-fastapi"), newProblem(ns, "cel-lens"))
		plan := linterPlan(1)
		plan[model.PlanModelFile] = scaffold.File{Data: []byte(strings.Replace(linterDocs,
			"frameworkRef: {name: python-fastapi}", "frameworkRef: {name: python-fastapi}\n  standardRef: {name: python-strict}", 1))}
		plan["plan/context/lint-findings.md"] = scaffold.File{Data: []byte(lintFindings)}
		plan["plan/context/rules.md"] = scaffold.File{Data: []byte(rulesContext)}
		planRound(ns, 1, 1, plan)

		By("applying the round's context to main, with the linter's slice")
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		main := gitFake.MainFiles(ns, problemRepo)
		Expect(string(main["context/lint-findings.md"].Data)).To(Equal(lintFindings))
		Expect(string(main["context/rules.md"].Data)).To(Equal(rulesContext))
		Expect(string(main["slices/linter.md"].Data)).To(And(ContainSubstring("kind: Flibbertigibbet"),
			ContainSubstring("Findings name the rule"), ContainSubstring("## context/rules.md"),
			ContainSubstring("A rule is one CEL expression")))

		By("recording the context's form in the Problem's status, for the UI to draw (#505)")
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(status.ContextFiles).To(Equal(int32(2)))
			g.Expect(status.Context).To(Equal([]factoryv1beta1.ProblemContextItem{
				{Kind: "Flibbertigibbet", Name: "lint-findings", Units: []string{"linter"},
					Links: []factoryv1beta1.ProblemContextLink{{To: "rules", As: "about"}, {To: "linter", As: "found-by"}}},
				{Kind: "Concept", Name: "rules"},
			}))
		}).Should(Succeed())

		By("naming the slice in the Unit's status")
		unit := &factoryv1beta1.Unit{}
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "linter"), unit)).To(Succeed())
			g.Expect(unit.Status.Context).To(Equal(&factoryv1beta1.UnitContextStatus{Repository: problemRepo,
				Path: "slices/linter.md"}))
		}).Should(Succeed())

		// The round's issue starts the linter's first Task through its Crew. A
		// second Task made here would wait behind it whenever the Crew is
		// first (one Task works on a Unit at a time), so the first one is
		// the implementer looked at.
		By("pointing the implementer of the round's issue at it")
		Eventually(func(g Gomega) {
			g.Expect(sandboxEnv(g, ns, "linter-1-r1-implement")).To(ContainElements(
				And(HaveKeyWithValue("name", "THOPUS_CONTEXT_REPOSITORY"),
					HaveKeyWithValue("value", HaveSuffix("/"+problemRepo+".git"))),
				map[string]any{"name": "THOPUS_CONTEXT_PATH", "value": "slices/linter.md"},
			))
		}).Should(Succeed())
	})

	It("refuses context that links to nothing or names another Problem's Unit, and checks it over main's", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		bad := linterPlan(1)
		bad["plan/context/lint-findings.md"] = scaffold.File{Data: []byte(lintFindings)}
		bad["plan/context/style.md"] = scaffold.File{Data: []byte("---\nkind: Decision\nname: style\nunits: [billing]\n---\n")}
		planRound(ns, 1, 1, bad)
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(task.Status.Round).To(Equal(int32(2)))
			g.Expect(task.Status.Feedback).To(And(
				ContainSubstring(`plan/context/lint-findings.md: links to "rules", which is neither`),
				ContainSubstring(`plan/context/style.md: units: names "billing"`)))
		}).Should(Succeed())

		By("applying the round once its files hold")
		good := linterPlan(1)
		good["plan/context/lint-findings.md"] = scaffold.File{Data: []byte(lintFindings)}
		good["plan/context/rules.md"] = scaffold.File{Data: []byte(rulesContext)}
		planRound(ns, 1, 2, good)
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		Expect(gitFake.MainFiles(ns, problemRepo)).To(HaveKey(model.SlicePath("linter")))
	})

	It("refuses a mistake in a typed file, takes a plan with gaps and shows them, and starts nothing for it (#807)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newStandard(ns, "python-strict", "python-fastapi"), newProblem(ns, "cel-lens"))
		plan := func(as string) scaffold.Tree {
			files := linterPlan(1)
			files["plan/context/lint.md"] = scaffold.File{Data: []byte(strings.Replace(lintAction, "as: changes", "as: "+as, 1))}
			files["plan/context/finding.md"] = scaffold.File{Data: []byte(findingThing)}
			return files
		}
		planRound(ns, 1, 1, plan("chnges"))
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(task.Status.Round).To(Equal(int32(2)))
			g.Expect(task.Status.Feedback).To(And(ContainSubstring("plan/context/lint.md:8: "),
				ContainSubstring(`"chnges" is no word for a link (did you mean "changes"?)`)))
		}).Should(Succeed())
		Expect(gitFake.MainFiles(ns, problemRepo)).NotTo(HaveKey("context/lint.md"))

		By("taking the plan once the word is right, though things are missing")
		planRound(ns, 1, 2, plan("changes"))
		// The round's one pass, whose planner leaves the gaps as they are (#809).
		passRun(ns, model.StepClose, 1, plan("changes"))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
		Expect(string(gitFake.MainFiles(ns, problemRepo)[model.ContextGapsFile].Data)).To(And(
			ContainSubstring("## Missing"), ContainSubstring("- gap: lint: "), ContainSubstring("[trigger]"),
			Not(ContainSubstring("## Wrong"))))
		status := getProblem(Default, ns).Status
		Expect(status.Passes.Over).To(Equal("the first pass closed nothing"))
		Expect(status.ContextGaps).To(BeNumerically(">", 0))
		Expect(status.Context).To(HaveLen(2))
		Expect(status.Context[0].Origin).To(Equal("made"), "what the explorer's traces need (#818)")
		lint := status.Context[1]
		Expect(lint.Gaps).To(ContainElement(HaveField("Key", "trigger")))
		lint.Gaps = nil
		Expect(lint).To(Equal(factoryv1beta1.ProblemContextItem{Kind: "Step", Name: "lint", Core: "action", Standing: "assumed",
			Units: []string{"linter"}, Links: []factoryv1beta1.ProblemContextLink{{To: "linter", As: "performed by"},
				{To: "finding", As: "changes", Effect: "open > fixed", When: "the rule is valid"}}}))

		By("making what the plan says and nothing for the context")
		Consistently(func(g Gomega) {
			var units factoryv1beta1.UnitList
			g.Expect(k8sClient.List(ctx, &units, client.InNamespace(ns))).To(Succeed())
			g.Expect(units.Items).To(HaveLen(1))
			var crews factoryv1beta1.CrewList
			g.Expect(k8sClient.List(ctx, &crews, client.InNamespace(ns))).To(Succeed())
			g.Expect(crews.Items).To(HaveLen(1))
			var tasks factoryv1beta1.TaskList
			g.Expect(k8sClient.List(ctx, &tasks, client.InNamespace(ns))).To(Succeed())
			for _, task := range tasks.Items {
				g.Expect(task.Name).To(BeElementOf("cel-lens-plan-1", "cel-lens-plan-1-close", "linter-1"))
			}
			g.Expect(getProblem(g, ns).Status.Round).To(Equal(int32(1)))
		}, "2s").Should(Succeed())
	})

	It("reports a file that was wrong on main already, and lets it stop nothing (#807)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		planRoundOf(ns, 1, "", linterPlan(1))
		Expect(gitFake.MainFiles(ns, problemRepo)).NotTo(HaveKey(model.ContextGapsFile))
		gitFake.CommitToMain(ns, problemRepo, scaffold.Tree{
			"context/broken.md":  {Data: []byte("no front matter\n")},
			"context/lint.md":    {Data: []byte(strings.Replace(lintAction, "as: changes", "as: chnges", 1))},
			"context/finding.md": {Data: []byte(findingThing)},
		})

		By("starting and applying the next round, with a file that links to a wrong one")
		second := linterPlan(1)
		second["plan/context/note.md"] = scaffold.File{Data: []byte("---\nkind: Note\nname: note\nlinks: [{to: broken}]\n" +
			"units: [linter]\n---\nA new note.\n")}
		planRoundOf(ns, 2, "Lint faster", second)
		main := gitFake.MainFiles(ns, problemRepo)
		Expect(string(main["slices/linter.md"].Data)).To(And(ContainSubstring("A new note."), ContainSubstring("no front matter"),
			ContainSubstring("## context/lint.md")))
		Expect(string(main[model.ContextGapsFile].Data)).To(And(ContainSubstring("## Wrong"),
			ContainSubstring("- context/broken.md: "), ContainSubstring("- context/lint.md:8: ")))
		status := getProblem(Default, ns).Status
		Expect(status.ContextFiles).To(Equal(int32(4)))
		Expect(status.Context[0]).To(And(HaveField("Name", "broken"), HaveField("Wrong", Not(BeEmpty()))))

		By("saying it at the next round's start too, and no more once nothing is wrong or missing")
		gitFake.CommitToMain(ns, problemRepo, scaffold.Tree{
			"context/broken.md":  {Data: []byte("---\nkind: Note\nname: broken\n---\nMended.\n")},
			"context/lint.md":    {Data: []byte("---\nkind: Note\nname: lint\n---\nMended.\n")},
			"context/finding.md": {Data: []byte("---\nkind: Note\nname: finding\n---\nMended.\n")},
		})
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Prompts = append(problem.Spec.Prompts, "Lint better") })).To(Succeed())
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(status.Round).To(Equal(int32(3)))
			g.Expect(status.ContextGaps).To(BeZero())
			g.Expect(status.Context[0].Wrong).To(BeEmpty())
			g.Expect(gitFake.MainFiles(ns, problemRepo)).NotTo(HaveKey(model.ContextGapsFile))
		}).Should(Succeed())
	})

	It("takes away, renames and edits context a round says in plan/changes.yaml, once and with the why (#808)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		first := linterPlan(1)
		first["plan/context/lint-findings.md"] = scaffold.File{Data: []byte(lintFindings)}
		first["plan/context/rules.md"] = scaffold.File{Data: []byte(rulesContext)}
		first["plan/context/style.md"] = scaffold.File{Data: []byte("---\nkind: Decision\nname: style\n---\nTabs.\n")}
		planRoundOf(ns, 1, "", first)
		Expect(gitFake.MainFiles(ns, problemRepo)).To(HaveKey("context/style.md"))

		By("refusing a removal of what a file still links to, with the link")
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Prompts = append(problem.Spec.Prompts, "forget the style") })).To(Succeed())
		bad := linterPlan(2)
		bad[model.PlanChangesFile] = scaffold.File{Data: []byte("- {remove: rules, why: nobody reads them}\n")}
		planRound(ns, 2, 1, bad)
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-2")
			g.Expect(task.Status.Round).To(Equal(int32(2)))
			g.Expect(task.Status.Feedback).To(ContainSubstring(
				"plan/changes.yaml:1: remove rules: rules is still named by lint-findings ({to: rules, as: about})"))
		}).Should(Succeed())

		By("making the changes of a plan that holds")
		good := linterPlan(2)
		good[model.PlanChangesFile] = scaffold.File{Data: []byte("- {remove: style, why: the linter decides it}\n" +
			"- {rename: rules, to: checks, why: the word the person uses}\n")}
		planRound(ns, 2, 2, good)
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Round).To(Equal(int32(2)))
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
			g.Expect(b.Status.ContextFiles).To(Equal(int32(2)))
		}).Should(Succeed())
		main := gitFake.MainFiles(ns, problemRepo)
		Expect(main).NotTo(Or(HaveKey("context/style.md"), HaveKey("context/rules.md")))
		Expect(string(main["context/checks.md"].Data)).To(Equal(strings.Replace(rulesContext, "name: rules", "name: checks", 1)))
		Expect(string(main["context/lint-findings.md"].Data)).To(ContainSubstring("{to: checks, as: about}"))
		Expect(string(main["slices/linter.md"].Data)).To(ContainSubstring("## context/checks.md"))

		By("telling the history who changed what, and why")
		commits, err := gitFake.History(ctx, ports.Repository{Owner: ns, Name: problemRepo}, 50)
		Expect(err).NotTo(HaveOccurred())
		Expect(commits).To(ContainElement(HaveField("Message", And(HavePrefix("Plan round 2 of Problem cel-lens"),
			ContainSubstring("- remove style: the linter decides it"),
			ContainSubstring("- rename rules to checks: the word the person uses")))))
	})
})
