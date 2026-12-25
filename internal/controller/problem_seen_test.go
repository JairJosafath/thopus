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
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ontology"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

const (
	lintChanges  = "lint/changes/finding"
	linterSeenAt = "seen/linter.yaml"
)

// ciRun is a run of the linter's check that a push of main started.
func ciRun(id int64, conclusion string, started time.Time) ports.WorkflowRun {
	return ports.WorkflowRun{ID: id, Workflow: "check.yaml", Event: "push", Ref: "refs/heads/main", Status: "completed",
		Conclusion: conclusion, Started: started, URL: fmt.Sprintf("http://forge/runs/%d", id)}
}

// linterChecks is what the Git host says of a commit of the linter: its
// statuses, which an agent's token can write too, and its CI runs.
func linterChecks(ns, commit, state string, runs ...ports.WorkflowRun) {
	gitFake.SetCheckContexts(ns, "linter", commit, state, map[string]string{"check / check (push)": state})
	gitFake.SetCommitRuns(ns, "linter", commit, runs...)
}

// landed is a new commit on the linter's main.
func landed(ns, name string) string {
	gitFake.CommitToMain(ns, "linter", scaffold.Tree{name: {Data: []byte(name)}})
	return gitFake.MainHead(ns, "linter").Hash
}

// linterMerged records the linter's issue n as merged at a commit, from the
// head of its pull request.
func linterMerged(ns string, n int32, commit, head string) {
	GinkgoHelper()
	name := fmt.Sprintf("linter-done-%d", n)
	task := newTask(ns, name, "")
	task.Spec.UnitRef.Name, task.Spec.AgentRef.Name, task.Spec.Issue = "linter", "nobody", n
	mustCreate(task)
	Eventually(func(g Gomega) {
		cond := condition(getTask(g, ns, name).Status.Conditions, ConditionProgressing)
		g.Expect(cond).NotTo(BeNil())
		g.Expect(cond.Reason).To(Equal("AgentNotFound"))
	}).Should(Succeed())
	Eventually(func(g Gomega) {
		task := getTask(g, ns, name)
		done := metav1.Now()
		task.Status.Phase, task.Status.MergeCommit, task.Status.Commit = factoryv1beta1.TaskMerged, commit, head
		task.Status.CompletedAt, task.Status.PullRequest = &done, 900+n
		g.Expect(k8sClient.Status().Update(ctx, task)).To(Succeed())
	}).Should(Succeed())
}

