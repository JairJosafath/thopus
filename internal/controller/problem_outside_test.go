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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// A round offered to an agent outside the cluster (#962;
// docs/plans/done/plan-with-your-own-ai.md, step 6), with the spec posting what the
// agent posts.
var _ = Describe("A round planned outside (#962)", func() {
	const first = "cel-lens-plan-1"
	var ns, person string
	BeforeEach(func() {
		ns = newProjectNamespace()
		createFactory(ns)
		person = "ada-" + ns + "@example.com"
		grant(person, roleTaskWord)
		problemAgents(ns, 3)
		gitFake.AddAccount(outsideAccount)
		agent := externalAgentNamed(ns, outsideAgent, factoryv1beta1.ExternalPlanner)
		agent.Spec.External.Account = outsideAccount
		mustCreate(agent)
	})

	started := func(change func(*factoryv1beta1.Problem)) {
		GinkgoHelper()
		problem := newProblem(ns, "cel-lens")
		problem.Spec.Agents.Planner.Name = outsideAgent
		if change != nil {
			change(problem)
		}
		mustCreate(problem)
	}
	markers := func(g Gomega, issue int, kind string) []string {
		comments, err := gitFake.ListIssueComments(ctx, ports.Repository{Owner: ns, Name: problemRepo}, issue)
		g.Expect(err).NotTo(HaveOccurred())
		var out []string
		for _, c := range comments {
			if c.Author == "c4admin" && strings.HasPrefix(c.Body, "<!-- thopus:"+kind+" ") {
				out = append(out, c.Body)
			}
		}
		return out
	}
	// offered waits until n offers were posted on the round's issue, and returns it.
	offered := func(n int) int {
		GinkgoHelper()
		issue := 0
		Eventually(func(g Gomega) {
			task := getTask(g, ns, first)
			g.Expect(task.DeletionTimestamp).To(BeNil())
			g.Expect(task.Spec.AgentRef.Name).To(Equal(outsideAgent))
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskImplementing))
			g.Expect(progressOfTask(g, ns, first).Reason).To(Equal(model.ReasonWaitingForAgent))
			issue = int(task.Spec.Issue)
			g.Expect(getProblem(g, ns).Status.PlanIssue).To(HaveValue(HaveField("Number", task.Spec.Issue)))
			g.Expect(markers(g, issue, model.MarkerOffer)).To(HaveLen(n))
		}, orderWait).Should(Succeed())
		return issue
	}
	says := func(issue int, body string) { gitFake.CommentAs(ns, problemRepo, issue, outsideAccount, body) }
	claims := func(issue int, session string) {
		GinkgoHelper()
		says(issue, mustMarker(model.SessionMarker(model.MarkerClaim, session)))
		Eventually(func(g Gomega) {
			g.Expect(progressOfTask(g, ns, first).Reason).To(Equal(model.ReasonRunningOutside))
		}, orderWait).Should(Succeed())
	}
	handsIn := func(issue int, session string) string {
		GinkgoHelper()
		sha := gitFake.PushPlan(ns, problemRepo, 1, linterPlan(1))
		says(issue, mustMarker(model.DoneMarker(session, sha, "", "A linter.")))
		Eventually(func(g Gomega) {
			task := getTask(g, ns, first)
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskAwaitingApproval))
			g.Expect(task.Status.Commit).To(Equal(sha))
			g.Expect(getProblem(g, ns).Status.Proposal).To(HaveValue(HaveField("Commit", sha)))
		}, orderWait).Should(Succeed())
		return sha
	}
	word := func(annotation, value string) {
		GinkgoHelper()
		Eventually(func() error { return wordAs(asUser(person), getTask(Default, ns, first), annotation, value, person) }).
			Should(Succeed())
	}
	noSandbox := func() {
		GinkgoHelper()
		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(SandboxGVK.GroupVersion().WithKind("SandboxList"))
		Expect(k8sClient.List(ctx, list, client.InNamespace(ns))).To(Succeed())
		Expect(list.Items).To(BeEmpty(), "a round planned outside makes no Sandbox")
	}
	accessGone := func() {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			g.Expect(gitFake.Granted(ns, problemRepo, outsideAccount)).To(BeFalse())
			g.Expect(getProblem(g, ns).Status.OutsideAccounts).To(BeEmpty())
		}, orderWait).Should(Succeed())
	}
	names := func(planner string) {
		GinkgoHelper()
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Agents.Planner.Name = planner })).To(Succeed())
	}
	stops := func(stopped bool) {
		GinkgoHelper()
		agent := &factoryv1beta1.Agent{}
		Expect(k8sClient.Get(ctx, key(ns, outsideAgent), agent)).To(Succeed())
		Expect(patch(agent, func() { agent.Spec.External.Stopped = stopped })).To(Succeed())
	}

	It("goes from the offer to a waiting plan and its approval, with access to the planning repository alone and no Sandbox", func() {
		started(func(p *factoryv1beta1.Problem) { p.Spec.Autopilot = model.AutopilotOn })
		issue := offered(1)

		By("offering it on an issue of the round, with the branch, the access and the approval it needs")
		opened := gitFake.Issue(ns, problemRepo, issue)
		Expect(opened.Title).To(Equal("Plan round 1"))
		Expect(opened.Labels).To(ContainElement(model.LabelInProgress))
		offer := markers(Default, issue, model.MarkerOffer)[0]
		Expect(offer).To(And(ContainSubstring("account="+outsideAccount), ContainSubstring("branch=plan/1"),
			ContainSubstring("THOPUS_OPERATOR=c4admin"), ContainSubstring("PLANNER.md"),
			HaveSuffix(model.OutsidePlanLossLine()+"\n")))
		Expect(gitFake.BranchExists(ns, problemRepo, "plan/1")).To(BeTrue())
		Expect(gitFake.Granted(ns, problemRepo, outsideAccount)).To(BeTrue())
		Expect(gitFake.RunsCI(ns, problemRepo)).To(BeFalse(), "a planning repository runs no CI")
		problem := getProblem(Default, ns)
		Expect(problem.Finalizers).To(ContainElement(outsideAccessFinalizer))
		Expect(problem.Status.OutsideAccounts).To(ConsistOf(And(HaveField("Agent", outsideAgent),
			HaveField("State", factoryv1beta1.OutsideAccessGiven))))
		Expect(getTask(Default, ns, first).Status.Approval).To(HaveValue(And(HaveField("Require", factoryv1beta1.ApprovalPerson),
			HaveField("Commit", ""))))

		By("recording the agent's sign, and nothing from anybody else")
		gitFake.CommentAs(ns, problemRepo, issue, "somebody", mustMarker(model.SessionMarker(model.MarkerClaim, "s0")))
		Consistently(func(g Gomega) {
			g.Expect(progressOfTask(g, ns, first).Reason).To(Equal(model.ReasonWaitingForAgent))
		}, "1s").Should(Succeed())
		claims(issue, "s1")
		Eventually(func(g Gomega) {
			agent := &factoryv1beta1.Agent{}
			g.Expect(k8sClient.Get(ctx, key(ns, outsideAgent), agent)).To(Succeed())
			g.Expect(agent.Status.External).To(HaveValue(HaveField("LastSignAt", Not(BeNil()))))
			g.Expect(condition(agent.Status.Conditions, factoryv1beta1.ConditionConnected)).To(HaveField("Status", metav1.ConditionTrue))
		}, orderWait).Should(Succeed())

		By("holding the plan for a person, and applying it once they approve")
		sha := handsIn(issue, "s1")
		Expect(getProblem(Default, ns).Status.Created).To(BeEmpty())
		word(model.ChatAnnotationApproveSpec, sha)
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.History).To(ContainElement(And(HaveField("Round", int32(1)),
				HaveField("Outcome", model.ReasonApplied))))
		}, orderWait).Should(Succeed())

		By("ending the access and the issue with the round")
		accessGone()
		Eventually(func(g Gomega) {
			g.Expect(gitFake.Issue(ns, problemRepo, issue).State).To(Equal("closed"))
			problem := getProblem(g, ns)
			g.Expect(problem.Status.PlanIssue).To(BeNil())
			g.Expect(problem.Finalizers).NotTo(ContainElement(outsideAccessFinalizer))
		}, orderWait).Should(Succeed())
		runs := getTask(Default, ns, first).Status.Runs
		Expect(runs).To(ConsistOf(And(HaveField("Harness", model.HarnessExternal), HaveField("Role", model.RolePlanner))))
		noSandbox()
	})

	It("offers the next try on the same issue with what the person asked, and its feedback", func() {
		started(nil)
		issue := offered(1)
		claims(issue, "s1")
		one := handsIn(issue, "s1")
		word(model.ChatAnnotationSpecChanges, one+" Two issues, please.")
		Expect(offered(2)).To(Equal(issue))
		Expect(markers(Default, issue, model.MarkerOffer)[1]).To(ContainSubstring("Two issues, please."))

		By("giving the request to the planner inside that takes over")
		names("planner")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, first)
			g.Expect(task.Spec.AgentRef.Name).To(Equal("planner"))
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskImplementing))
			g.Expect(task.Status.Feedback).To(ContainSubstring("Two issues, please."))
		}, orderWait).Should(Succeed())
	})

	It("starts the round again inside when another planner is named while the agent works", func() {
		started(nil)
		issue := offered(1)
		claims(issue, "s1")
		gitFake.PushPlan(ns, problemRepo, 1, linterPlan(3))
		was := getTask(Default, ns, first).UID
		names("planner")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, first)
			g.Expect(task.UID).NotTo(Equal(was))
			g.Expect(task.Spec.AgentRef.Name).To(Equal("planner"))
			g.Expect(task.Spec.Issue).To(BeZero())
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskImplementing))
			g.Expect(gitFake.BranchExists(ns, problemRepo, "plan/1")).To(BeFalse(), "what the agent pushed is no start for the next")
		}, orderWait).Should(Succeed())
		accessGone()
		Expect(gitFake.Issue(ns, problemRepo, issue).State).To(Equal("closed"))
		Expect(markers(Default, issue, model.MarkerEnded)).To(ContainElement(ContainSubstring("why=" + model.EndLeft)))

		By("applying the inside plan with nobody's approval, as ever")
		planRound(ns, 1, 1, linterPlan(1))
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.History).To(ContainElement(HaveField("Outcome", model.ReasonApplied)))
		}, orderWait).Should(Succeed())
	})

	It("drops a plan that waits when another planner is named, and keeps the access until the host took it away", func() {
		started(nil)
		issue := offered(1)
		claims(issue, "s1")
		sha := handsIn(issue, "s1")
		gitFake.FailAccessRemoval(errors.New("the host is away"))
		DeferCleanup(func() { gitFake.FailAccessRemoval(nil) })
		names("planner")
		Eventually(func(g Gomega) {
			g.Expect(client.IgnoreNotFound(k8sClient.Get(ctx, key(ns, first), &factoryv1beta1.Task{}))).To(Succeed())
			problem := getProblem(g, ns)
			g.Expect(problem.Status.Proposal).To(BeNil())
			g.Expect(problem.Status.OutsideAccounts).To(HaveLen(1))
			g.Expect(k8sClient.Get(ctx, key(ns, first), &factoryv1beta1.Task{})).NotTo(Succeed())
		}, orderWait).Should(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, first), &factoryv1beta1.Task{})).NotTo(Succeed(), "nobody plans while the account can push")
		}, "2s").Should(Succeed())
		gitFake.FailAccessRemoval(nil)
		accessGone()
		Eventually(func(g Gomega) {
			task := getTask(g, ns, first)
			g.Expect(task.Spec.AgentRef.Name).To(Equal("planner"))
			g.Expect(task.Status.Commit).NotTo(Equal(sha))
		}, orderWait).Should(Succeed())
	})

	It("takes a round from the planner inside to the one outside", func() {
		started(func(p *factoryv1beta1.Problem) { p.Spec.Agents.Planner.Name = "planner" })
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, first).Status.Phase).To(Equal(factoryv1beta1.TaskImplementing))
		}, orderWait).Should(Succeed())
		Expect(gitFake.RunsCI(ns, problemRepo)).To(BeFalse())
		gitFake.EnableCI(ns, problemRepo) // as in a repository of an older release
		names(outsideAgent)
		offered(1)
		Expect(gitFake.RunsCI(ns, problemRepo)).To(BeFalse())
	})

	It("gives no access while the Git host keeps the planning repository's CI on, and says so", func() {
		gitFake.FailDisableCI(ns, problemRepo, errors.New("the token may not"))
		started(nil)
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.OutsideAccounts).To(ConsistOf(And(
				HaveField("State", factoryv1beta1.OutsideAccessRefused), HaveField("Reason", model.ReasonCINotOff),
				HaveField("Message", ContainSubstring("the token may not")))))
			g.Expect(progressOfTask(g, ns, first).Reason).To(Equal(model.ReasonCINotOff))
		}, orderWait).Should(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(gitFake.Granted(ns, problemRepo, outsideAccount)).To(BeFalse())
			g.Expect(markers(g, int(getTask(g, ns, first).Spec.Issue), model.MarkerOffer)).To(BeEmpty())
		}, "2s").Should(Succeed())
		gitFake.FailDisableCI(ns, problemRepo, nil)
		offered(1)
		Expect(gitFake.Granted(ns, problemRepo, outsideAccount)).To(BeTrue())
	})

	It("ends the run and the access when the Agent is stopped, and offers it again after", func() {
		started(nil)
		issue := offered(1)
		claims(issue, "s1")
		stops(true)
		Eventually(func(g Gomega) {
			g.Expect(markers(g, issue, model.MarkerEnded)).To(HaveLen(1))
			g.Expect(progressOfTask(g, ns, first)).To(And(HaveField("Reason", model.ReasonExternalNotAllowed),
				HaveField("Message", ContainSubstring("is stopped"))))
			g.Expect(condition(getProblem(g, ns).Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(And(
				HaveField("Status", metav1.ConditionTrue), HaveField("Message", ContainSubstring("is stopped"))))
		}, orderWait).Should(Succeed())
		accessGone()
		stops(false)
		Expect(offered(2)).To(Equal(issue))
		Expect(gitFake.Granted(ns, problemRepo, outsideAccount)).To(BeTrue())
		Expect(markers(Default, issue, model.MarkerEnded)).To(HaveLen(1))
	})

	DescribeTable("goes on with a plan that waits for a person", func(leave func()) {
		started(nil)
		issue := offered(1)
		claims(issue, "s1")
		sha := handsIn(issue, "s1")
		leave()
		accessGone()
		Consistently(func(g Gomega) {
			g.Expect(getTask(g, ns, first).Status.Phase).To(Equal(factoryv1beta1.TaskAwaitingApproval))
		}, "2s").Should(Succeed())
		word(model.ChatAnnotationApproveSpec, sha)
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.History).To(ContainElement(HaveField("Outcome", model.ReasonApplied)))
		}, orderWait).Should(Succeed())
	},
		Entry("when its Agent is stopped", func() { stops(true) }),
		Entry("when its Agent is deleted", func() {
			Expect(k8sClient.Delete(ctx, externalAgentNamed(ns, outsideAgent))).To(Succeed())
		}),
	)

	It("fails the round when the agent stays silent, each offer after the last", func() {
		problem := &factoryv1beta1.Agent{}
		Expect(k8sClient.Get(ctx, key(ns, outsideAgent), problem)).To(Succeed())
		Expect(patch(problem, func() { problem.Spec.MaxRounds = 1 })).To(Succeed())
		started(nil)
		issue := 0
		for n := 1; n <= 3; n++ {
			issue = offered(n)
			claims(issue, fmt.Sprintf("s%d", n))
			skewOutsideClocks(time.Duration(n) * 66 * time.Minute)
			Eventually(func(g Gomega) { g.Expect(markers(g, issue, model.MarkerEnded)).To(HaveLen(n)) }, orderWait).Should(Succeed())
		}
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, first).Status.Phase).To(Equal(factoryv1beta1.TaskFailed))
			g.Expect(gitFake.Issue(ns, problemRepo, issue).State).To(Equal("closed"))
		}, orderWait).Should(Succeed())
		accessGone()
		Expect(plannedOutside(getTask(Default, ns, first))).To(BeTrue(), "a run that ended silently holds the plan too")
		noSandbox()
	})

	It("starts a deleted Task's round on a new issue and a new branch", func() {
		started(nil)
		issue := offered(1)
		claims(issue, "s1")
		pushed := gitFake.PushPlan(ns, problemRepo, 1, linterPlan(3))
		Expect(k8sClient.Delete(ctx, getTask(Default, ns, first))).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, first).Spec.Issue).NotTo(Equal(int32(issue)))
		}, orderWait).Should(Succeed())
		next := offered(1)
		Expect(gitFake.Issue(ns, problemRepo, issue).State).To(Equal("closed"))
		Expect(gitFake.Issue(ns, problemRepo, next).State).To(Equal("open"))
		head, err := gitFake.BranchCommit(ctx, ports.Repository{Owner: ns, Name: problemRepo}, "plan/1")
		Expect(err).NotTo(HaveOccurred())
		Expect(head).NotTo(Equal(pushed))
	})

	It("takes the access away before a deleted Problem goes, also when the host fails at first", func() {
		started(nil)
		issue := offered(1)
		gitFake.FailAccessRemoval(errors.New("the host is away"))
		DeferCleanup(func() { gitFake.FailAccessRemoval(nil) })
		Expect(k8sClient.Delete(ctx, newProblem(ns, "cel-lens"))).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(gitFake.Issue(ns, problemRepo, issue).State).To(Equal("closed"))
			g.Expect(getProblem(g, ns).Finalizers).To(ContainElement(outsideAccessFinalizer))
		}, orderWait).Should(Succeed())
		gitFake.FailAccessRemoval(nil)
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Annotations = map[string]string{"look": "again"} })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(gitFake.Granted(ns, problemRepo, outsideAccount)).To(BeFalse())
			g.Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), &factoryv1beta1.Problem{})).NotTo(Succeed())
		}, 2*botDeleteRetry).Should(Succeed())
	})

	It("asks for another planner when the Agent may not plan, and gives nothing", func() {
		agent := &factoryv1beta1.Agent{}
		Expect(k8sClient.Get(ctx, key(ns, outsideAgent), agent)).To(Succeed())
		Expect(patch(agent, func() {
			agent.Spec.External.Roles = []factoryv1beta1.ExternalRole{factoryv1beta1.ExternalImplementer}
		})).To(Succeed())
		started(nil)
		Eventually(func(g Gomega) {
			g.Expect(condition(getProblem(g, ns).Status.Conditions, factoryv1beta1.ConditionNeedsInput)).To(And(
				HaveField("Status", metav1.ConditionTrue), HaveField("Message", ContainSubstring("do not list planner"))))
		}, orderWait).Should(Succeed())
		Expect(gitFake.OpenIssues(ns, problemRepo)).To(BeEmpty())
		Expect(gitFake.Granted(ns, problemRepo, outsideAccount)).To(BeFalse())
	})
})

var _ = Describe("Failed issues of a Problem planned outside (#962)", func() {
	It("wait for the person, as no tending round is offered", func() {
		ns := newProjectNamespace()
		autopilotProblem(ns, model.AutopilotOn)
		gitFake.AddAccount(outsideAccount)
		agent := externalAgentNamed(ns, outsideAgent, factoryv1beta1.ExternalPlanner)
		agent.Spec.External.Account = outsideAccount
		mustCreate(agent)
		problem := getProblem(Default, ns)
		Expect(patch(problem, func() { problem.Spec.Agents.Planner.Name = outsideAgent })).To(Succeed())
		failedLinterIssue(ns, 2)
		Consistently(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Round).To(Equal(int32(1)))
		}, "4s").Should(Succeed())
		Expect(gitFake.Granted(ns, problemRepo, outsideAccount)).To(BeFalse())
	})
})
