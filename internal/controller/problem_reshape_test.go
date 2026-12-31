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
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports/fake"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// webshopUnit is a Unit of the webshop in folder name of repository cel-lens.
func webshopUnit(name string) string {
	return fmt.Sprintf(`---
apiVersion: factory.thopus.io/v1beta1
kind: Unit
metadata:
  name: %s
spec:
  type: service
  gitProviderRef: {name: forge}
  frameworkRef: {name: python-fastapi}
  standardRef: {name: python-strict}
  computeRef: {name: small}
  deploymentRef: {name: k8s-manifests}
  place: {repository: cel-lens, path: %s}
`, name, name)
}

// reshapeIssueFile is a ready issue, after the issues it names.
func reshapeIssueFile(title, after string) []byte {
	front := "title: " + title + "\nlabels: [kind/chore]\n"
	if after != "" {
		front += "after: [" + after + "]\n"
	}
	return []byte("---\n" + front + "---\n## Goal\n\n" + title + ".\n\n## Acceptance criteria\n\n- [ ] " + title + "\n")
}

const splitPayments = `reshapes:
  - split: shop
    into: payments
    why: Payments change on their own and keep card data apart from the shop.
`

// The planner's plans for the webshop's rounds.
func webshopPlan(choice string) scaffold.Tree {
	return scaffold.Tree{
		model.PlanModelFile:   {Data: []byte(webshopUnit("shop"))},
		model.PlanChoicesFile: {Data: []byte("- " + choice + "\n")},
	}
}

// webshopFiles are main's files of repository cel-lens under prefix.
func webshopFiles(ns, prefix string) map[string]string {
	out := map[string]string{}
	for path, f := range gitFake.MainFiles(ns, "cel-lens") {
		if strings.HasPrefix(path, prefix) {
			out[path] = string(f.Data)
		}
	}
	return out
}

