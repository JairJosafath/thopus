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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/fake"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// offeredAndClaimed waits for the offer of round 1 on issue n, claims it as
// the outside agent, and waits until Task name runs outside.
func offeredAndClaimed(ns, name string, n int) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		g.Expect(operatorMarkers(g, ns, n, model.MarkerOffer)).To(HaveLen(1))
	}).Should(Succeed())
	agentSays(ns, n, mustMarker(model.SessionMarker(model.MarkerClaim, "s1")))
	Eventually(func(g Gomega) {
		g.Expect(progressOfTask(g, ns, name).Reason).To(Equal(model.ReasonRunningOutside))
	}).Should(Succeed())
}

// dropLaptop has crew name the in-cluster claude in the outside agent's place,
// and nobody as its spec writer.
func dropLaptop(crew *factoryv1beta1.Crew) {
	GinkgoHelper()
	Expect(patch(crew, func() {
		crew.Spec.Implementer = factoryv1beta1.LocalRef{Name: "claude"}
		crew.Spec.SpecWriter = nil
	})).To(Succeed())
}

// expectWaitsForAgent waits until Task name says that its agent left the crew.
func expectWaitsForAgent(ns, name string) {
	GinkgoHelper()
	Eventually(func(g Gomega) {
		cond := progressOfTask(g, ns, name)
		g.Expect(cond.Reason).To(Equal(model.ReasonAgentLeftCrew))
		g.Expect(cond.Message).To(ContainSubstring("Name it there again before"))
	}).Should(Succeed())
}

// expectLeft waits until Task name ended because its agent left the crew, and
// returns why, as it says it.
func expectLeft(ns, name string) string {
	GinkgoHelper()
	var message string
	Eventually(func(g Gomega) {
		task := getTask(g, ns, name)
		g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskFailed))
		cond := condition(task.Status.Conditions, ConditionSucceeded)
		g.Expect(cond.Reason).To(Equal(model.ReasonAgentLeftCrew))
		message = cond.Message
	}).Should(Succeed())
	return message
}

// openLaptopsPull pushes head as the outside agent's work of Task name on
// issue n, and waits until its pull request is reviewed.
func openLaptopsPull(ns, name string, n int, head string) {
	GinkgoHelper()
	gitFake.PushBranchHead(ns, "orders-api", "task/"+name, head)
	agentSays(ns, n, mustMarker(model.DoneMarker("s1", head, "", "Validated orders.")))
	Eventually(func(g Gomega) {
		g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskChecking))
	}).Should(Succeed())
	gitFake.SetChecks(ns, "orders-api", head, "success")
	Eventually(func(g Gomega) { sandboxExists(g, ns, name+"-r1-review-a1") }).Should(Succeed())
}

