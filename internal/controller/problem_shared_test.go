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
	"context"
	"fmt"
	"path"
	"strings"
	"sync"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// testLists are the lists of shared templates of the suite, by address.
var testLists sync.Map

// readTestList is the suite's SharedList. An address no spec wrote a list for,
// the public one included, has an empty one.
func readTestList(_ context.Context, address string) ([]byte, error) {
	if text, ok := testLists.Load(address); ok {
		return []byte(text.(string)), nil
	}
	return []byte("templates: []\n"), nil
}

const (
	sharedRepository = "https://git.example/shared-templates.git"
	sharedCommit     = "abcdefabcdefabcdefabcdefabcdefabcdefabcd"
	sharedList       = `templates:
  - name: shell
    description: A command in shell.
    repository: ` + sharedRepository + `
    path: kept
    license: MIT
    needs: []
    types: [cli]
    about: [posix shell]
    versions:
      - ref: v1.2.0
        proof: {proven: true, date: "2026-12-25", commit: ` + sharedCommit + `, release: 0.33.2}
`
)

// needsShellAs is a plan that lacks a Framework it calls name.
func needsShellAs(name string) scaffold.Tree {
	plan := needsShell()
	for p, f := range plan {
		plan[p] = scaffold.File{Data: []byte(strings.ReplaceAll(string(f.Data), "shell-cli", name))}
	}
	return plan
}

