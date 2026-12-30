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

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// lineRule is a rule on lintAction.
const lineRule = `---
kind: Rule
core: rule
name: names-the-line
about: [lint]
ok: "rule.cel:3: no such field"
no: "rule.cel is wrong"
---
A finding names its line.
`

var _ = Describe("Issues cut from a Problem's context", func() {
	It("hold their rules and their version, and are marked, open or done, when the context changes (#813)", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		problemAgents(ns, 3)
		mustCreate(newProblem(ns, "cel-lens"))
		plan := linterPlan(3)
		about := func(n, name string) {
			p := "plan/issues/0" + n + "-linter.md"
			plan[p] = scaffold.File{Data: []byte(strings.Replace(string(plan[p].Data), "title:",
				"about: ["+name+"]\ncheck: make check passes\ntitle:", 1))}
		}
		about("1", "lint")
		about("2", "names-the-line")
		plan["plan/context/lint.md"] = scaffold.File{Data: []byte(lintAction)}
		plan["plan/context/finding.md"] = scaffold.File{Data: []byte(findingThing)}
		plan["plan/context/names-the-line.md"] = scaffold.File{Data: []byte(lineRule)}
		planRound(ns, 1, 1, plan)
		// The round's one pass, whose planner leaves the gaps as they are (#809).
		passRun(ns, model.StepClose, 1, plan)
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}, orderWait).Should(Succeed())

		status := getProblem(Default, ns).Status
		repo := ports.Repository{Owner: ns, Name: "linter"}
		read := func(n int32) (factoryv1beta1.ProblemIssue, ports.Issue) {
			GinkgoHelper()
			var found factoryv1beta1.ProblemIssue
			Expect(getProblem(Default, ns).Status.Issues).To(ContainElement(HaveField("N", n), &found))
			issue, err := gitFake.GetIssue(ctx, repo, int(found.Number))
			Expect(err).NotTo(HaveOccurred())
			return found, issue
		}
		contextOf := func(commit string) scaffold.Tree {
			GinkgoHelper()
			tree, err := gitFake.ReadMainAt(ctx, ports.Repository{Owner: ns, Name: problemRepo}, commit,
				[]string{model.ContextDir + "/"})
			Expect(err).NotTo(HaveOccurred())
			Expect(tree).NotTo(BeEmpty())
			return tree
		}
		first, issue := read(1)
		// The issue names the commit it was cut from. That is main's as the status
		// has it, unless the operator had to record the issue in a later reconcile
		// (#956): the context is the same at both, and the issue was held against
		// the later one.
		Expect(first.Cut).To(Equal(&factoryv1beta1.ProblemIssueCut{Unit: "linter", About: []string{"lint"},
			Context: model.CutCommit(issue.Body), Compared: status.ContextCommit}))
		Expect(contextOf(first.Cut.Context)).To(Equal(contextOf(status.ContextCommit)))
		Expect(issue.Body).To(And(ContainSubstring("- [ ] Proof: make check passes"),
			ContainSubstring("  - Wrong: rule.cel is wrong"), ContainSubstring("at commit "+first.Cut.Context)))
		plain, untouched := read(3)
		Expect(plain.Cut).To(BeNil())

		By("a person's change to the rule, with the second issue done")
		done, _ := read(2)
		cutFrom := map[int32]string{1: first.Cut.Context, 2: done.Cut.Context}
		Expect(gitFake.CloseIssueByHand(ns, "linter", int(done.Number))).To(Succeed())
		Eventually(func() error {
			problem := getProblem(Default, ns)
			return patch(problem, func() {
				problem.Spec.ContextChanges = append(problem.Spec.ContextChanges, contextChange("ch-1", status.ContextCommit,
					"- {set: names-the-line, key: text, value: A finding names its line and column., why: w}"))
			})
		}).Should(Succeed())
		for _, n := range []int32{1, 2} {
			Eventually(func(g Gomega) {
				now := getProblem(g, ns).Status
				var found factoryv1beta1.ProblemIssue
				g.Expect(now.Issues).To(ContainElement(HaveField("N", n), &found))
				g.Expect(found.Cut.Changed).To(ConsistOf(ContainSubstring("line and column")))
				g.Expect(found.Cut.Context).To(Equal(cutFrom[n]), "the version it was cut from stays")
				g.Expect(found.Cut.Compared).To(And(Equal(now.ContextCommit), Not(Equal(status.ContextCommit))))
			}).Should(Succeed())
			_, issue := read(n)
			Expect(issue.Labels).To(ContainElement(model.LabelOntologyChanged))
			Expect(issue.Body).To(And(ContainSubstring("## Changed since this was cut"),
				ContainSubstring(`now "A finding names its line and column."`)))
		}
		_, now := read(3)
		Expect(now.Body).To(Equal(untouched.Body))
		Expect(now.Labels).NotTo(ContainElement(model.LabelOntologyChanged))
		Expect(getProblem(Default, ns).Status.Round).To(Equal(int32(1)), "a mark starts no round")

		By("the next round's planner, who is shown both")
		Eventually(func() error {
			problem := getProblem(Default, ns)
			return patch(problem, func() { problem.Spec.Prompts = append(problem.Spec.Prompts, "Lint VAPs too.") })
		}).Should(Succeed())
		Eventually(func() string { return string(gitFake.MainFiles(ns, problemRepo)["model/units.yaml"].Data) }).Should(And(
			ContainSubstring("changedIssues"), ContainSubstring("state: open"), ContainSubstring("state: closed")))
	})
})
