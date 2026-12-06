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
		mustCreate(newHandProblem(ns, "webshop-core"), newStandard(ns, "python-strict", "python-fastapi"),
			newPlacedUnit(ns, "orders-api", "shop", "orders"))
		orders := eventuallyUnit(ns, "orders-api", factoryv1beta1.UnitReady)
		Expect(orders.Status.RepositoryURL).To(HaveSuffix("/" + ns + "/shop"))

		repo := gitFake.Repo(ns, "shop")
		Expect(repo.Commits).To(HaveLen(1))
		Expect(repo.Files).To(HaveKey("orders/pyproject.toml"))
		Expect(repo.Files).To(HaveKey("orders/app/main.py"))
		Expect(repo.Files).To(HaveKey("orders/deploy/k8s/service.yaml"))
		Expect(repo.Files).To(HaveKey("orders/.thopus.yaml"))
		Expect(repo.Files).To(HaveKey(".devcontainer/devcontainer.json"))
		Expect(string(repo.Files["AGENTS.md"].Data)).To(Equal("Rules for orders-api, checked by python-strict\n"),
			"the Standard renders once, at the root")
		Expect(repo.Files).NotTo(HaveKey("pyproject.toml"))
		Expect(repo.Files).NotTo(HaveKey("orders/AGENTS.md"))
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
		root, err := scaffold.ParseIdentity(repo.Files[scaffold.IdentityPath].Data)
		Expect(err).NotTo(HaveOccurred())
		Expect(root.Units).To(Equal([]scaffold.RepositoryUnit{{Name: "catalog-api", Path: "catalog"},
			{Name: "orders-api", Path: "orders"}}))
		Expect(string(repo.Files[scaffold.SharedMakefilePath].Data)).To(ContainSubstring("UNITS ?= catalog-api orders-api"))
		own, err := scaffold.ParseIdentity(repo.Files["catalog/.thopus.yaml"].Data)
		Expect(err).NotTo(HaveOccurred())
		Expect(own.Unit).To(Equal("catalog-api"))

		By("the first Unit keeping the root's Standard files, the later one leaving them to it")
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
		Expect(gitFake.Repo(ns, "shop").Commits).To(HaveLen(2), "a Unit that can't have its place writes nothing")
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
