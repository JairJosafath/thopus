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
	"slices"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// contextChange is a change a person sends, of the context as they read it at
// a commit of main.
func contextChange(id, read, text string) factoryv1beta1.ProblemContextChange {
	return factoryv1beta1.ProblemContextChange{ID: id, Read: read, Text: text, By: "a person"}
}

var someCommit = strings.Repeat("ab", 20)

// A person's changes to the open context (docs/design.md, "Changing it"; #808).
var _ = Describe("Problem context changes", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("take 20, and drop some to take more", func() {
		problem := newProblem(ns, "cel-lens")
		for i := range 20 {
			problem.Spec.ContextChanges = append(problem.Spec.ContextChanges,
				contextChange(fmt.Sprintf("ch-%d", i), someCommit, strings.Repeat("x", 4096)))
		}
		mustCreate(problem)
		next := contextChange("ch-20", someCommit, "- {remove: a, why: b}")
		Expect(patch(problem, func() { problem.Spec.ContextChanges = append(problem.Spec.ContextChanges, next) })).
			To(MatchError(ContainSubstring("spec.contextChanges")))
		Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
		Expect(patch(problem, func() { problem.Spec.ContextChanges = append(problem.Spec.ContextChanges[5:], next) })).
			To(Succeed())
	})

	It("refuse one that changes after it was sent, or that is no change", func() {
		problem := newProblem(ns, "cel-lens")
		problem.Spec.ContextChanges = []factoryv1beta1.ProblemContextChange{contextChange("ch-1", someCommit, "- {remove: a, why: b}")}
		mustCreate(problem)
		Expect(patch(problem, func() { problem.Spec.ContextChanges[0].Text = "- {remove: c, why: b}" })).
			To(MatchError(ContainSubstring("a context change can't change")))
		for field, wrong := range map[string]factoryv1beta1.ProblemContextChange{
			"id":   contextChange("Not A Label", someCommit, "x"),
			"read": contextChange("ch-2", "main", "x"),
			"text": contextChange("ch-2", someCommit, strings.Repeat("x", 4097)),
		} {
			other := newProblem(ns, "other")
			other.Spec.ContextChanges = []factoryv1beta1.ProblemContextChange{wrong}
			Expect(k8sClient.Create(ctx, other)).To(MatchError(ContainSubstring("spec.contextChanges[0]." + field)))
		}
	})

	It("need an idea: a Problem written by hand has no context", func() {
		problem := newProblem(ns, "by-hand")
		problem.Spec.Idea = ""
		problem.Spec.ContextChanges = []factoryv1beta1.ProblemContextChange{contextChange("ch-1", someCommit, "x")}
		Expect(k8sClient.Create(ctx, problem)).To(MatchError(ContainSubstring("contextChanges need an idea")))
	})

	// planned is a Problem whose first round is over, with a context, and the
	// commit a person reads it at.
	planned := func() string {
		GinkgoHelper()
		createFactory(ns)
		problemAgents(ns, 3)
		// A Standard, so agents may work on the linter.
		mustCreate(newStandard(ns, "python-strict", "python-fastapi"), newProblem(ns, "cel-lens"))
		plan := linterPlan(1)
		plan[model.PlanModelFile] = scaffold.File{Data: []byte(strings.Replace(linterDocs,
			"frameworkRef: {name: python-fastapi}", "frameworkRef: {name: python-fastapi}\n  standardRef: {name: python-strict}", 1))}
		plan["plan/context/lint-findings.md"] = scaffold.File{Data: []byte(lintFindings)}
		plan["plan/context/rules.md"] = scaffold.File{Data: []byte(rulesContext)}
		planRoundOf(ns, 1, "", plan)
		read := getProblem(Default, ns).Status.ContextCommit
		at, err := gitFake.ReadMainAt(ctx, ports.Repository{Owner: ns, Name: problemRepo}, read, []string{"context/"})
		Expect(err).NotTo(HaveOccurred())
		Expect(at).To(HaveKey("context/rules.md"))
		return read
	}
	send := func(changes ...factoryv1beta1.ProblemContextChange) {
		GinkgoHelper()
		Eventually(func() error {
			problem := getProblem(Default, ns)
			return patch(problem, func() { problem.Spec.ContextChanges = append(problem.Spec.ContextChanges, changes...) })
		}).Should(Succeed())
	}
	answer := func(id string) factoryv1beta1.ProblemContextChangeStatus {
		GinkgoHelper()
		var got factoryv1beta1.ProblemContextChangeStatus
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.ContextChanges).To(ContainElement(HaveField("ID", id), &got))
		}).Should(Succeed())
		return got
	}
	commits := func() []ports.Commit {
		GinkgoHelper()
		out, err := gitFake.History(ctx, ports.Repository{Owner: ns, Name: problemRepo}, 100)
		Expect(err).NotTo(HaveOccurred())
		return out
	}
	made := func(id string) int {
		n := 0
		for _, c := range commits() {
			if strings.Contains(c.Message, "\nContext-change: "+id+" ") {
				n++
			}
		}
		return n
	}

	It("are made by the operator, with who and why in the history, and make nothing else (#808)", func() {
		read := planned()
		things := func() map[string][]string {
			GinkgoHelper()
			names := map[string][]string{}
			for kind, list := range map[string]client.ObjectList{"Unit": &factoryv1beta1.UnitList{},
				"Crew": &factoryv1beta1.CrewList{}, "Task": &factoryv1beta1.TaskList{},
				"TestEnvironment": &factoryv1beta1.TestEnvironmentList{}, "Session": &factoryv1beta1.SessionList{}} {
				Expect(k8sClient.List(ctx, list, client.InNamespace(ns))).To(Succeed())
				Expect(apimeta.EachListItem(list, func(o runtime.Object) error {
					names[kind] = append(names[kind], o.(client.Object).GetName())
					return nil
				})).To(Succeed())
			}
			return names
		}
		// The round's own issue starts one Task; it is there before the change is.
		Eventually(func() []string { return things()["Task"] }).Should(HaveLen(2))
		before, issues := things(), gitFake.IssueCount(ns, "linter")

		send(contextChange("ch-1", read, "- {rename: rules, to: checks, why: the word we use}"))
		got := answer("ch-1")
		Expect(got.State).To(Equal(factoryv1beta1.ContextChangeApplied), got.Message)
		Expect(got.Message).To(ContainSubstring("context/checks.md, new"))
		main := gitFake.MainFiles(ns, problemRepo)
		Expect(main).To(And(HaveKey("context/checks.md"), Not(HaveKey("context/rules.md"))))
		Expect(string(main["slices/linter.md"].Data)).To(ContainSubstring("## context/checks.md"))
		status := getProblem(Default, ns).Status
		Expect(status.Context).To(ContainElement(HaveField("Name", "checks")))
		Expect(status.ContextCommit).To(And(Equal(got.Commit), Not(Equal(read))))
		Expect(commits()).To(ContainElement(And(HaveField("Hash", got.Commit), HaveField("Message",
			And(ContainSubstring("- rename rules to checks: the word we use\n"), ContainSubstring("\nSent by: a person\n"))))))

		By("saying what the context lacks after a change (#807)")
		send(contextChange("ch-2", got.Commit, "- {set: checks, key: core, value: goal, why: it is what we want}"))
		Expect(answer("ch-2").State).To(Equal(factoryv1beta1.ContextChangeApplied), answer("ch-2").Message)
		Expect(gitFake.MainFiles(ns, problemRepo)).To(HaveKey(model.ContextGapsFile))
		Expect(getProblem(Default, ns).Status.ContextGaps).To(BeNumerically(">", 0))

		Consistently(things, "2s").Should(Equal(before))
		Expect(gitFake.IssueCount(ns, "linter")).To(Equal(issues))
		Expect(getProblem(Default, ns).Status.Round).To(Equal(int32(1)))
		Expect(made("ch-1")).To(Equal(1))
	})

	It("are refused on their own when outdated, in use or read at no commit of main (#808)", func() {
		read := planned()
		send(contextChange("first", read, "- {set: rules, key: text, value: A rule is a sentence., why: w}"),
			contextChange("late", read, "- {set: rules, key: text, value: Another., why: w}"),
			contextChange("in-use", read, "- {remove: rules, why: w}"),
			contextChange("lost", someCommit, "- {remove: lint-findings, why: w}"),
			contextChange("last", read, "- {set: lint-findings, key: text, value: Short., why: w}"))
		Expect(answer("last").State).To(Equal(factoryv1beta1.ContextChangeApplied), answer("last").Message)
		Expect(answer("first").State).To(Equal(factoryv1beta1.ContextChangeApplied))
		for id, why := range map[string]string{
			"late":   "context/rules.md has changed since it was read:",
			"in-use": "rules is still named by lint-findings",
			"lost":   "is no commit of the Problem's main",
		} {
			got := answer(id)
			Expect(got.State).To(Equal(factoryv1beta1.ContextChangeRefused), id)
			Expect(got.Message).To(ContainSubstring(why))
			Expect(got.Commit).To(BeEmpty())
			Expect(made(id)).To(BeZero())
		}
		Expect(string(gitFake.MainFiles(ns, problemRepo)["context/rules.md"].Data)).To(ContainSubstring("A rule is a sentence."))
	})

	It("wait while a round is planned, and are made once, also when the answer was lost (#808)", func() {
		read := planned()
		Eventually(func() error {
			problem := getProblem(Default, ns)
			return patch(problem, func() { problem.Spec.Prompts = append(problem.Spec.Prompts, "go on") })
		}).Should(Succeed())
		Eventually(func(g Gomega) { getTask(g, ns, "cel-lens-plan-2") }).Should(Succeed())
		send(contextChange("ch-1", read, "- {set: rules, key: text, value: Waited., why: w}"))
		Consistently(func(g Gomega) { g.Expect(getProblem(g, ns).Status.ContextChanges).To(BeEmpty()) }, "1s").Should(Succeed())
		next := linterPlan(2)
		next[model.PlanModelFile] = gitFake.MainFiles(ns, problemRepo)[model.PlanModelFile]
		planRound(ns, 2, 1, next)
		got := answer("ch-1")
		Expect(got.State).To(Equal(factoryv1beta1.ContextChangeApplied), got.Message)

		By("finding its commit when the operator stopped before it wrote the answer")
		Eventually(func() error {
			problem := getProblem(Default, ns)
			orig := problem.DeepCopy()
			problem.Status.ContextChanges = nil
			return k8sClient.Status().Patch(ctx, problem, client.MergeFrom(orig))
		}).Should(Succeed())
		send(contextChange("ch-2", got.Commit, "- {set: rules, key: text, value: Again., why: w}"))
		Expect(answer("ch-2").State).To(Equal(factoryv1beta1.ContextChangeApplied), answer("ch-2").Message)
		again := answer("ch-1")
		Expect(again.State).To(Equal(factoryv1beta1.ContextChangeApplied), again.Message)
		Expect(again.Commit).To(Equal(got.Commit))
		By("saying what the lost answer said (#875)")
		Expect(got.Message).To(ContainSubstring("context/rules.md"))
		Expect(again.Message).To(Equal(got.Message))
		Expect(made("ch-1")).To(Equal(1))
	})

	It("can't be written by an agent: only the operator pushes to main (#808)", func() {
		planned()
		repo := ports.Repository{Owner: ns, Name: problemRepo}
		files := scaffold.Tree{"context/rules.md": {Data: []byte("mine")}}
		// Every token in the namespace but the operator's own: the planner's,
		// and that of the linter's agents once the Unit has them.
		var given []corev1.Secret
		Eventually(func(g Gomega) {
			var secrets corev1.SecretList
			g.Expect(k8sClient.List(ctx, &secrets, client.InNamespace(ns))).To(Succeed())
			given = slices.DeleteFunc(secrets.Items, func(s corev1.Secret) bool {
				return s.Name == "forge-credentials" || len(s.Data["token"]) == 0
			})
			g.Expect(len(given)).To(BeNumerically(">=", 2))
		}).Should(Succeed())
		By("the planner's credential working where it may push")
		Expect(given).To(ContainElement(HaveField("Name", problemGitSecret("cel-lens"))))
		for _, s := range given {
			if s.Name == problemGitSecret("cel-lens") {
				_, err := gitFake.PushAs(ctx, ports.Credentials{Username: string(s.Data["username"]), Token: string(s.Data["token"])},
					repo, gitFake.MainHead(ns, problemRepo).Hash, "plan/9", files)
				Expect(err).NotTo(HaveOccurred())
			}
			_, err := gitFake.PushAs(ctx, ports.Credentials{Username: string(s.Data["username"]), Token: string(s.Data["token"])},
				repo, gitFake.MainHead(ns, problemRepo).Hash, ports.DefaultBranch, files)
			Expect(err).To(HaveOccurred(), s.Name)
		}
		Expect(string(gitFake.MainFiles(ns, problemRepo)["context/rules.md"].Data)).To(Equal(rulesContext))
	})
})
