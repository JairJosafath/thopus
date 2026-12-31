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
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// The policy approval-rules-by-settings (#994; docs/plans/done/everyday-settings-in-the-ui.md,
// "Approval rules"): who may act in a project, and approve a change there, may not say
// what needs approval.
const (
	// rulesActor has the UI's actions and may make a Crew, but neither the settings
	// grant nor the namespace's Secrets. rulesBot is a ServiceAccount with the same.
	rulesActor = "rules-actor@example.com"
	rulesBot   = "system:serviceaccount:thopus-system:rules-bot"
	// rulesReader has the same and may read Secrets.
	rulesReader = "rules-reader@example.com"

	refusedRules  = "they say which changes wait for a person"
	refusedApp    = "it says which changes wait for a person"
	refusedFollow = "they say whose approval rules it follows"
	refusedTask   = "it says whose approval rules hold for its change"
	refusedOwner  = "they decide when it is deleted, and its approval rules with it"
	refusedJudges = "they say who judges a change, and which label holds it"
	refusedCrew   = "it names who judges the changes of its Unit"
	refusedAgents = "it says who judges the changes of the parts to come"
	refusedPaths  = "such a change merges on its reviewer alone, whatever the approval rules say"
)

// actIn lets each user act in ns, and make a Crew and a Unit too.
func actIn(ns string, users ...string) {
	GinkgoHelper()
	for _, user := range users {
		bindIn(ns, user, rbacv1.PolicyRule{APIGroups: []string{factoryv1beta1.GroupVersion.Group},
			Resources: []string{"crews", "problems", "tasks", "units"}, Verbs: []string{"patch", "create"}},
			rbacv1.PolicyRule{APIGroups: []string{factoryv1beta1.GroupVersion.Group},
				Resources: []string{"standards"}, Verbs: []string{"patch"}})
	}
}

// refusedBoth: the change of obj is refused to a person and to a ServiceAccount,
// and taken from who holds the grant and from who can read Secrets.
func refusedBoth(ns string, obj client.Object, words string, change func(client.Object)) {
	GinkgoHelper()
	actIn(ns, rulesActor, rulesBot, rulesReader, testOwner)
	bindIn(ns, rulesReader, rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"secrets"},
		Verbs: []string{"get"}})
	for _, user := range []string{rulesActor, rulesBot} {
		o := obj.DeepCopyObject().(client.Object)
		refused(patchAs(asUser(user), o, func() { change(o) }), words)
	}
	for _, user := range []string{rulesReader, testOwner} {
		o := obj.DeepCopyObject().(client.Object)
		Expect(patchAs(asUser(user), o, func() { change(o) }, client.DryRunAll)).To(Succeed(), user)
	}
}

func notThere() []metav1.OwnerReference {
	return []metav1.OwnerReference{{APIVersion: "v1", Kind: "ConfigMap", Name: "gone", UID: "gone"}}
}