// #985: a crew that stops naming its outside agent with work under way. On the
// code before it, the Task stood still, ExternalNotAllowed, and kept its place
// in the crew for good.
var _ = Describe("A Task whose Crew stopped naming its outside Agent (#985)", func() {
	It("ends after the Agent's grace, and the Crew's agent goes on from the branch, at no try", func() {
		ns := newProjectNamespace()
		crew := outsideCrew(ns, 2)
		n := gitFake.AddIssue(ns, "orders-api", "Validate orders", clearIssue, []string{model.LabelReady})
		mustCreate(newAgent(ns, 2), crew)
		name := fmt.Sprintf("orders-api-%d", n)
		offeredAndClaimed(ns, name, n)
		gitFake.PushBranchHead(ns, "orders-api", "task/"+name, "abcdef1234567890")

		By("saying until when the work is kept, and ending nothing before")
		dropLaptop(crew)
		expectAccessGone(ns, outsideAccount)
		expectWaitsForAgent(ns, name)
		Consistently(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskImplementing))
			g.Expect(operatorMarkers(g, ns, n, model.MarkerEnded)).To(BeEmpty())
		}, "2s").Should(Succeed())

		By("ending it once the grace is past, with the run and the reason on the issue")
		skewOutsideClocks(6 * time.Minute)
		why := expectLeft(ns, name)
		Expect(why).To(ContainSubstring("No Crew of Unit orders-api names Agent laptop as its implementer"))
		Expect(why).To(ContainSubstring("What it pushed stays on branch task/" + name))
		Expect(operatorMarkers(Default, ns, n, model.MarkerEnded)).To(HaveLen(1))
		Expect(gitFake.Issue(ns, "orders-api", n).Comments).To(ContainElement(ContainSubstring(why)))

		By("starting the issue again with the Crew's agent, on the branch as it was left")
		again := name + "-2"
		Eventually(func(g Gomega) {
			task := getTask(g, ns, again)
			g.Expect(task.Spec.AgentRef.Name).To(Equal("claude"))
			g.Expect(task.Status.Branch).To(Equal("task/" + name))
			g.Expect(sandboxEnv(g, ns, again+"-r1-implement")).To(ContainElement(And(
				HaveKeyWithValue("name", agentrunner.EnvFeedback),
				HaveKeyWithValue("value", model.LeftBranchFeedback("laptop")))))
		}).Should(Succeed())
		Expect(gitFake.Issue(ns, "orders-api", n).Labels).To(ConsistOf(model.LabelInProgress))
		Expect(crewTask(getTask(Default, ns, name)).NoCI).To(BeTrue(), "it costs the issue no try")
	})

	It("hands the issue to a person when the Crew names nobody for the job, and the Crew's next work starts", func() {
		ns := newProjectNamespace()
		crew := outsideCrew(ns, 2)
		n := gitFake.AddIssue(ns, "orders-api", "Export orders", "Orders as CSV.", []string{model.LabelNeedsSpec})
		mustCreate(newAgent(ns, 2), crew)
		name := fmt.Sprintf("orders-api-%d-spec", n)
		offeredAndClaimed(ns, name, n)
		next := gitFake.AddIssue(ns, "orders-api", "Validate orders", clearIssue, []string{model.LabelReady})

		dropLaptop(crew)
		expectWaitsForAgent(ns, name)
		skewOutsideClocks(6 * time.Minute)
		expectLeft(ns, name)
		Expect(gitFake.Issue(ns, "orders-api", n).Labels).To(ConsistOf(model.LabelNeedsHuman))
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, fmt.Sprintf("orders-api-%d", next)).Spec.AgentRef.Name).To(Equal("claude"))
		}).Should(Succeed())
	})

	It("goes on with the same claim when the Crew names the Agent again within the grace", func() {
		ns := newProjectNamespace()
		crew := outsideCrew(ns, 2)
		n := gitFake.AddIssue(ns, "orders-api", "Validate orders", clearIssue, []string{model.LabelReady})
		mustCreate(newAgent(ns, 2), crew)
		name := fmt.Sprintf("orders-api-%d", n)
		offeredAndClaimed(ns, name, n)
		dropLaptop(crew)
		expectWaitsForAgent(ns, name)

		By("taking no answer while no Crew names it")
		gitFake.PushBranchHead(ns, "orders-api", "task/"+name, "abcdef1234567890")
		time.Sleep(1100 * time.Millisecond) // the condition's time has whole seconds
		agentSays(ns, n, mustMarker(model.DoneMarker("s1", "abcdef1234567890", "", "Validated orders.")))
		Consistently(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskImplementing))
		}, "2s").Should(Succeed())

		By("taking it once one does, with no second offer")
		Expect(patch(crew, func() { crew.Spec.Implementer = factoryv1beta1.LocalRef{Name: "laptop"} })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskChecking))
		}).Should(Succeed())
		Expect(operatorMarkers(Default, ns, n, model.MarkerOffer)).To(HaveLen(1))
		Expect(operatorMarkers(Default, ns, n, model.MarkerEnded)).To(BeEmpty())
	})

	It("merges what the Agent handed in before the drop", func() {
		ns := newProjectNamespace()
		crew := outsideCrew(ns, 2)
		n := gitFake.AddIssue(ns, "orders-api", "Validate orders", clearIssue, []string{model.LabelReady})
		mustCreate(newAgent(ns, 2), crew)
		name := fmt.Sprintf("orders-api-%d", n)
		offeredAndClaimed(ns, name, n)
		openLaptopsPull(ns, name, n, "abcdef1234567890")

		dropLaptop(crew)
		expectAccessGone(ns, outsideAccount)
		skewOutsideClocks(6 * time.Minute)
		finishSandbox(ns, name+"-r1-review-a1", name,
			&agentrunner.Result{Role: "review", Verdict: "approve", Summary: "Good."}, "")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskMerged))
		}).Should(Succeed())
	})

	It("ends when the reviewer asks for more, and the Crew's agent goes on with the pull request", func() {
		ns := newProjectNamespace()
		crew := outsideCrew(ns, 2)
		n := gitFake.AddIssue(ns, "orders-api", "Validate orders", clearIssue, []string{model.LabelReady})
		mustCreate(newAgent(ns, 2), crew)
		name := fmt.Sprintf("orders-api-%d", n)
		offeredAndClaimed(ns, name, n)
		openLaptopsPull(ns, name, n, "abcdef1234567890")

		dropLaptop(crew)
		Eventually(func(g Gomega) {
			cond := condition(getTask(g, ns, name).Status.Conditions, ConditionAgentNamed)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Message).To(ContainSubstring("what it handed in goes on"))
		}).Should(Succeed())
		skewOutsideClocks(6 * time.Minute)
		finishSandbox(ns, name+"-r1-review-a1", name, &agentrunner.Result{Role: "review",
			Verdict: model.VerdictChanges, Summary: "Reject negative amounts too."}, "")
		Expect(expectLeft(ns, name)).To(ContainSubstring("stays, and the agent the Crew names now goes on"))
		Eventually(func(g Gomega) {
			task := getTask(g, ns, name+"-2")
			g.Expect(task.Status.Continues).To(Equal(name))
			g.Expect(task.Status.PullRequest).To(Equal(getTask(g, ns, name).Status.PullRequest))
			g.Expect(sandboxEnv(g, ns, name+"-2-r1-implement")).To(ContainElement(And(
				HaveKeyWithValue("name", agentrunner.EnvFeedback),
				HaveKeyWithValue("value", ContainSubstring("Reject negative amounts too.")))))
		}).Should(Succeed())
		Expect(gitFake.PullRequests(ns, "orders-api")).To(HaveLen(1))
	})

	It("lets the triage of the Crew's next triager start", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		crewAgents(ns, 2)
		gitFake.AddAccount(outsideAccount)
		laptop := externalAgentNamed(ns, "laptop", factoryv1beta1.ExternalTriager)
		laptop.Spec.External.Account = outsideAccount
		mustCreate(laptop)
		crew := newCrew(ns)
		crew.Spec.Triager = &factoryv1beta1.LocalRef{Name: "laptop"}
		n := gitFake.AddIssue(ns, "orders-api", "Validate orders", "Reject orders that have no lines.",
			[]string{model.LabelProposed})
		mustCreate(crew)
		name := fmt.Sprintf("orders-api-%d-triage", n)
		offeredAndClaimed(ns, name, n)

		Expect(patch(crew, func() { crew.Spec.Triager = &factoryv1beta1.LocalRef{Name: "claude"} })).To(Succeed())
		expectWaitsForAgent(ns, name)
		skewOutsideClocks(6 * time.Minute)
		expectLeft(ns, name)
		Expect(gitFake.Issue(ns, "orders-api", n).Labels).To(ConsistOf(model.LabelProposed))
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name+"-2").Spec.AgentRef.Name).To(Equal("claude"))
		}).Should(Succeed())
	})

	It("ends when the Agent is deleted with the drop", func() {
		ns := newProjectNamespace()
		crew := outsideCrew(ns, 2)
		n := gitFake.AddIssue(ns, "orders-api", "Validate orders", clearIssue, []string{model.LabelReady})
		mustCreate(newAgent(ns, 2), crew)
		name := fmt.Sprintf("orders-api-%d", n)
		offeredAndClaimed(ns, name, n)
		dropLaptop(crew)
		Expect(k8sClient.Delete(ctx, &factoryv1beta1.Agent{ObjectMeta: objectMeta(ns, "laptop")})).To(Succeed())
		expectWaitsForAgent(ns, name)
		skewOutsideClocks(6 * time.Minute)
		expectLeft(ns, name)
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name+"-2").Spec.AgentRef.Name).To(Equal("claude"))
		}).Should(Succeed())
	})

	It("still counts the account's approval of a spec it handed in as no person's, the Agent gone or not", func() {
		ns := newProjectNamespace()
		crew := outsideCrew(ns, 3)
		n := gitFake.AddIssue(ns, "orders-api", "Export orders", "Orders as CSV.", []string{model.LabelNeedsSpec})
		mustCreate(newAgent(ns, 2), crew)
		name := fmt.Sprintf("orders-api-%d-spec", n)
		offeredAndClaimed(ns, name, n)
		head, err := gitFake.PushBranch(ctx, ports.Repository{Owner: ns, Name: "orders-api"},
			gitFake.MainHead(ns, "orders-api").Hash, "task/"+name,
			scaffold.Tree{model.SpecPath(n): {Data: []byte(testSpec)}}, nil, "", ports.Signature{})
		Expect(err).NotTo(HaveOccurred())
		agentSays(ns, n, mustMarker(model.DoneMarker("s1", head, "", "Wrote the spec.")))
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskChecking))
		}).Should(Succeed())
		gitFake.SetChecks(ns, "orders-api", head, "success")
		Eventually(func(g Gomega) { sandboxExists(g, ns, name+"-r1-review-a1") }).Should(Succeed())
		finishSandbox(ns, name+"-r1-review-a1", name,
			&agentrunner.Result{Role: "review", Verdict: "approve", Summary: "A clear plan."}, "")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskAwaitingApproval))
		}).Should(Succeed())

		dropLaptop(crew)
		expectAccessGone(ns, outsideAccount)
		pr := gitFake.PullRequests(ns, "orders-api")[0]
		gitFake.AddReview(ns, "orders-api", pr.Number, fake.Review{User: outsideAccount, Event: ports.ReviewApprove,
			Commit: head})
		Consistently(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskAwaitingApproval))
		}, "3s").Should(Succeed())

		By("finding the account in the operator's own offer once the Agent is deleted")
		reconciler := &TaskReconciler{Client: k8sClient, APIReader: k8sClient}
		git := gitAccess{gitProvider: &factoryv1beta1.GitProvider{}, provider: gitFake,
			creds: ports.Credentials{Username: "c4admin"}}
		Expect(k8sClient.DeleteAllOf(context.Background(), &factoryv1beta1.Agent{}, client.InNamespace(ns))).To(Succeed())
		Expect(reconciler.workedOutside(ctx, getTask(Default, ns, name), git,
			ports.Repository{Owner: ns, Name: "orders-api"})).To(ConsistOf(outsideAccount))
	})
})