// The project's list is looked at before an agent drafts (docs/design.md, "Shared templates").
var _ = Describe("Problem shared templates", func() {
	var ns string
	BeforeEach(func() {
		ns = newProjectNamespace()
		createFactory(ns)
		problemAgents(ns, 3)
		address := "https://lists.example/" + ns + ".yaml"
		testLists.Store(address, sharedList)
		project := &factoryv1beta1.Project{}
		Expect(k8sClient.Get(ctx, key(ns, ns), project)).To(Succeed())
		Expect(patch(project, func() {
			project.Annotations = map[string]string{factoryv1beta1.AnnotationTemplateList: address}
		})).To(Succeed())
		_, files := shellDraft()
		kept := scaffold.Tree{"kept/another/README.md": {Data: []byte("Not of it.\n")}}
		for p, f := range files {
			kept[path.Join("kept", p)] = f
		}
		gitFake.AddTemplate(sharedRepository, sharedCommit, kept)
		mustCreate(newProblem(ns, "cel-lens"))
	})

	draftIs := func(state factoryv1beta1.ProblemDraftState) *factoryv1beta1.ProblemDraft {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Draft).To(HaveValue(HaveField("State", state)))
		}, orderWait).Should(Succeed())
		return getProblem(Default, ns).Status.Draft
	}
	startsFrom := func(step, branch string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			g.Expect(sandboxEnv(g, ns, "cel-lens-plan-1-"+step+"-r1-plan")).To(ContainElement(
				map[string]any{"name": agentrunner.EnvPlanFrom, "value": branch}))
		}, orderWait).Should(Succeed())
	}

	It("proves one that fits with no agent, and installs it at the proven commit after a person's yes (#816)", func() {
		planRound(ns, 1, 1, needsShellAs("terminal-tool"))
		startsFrom("prove-1", "plan/1-shared")
		plan, draft := shellDraft()
		pushed, _, err := gitFake.For(ports.Config{Owner: ns}).ReadFiles(ctx, gitFake.For(ports.Config{Owner: ns}).Repository(problemRepo), "plan/1-shared",
			[]string{model.PlanDir + "/"})
		Expect(err).NotTo(HaveOccurred())
		files, ok := pushed.Sub(model.PlanDraftDir)
		Expect(ok).To(BeTrue())
		Expect(files.Paths()).To(ConsistOf(draft.Paths()), "the template and nothing beside it")

		By("asking a person, who reads that it is a stranger's")
		passRun(ns, "prove-1", 1, proven(plan, draft, nil))
		waiting := draftIs(factoryv1beta1.DraftWaiting)
		Expect(waiting.Framework).To(Equal("shell-cli"))
		Expect(waiting.Digest).To(Equal(scaffold.TreeDigest(draft)))
		Expect(waiting.Guides).To(ContainElement(ContainSubstring("AGENTS.md")))
		Expect(waiting.Listed).To(HaveValue(And(HaveField("Template", "shell@v1.2.0"), HaveField("Commit", sharedCommit),
			HaveField("Wanted", "terminal-tool"), HaveField("Refused", BeEmpty()))))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.NeedsYou).To(ContainElement(And(HaveField("Kind", "Template"),
				HaveField("Question", ContainSubstring("shell@v1.2.0")))))
		}, orderWait).Should(Succeed())
		review, _, err := gitFake.For(ports.Config{Owner: ns}).ReadFiles(ctx, gitFake.For(ports.Config{Owner: ns}).Repository(problemRepo), waiting.Branch,
			[]string{model.PlanDraftReviewFile})
		Expect(err).NotTo(HaveOccurred())
		Expect(string(review[model.PlanDraftReviewFile].Data)).To(And(ContainSubstring("No agent of this project wrote it"),
			ContainSubstring(sharedCommit), ContainSubstring("AGENTS.md")))
		Consistently(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "shell-cli"), &factoryv1beta1.Framework{})).To(Satisfy(apierrors.IsNotFound))
			g.Expect(planTasks(g, ns)).To(ConsistOf("cel-lens-plan-1", "cel-lens-plan-1-prove-1"), "no agent drafted")
		}, "2s").Should(Succeed())

		By("installing it as thopus templates add does")
		answerTemplate(ns, waiting.Digest, factoryv1beta1.TemplateYes)
		accepted := draftIs(factoryv1beta1.DraftAccepted)
		Expect(accepted.Repository).To(Equal(sharedRepository))
		Expect(accepted.Ref).To(Equal("v1.2.0"))
		framework, standard := &factoryv1beta1.Framework{}, &factoryv1beta1.Standard{}
		Expect(k8sClient.Get(ctx, key(ns, "shell-cli"), framework)).To(Succeed())
		Expect(k8sClient.Get(ctx, key(ns, "shell-standard"), standard)).To(Succeed())
		Expect(framework.Spec.Template).To(Equal(factoryv1beta1.TemplateSource{URL: sharedRepository, Ref: sharedCommit, Path: "kept/shell-cli"}))
		Expect(standard.Spec.Template.Ref).To(Equal(sharedCommit))
		Expect(standard.Annotations).To(And(HaveKey(factoryv1beta1.AnnotationGuidesAccepted),
			HaveKeyWithValue(factoryv1beta1.AnnotationSharedTemplate, "shell@v1.2.0"),
			HaveKeyWithValue(factoryv1beta1.AnnotationSharedList, "https://lists.example/"+ns+".yaml")))
		Expect(gitFake.Tag(ns, "template-shell-cli", firstTemplateTag)).To(BeEmpty(), "it keeps its author's repository")
	})

	It("has one drafted from the plan alone when the listed one isn't proven here, and says how to share that (#816)", func() {
		planRound(ns, 1, 1, needsShell())
		startsFrom("prove-1", "plan/1-shared")
		passRun(ns, "prove-1", 1, nil)
		startsFrom("draft-2", "plan/1")
		Expect(sandboxEnv(Default, ns, "cel-lens-plan-1-draft-2-r1-plan")).NotTo(ContainElement(
			HaveKeyWithValue("value", ContainSubstring("gave up"))), "the agent isn't told to mend a template it wasn't given")
		drafting := getProblem(Default, ns).Status.Draft
		Expect(drafting.Listed.Refused).To(ContainSubstring("gave up"))
		Expect(drafting.Digest).To(BeEmpty())

		plan, draft := shellDraft()
		passRun(ns, "draft-2", 1, plan)
		passRun(ns, "prove-2", 1, proven(plan, draft, nil))
		waiting := draftIs(factoryv1beta1.DraftWaiting)
		Expect(getProblem(Default, ns).Status.NeedsYou).NotTo(ContainElement(HaveField("Question", ContainSubstring("shell@v1.2.0"))))
		answerTemplate(ns, waiting.Digest, factoryv1beta1.TemplateYes)
		Expect(draftIs(factoryv1beta1.DraftAccepted).Ref).To(Equal(firstTemplateTag))
		page := string(gitFake.MainFiles(ns, "template-shell-cli")[shareFile].Data)
		Expect(page).To(And(ContainSubstring("name: shell-cli"), ContainSubstring("thopus sends it nowhere"),
			ContainSubstring("https://lists.example/"+ns+".yaml")))
	})

	It("doesn't bring back one a person said no to (#816)", func() {
		planRound(ns, 1, 1, needsShell())
		plan, draft := shellDraft()
		passRun(ns, "prove-1", 1, proven(plan, draft, nil))
		answerTemplate(ns, draftIs(factoryv1beta1.DraftWaiting).Digest, factoryv1beta1.TemplateNo)
		draftIs(factoryv1beta1.DraftDeclined)
		problem := getProblem(Default, ns)
		Expect(writeAs(problemWriter(agentPerson), problem, func() {
			problem.Spec.TemplateAnswer = nil
			problem.Spec.Prompts = append(problem.Spec.Prompts, "Draft another one.")
		})).To(Succeed())
		planRound(ns, 2, 1, needsShell())
		Eventually(func(g Gomega) {
			g.Expect(planTasks(g, ns)).To(ContainElement("cel-lens-plan-2-draft-1"))
			g.Expect(getProblem(g, ns).Status.Draft.Listed).To(HaveValue(HaveField("Refused", ContainSubstring("said no"))))
		}, orderWait).Should(Succeed())
		Expect(planTasks(Default, ns)).NotTo(ContainElement(fmt.Sprintf("cel-lens-plan-2-%s", model.ProveStep(1))))
	})
})
