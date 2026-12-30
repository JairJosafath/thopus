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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/fake"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// A label rule goes on holding a change once its label was seen, until a
// person who may loosen it takes the label off (docs/design.md, "Approval
// rules").
var _ = Describe("Crew approval rules by label", func() {
	const (
		repo = "orders-api"
		risk = "risk/high"
		why  = "approval rule 1 (labels risk/high) asks for a person"
		gone = why + ", as the issue had the label risk/high and no person with write access took it off"
	)
	var ns string
	BeforeEach(func() {
		ns = newProjectNamespace()
		gitFake.SetAccess(ns, repo, "ada", string(ports.AccessWrite))
	})

	personForRisk := []factoryv1beta1.ApprovalRule{{Labels: []string{risk}, Require: factoryv1beta1.ApprovalPerson}}

	// start files a ready issue with labels, creates orders-api's Crew with
	// personForRisk, and waits for the issue's Task to implement.
	start := func(labels ...string) (int, string) {
		GinkgoHelper()
		readyUnit(ns)
		crewAgents(ns, 1)
		n := gitFake.AddIssue(ns, repo, "Export orders", clearIssue, append([]string{model.LabelReady}, labels...))
		crew := newCrew(ns)
		crew.Spec.Approval = personForRisk
		mustCreate(crew)
		name := fmt.Sprintf("%s-%d", repo, n)
		Eventually(func(g Gomega) { sandboxExists(g, ns, name+"-r1-implement") }).Should(Succeed())
		return n, name
	}
	// pushed puts a change on the Task's branch, its checks passed, and
	// returns its head.
	pushed := func(name string) string {
		GinkgoHelper()
		head, err := gitFake.PushBranch(ctx, ports.Repository{Owner: ns, Name: repo}, gitFake.MainHead(ns, repo).Hash,
			"task/"+name, scaffold.Tree{"src/orders/export.py": {Data: []byte("orders = []\n")}}, nil, "", ports.Signature{})
		Expect(err).NotTo(HaveOccurred())
		gitFake.SetChecks(ns, repo, head, "success")
		return head
	}
	// implemented ends the implementer's run with a change pushed.
	implemented := func(name string) string {
		GinkgoHelper()
		head := pushed(name)
		finishSandbox(ns, name+"-r1-implement", name,
			&agentrunner.Result{Role: "implement", Commit: head, Summary: "Exported the orders."}, "")
		return head
	}
	reviewed := func(name string, attempt int) {
		GinkgoHelper()
		sandbox := fmt.Sprintf("%s-r1-review-a%d", name, attempt)
		Eventually(func(g Gomega) { sandboxExists(g, ns, sandbox) }).Should(Succeed())
		finishSandbox(ns, sandbox, name, &agentrunner.Result{Role: "review", Verdict: model.VerdictApprove,
			Summary: "Fine."}, "")
	}
	seen := func(name string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			g.Expect(condition(getTask(g, ns, name).Status.Conditions, conditionLabelsAsk)).To(
				HaveField("Message", model.PersonLabelsMessage([]string{risk})))
		}).Should(Succeed())
	}
	awaiting := func(name, why string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			task := getTask(g, ns, name)
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskAwaitingApproval))
			g.Expect(task.Status.Approval).To(And(HaveField("Require", factoryv1beta1.ApprovalPerson),
				HaveField("Reason", why)))
			g.Expect(condition(task.Status.Conditions, factoryv1beta1.ConditionNeedsYou)).To(And(Not(BeNil()),
				HaveField("Message", ContainSubstring("waits for a person because "+why+";"))))
		}).Should(Succeed())
		Expect(gitFake.PullRequests(ns, repo)[0].Merged).To(BeFalse())
	}
	merged := func(name string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskMerged))
		}).Should(Succeed())
	}

	It("goes on holding a change whose label an agent's account took off, until a person approves it", func() {
		n, name := start(risk)
		seen(name)
		gitFake.UnlabelAs(ns, repo, n, ns+"-orders-api-agent", risk)
		head := implemented(name)
		reviewed(name, 1)
		awaiting(name, gone)
		gitFake.AddReview(ns, repo, 1, fake.Review{User: "ada", Event: ports.ReviewApprove, Commit: head})
		merged(name)
		Expect(getTask(Default, ns, name).Status.Approval.ApprovedBy).To(Equal("ada"))
	})

	It("counts a label that came and went between two looks, and one deleted from the repository", func() {
		n, name := start()
		gitFake.LabelAs(ns, repo, n, "ada", risk)
		gitFake.UnlabelAs(ns, repo, n, "reader", risk)
		implemented(name)
		reviewed(name, 1)
		awaiting(name, gone)

		By("keeping what it saw when the host's record of the label goes with the label")
		gitFake.DeleteLabel(ns, repo, n, risk)
		Consistently(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskAwaitingApproval))
		}, "2s").Should(Succeed())
	})

	It("lets a change go on once a person with write access takes the label off", func() {
		n, name := start(risk)
		implemented(name)
		reviewed(name, 1)
		awaiting(name, why)
		gitFake.UnlabelAs(ns, repo, n, "ada", risk)
		merged(name)
		task := getTask(Default, ns, name)
		Expect(task.Status.Approval).To(And(HaveField("Require", factoryv1beta1.ApprovalReviewer),
			HaveField("ApprovedBy", "")))
		Expect(condition(task.Status.Conditions, conditionLabelsAsk)).To(BeNil())
	})

	It("holds a change labelled while it was reviewed", func() {
		n, name := start()
		implemented(name)
		Eventually(func(g Gomega) { sandboxExists(g, ns, name+"-r1-review-a1") }).Should(Succeed())
		gitFake.LabelAs(ns, repo, n, "ada", risk)
		reviewed(name, 1)
		awaiting(name, why)
	})

	It("reviews an approved change again when it is labelled while its branch takes in main", func() {
		n, name := start()
		implemented(name)
		Eventually(func(g Gomega) { sandboxExists(g, ns, name+"-r1-review-a1") }).Should(Succeed())
		gitFake.FallBehind(ns, repo, 1)
		reviewed(name, 1)
		var head string
		Eventually(func(g Gomega) {
			task := getTask(g, ns, name)
			g.Expect(task.Status.MergeWhenChecksPass).To(BeTrue())
			head = task.Status.Commit
		}).Should(Succeed())
		gitFake.LabelAs(ns, repo, n, "ada", risk)
		gitFake.SetChecks(ns, repo, head, "success")
		reviewed(name, 2)
		awaiting(name, why)
	})

	It("starts a new try of the issue from the labels its earlier Tasks saw", func() {
		n, name := start(risk)
		seen(name)
		gitFake.DeleteLabel(ns, repo, n, risk)
		finishSandbox(ns, name+"-r1-implement", name,
			&agentrunner.Result{Role: "implement", Error: "no luck"}, "")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskFailed))
		}).Should(Succeed())
		next := newTask(ns, name+"-again", "")
		next.Spec.Issue = int32(n)
		next.Labels = map[string]string{LabelCrew: getTask(Default, ns, name).Labels[LabelCrew]}
		mustCreate(next)
		seen(next.Name)
	})

	It("goes on holding a change handed in by an outside agent whose account took the label off", func() {
		crew := outsideCrew(ns, 2)
		crew.Spec.Approval = personForRisk
		n := gitFake.AddIssue(ns, repo, "Validate orders", clearIssue, []string{model.LabelReady, risk})
		mustCreate(crew)
		name := fmt.Sprintf("%s-%d", repo, n)
		expectAccessGiven(ns, outsideAccount)
		Eventually(func(g Gomega) {
			g.Expect(operatorMarkers(g, ns, n, model.MarkerOffer)).To(HaveLen(1))
		}).Should(Succeed())
		agentSays(ns, n, mustMarker(model.SessionMarker(model.MarkerClaim, "s1")))
		gitFake.UnlabelAs(ns, repo, n, outsideAccount, risk)
		head := pushed(name)
		agentSays(ns, n, mustMarker(model.DoneMarker("s1", head, "", "Validated orders.")))
		reviewed(name, 1)
		awaiting(name, gone)
	})

	It("counts a label that asks for less only when a person with write access put it on", func() {
		const docs = "kind/docs"
		lessForDocs := []factoryv1beta1.ApprovalRule{{Labels: []string{docs}, Require: factoryv1beta1.ApprovalNone},
			{Paths: []string{"src/"}, Require: factoryv1beta1.ApprovalPerson}}
		const holds = "approval rule 2 (paths src/) asks for a person for src/orders/export.py; the label kind/docs " +
			"spares it nothing, as "
		readyUnit(ns)
		crewAgents(ns, 1)
		agent := ns + "-orders-api-agent"
		n := gitFake.AddIssue(ns, repo, "Export orders", clearIssue, []string{model.LabelReady})
		gitFake.LabelAs(ns, repo, n, agent, docs)
		crew := newCrew(ns)
		crew.Spec.Approval = lessForDocs
		mustCreate(crew)
		name := fmt.Sprintf("%s-%d", repo, n)
		Eventually(func(g Gomega) { sandboxExists(g, ns, name+"-r1-implement") }).Should(Succeed())
		implemented(name)
		reviewed(name, 1)
		awaiting(name, holds+agent+" put it on, not a person with write access")

		By("a person's label, on the next issue, sparing it the review")
		Expect(gitFake.CloseIssueByHand(ns, repo, n)).To(Succeed())
		next := gitFake.AddIssue(ns, repo, "Export invoices", clearIssue, []string{model.LabelReady})
		gitFake.LabelAs(ns, repo, next, "ada", docs)
		name = fmt.Sprintf("%s-%d", repo, next)
		Eventually(func(g Gomega) { sandboxExists(g, ns, name+"-r1-implement") }).Should(Succeed())
		implemented(name)
		merged(name)
		Expect(getTask(Default, ns, name).Status.Approval).To(And(HaveField("Require", factoryv1beta1.ApprovalNone),
			HaveField("Reason", "approval rule 1 (labels kind/docs) asks for no review")))
	})
})
