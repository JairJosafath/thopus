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

var _ = Describe("Unit checks", func() {
	It("defaults to EveryChange and takes a change of the field", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(unit)
		Expect(unit.Spec.Checks).To(Equal(factoryv1beta1.ChecksEveryChange))

		Expect(patch(unit, func() { unit.Spec.Checks = factoryv1beta1.ChecksBeforeRelease })).To(Succeed())
		Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
		Expect(unit.Spec.Checks).To(Equal(factoryv1beta1.ChecksBeforeRelease))
	})

	It("refuses an unknown value", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.Checks = "Nightly"
		Expect(k8sClient.Create(ctx, unit)).To(MatchError(ContainSubstring("Unsupported value")))
	})

	It("says when its Standard can't run the full check only before a release", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "strict"}
		unit.Spec.Checks = factoryv1beta1.ChecksBeforeRelease
		standard := newStandard(ns, "strict", "python-fastapi")
		mustCreate(newHandProblem(ns, "webshop-core"), standard, unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionChecksApplied)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonStandardRunsFullChecks))
			g.Expect(cond.Message).To(ContainSubstring("The Standard strict"))
		}).Should(Succeed())

		// The Standard learning to do it applies the Unit's choice.
		Expect(patch(standard, func() { standard.Spec.ChecksBeforeRelease = true })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionChecksApplied)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionTrue))
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonBeforeRelease))
		}).Should(Succeed())
	})

	It("applies EveryChange on any Standard, and has no condition without one", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "strict"}
		mustCreate(newHandProblem(ns, "webshop-core"), newStandard(ns, "strict", "python-fastapi"), unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionChecksApplied)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionTrue))
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonEveryChange))
		}).Should(Succeed())

		Expect(patch(unit, func() { unit.Spec.StandardRef = nil })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionChecksApplied)).To(BeNil())
		}).Should(Succeed())
	})
})