// Reshaping a Problem (docs/plans/done/ontology.md, step 5; #503).
var _ = Describe("Problem reshape", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("splits a one-unit webshop into two units through issues, the operator writing no code (#503)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		problem.Spec.Autopilot = model.AutopilotAsk
		problem.Spec.Layout = factoryv1beta1.LayoutMonorepo
		mustCreate(newStandard(ns, "python-strict", "python-fastapi"), problem)

		By("round 1 making one Unit, shop, in folder shop of repository cel-lens")
		planRoundOf(ns, 1, "", webshopPlan("One Unit sells and charges"))
		eventuallyUnit(ns, "shop", factoryv1beta1.UnitReady)
		// The shop's agents wrote its payment code.
		gitFake.CommitToMain(ns, "cel-lens", scaffold.Tree{
			"shop/app/payments.py": {Data: []byte("def charge(order):\n    return order.total\n")}})
		shopBefore := webshopFiles(ns, "shop/")

		By("a person giving the shop's crew rules of its own")
		own := []factoryv1beta1.ApprovalRule{{Paths: []string{"shop/app/"}, Require: factoryv1beta1.ApprovalPerson}}
		var crew factoryv1beta1.Crew
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "shop"), &crew)).To(Succeed())
			g.Expect(patch(&crew, func() { crew.Spec.Approval = own })).To(Succeed())
		}).Should(Succeed())

		By("round 2 proposing the split, which waits for the person under Ask")
		proposal := webshopPlan("Payments are better on their own; asked the person")
		proposal[model.PlanReshapeFile] = scaffold.File{Data: []byte(splitPayments)}
		planRoundOf(ns, 2, "Payments get a team of their own.", proposal)
		Eventually(func(g Gomega) {
			p := getProblem(g, ns)
			g.Expect(p.Status.Reshapes).To(HaveLen(1))
			g.Expect(p.Status.Reshapes[0]).To(And(
				HaveField("Kind", model.ReshapeSplit), HaveField("Unit", "shop"), HaveField("Into", "payments"),
				HaveField("Round", int32(2)), HaveField("Phase", model.ReshapeWaiting)))
			g.Expect(p.Status.NeedsYou).To(ContainElement(And(HaveField("Kind", model.AttentionReshape),
				HaveField("Question", ContainSubstring("split Unit shop, making Unit payments")),
				HaveField("Why", ContainSubstring("keep card data apart")))))
		}).Should(Succeed())
		err := k8sClient.Get(ctx, key(ns, "payments"), &factoryv1beta1.Unit{})
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "a waiting split makes no Unit")
		Expect(string(gitFake.MainFiles(ns, problemRepo)[model.WorkspaceReshapesFile].Data)).To(
			And(ContainSubstring("split: shop"), ContainSubstring("phase: Waiting")))

		By("round 3, whose prompt says yes, carrying it out by a new Unit and two issues")
		split := webshopPlan("Split payments out of the shop, as the person said")
		split[model.PlanModelFile] = scaffold.File{Data: []byte(webshopUnit("shop") + webshopUnit("payments"))}
		split[model.PlanReshapeFile] = scaffold.File{Data: []byte(splitPayments)}
		split["plan/issues/01-payments.md"] = scaffold.File{
			Data: reshapeIssueFile("Bring the payment code over from shop/app/payments.py", "")}
		split["plan/issues/02-shop.md"] = scaffold.File{
			Data: reshapeIssueFile("Take out the payment code payments now holds", "1")}
		planRoundOf(ns, 3, "Yes, split payments out.", split)

		payments := eventuallyUnit(ns, "payments", factoryv1beta1.UnitReady)
		Expect(payments.Spec.Place).To(Equal(&factoryv1beta1.UnitPlace{Repository: "cel-lens", Path: "payments"}))
		Expect(payments.Spec.Reshape).To(Equal(&factoryv1beta1.UnitReshape{Round: 3, Kind: model.ReshapeSplit,
			From: factoryv1beta1.UnitReshapeSource{Unit: "shop", Repository: "cel-lens", Path: "shop",
				RepositoryURL: payments.Status.RepositoryURL}}), "the split's part comes from shop's folder")
		p := getProblem(Default, ns)
		Expect(p.Status.Reshapes).To(ConsistOf(And(HaveField("Phase", model.ReshapeCarrying),
			HaveField("Round", int32(3)), HaveField("Issues", []int32{1, 2}))))
		Expect(p.Status.NeedsYou).NotTo(ContainElement(HaveField("Kind", model.AttentionReshape)))

		By("giving the new part's crew the shop's own rules, beside the app's")
		var made factoryv1beta1.Crew
		Eventually(func(g Gomega) { g.Expect(k8sClient.Get(ctx, key(ns, "payments"), &made)).To(Succeed()) }).Should(Succeed())
		Expect(made.Spec.Approval).To(BeEmpty())
		Expect(made.Spec.InheritedApproval).To(Equal([]factoryv1beta1.InheritedApproval{{Crew: "shop", Approval: own}}))

		By("filing the code's move as issues, the take-out after the bring-in")
		issues := gitFake.OpenIssues(ns, "cel-lens")
		bringIn := slices.IndexFunc(issues, func(i fake.Issue) bool { return strings.HasPrefix(i.Title, "Bring") })
		takeOut := slices.IndexFunc(issues, func(i fake.Issue) bool { return strings.HasPrefix(i.Title, "Take out") })
		Expect(bringIn).To(BeNumerically(">=", 0))
		Expect(takeOut).To(BeNumerically(">=", 0))
		Expect(issues[bringIn].FiledLabels).To(ContainElement("unit/payments"))
		Expect(issues[takeOut].FiledLabels).To(ContainElement("unit/shop"))
		Expect(issues[takeOut].Blockers).To(ContainElement(fmt.Sprintf("#%d", issues[bringIn].Number)))

		By("leaving the shop's code to the agents: the operator wrote nothing under shop/")
		Expect(webshopFiles(ns, "shop/")).To(Equal(shopBefore))
		Expect(webshopFiles(ns, "payments/")).NotTo(HaveKey("payments/app/payments.py"))

		By("telling the new Unit's agents where its part is")
		var unit factoryv1beta1.Unit
		Expect(k8sClient.Get(ctx, key(ns, "payments"), &unit)).To(Succeed())
		Expect(unitContext(ctx, k8sClient, &unit).Text()).To(ContainSubstring(
			"split out of Unit shop, whose code is in shop/ of this repository"))

		By("ending the split once the agents' issues are closed")
		for _, i := range []int{bringIn, takeOut} {
			Expect(gitFake.CloseIssueByHand(ns, "cel-lens", issues[i].Number)).To(Succeed())
		}
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Reshapes).To(ConsistOf(HaveField("Phase", model.ReshapeDone)))
			var u factoryv1beta1.Unit
			g.Expect(k8sClient.Get(ctx, key(ns, "payments"), &u)).To(Succeed())
			g.Expect(u.Spec.Reshape).To(BeNil())
		}).Should(Succeed())
		Expect(webshopFiles(ns, "shop/")).To(Equal(shopBefore), "still nothing written by the operator")
	})

	It("merges a Unit into another under autopilot On, and deletes it once its issues are closed (#503)", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		problem.Spec.Autopilot = model.AutopilotOn
		problem.Spec.Layout = factoryv1beta1.LayoutMonorepo
		mustCreate(newStandard(ns, "python-strict", "python-fastapi"), problem)
		two := webshopPlan("A shop and its payments")
		two[model.PlanModelFile] = scaffold.File{Data: []byte(webshopUnit("shop") + webshopUnit("payments"))}
		planRoundOf(ns, 1, "", apart(two, "payments"))
		eventuallyUnit(ns, "payments", factoryv1beta1.UnitReady)

		By("a person giving the crew of payments rules of its own")
		rules := func(path string) []factoryv1beta1.ApprovalRule {
			return []factoryv1beta1.ApprovalRule{{Paths: []string{path}, Require: factoryv1beta1.ApprovalPerson}}
		}
		setRules := func(path string) {
			GinkgoHelper()
			var crew factoryv1beta1.Crew
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, key(ns, "payments"), &crew)).To(Succeed())
				g.Expect(patch(&crew, func() { crew.Spec.Approval = rules(path) })).To(Succeed())
			}).Should(Succeed())
		}
		inherited := func(g Gomega) []factoryv1beta1.InheritedApproval {
			var kept factoryv1beta1.Crew
			g.Expect(k8sClient.Get(ctx, key(ns, "shop"), &kept)).To(Succeed())
			g.Expect(kept.Spec.Approval).To(BeEmpty())
			return kept.Spec.InheritedApproval
		}
		setRules("payments/")

		By("a round merging payments into the shop, which goes ahead at once")
		merge := webshopPlan("Payments are a few lines of the shop")
		merge[model.PlanReshapeFile] = scaffold.File{Data: []byte("reshapes:\n  - merge: payments\n    into: shop\n" +
			"    why: Payments are a few lines of the shop's code.\n")}
		merge["plan/issues/01-shop.md"] = scaffold.File{Data: reshapeIssueFile("Bring the payment code into shop/", "")}
		merge["plan/issues/02-payments.md"] = scaffold.File{Data: reshapeIssueFile("Take out the code shop took", "1")}
		planRoundOf(ns, 2, "Fold payments into the shop.", merge)
		Expect(getProblem(Default, ns).Status.Reshapes).To(ConsistOf(And(HaveField("Kind", model.ReshapeMerge),
			HaveField("Phase", model.ReshapeCarrying))))
		shop := eventuallyUnit(ns, "shop", factoryv1beta1.UnitReady)
		Expect(shop.Spec.Reshape).To(HaveField("From.Unit", "payments"))
		eventuallyUnit(ns, "payments", factoryv1beta1.UnitReady)

		By("giving the shop's crew those rules before any code comes over")
		first := factoryv1beta1.InheritedApproval{Crew: "payments", Approval: rules("payments/")}
		Expect(inherited(Default)).To(Equal([]factoryv1beta1.InheritedApproval{first}))
		setRules("shop/pay/")

		By("deleting payments once the agents' issues are closed")
		for _, i := range gitFake.OpenIssues(ns, "cel-lens") {
			Expect(gitFake.CloseIssueByHand(ns, "cel-lens", i.Number)).To(Succeed())
		}
		Eventually(func(g Gomega) {
			g.Expect(getProblem(g, ns).Status.Reshapes).To(ConsistOf(HaveField("Phase", model.ReshapeDone)))
			err := k8sClient.Get(ctx, key(ns, "payments"), &factoryv1beta1.Unit{})
			g.Expect(apierrors.IsNotFound(err)).To(BeTrue())
		}).Should(Succeed())
		Expect(inherited(Default)).To(Equal([]factoryv1beta1.InheritedApproval{first,
			{Crew: "payments", Approval: rules("shop/pay/")}}), "and those set since, each once")
		Expect(gitFake.MainFiles(ns, "cel-lens")).To(HaveKey("payments/.thopus.yaml"),
			"the repository is kept, its folder the agents' to empty")
	})

	It("keeps the app's rules for the code of a merged Unit whose Crew followed them", func() {
		createFactory(ns)
		problemAgents(ns, 3)
		problem := newProblem(ns, "cel-lens")
		problem.Spec.Autopilot = model.AutopilotOn
		problem.Spec.Layout = factoryv1beta1.LayoutMonorepo
		apps := []factoryv1beta1.ApprovalRule{{Paths: []string{"pay/"}, Require: factoryv1beta1.ApprovalPerson}}
		problem.Spec.CrewDefaults.Approval = apps
		mustCreate(newStandard(ns, "python-strict", "python-fastapi"), problem)
		two := webshopPlan("A shop and its payments")
		two[model.PlanModelFile] = scaffold.File{Data: []byte(webshopUnit("shop") + webshopUnit("payments"))}
		planRoundOf(ns, 1, "", apart(two, "payments"))
		eventuallyUnit(ns, "payments", factoryv1beta1.UnitReady)
		var shop factoryv1beta1.Crew
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "shop"), &shop)).To(Succeed())
			g.Expect(patch(&shop, func() {
				shop.Spec.Approval = []factoryv1beta1.ApprovalRule{{Require: factoryv1beta1.ApprovalReviewer}}
			})).To(Succeed())
		}).Should(Succeed())

		merge := webshopPlan("Payments are a few lines of the shop")
		merge[model.PlanReshapeFile] = scaffold.File{Data: []byte("reshapes:\n  - merge: payments\n    into: shop\n" +
			"    why: Payments are a few lines of the shop's code.\n")}
		merge["plan/issues/01-shop.md"] = scaffold.File{Data: reshapeIssueFile("Bring the payment code into shop/", "")}
		merge["plan/issues/02-payments.md"] = scaffold.File{Data: reshapeIssueFile("Take out the code shop took", "1")}
		planRoundOf(ns, 2, "Fold payments into the shop.", merge)
		Expect(k8sClient.Get(ctx, key(ns, "shop"), &shop)).To(Succeed())
		Expect(shop.Spec.InheritedApproval).To(Equal([]factoryv1beta1.InheritedApproval{{Crew: "payments", Approval: apps}}))
	})

	It("refuses a Unit's place changed without a move", func() {
		createFactory(ns)
		unit := newPlacedUnit(ns, "orders-api", "shop", "orders")
		mustCreate(newHandProblem(ns, "webshop-core"), newStandard(ns, "python-strict", "python-fastapi"), unit)
		err := patch(unit, func() { unit.Spec.Place.Path = "store" })
		Expect(err).To(MatchError(ContainSubstring("place is immutable")))

		By("taking a move a round asked for")
		Expect(patch(unit, func() {
			unit.Spec.Place.Path = "store"
			unit.Spec.Reshape = &factoryv1beta1.UnitReshape{Round: 2, Kind: model.ReshapeMove,
				From: factoryv1beta1.UnitReshapeSource{Unit: "orders-api", Repository: "shop", Path: "orders"}}
		})).To(Succeed())

		By("refusing a second change of place in the same round")
		err = patch(unit, func() { unit.Spec.Place.Path = "shop" })
		Expect(err).To(MatchError(ContainSubstring("place is immutable")))
		err = patch(unit, func() { unit.Spec.Reshape.Round = 1 })
		Expect(err).To(MatchError(ContainSubstring("reshape.round can't go back")))
	})

	It("scaffolds a Unit moved to another folder of its shared repository by a pull request", func() {
		createFactory(ns)
		mustCreate(newHandProblem(ns, "webshop-core"), newStandard(ns, "python-strict", "python-fastapi"),
			newPlacedUnit(ns, "orders-api", "shop", "orders"))
		eventuallyUnit(ns, "orders-api", factoryv1beta1.UnitReady)
		mustCreate(newPlacedUnit(ns, "catalog-api", "shop", "catalog"))
		unit := eventuallyUnit(ns, "catalog-api", factoryv1beta1.UnitReady)

		Expect(patch(unit, func() {
			unit.Spec.Place.Path = "store"
			unit.Spec.Reshape = &factoryv1beta1.UnitReshape{Round: 2, Kind: model.ReshapeMove,
				From: factoryv1beta1.UnitReshapeSource{Unit: "catalog-api", Repository: "shop", Path: "catalog"}}
		})).To(Succeed())
		Eventually(func(g Gomega) {
			var u factoryv1beta1.Unit
			g.Expect(k8sClient.Get(ctx, key(ns, "catalog-api"), &u)).To(Succeed())
			g.Expect(u.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
			g.Expect(u.Status.ScaffoldedPlace).To(Equal(&factoryv1beta1.UnitPlace{Repository: "shop", Path: "store"}))
		}).Should(Succeed())
		main := gitFake.MainFiles(ns, "shop")
		Expect(main).To(HaveKey("store/.thopus.yaml"))
		Expect(main).To(HaveKey("catalog/app/main.py"), "the old folder is the agents' to empty")
	})

	It("scaffolds a moved Unit's new place before its issues are filed there", func() {
		createFactory(ns)
		mustCreate(newHandProblem(ns, "webshop-core"), newStandard(ns, "python-strict", "python-fastapi"),
			newPlacedUnit(ns, "orders-api", "shop", "orders"))
		unit := eventuallyUnit(ns, "orders-api", factoryv1beta1.UnitReady)
		Expect(unit.Status.ScaffoldedPlace).To(Equal(&factoryv1beta1.UnitPlace{Repository: "shop", Path: "orders"}))

		Expect(patch(unit, func() {
			unit.Spec.Place = &factoryv1beta1.UnitPlace{Repository: "orders-api"}
			unit.Spec.Reshape = &factoryv1beta1.UnitReshape{Round: 2, Kind: model.ReshapeMove,
				From: factoryv1beta1.UnitReshapeSource{Unit: "orders-api", Repository: "shop", Path: "orders"}}
		})).To(Succeed())
		Eventually(func(g Gomega) {
			var u factoryv1beta1.Unit
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), &u)).To(Succeed())
			g.Expect(u.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
			g.Expect(u.Status.ScaffoldedPlace).To(Equal(&factoryv1beta1.UnitPlace{Repository: "orders-api"}))
			g.Expect(u.Status.RepositoryURL).To(HaveSuffix("/" + ns + "/orders-api"))
		}).Should(Succeed())
		Expect(gitFake.MainFiles(ns, "orders-api")).To(HaveKey(".thopus.yaml"), "the new place is scaffolded")
		Expect(gitFake.MainFiles(ns, "shop")).To(HaveKey("orders/app/main.py"),
			"the old place is the agents' to empty, by an issue")
	})
})
