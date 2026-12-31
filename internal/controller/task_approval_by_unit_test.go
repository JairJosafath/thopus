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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/ports/fake"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// Which approval rules hold for a change (docs/design.md, "Approval rules"): those
// of the Crew of its Unit, else its app's, whoever started its Task.
var _ = Describe("Approval rules, by the Unit a change is for", func() {
	const unit, name, app = "orders-api", "export", "webshop-core"
	const everyChange = "approval rule 1 (every change) asks for a person"
	person := []factoryv1beta1.ApprovalRule{{Require: factoryv1beta1.ApprovalPerson}}
	reviewer := []factoryv1beta1.ApprovalRule{{Require: factoryv1beta1.ApprovalReviewer}}

	var ns string
	BeforeEach(func() {
		ns = newProjectNamespace()
		readyUnit(ns)
		crewAgents(ns, 3)
	})

	// rule gives the app rules.
	rule := func(rules []factoryv1beta1.ApprovalRule) {
		GinkgoHelper()
		problem := newHandProblem(ns, app)
		Expect(k8sClient.Get(ctx, key(ns, app), problem)).To(Succeed())
		Expect(patch(problem, func() { problem.Spec.CrewDefaults.Approval = rules })).To(Succeed())
	}
	crewWith := func(crew string, rules []factoryv1beta1.ApprovalRule) *factoryv1beta1.Crew {
		c := newCrew(ns)
		c.Name, c.Spec.Approval = crew, rules
		return c
	}
	// reviewed starts a Task with labels that reviewer reviews, and takes it through
	// its round to the reviewer's approval.
	reviewed := func(by string, labels map[string]string) string {
		GinkgoHelper()
		task := newTask(ns, name, "Export the orders.")
		task.Labels, task.Spec.ReviewerRef = labels, &factoryv1beta1.LocalRef{Name: by}
		mustCreate(task)
		Eventually(func(g Gomega) { sandboxExists(g, ns, name+"-r1-implement") }).Should(Succeed())
		head, err := gitFake.PushBranch(ctx, ports.Repository{Owner: ns, Name: unit}, gitFake.MainHead(ns, unit).Hash,
			"task/"+name, scaffold.Tree{"app.py": {Data: []byte("export\n")}}, nil, "", ports.Signature{})
		Expect(err).NotTo(HaveOccurred())
		finishSandbox(ns, name+"-r1-implement", name,
			&agentrunner.Result{Role: "implement", Commit: head, Summary: "Exported the orders."}, "")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskChecking))
		}).Should(Succeed())
		gitFake.SetChecks(ns, unit, head, "success")
		finishSandbox(ns, name+"-r1-review-a1", name,
			&agentrunner.Result{Role: "review", Verdict: model.VerdictApprove, Summary: "Fine."}, "")
		return head
	}
	waits := func(why string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			task := getTask(g, ns, name)
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskAwaitingApproval))
			g.Expect(condition(task.Status.Conditions, factoryv1beta1.ConditionNeedsYou)).To(And(Not(BeNil()),
				HaveField("Status", metav1.ConditionTrue),
				HaveField("Message", ContainSubstring("waits for a person because "+why))))
		}).Should(Succeed())
		Expect(gitFake.PullRequests(ns, unit)[0].Merged).To(BeFalse())
	}
	merges := func() {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, name).Status.Phase).To(Equal(factoryv1beta1.TaskMerged))
		}).Should(Succeed())
	}

	It("holds a Task made by hand to the app's rules, until a person approves it", func() {
		rule(person)
		head := reviewed("reviewer", nil)
		waits(everyChange)
		gitFake.AddReview(ns, unit, gitFake.PullRequests(ns, unit)[0].Number,
			fake.Review{User: "ada", Event: ports.ReviewApprove, Commit: head})
		merges()
		Expect(getTask(Default, ns, name).Status.Approval).To(HaveField("ApprovedBy", "ada"))
	})

	It("holds a Task made by hand to its Unit's Crew's own rules", func() {
		mustCreate(crewWith(unit, person))
		reviewed("reviewer", nil)
		waits(everyChange)
	})

	It("merges a Task made by hand where the Crew's own rules leave it to the reviewer, whatever the app's say", func() {
		rule(person)
		mustCreate(crewWith(unit, reviewer))
		reviewed("reviewer", nil)
		merges()
	})

	It("holds the Tasks of a Crew without rules to the app's, also of one the app didn't make", func() {
		rule(person)
		mustCreate(crewWith("second", nil))
		reviewed("reviewer", map[string]string{LabelCrew: "second"})
		waits(everyChange)
	})

	It("holds a Task whose label names the Crew of another Unit to its own Unit's rules", func() {
		rule(person)
		other := newCrewOf(ns, "cart-api")
		other.Spec.Approval = reviewer
		mustCreate(other)
		reviewed("reviewer", map[string]string{LabelCrew: "cart-api"})
		waits(everyChange)
	})

	It("holds a Task whose Crew is gone to the app's rules", func() {
		rule(person)
		reviewed("reviewer", map[string]string{LabelCrew: "gone"})
		waits(everyChange)
	})

	It("merges a Task made by hand on the Crew's reviewer where nobody set a rule", func() {
		mustCreate(crewWith(unit, nil))
		reviewed("reviewer", nil)
		merges()
		Expect(getTask(Default, ns, name).Status.Approval).To(BeNil())
	})

	It("holds a Task made by hand that another Agent reviews than the Crew's", func() {
		mustCreate(crewWith(unit, nil))
		reviewed("claude", nil)
		waits("a person started it, and claude reviews it in place of reviewer, the reviewer of Crew orders-api")
	})

	It("holds a Task made by hand that the Crew's verifier doesn't verify", func() {
		crew := crewWith(unit, nil)
		crew.Spec.Verifier = &factoryv1beta1.LocalRef{Name: "claude"}
		mustCreate(crew)
		reviewed("reviewer", nil)
		waits("a person started it, and claude, the verifier of Crew orders-api, doesn't verify it")
	})

	It("holds a change of a split's new part to what the old part's Crew had, until that is taken away", func() {
		crew := crewWith(unit, reviewer)
		crew.Spec.InheritedApproval = []factoryv1beta1.InheritedApproval{{Crew: "shop", Approval: person}}
		mustCreate(crew)
		reviewed("reviewer", map[string]string{LabelCrew: unit})
		waits(everyChange + ", by the rules of Crew shop, which this part was split from")
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, unit), crew)).To(Succeed())
			g.Expect(patch(crew, func() { crew.Spec.InheritedApproval = nil })).To(Succeed())
		}).Should(Succeed())
		merges()
	})

	It("leaves the Crew's cost cap and pause to the Crew's own Tasks", func() {
		crew := crewWith(unit, person)
		crew.Spec.TaskBudgetUSD, crew.Spec.Paused, crew.Spec.PauseRuns = 1, true, true
		mustCreate(crew)
		reviewed("reviewer", nil)
		waits(everyChange)
	})
})
