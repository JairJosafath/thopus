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
	It("becomes a child of its Problem, with ancestor labels", func() {
		ns := newProjectNamespace()
		system := newHandProblem(ns, "webshop-core")
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(system, unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(controlledBy(unit, system)).To(BeTrue())
			g.Expect(unit.Labels).To(HaveKeyWithValue(factoryv1beta1.LabelProject, ns))
			g.Expect(unit.Labels).To(HaveKeyWithValue(factoryv1beta1.LabelProblem, "webshop-core"))
		}).Should(Succeed())

		// ownerReferences carry blockOwnerDeletion, so deleting the Problem cascades
		// through the garbage collector, which envtest lacks and Go tests trust.
		ref := metav1.GetControllerOf(unit)
		Expect(ref.BlockOwnerDeletion).To(HaveValue(BeTrue()))
	})

	It("waits for a missing Problem, then is adopted when it appears", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitPending))
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionReferencesResolved)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Message).To(Equal("Problem webshop-core not found"))
		}).Should(Succeed())

		system := newHandProblem(ns, "webshop-core")
		mustCreate(system)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(controlledBy(unit, system)).To(BeTrue())
		}).Should(Succeed())
	})

	It("keeps its Problem for life", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(unit)

		Expect(patch(unit, func() { unit.Spec.ProblemRef.Name = "another-problem" })).
			To(MatchError(ContainSubstring("problemRef is immutable")))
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

var _ = Describe("Unit's place and uses", func() {
	It("sits at its repository's root, in a repository named after it", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.Place = &factoryv1beta1.UnitPlace{Path: "services/orders"}
		Expect(k8sClient.Create(ctx, unit)).To(MatchError(ContainSubstring("path must be empty")))
		unit.Spec.Place = &factoryv1beta1.UnitPlace{Repository: "shop"}
		Expect(k8sClient.Create(ctx, unit)).To(MatchError(ContainSubstring("place.repository is the Unit's name")))
		unit.Spec.Place = &factoryv1beta1.UnitPlace{Repository: "orders-api"}
		Expect(k8sClient.Create(ctx, unit)).To(Succeed())
		Expect(unit.Repository()).To(Equal("orders-api"))
		Expect(patch(unit, func() { unit.Spec.Place = nil })).To(MatchError(ContainSubstring("place is immutable")))
	})

	It("uses other Units, never itself", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.Uses = []factoryv1beta1.UnitUse{{Unit: "orders-api"}}
		Expect(k8sClient.Create(ctx, unit)).To(MatchError(ContainSubstring("a Unit can't use itself")))
		unit.Spec.Uses = []factoryv1beta1.UnitUse{{Unit: "payments", Bundles: true}}
		Expect(k8sClient.Create(ctx, unit)).To(Succeed())
	})
})

var _ = Describe("Problem written by hand", func() {
	It("has no planner and no repository, and owns its Units", func() {
		ns := newProjectNamespace()
		problem := newHandProblem(ns, "webshop-core")
		mustCreate(problem, newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService))
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "webshop-core"), problem)).To(Succeed())
			g.Expect(problem.Status.Phase).To(Equal(factoryv1beta1.ProblemHandWritten))
			g.Expect(problem.Status.RepositoryURL).To(BeEmpty())
			g.Expect(problem.Finalizers).To(BeEmpty())
			var unit factoryv1beta1.Unit
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), &unit)).To(Succeed())
			g.Expect(controlledBy(&unit, problem)).To(BeTrue())
		}).Should(Succeed())
	})

	It("takes no prompt and can't gain an idea", func() {
		ns := newProjectNamespace()
		problem := newHandProblem(ns, "webshop-core")
		problem.Spec.Prompts = []string{"add a cart"}
		Expect(k8sClient.Create(ctx, problem)).To(MatchError(ContainSubstring("need an idea")))
		problem.Spec.Prompts = nil
		mustCreate(problem)
		Expect(patch(problem, func() { problem.Spec.Idea = "a webshop" })).
			To(MatchError(ContainSubstring("idea is set at creation or never")))
	})
})
