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

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// smallChanges is a plan/preferences.yaml that proposes one preference.
const smallChanges = `propose:
  - name: small-changes
    sentence: Keep each pull request small, one behaviour at a time.
    evidence: Prompts 1 and 2 asked to split a change the round had planned as one.
`

// Step 6 of docs/plans/done/ontology.md (#504): preferences, stated and learned.
var _ = Describe("Problem preferences", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("gives the planner the Project's stated preferences, lays a new Unit out by the monorepo default, and "+
		"refuses a plan that breaks it (#504)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		var project factoryv1beta1.Project
		Expect(k8sClient.Get(ctx, key(ns, ns), &project)).To(Succeed())
		Expect(patch(&project, func() { project.Spec.Preferences = []string{"Test first."} })).To(Succeed())
		problem := newProblem(ns, "cel-lens")
		problem.Spec.Layout = ""
		mustCreate(problem)

		By("refusing a new Unit at a repository's root")
		atRoot := linterPlan(1)
		atRoot[model.PlanModelFile] = scaffold.File{Data: []byte(linterDocs +
			"  place: {repository: linter, path: \"\"}\n")}
		planRound(ns, 1, 1, atRoot)
		files := gitFake.MainFiles(ns, problemRepo)
		Expect(string(files[model.WorkspacePreferencesFile].Data)).To(And(
			ContainSubstring("layout: monorepo"), ContainSubstring("layoutFrom: default"),
			ContainSubstring("- Test first."), ContainSubstring("statedFrom: Project")))
		Expect(string(files[model.ProblemFile].Data)).To(ContainSubstring("The layout is **monorepo**"))
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(task.Status.Round).To(Equal(int32(2)))
			g.Expect(task.Status.Feedback).To(ContainSubstring(
				"Unit/linter: place puts it at the root of repository linter; the Problem's layout is monorepo"))
		}).Should(Succeed())

		By("giving the Unit the plan leaves without a place a folder of the Problem's repository")
		planRound(ns, 1, 2, linterPlan(1))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}, orderWait).Should(Succeed())
		var unit factoryv1beta1.Unit
		Expect(k8sClient.Get(ctx, key(ns, "linter"), &unit)).To(Succeed())
		Expect(unit.Spec.Place).To(Equal(&factoryv1beta1.UnitPlace{Repository: "cel-lens", Path: "linter"}))
	})

	It("leaves a project's house rules as a person set them, through a round (#994)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		project := &factoryv1beta1.Project{}
		Expect(k8sClient.Get(ctx, key(ns, ns), project)).To(Succeed())
		Expect(patch(project, func() {
			project.Spec.Preferences = []string{"Test first.", "By hand,\nover two lines."}
			project.Spec.License = "MIT"
			project.Spec.Layout = factoryv1beta1.LayoutMultirepo
			project.Spec.TemplateDrafts = factoryv1beta1.TemplateDraftsOff
		})).To(Succeed())
		want := *project.Spec.DeepCopy()
		mustCreate(newProblem(ns, "cel-lens"))
		planRound(ns, 1, 1, linterPlan(1))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}, orderWait).Should(Succeed())
		Expect(k8sClient.Get(ctx, key(ns, ns), project)).To(Succeed())
		Expect(project.Spec).To(Equal(want))
	})

	It("lists a learned preference under needsYou whatever the autopilot, and learns it only once a prompt "+
		"says yes (#504)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		problem.Spec.Preferences = []string{"Python for services."}
		mustCreate(problem)
		Expect(problem.Spec.Autopilot).To(Equal(model.AutopilotOff))

		By("keeping the proposal waiting once its round is applied")
		proposes := linterPlan(1)
		proposes[model.PlanPreferencesFile] = scaffold.File{Data: []byte(smallChanges)}
		planRound(ns, 1, 1, proposes)
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
			g.Expect(b.Status.PreferenceProposals).To(ConsistOf(And(HaveField("Name", "small-changes"),
				HaveField("Round", int32(1)), HaveField("ProposedAt", Not(BeNil())))))
			g.Expect(b.Status.LearnedPreferences).To(BeEmpty(), "nothing is learned before the person says yes")
			g.Expect(b.Status.NeedsYou).To(ContainElement(And(HaveField("Kind", model.AttentionPreference),
				HaveField("Name", "small-changes"),
				HaveField("Why", ContainSubstring("Prompts 1 and 2")))))
		}, orderWait).Should(Succeed())

		By("refusing an answer in a plan that proposes it again")
		problem = getProblem(Default, ns)
		Expect(patch(problem, func() {
			problem.Spec.Prompts = append(problem.Spec.Prompts, "Yes, keep pull requests small.")
		})).To(Succeed())
		Eventually(func(g Gomega) { getTask(g, ns, "cel-lens-plan-2") }).Should(Succeed())
		Expect(string(gitFake.MainFiles(ns, problemRepo)[model.WorkspacePreferencesFile].Data)).To(And(
			ContainSubstring("layout: multirepo"), ContainSubstring("statedFrom: Problem"),
			ContainSubstring("- Python for services."), ContainSubstring("name: small-changes")))
		again := quietPlan()
		again[model.PlanPreferencesFile] = scaffold.File{Data: []byte(smallChanges)}
		planRound(ns, 2, 1, again)
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, "cel-lens-plan-2").Status.Feedback).To(ContainSubstring(
				"plan/preferences.yaml small-changes: is the name of a waiting preference"))
		}).Should(Succeed())

		By("learning it from the plan that answers the new prompt's yes")
		yes := quietPlan()
		yes[model.PlanPreferencesFile] = scaffold.File{Data: []byte(`answers:
  - name: small-changes
    answer: yes
    why: 'Prompt 2: "Yes, keep pull requests small."'
`)}
		yes[model.PlanModelFile] = scaffold.File{Data: []byte(linterDocs)}
		planRound(ns, 2, 2, yes)
		Eventually(func(g Gomega) {
			b := getProblem(g, ns)
			g.Expect(b.Status.PromptsPlanned).To(Equal(int32(1)))
			g.Expect(b.Status.LearnedPreferences).To(ConsistOf(And(HaveField("Name", "small-changes"),
				HaveField("Sentence", "Keep each pull request small, one behaviour at a time."))))
			g.Expect(b.Status.PreferenceProposals).To(BeEmpty())
			g.Expect(b.Status.NeedsYou).NotTo(ContainElement(HaveField("Kind", model.AttentionPreference)))
		}, orderWait).Should(Succeed())
	})
})