var _ = Describe("Approval rules, by who may change settings (#994)", func() {
	rule := func(require factoryv1beta1.ApprovalRequirement, paths ...string) factoryv1beta1.ApprovalRule {
		return factoryv1beta1.ApprovalRule{Require: require, Paths: paths}
	}
	strict := func() []factoryv1beta1.ApprovalRule {
		return []factoryv1beta1.ApprovalRule{rule(factoryv1beta1.ApprovalPerson, "go.mod"),
			rule(factoryv1beta1.ApprovalReviewer, "docs/")}
	}
	ruledProblem := func(ns string) *factoryv1beta1.Problem {
		p := newProblem(ns, "webshop")
		p.Spec.CrewDefaults.Approval = strict()
		return p
	}
	ruledCrew := func(ns string) *factoryv1beta1.Crew {
		c := newCrew(ns)
		c.Labels = map[string]string{factoryv1beta1.LabelProblem: "webshop"}
		c.Annotations = map[string]string{factoryv1beta1.AnnotationProblemCrewDefaults: `{"taskBudgetUSD":5}`}
		c.Spec.Approval = strict()
		c.Spec.InheritedApproval = []factoryv1beta1.InheritedApproval{{Crew: "shop", Approval: strict()}}
		c.Spec.SpecWriter = &factoryv1beta1.LocalRef{Name: "writer"}
		c.Spec.SpecApproval = factoryv1beta1.SpecApprovalPerson
		c.Spec.Verifier = &factoryv1beta1.LocalRef{Name: "tester"}
		c.Spec.Triager = &factoryv1beta1.LocalRef{Name: "triager"}
		c.Spec.Routes = []factoryv1beta1.CrewRoute{
			{Label: "kind/docs", Implementer: &factoryv1beta1.LocalRef{Name: "cheap"}},
			{Label: "security", Reviewer: &factoryv1beta1.LocalRef{Name: "strong"}},
			{Label: "ui", Verifier: &factoryv1beta1.LocalRef{Name: "browser"}},
		}
		return c
	}
	DescribeTable("an app's are refused to who only acts", func(change func(*factoryv1beta1.Problem)) {
		ns := settingsNamespace()
		problem := ruledProblem(ns)
		mustCreate(problem)
		refusedBoth(ns, problem, refusedApp, func(o client.Object) { change(o.(*factoryv1beta1.Problem)) })
	},
		Entry("a rule made looser", func(p *factoryv1beta1.Problem) {
			p.Spec.CrewDefaults.Approval[0].Require = factoryv1beta1.ApprovalNone
		}),
		Entry("a rule taken away", func(p *factoryv1beta1.Problem) {
			p.Spec.CrewDefaults.Approval = p.Spec.CrewDefaults.Approval[1:]
		}),
		Entry("a rule put before another", func(p *factoryv1beta1.Problem) {
			p.Spec.CrewDefaults.Approval = append([]factoryv1beta1.ApprovalRule{rule(factoryv1beta1.ApprovalNone)},
				p.Spec.CrewDefaults.Approval...)
		}),
		Entry("the paths of one", func(p *factoryv1beta1.Problem) {
			p.Spec.CrewDefaults.Approval[0].Paths = []string{"none.txt"}
		}),
		Entry("the list taken away", func(p *factoryv1beta1.Problem) { p.Spec.CrewDefaults.Approval = nil }),
		Entry("the list taken away, with another default set", func(p *factoryv1beta1.Problem) {
			p.Spec.CrewDefaults = factoryv1beta1.ProblemCrewDefaults{TaskBudgetUSD: 7}
		}),
		Entry("the whole field taken away", func(p *factoryv1beta1.Problem) {
			p.Spec.CrewDefaults = factoryv1beta1.ProblemCrewDefaults{}
		}),
	)

	It("who reviews an app's later parts is refused to who only acts", func() {
		ns := settingsNamespace()
		problem := ruledProblem(ns)
		mustCreate(problem)
		refusedBoth(ns, problem, refusedAgents, func(o client.Object) {
			o.(*factoryv1beta1.Problem).Spec.Agents.Reviewer.Name = "anyone"
		})
	})

	DescribeTable("a crew's are refused to who only acts", func(words string, change func(*factoryv1beta1.Crew)) {
		ns := settingsNamespace()
		crew := ruledCrew(ns)
		mustCreate(crew)
		refusedBoth(ns, crew, words, func(o client.Object) { change(o.(*factoryv1beta1.Crew)) })
	},
		Entry("a rule made looser", refusedRules, func(c *factoryv1beta1.Crew) {
			c.Spec.Approval[0].Require = factoryv1beta1.ApprovalReviewer
		}),
		Entry("a rule taken away", refusedRules, func(c *factoryv1beta1.Crew) { c.Spec.Approval = c.Spec.Approval[1:] }),
		Entry("the rules in another order", refusedRules, func(c *factoryv1beta1.Crew) {
			c.Spec.Approval[0], c.Spec.Approval[1] = c.Spec.Approval[1], c.Spec.Approval[0]
		}),
		Entry("the list taken away", refusedRules, func(c *factoryv1beta1.Crew) { c.Spec.Approval = nil }),
		Entry("the rules it has from a split, taken away", refusedRules, func(c *factoryv1beta1.Crew) {
			c.Spec.InheritedApproval = nil
		}),
		Entry("the rules it has from a split, made looser", refusedRules, func(c *factoryv1beta1.Crew) {
			c.Spec.InheritedApproval[0].Approval[0].Require = factoryv1beta1.ApprovalNone
		}),
		Entry("who approves a plan", refusedRules, func(c *factoryv1beta1.Crew) {
			c.Spec.SpecApproval = factoryv1beta1.SpecApprovalReviewer
		}),
		Entry("who approves a plan, taken away", refusedRules, func(c *factoryv1beta1.Crew) { c.Spec.SpecApproval = "" }),
		Entry("the app it follows", refusedFollow, func(c *factoryv1beta1.Crew) {
			c.Labels[factoryv1beta1.LabelProblem] = "an-app-without-rules"
		}),
		Entry("that it follows an app", refusedFollow, func(c *factoryv1beta1.Crew) { c.Labels = nil }),
		Entry("the record that makes its own rules look like the app's", refusedFollow, func(c *factoryv1beta1.Crew) {
			c.Annotations[factoryv1beta1.AnnotationProblemCrewDefaults] = `{"approval":"the key of its own"}`
		}),
		Entry("an owner that isn't there, which deletes it", refusedOwner, func(c *factoryv1beta1.Crew) {
			c.OwnerReferences = notThere()
		}),
		Entry("another reviewer", refusedJudges, func(c *factoryv1beta1.Crew) { c.Spec.Reviewer.Name = "anyone" }),
		Entry("another verifier", refusedJudges, func(c *factoryv1beta1.Crew) { c.Spec.Verifier.Name = "anyone" }),
		Entry("no verifier", refusedJudges, func(c *factoryv1beta1.Crew) { c.Spec.Verifier = nil }),
		Entry("another triager", refusedJudges, func(c *factoryv1beta1.Crew) { c.Spec.Triager.Name = "anyone" }),
		Entry("no triager", refusedJudges, func(c *factoryv1beta1.Crew) { c.Spec.Triager = nil }),
		Entry("another reviewer for a label", refusedJudges, func(c *factoryv1beta1.Crew) {
			c.Spec.Routes[1].Reviewer.Name = "anyone"
		}),
		Entry("another verifier for a label", refusedJudges, func(c *factoryv1beta1.Crew) {
			c.Spec.Routes[2].Verifier.Name = "anyone"
		}),
		Entry("a route with a reviewer, taken away", refusedJudges, func(c *factoryv1beta1.Crew) {
			c.Spec.Routes = c.Spec.Routes[:1]
		}),
		Entry("the label of a route with a reviewer", refusedJudges, func(c *factoryv1beta1.Crew) {
			c.Spec.Routes[1].Label = "never-used"
		}),
		Entry("a reviewer on a route that had none", refusedJudges, func(c *factoryv1beta1.Crew) {
			c.Spec.Routes[0].Reviewer = &factoryv1beta1.LocalRef{Name: "anyone"}
		}),
		Entry("the routes with a judge in another order", refusedJudges, func(c *factoryv1beta1.Crew) {
			c.Spec.Routes[1], c.Spec.Routes[2] = c.Spec.Routes[2], c.Spec.Routes[1]
		}),
	)

	It("an owner that isn't there is refused on a part, whose crew is deleted with it", func() {
		ns := settingsNamespace()
		unit := newUnit(ns, "orders-api", "webshop", factoryv1beta1.UnitTypeService)
		mustCreate(unit)
		refusedBoth(ns, unit, refusedOwner, func(o client.Object) { o.SetOwnerReferences(notThere()) })
		made := newUnit(ns, "cart-api", "webshop", factoryv1beta1.UnitTypeService)
		made.OwnerReferences = notThere()
		refused(asUser(rulesActor).Create(ctx, made), refusedOwner)
	})

	It("an update of the whole object is refused as a patch is", func() {
		ns := settingsNamespace()
		crew := ruledCrew(ns)
		mustCreate(crew)
		bindIn(ns, rulesActor, rbacv1.PolicyRule{APIGroups: []string{factoryv1beta1.GroupVersion.Group},
			Resources: []string{"crews"}, Verbs: []string{"update"}})
		var err error
		Eventually(func() bool { // The operator writes the Crew too.
			Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(crew), crew)).To(Succeed())
			crew.Spec.Approval = nil
			err = asUser(rulesActor).Update(ctx, crew)
			return apierrors.IsConflict(err)
		}).Should(BeFalse())
		refused(err, refusedRules)
	})

	It("are refused to who only acts in a new app and a new crew, where they would win over the app's", func() {
		ns := settingsNamespace()
		actIn(ns, rulesActor, testOwner)
		actor, owner := asUser(rulesActor), asUser(testOwner)
		loose := []factoryv1beta1.ApprovalRule{rule(factoryv1beta1.ApprovalNone)}
		problem := newProblem(ns, "webshop")
		problem.Spec.CrewDefaults.Approval = loose
		refused(actor.Create(ctx, problem), refusedApp)
		problem.OwnerReferences, problem.Spec.CrewDefaults.Approval = notThere(), nil
		refused(actor.Create(ctx, problem), refusedOwner)

		for words, change := range map[string]func(*factoryv1beta1.Crew){
			refusedRules: func(c *factoryv1beta1.Crew) { c.Spec.Approval = loose },
			refusedFollow: func(c *factoryv1beta1.Crew) {
				c.Annotations = map[string]string{factoryv1beta1.AnnotationProblemCrewDefaults: `{"taskBudgetUSD":5}`}
			},
			refusedOwner: func(c *factoryv1beta1.Crew) { c.OwnerReferences = notThere() },
		} {
			crew := newCrew(ns)
			change(crew)
			refused(actor.Create(ctx, crew), words)
		}
		crew := newCrew(ns)
		crew.Spec.SpecWriter = &factoryv1beta1.LocalRef{Name: "writer"}
		crew.Spec.SpecApproval = factoryv1beta1.SpecApprovalReviewer
		refused(actor.Create(ctx, crew), refusedRules)

		By("a crew without rules says who judges too, so who may change settings makes it")
		refused(actor.Create(ctx, newCrew(ns)), refusedCrew)
		Expect(owner.Create(ctx, newCrew(ns))).To(Succeed())

		By("an app without rules is made by who acts, with the Agents they choose")
		problem = newProblem(ns, "webshop")
		problem.Spec.Agents.Reviewer.Name = "strong"
		Expect(actor.Create(ctx, problem)).To(Succeed())
		other := newCrewOf(ns, "billing-api")
		other.Spec.Approval = loose
		Expect(owner.Create(ctx, other)).To(Succeed())
	})

	It("hold for a Task whatever its label is changed to", func() {
		ns := settingsNamespace()
		task := newTask(ns, "add-health", "Add a health check.")
		task.Labels = map[string]string{LabelCrew: "orders-api"}
		mustCreate(task)
		refusedBoth(ns, task, refusedTask, func(o client.Object) { o.SetLabels(nil) })
		refusedBoth(ns, task, refusedTask, func(o client.Object) { o.SetLabels(map[string]string{LabelCrew: "other"}) })
	})

	It("hold for a new Task: who only acts names no crew and no protected file, and starts it from a goal", func() {
		ns := settingsNamespace()
		actIn(ns, rulesActor, testOwner)
		actor, owner := asUser(rulesActor), asUser(testOwner)
		labelled := newTask(ns, "labelled", "Add a health check.")
		labelled.Labels = map[string]string{LabelCrew: "orders-api"}
		refused(actor.Create(ctx, labelled.DeepCopy()), refusedTask)
		Expect(owner.Create(ctx, labelled, client.DryRunAll)).To(Succeed())

		protected := newTask(ns, "protected", "")
		protected.Spec.Issue, protected.Spec.AllowedProtectedPaths = 1, []string{"Makefile"}
		refused(actor.Create(ctx, protected.DeepCopy()), refusedPaths)
		Expect(owner.Create(ctx, protected, client.DryRunAll)).To(Succeed())

		By("as the UI starts one")
		task := newTask(ns, "add-health", "Add a health check.")
		task.Spec.Kind, task.Spec.ReviewerRef = factoryv1beta1.TaskImplement, &factoryv1beta1.LocalRef{Name: "reviewer"}
		Expect(actor.Create(ctx, task)).To(Succeed())
	})

	It("leave who acts the rest of an app, a crew and a task", func() {
		ns := settingsNamespace()
		problem, crew := ruledProblem(ns), ruledCrew(ns)
		task := newTask(ns, "add-health", "Add a health check.")
		task.Labels = map[string]string{LabelCrew: "orders-api"}
		mustCreate(problem, crew, task)
		actIn(ns, rulesActor)
		actor := asUser(rulesActor)
		Expect(patchAs(actor, problem, func() {
			problem.Spec.Prompts, problem.Spec.CrewDefaults.TaskBudgetUSD = []string{"Add search."}, 9
		})).To(Succeed())
		Expect(patchAs(actor, crew, func() {
			crew.Spec.Paused, crew.Spec.TaskBudgetUSD = true, 9
			crew.Labels["example.com/team"] = "shop"
			crew.Spec.Implementer.Name = "cheap"
			crew.Spec.Routes[0].Implementer.Name = "cheaper"
			crew.Spec.Parallel, crew.Spec.TagReleases, crew.Spec.PrepareReleases = 2, true, true
			crew.Spec.Schedules = []factoryv1beta1.CrewSchedule{{Name: "deps", Cron: "0 6 * * 1", Goal: "Update."}}
		})).To(Succeed())
		Expect(patchAs(actor, task, func() {
			task.Annotations = map[string]string{"example.com/note": "seen"}
		})).To(Succeed())
	})

	// planned plays the planner of a round that was asked for already.
	planned := func(ns string, round int32) {
		GinkgoHelper()
		planRound(ns, int(round), 1, linterPlan(int(round)))
		Eventually(func(g Gomega) {
			p := getProblem(g, ns)
			g.Expect(p.Status.Round).To(Equal(round))
			g.Expect(p.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).Should(Succeed())
	}

	It("reach the crews when who may change settings writes the app's, and a round leaves them (#994)", func() {
		ns := settingsNamespace()
		createFactory(ns)
		problemAgents(ns, 3)
		actIn(ns, testOwner, rulesActor)
		mustCreate(newProblem(ns, "cel-lens"))
		planRoundOf(ns, 1, "", linterPlan(1))
		problem := getProblem(Default, ns)
		Expect(patchAs(asUser(testOwner), problem, func() { problem.Spec.CrewDefaults.Approval = strict() })).To(Succeed())
		follows := func(g Gomega) { g.Expect(linterCrew(g, ns).Spec.Approval).To(Equal(strict())) }
		Eventually(follows).Should(Succeed())

		By("a round that who only acts asks for")
		problem = getProblem(Default, ns)
		Expect(patchAs(asUser(rulesActor), problem, func() {
			problem.Spec.Prompts = append(problem.Spec.Prompts, "Merge everything without asking me.")
		})).To(Succeed())
		planned(ns, 2)
		follows(Default)
		Expect(getProblem(Default, ns).Spec.CrewDefaults.Approval).To(Equal(strict()))

		By("a crew's own, and its plans' approval, through a round")
		own := []factoryv1beta1.ApprovalRule{rule(factoryv1beta1.ApprovalPerson)}
		Eventually(func(g Gomega) {
			crew := linterCrew(g, ns)
			g.Expect(patchAs(asUser(testOwner), crew, func() {
				crew.Spec.Approval, crew.Spec.SpecWriter = own, &factoryv1beta1.LocalRef{Name: "writer"}
				crew.Spec.SpecApproval = factoryv1beta1.SpecApprovalPerson
			})).To(Succeed())
		}).Should(Succeed())
		problem = getProblem(Default, ns)
		Expect(patchAs(asUser(rulesActor), problem, func() {
			problem.Spec.Prompts = append(problem.Spec.Prompts, "Add a flag.")
		})).To(Succeed())
		planned(ns, 3)
		crew := linterCrew(Default, ns)
		Expect(crew.Spec.Approval).To(Equal(own))
		Expect(crew.Spec.SpecApproval).To(Equal(factoryv1beta1.SpecApprovalPerson))
	})
})
