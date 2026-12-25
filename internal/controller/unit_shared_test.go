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
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// newPlacedUnit is newUnit with the Standard python-strict, in folder path
// of repository repo.
func newPlacedUnit(ns, name, repo, path string) *factoryv1beta1.Unit {
	unit := newUnit(ns, name, "webshop-core", factoryv1beta1.UnitTypeService)
	unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
	unit.Spec.Place = &factoryv1beta1.UnitPlace{Repository: repo, Path: path}
	return unit
}

// eventuallyScaffoldFails waits for ns/name to fail its scaffold with reason,
// and returns the condition's message.
func eventuallyScaffoldFails(ns, name, reason string) string {
	GinkgoHelper()
	var message string
	Eventually(func(g Gomega) {
		var unit factoryv1beta1.Unit
		g.Expect(k8sClient.Get(ctx, key(ns, name), &unit)).To(Succeed())
		g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitFailed))
		cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionScaffolded)
		g.Expect(cond).NotTo(BeNil())
		g.Expect(cond.Reason).To(Equal(reason))
		message = cond.Message
	}).Should(Succeed())
	return message
}

var _ = Describe("Units that share a repository (#270)", func() {
	It("scaffolds the first Unit as the repository's first commit and a later one by a merged pull request", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		standard := newStandard(ns, "python-strict", "python-fastapi")
		standard.Spec.ProtectedPaths = []string{"AGENTS.md", "Makefile"}
		mustCreate(newHandProblem(ns, "webshop-core"), standard, newPlacedUnit(ns, "orders-api", "shop", "orders"))
		orders := eventuallyUnit(ns, "orders-api", factoryv1beta1.UnitReady)
		Expect(orders.Status.RepositoryURL).To(HaveSuffix("/" + ns + "/shop"))

		repo := gitFake.Repo(ns, "shop")
		Expect(repo.Commits).To(HaveLen(1))
		Expect(repo.Files).To(HaveKey("orders/pyproject.toml"))
		Expect(repo.Files).To(HaveKey("orders/app/main.py"))
		Expect(repo.Files).To(HaveKey("orders/deploy/k8s/service.yaml"))
		Expect(repo.Files).To(HaveKey("orders/.thopus.yaml"))
		Expect(repo.Files).To(HaveKey(".devcontainer/devcontainer.json"))
		Expect(string(repo.Files["orders/AGENTS.md"].Data)).To(Equal("Rules for orders-api, checked by python-strict\n"),
			"the Standard's guides are in the Unit's folder (#660)")
		Expect(string(repo.Files["AGENTS.md"].Data)).To(ContainSubstring("in that Unit's folder"),
			"the root's sends an agent there")
		Expect(repo.Files).To(HaveKey("orders/Makefile"), "the Standard's tool files are in the Unit's folder (#659)")
		Expect(repo.Files).NotTo(HaveKey("Makefile"))
		Expect(repo.Files).NotTo(HaveKey("pyproject.toml"))
		Expect(gitFake.Repo(ns, "orders-api").Commits).To(BeEmpty(), "no repository named after the Unit")

		By("a later Unit joining by a pull request the operator merges")
		mustCreate(newPlacedUnit(ns, "catalog-api", "shop", "catalog"))
		catalog := eventuallyUnit(ns, "catalog-api", factoryv1beta1.UnitReady)
		Expect(catalog.Status.ScaffoldedFrom).To(ContainElement("python-strict@v1.0.0"))
		Expect(condition(catalog.Status.Conditions, factoryv1beta1.ConditionScaffolded).Message).
			To(ContainSubstring("Merged the scaffold pull request"))
		Expect(gitFake.ForcedMerges(ns, "shop")).To(HaveLen(1))
		repo = gitFake.Repo(ns, "shop")
		Expect(repo.Commits).To(HaveLen(2))
		Expect(repo.Files).To(HaveKey("catalog/pyproject.toml"))
		Expect(repo.Files).To(HaveKey("orders/pyproject.toml"), "the first Unit's folder stays")
		Expect(string(repo.Files["catalog/AGENTS.md"].Data)).To(Equal("Rules for catalog-api, checked by python-strict\n"),
			"the later Unit's agents read its own guides (#660)")
		root, err := scaffold.ParseIdentity(repo.Files[scaffold.IdentityPath].Data)
		Expect(err).NotTo(HaveOccurred())
		Expect(root.Units).To(Equal([]scaffold.RepositoryUnit{{Name: "catalog-api", Path: "catalog", OwnStandard: true},
			{Name: "orders-api", Path: "orders", OwnStandard: true}}))
		Expect(string(repo.Files[scaffold.SharedMakefilePath].Data)).To(ContainSubstring("UNITS ?= catalog-api orders-api"))
		own, err := scaffold.ParseIdentity(repo.Files["catalog/.thopus.yaml"].Data)
		Expect(err).NotTo(HaveOccurred())
		Expect(own.Unit).To(Equal("catalog-api"))

		By("keeping agents from the Standard's files in each folder")
		paths, err := protectedPaths(ctx, k8sClient, catalog)
		Expect(err).NotTo(HaveOccurred())
		Expect(paths).To(ContainElements("AGENTS.md", "Makefile", "catalog/Makefile", "orders/Makefile"))
		Expect(paths).To(ContainElements("catalog/AGENTS.md", "orders/AGENTS.md", "catalog/docs/agents/",
			"orders/docs/style/"), "the guides, though the Standard doesn't name them all (#660)")

		By("each Unit's Standard update bringing its folder's files, its guides among them (#659, #660)")
		gitFake.AddTemplate(templatesURL+"python-strict", "v1.1.0", scaffold.Tree{
			"AGENTS.md.tmpl": {Data: []byte("New rules for {{ .Unit }}\n")},
			"Makefile":       {Data: []byte("check:\n\ttrue again\n")},
		})
		Expect(patch(standard, func() { standard.Spec.Template.Ref = "v1.1.0" })).To(Succeed())
		for name, want := range map[string][]string{"orders-api": {"orders/AGENTS.md", "orders/Makefile"},
			"catalog-api": {"catalog/AGENTS.md", "catalog/Makefile"}} {
			var update factoryv1beta1.StandardUpdateStatus
			Eventually(func(g Gomega) {
				var unit factoryv1beta1.Unit
				g.Expect(k8sClient.Get(ctx, key(ns, name), &unit)).To(Succeed())
				g.Expect(unit.Status.Standard).NotTo(BeNil())
				g.Expect(unit.Status.Standard.Update).NotTo(BeNil())
				update = *unit.Status.Standard.Update
				g.Expect(update.PullRequest).NotTo(BeZero())
			}).Should(Succeed())
			Expect(update.Paths).To(Equal(want))
			Expect(update.Branch).To(Equal("standard-update/python-strict-v1.1.0-" + name))
			gitFake.SetChecks(ns, "shop", update.Commit, "success")
		}
		Eventually(func(g Gomega) {
			files := gitFake.MainFiles(ns, "shop")
			for _, p := range []string{"orders/Makefile", "catalog/Makefile"} {
				g.Expect(string(files[p].Data)).To(ContainSubstring("true again"), p)
			}
			g.Expect(string(files["orders/AGENTS.md"].Data)).To(Equal("New rules for orders-api\n"))
			g.Expect(string(files["catalog/AGENTS.md"].Data)).To(Equal("New rules for catalog-api\n"))
			for _, name := range []string{"orders-api", "catalog-api"} {
				var unit factoryv1beta1.Unit
				g.Expect(k8sClient.Get(ctx, key(ns, name), &unit)).To(Succeed())
				g.Expect(unit.Status.Standard.Update).To(BeNil())
				g.Expect(unit.Status.Standard.Ref).To(Equal("v1.1.0"))
				g.Expect(unit.Status.Standard.LeftOut).To(BeEmpty())
			}
		}).Should(Succeed())

		By("a later Unit v0.33.2 scaffolded, with no Standard files in its folder, leaving them to the first")
		Eventually(func() error {
			if err := k8sClient.Get(ctx, key(ns, "catalog-api"), catalog); err != nil {
				return err
			}
			catalog.Status.StandardInFolder = false
			return k8sClient.Status().Update(ctx, catalog)
		}).Should(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "catalog-api"), catalog)).To(Succeed())
			cond := condition(catalog.Status.Conditions, factoryv1beta1.ConditionStandardUpdated)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonSharedRepository))
			g.Expect(cond.Message).To(ContainSubstring("orders-api"))
		}).Should(Succeed())

		By("a Unit whose folder overlaps another's failing, naming both")
		mustCreate(newPlacedUnit(ns, "orders-admin", "shop", "orders/admin"))
		message := eventuallyScaffoldFails(ns, "orders-admin", factoryv1beta1.ReasonPlaceOverlaps)
		Expect(message).To(ContainSubstring("orders-admin"))
		Expect(message).To(ContainSubstring("orders-api"))

		By("a Unit at the root of a shared repository failing")
		mustCreate(newPlacedUnit(ns, "shop-root", "shop", ""))
		eventuallyScaffoldFails(ns, "shop-root", factoryv1beta1.ReasonPlaceOverlaps)

		By("a Unit with another stack failing, naming both")
		other := newPlacedUnit(ns, "payments", "shop", "payments")
		other.Spec.StandardRef = nil
		mustCreate(other)
		message = eventuallyScaffoldFails(ns, "payments", factoryv1beta1.ReasonStackDiffers)
		Expect(message).To(ContainSubstring("payments"))
		Expect(message).To(ContainSubstring("Standard none"))
		Expect(gitFake.Repo(ns, "shop").Commits).To(HaveLen(4), "a Unit that can't have its place writes nothing")
	})

	It("protects main again when the operator was killed after a later Unit's scaffold merged (#369)", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		mustCreate(newHandProblem(ns, "webshop-core"), newStandard(ns, "python-strict", "python-fastapi"),
			newPlacedUnit(ns, "orders-api", "shop", "orders"))
		eventuallyUnit(ns, "orders-api", factoryv1beta1.UnitReady)
		mustCreate(newPlacedUnit(ns, "catalog-api", "shop", "catalog"))
		catalog := eventuallyUnit(ns, "catalog-api", factoryv1beta1.UnitReady)
		rule, _ := gitFake.BranchRule(ns, "shop")
		Expect(rule.StatusContexts).NotTo(BeEmpty())

		By("main without its checks and the Unit not Ready yet, as a kill in the forced merge leaves them")
		host := gitFake.For(ports.Config{Owner: ns})
		Expect(host.ProtectBranch(ctx, host.Repository("shop"), ports.DefaultBranch, ports.BranchRule{})).To(Succeed())
		Eventually(func() error {
			if err := k8sClient.Get(ctx, key(ns, "catalog-api"), catalog); err != nil {
				return err
			}
			catalog.Status = factoryv1beta1.UnitStatus{}
			return k8sClient.Status().Update(ctx, catalog)
		}).Should(Succeed())
		eventuallyUnit(ns, "catalog-api", factoryv1beta1.UnitReady)
		again, _ := gitFake.BranchRule(ns, "shop")
		Expect(again).To(Equal(rule))
		Expect(gitFake.ForcedMerges(ns, "shop")).To(HaveLen(1), "it merges nothing twice")
	})

	It("fails a Unit in a folder of another Unit's own repository", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		mustCreate(newHandProblem(ns, "webshop-core"), newStandard(ns, "python-strict", "python-fastapi"),
			newPlacedUnit(ns, "orders-api", "", ""))
		eventuallyUnit(ns, "orders-api", factoryv1beta1.UnitReady)

		// Its own repository, under another name: no Unit took it in Kubernetes.
		mustCreate(newPlacedUnit(ns, "catalog-api", "orders-api", "catalog"))
		message := eventuallyScaffoldFails(ns, "catalog-api", factoryv1beta1.ReasonPlaceOverlaps)
		Expect(message).To(ContainSubstring("the root"))
	})

	It("fails a Unit in a folder when the repository's root names another Problem", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		mustCreate(newHandProblem(ns, "webshop-core"), newHandProblem(ns, "billing"),
			newStandard(ns, "python-strict", "python-fastapi"), newPlacedUnit(ns, "orders-api", "shop", "orders"))
		eventuallyUnit(ns, "orders-api", factoryv1beta1.UnitReady)
		Expect(k8sClient.Delete(ctx, &factoryv1beta1.Unit{ObjectMeta: objectMeta(ns, "orders-api")})).To(Succeed())
		Eventually(func() error {
			return k8sClient.Get(ctx, key(ns, "orders-api"), &factoryv1beta1.Unit{})
		}).ShouldNot(Succeed())

		invoices := newPlacedUnit(ns, "invoices", "shop", "invoices")
		invoices.Spec.ProblemRef.Name = "billing"
		mustCreate(invoices)
		message := eventuallyScaffoldFails(ns, "invoices", factoryv1beta1.ReasonNotShared)
		Expect(message).To(ContainSubstring("webshop-core"))
	})

	It("checks a place's form when it is written", func() {
		ns := newProjectNamespace()
		for _, tc := range []struct {
			place   factoryv1beta1.UnitPlace
			adopt   bool
			message string
		}{
			{place: factoryv1beta1.UnitPlace{Path: "../orders"}, message: "spec.place.path"},
			{place: factoryv1beta1.UnitPlace{Path: "Orders"}, message: "spec.place.path"},
			{place: factoryv1beta1.UnitPlace{Path: "orders/"}, message: "spec.place.path"},
			{place: factoryv1beta1.UnitPlace{Repository: "problem-shop", Path: "orders"},
				message: "can't start with problem-"},
			{place: factoryv1beta1.UnitPlace{Repository: "shop", Path: "orders"}, adopt: true,
				message: "sits at its root"},
		} {
			unit := newPlacedUnit(ns, "orders-api", tc.place.Repository, tc.place.Path)
			unit.Spec.Adopt = tc.adopt
			err := k8sClient.Create(ctx, unit)
			Expect(err).To(HaveOccurred(), "%+v", tc.place)
			Expect(err.Error()).To(ContainSubstring(tc.message), "%+v", tc.place)
		}

		unit := newPlacedUnit(ns, "orders-api", "shop", "services/orders")
		mustCreate(unit)
		orig := unit.DeepCopy()
		unit.Spec.Place.Path = "orders"
		err := k8sClient.Patch(ctx, unit, client.MergeFrom(orig))
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("place is immutable"))
	})
})
