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
)

var _ = Describe("Unit", func() {
	It("becomes a child of its SoftwareSystem, with ancestor labels", func() {
		ns := newProjectNamespace()
		system := newSystem(ns, "webshop-core")
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(system, unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(controlledBy(unit, system)).To(BeTrue())
			g.Expect(unit.Labels).To(HaveKeyWithValue(factoryv1beta1.LabelProject, ns))
			g.Expect(unit.Labels).To(HaveKeyWithValue(factoryv1beta1.LabelSoftwareSystem, "webshop-core"))
		}).Should(Succeed())

		// ownerReferences carry blockOwnerDeletion, so deleting the system cascades
		// through the garbage collector, which envtest lacks and Go tests trust.
		ref := metav1.GetControllerOf(unit)
		Expect(ref.BlockOwnerDeletion).To(HaveValue(BeTrue()))
	})

	It("waits for a missing SoftwareSystem, then is adopted when it appears", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitPending))
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionReferencesResolved)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Message).To(Equal("SoftwareSystem webshop-core not found"))
		}).Should(Succeed())

		system := newSystem(ns, "webshop-core")
		mustCreate(system)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(controlledBy(unit, system)).To(BeTrue())
		}).Should(Succeed())
	})

	It("keeps its SoftwareSystem for life", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(unit)

		Expect(patch(unit, func() { unit.Spec.SoftwareSystemRef.Name = "another-system" })).
			To(MatchError(ContainSubstring("softwareSystemRef is immutable")))
	})

	It("accepts the operator type", func() {
		ns := newProjectNamespace()
		mustCreate(newUnit(ns, "backup-operator", "webshop-core", factoryv1beta1.UnitTypeOperator))
	})

	It("accepts the function type", func() {
		ns := newProjectNamespace()
		mustCreate(newUnit(ns, "orders-fn", "webshop-core", factoryv1beta1.UnitTypeFunction))
	})

	It("rejects a type outside the fixed list", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", "lambda")
		Expect(k8sClient.Create(ctx, unit)).To(MatchError(ContainSubstring("Unsupported value")))
	})

	It("takes a license only from the fixed set of SPDX ids (#1859)", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.License = "WTFPL"
		Expect(k8sClient.Create(ctx, unit)).To(MatchError(ContainSubstring("license")))
		unit.Spec.License = "MIT"
		Expect(k8sClient.Create(ctx, unit)).To(Succeed())
	})
})

var _ = Describe("SoftwareSystem", func() {
	It("rolls up its Units and DataStores", func() {
		ns := newProjectNamespace()
		mustCreate(
			newSystem(ns, "webshop-core"),
			newSystem(ns, "back-office"),
			newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService),
			newUnit(ns, "storefront", "webshop-core", factoryv1beta1.UnitTypeStaticSite),
			newUnit(ns, "reports", "back-office", factoryv1beta1.UnitTypeJob),
			newOrdersDB(ns),
		)
		Eventually(func(g Gomega) {
			var system factoryv1beta1.SoftwareSystem
			g.Expect(k8sClient.Get(ctx, key(ns, "webshop-core"), &system)).To(Succeed())
			g.Expect(system.Status.Units).To(BeEquivalentTo(2))
			g.Expect(system.Status.DataStores).To(BeEquivalentTo(1))
			g.Expect(system.Status.Summary).To(Equal("0 of 2 containers Ready, 0 active sessions"))
		}).Should(Succeed())
	})
})