// seenProblem plans the linter with typed files, or free notes, and gives the
// number of its first issue, the one about lint.
func seenProblem(ns string, typed bool) int32 {
	GinkgoHelper()
	createFactory(ns)
	problemAgents(ns, 3)
	mustCreate(newProblem(ns, "cel-lens"))
	plan := linterPlan(2)
	if typed {
		p := "plan/issues/01-linter.md"
		plan[p] = scaffold.File{Data: []byte(strings.Replace(string(plan[p].Data), "title:",
			"about: [lint]\ncheck: make check passes\ntitle:", 1))}
		plan["plan/context/lint.md"] = scaffold.File{Data: []byte(lintAction)}
		plan["plan/context/finding.md"] = scaffold.File{Data: []byte(findingThing)}
	} else {
		plan["plan/context/idea.md"] = scaffold.File{Data: []byte("---\nkind: Concept\nname: idea\n---\nAn idea.\n")}
	}
	// Whoever writes seen/ on a plan's branch writes it for nobody.
	plan[linterSeenAt] = scaffold.File{Data: []byte("- {about: " + lintChanges + ", seen: confirmed, where: ci/linter, at: \"2026-01-01\"}\n")}
	planRound(ns, 1, 1, plan)
	if typed {
		passRun(ns, model.StepClose, 1, plan)
	}
	Eventually(func(g Gomega) {
		g.Expect(getProblem(g, ns).Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
	}, orderWait).Should(Succeed())
	var first int32
	for _, issue := range getProblem(Default, ns).Status.Issues {
		if issue.N == 1 {
			first = issue.Number
		}
	}
	return first
}

func seenOf(status factoryv1beta1.ProblemStatus, about, seen string) *factoryv1beta1.ProblemContextSighting {
	for i, s := range status.ContextSeen {
		if s.About == about && s.Seen == seen {
			return &status.ContextSeen[i]
		}
	}
	return nil
}

var _ = Describe("What was seen working", func() {
	It("comes from a run on main, goes with a change, and asks once when it fails twice (#819)", func() {
		ns := newProjectNamespace()
		first := seenProblem(ns, true)
		Expect(getProblem(Default, ns).Status.ContextSeen).To(BeEmpty(), "a plan can't say something was seen")
		Expect(gitFake.MainFiles(ns, problemRepo)).NotTo(HaveKey(linterSeenAt))

		By("a green status that no run backs, as an agent's token could write")
		merged := landed(ns, "lint.py")
		linterChecks(ns, merged, "success")
		linterMerged(ns, first, merged, "")
		Consistently(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.ContextSeen).To(BeEmpty())
		}, "2500ms").Should(Succeed())

		By("a run that passed")
		started := time.Now().Add(-time.Minute)
		linterChecks(ns, merged, "success", ciRun(1, "success", started))
		Eventually(func(g Gomega) {
			s := seenOf(getProblem(g, ns).Status, lintChanges, ontology.Confirmed)
			g.Expect(s).NotTo(BeNil())
			g.Expect(s.Where).To(Equal("ci/linter"))
			g.Expect(s.Commit).To(Equal(merged))
			g.Expect(s.At).To(Equal(started.UTC().Format(time.RFC3339)))
			g.Expect(s.Run).To(Equal("http://forge/runs/1"))
		}).Should(Succeed())
		before := getProblem(Default, ns).Status
		Expect(string(gitFake.MainFiles(ns, problemRepo)[linterSeenAt].Data)).To(And(
			ContainSubstring("about: "+lintChanges), ContainSubstring("commit: "+merged)))

		By("one flaky run")
		flaky := landed(ns, "more.py")
		linterChecks(ns, flaky, "failure", ciRun(2, "failure", time.Now()))
		Eventually(func() int { return gitFake.Reruns(ns, "linter", 2) }).Should(Equal(1))
		linterChecks(ns, flaky, "success", ciRun(2, "success", time.Now().Add(time.Second)))
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(status.ContextChecks).To(ContainElement(And(HaveField("Unit", "linter"),
				HaveField("State", seenPassing), HaveField("Commit", flaky))))
			g.Expect(seenOf(status, lintChanges, ontology.Missing)).To(BeNil())
			g.Expect(status.NeedsYou).To(BeEmpty())
		}).Should(Succeed())

		By("a check that fails again")
		broken := landed(ns, "broken.py")
		linterChecks(ns, broken, "failure", ciRun(3, "failure", time.Now()))
		Eventually(func() int { return gitFake.Reruns(ns, "linter", 3) }).Should(Equal(1))
		Expect(getProblem(Default, ns).Status.NeedsYou).To(BeEmpty())
		linterChecks(ns, broken, "failure", ciRun(3, "failure", time.Now().Add(time.Second)))
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(seenOf(status, lintChanges, ontology.Missing)).NotTo(BeNil())
			g.Expect(seenOf(status, lintChanges, ontology.Confirmed)).NotTo(BeNil(), "when it worked stays")
			g.Expect(status.NeedsYou).To(ConsistOf(And(HaveField("Kind", "Unit"), HaveField("Name", "linter"),
				HaveField("Question", ContainSubstring(lintChanges)))))
			g.Expect(status.Context).To(Equal(before.Context), "what the plan says stays")
		}).Should(Succeed())
		Expect(gitFake.Reruns(ns, "linter", 3)).To(Equal(1))

		By("main that passes again")
		fixed := landed(ns, "fixed.py")
		linterChecks(ns, fixed, "success", ciRun(4, "success", time.Now()))
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(seenOf(status, lintChanges, ontology.Missing)).To(BeNil())
			g.Expect(seenOf(status, lintChanges, ontology.Confirmed).Commit).To(Equal(fixed))
			g.Expect(status.NeedsYou).To(BeEmpty())
		}).Should(Succeed())

		By("a person who changes the link")
		Eventually(func() error {
			problem := getProblem(Default, ns)
			return patch(problem, func() {
				problem.Spec.ContextChanges = append(problem.Spec.ContextChanges, contextChange("ch-1", problem.Status.ContextCommit,
					"- {set: "+lintChanges+", key: effect, value: dropped, why: w}"))
			})
		}).Should(Succeed())
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(status.ContextChanges).To(ConsistOf(HaveField("State", factoryv1beta1.ContextChangeApplied)))
			g.Expect(seenOf(status, lintChanges, ontology.Confirmed)).To(BeNil())
			g.Expect(seenOf(status, "lint/performed by/linter", ontology.Confirmed)).NotTo(BeNil(), "another link keeps it")
		}).Should(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(seenOf(getProblem(g, ns).Status, lintChanges, ontology.Confirmed)).To(BeNil(), "the old issue isn't about what it says now")
		}, "2500ms").Should(Succeed())
		Expect(getProblem(Default, ns).Status.Round).To(Equal(int32(1)), "nothing seen starts a round")
	})

	It("counts a pull request's run for a merge that skipped main's, and lists what nobody planned (#819)", func() {
		ns := newProjectNamespace()
		first := seenProblem(ns, true)
		merged := landed(ns, "lint.py")
		linterChecks(ns, merged, "success")
		gitFake.SetCommitTree(ns, "linter", merged, "tree-1")
		gitFake.SetCommitTree(ns, "linter", "head-1", "tree-0")
		run := ciRun(1, "success", time.Now().Add(-time.Minute))
		run.Event, run.Ref = "pull_request", "refs/pull/1/head"
		linterChecks(ns, "head-1", "success", run)
		linterMerged(ns, first, merged, "head-1")
		Consistently(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.ContextSeen).To(BeEmpty(), "other files than what was checked")
		}, "2500ms").Should(Succeed())
		gitFake.SetCommitTree(ns, "linter", "head-1", "tree-1")
		Eventually(func(g Gomega) {
			s := seenOf(getProblem(g, ns).Status, lintChanges, ontology.Confirmed)
			g.Expect(s).NotTo(BeNil())
			g.Expect(s.Commit).To(Equal(merged))
		}).Should(Succeed())

		By("an issue no round filed")
		extra := gitFake.AddIssue(ns, "linter", "Gift cards", "Add them.", []string{"kind/feature"})
		again := landed(ns, "gift.py")
		linterMerged(ns, int32(extra), again, "")
		linterChecks(ns, again, "success", ciRun(2, "success", time.Now()))
		Eventually(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(status.ContextSeen).To(ContainElement(And(HaveField("ID", fmt.Sprintf("linter-%d", extra)),
				HaveField("Seen", "unplanned"), HaveField("Say", ContainSubstring("Gift cards")))))
			g.Expect(status.NeedsYou).To(BeEmpty())
		}).Should(Succeed())
		Expect(string(gitFake.MainFiles(ns, problemRepo)[model.ContextGapsFile].Data)).To(ContainSubstring("## Seen, and in no plan"))
	})

	// The Git host has a merge, and its run, before the operator has it: a
	// person merged it, or the operator was away.
	It("counts an issue whose merge shows after the look at its commit (#819)", func() {
		ns := newProjectNamespace()
		first := seenProblem(ns, true)
		looked := func(commit string) {
			GinkgoHelper()
			Eventually(func(g Gomega) {
				g.Expect(getProblem(g, ns).Status.ContextChecks).To(ContainElement(And(HaveField("Unit", "linter"),
					HaveField("State", seenPassing), HaveField("Commit", commit))))
			}).Should(Succeed())
		}
		start := landed(ns, "start.py")
		linterChecks(ns, start, "success", ciRun(1, "success", time.Now()))
		earlier := gitFake.AddIssue(ns, "linter", "Tidy up", "Do.", []string{model.LabelBug})
		linterMerged(ns, int32(earlier), start, "")
		looked(start)

		By("one that a round filed")
		merged := landed(ns, "lint.py")
		linterChecks(ns, merged, "success", ciRun(2, "success", time.Now()))
		looked(merged)
		linterMerged(ns, first, merged, "")
		Eventually(func(g Gomega) {
			g.Expect(seenOf(getProblem(g, ns).Status, lintChanges, ontology.Confirmed)).NotTo(BeNil())
		}).Should(Succeed())

		By("one that nobody planned")
		extra := gitFake.AddIssue(ns, "linter", "Gift cards", "Add them.", []string{"kind/feature"})
		again := landed(ns, "gift.py")
		linterChecks(ns, again, "success", ciRun(3, "success", time.Now()))
		looked(again)
		linterMerged(ns, int32(extra), again, "")
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.ContextSeen).To(ContainElement(And(HaveField("ID", fmt.Sprintf("linter-%d", extra)),
				HaveField("Seen", "unplanned"))))
		}).Should(Succeed())

		By("looking no more once each is counted")
		reads := gitFake.HistoryCount(ns, "linter")
		Consistently(func() int { return gitFake.HistoryCount(ns, "linter") }, "2500ms").Should(BeNumerically("<=", reads+1))
	})

	It("counts a Unit's very first issue when its merge shows late (#819)", func() {
		ns := newProjectNamespace()
		first := seenProblem(ns, true)
		merged := landed(ns, "lint.py")
		linterChecks(ns, merged, "success", ciRun(1, "success", time.Now()))
		// Without a merged issue there is nothing to look for, so main isn't held
		// as read.
		Consistently(func(g Gomega) {
			for _, c := range getProblem(g, ns).Status.ContextChecks {
				g.Expect(c).To(Equal(factoryv1beta1.ProblemContextCheck{Unit: "linter"}))
			}
		}, "2500ms").Should(Succeed())
		linterMerged(ns, first, merged, "")
		Eventually(func(g Gomega) {
			g.Expect(seenOf(getProblem(g, ns).Status, lintChanges, ontology.Confirmed)).NotTo(BeNil())
		}).Should(Succeed())
	})

	It("costs a Problem with free notes nothing (#819)", func() {
		ns := newProjectNamespace()
		first := seenProblem(ns, false)
		merged := landed(ns, "lint.py")
		linterChecks(ns, merged, "success", ciRun(1, "success", time.Now()))
		linterMerged(ns, first, merged, "")
		reads := gitFake.HistoryCount(ns, "linter")
		Consistently(func(g Gomega) {
			status := getProblem(g, ns).Status
			g.Expect(status.ContextSeen).To(BeEmpty())
			g.Expect(status.ContextChecks).To(BeEmpty())
			g.Expect(gitFake.HistoryCount(ns, "linter")).To(Equal(reads))
		}, "2500ms").Should(Succeed())
		Expect(gitFake.MainFiles(ns, problemRepo)).NotTo(HaveKey(HavePrefix("seen/")))
	})
})
