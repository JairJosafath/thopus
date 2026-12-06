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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// #43: a model applied in one go may create a Unit's Relationships after
// it. The scaffold waits out a settle window after the Unit's creation,
// so they count, and the Connector they name is scaffolded.
//
// The window is measured from creationTimestamp, which is cut to the second,
// and the suite's manager may still be starting when the spec begins, so the
// Relationship is created a second after the Unit itself rather than a
// second after Settling is first seen, and the window is wide enough that a
// slow start can't close it first.
const settleSpecWindow = 6 * time.Second

var _ = Describe("Unit scaffold settle window", func() {
	It("scaffolds a Connector the Unit names in an edit just after its creation (#43)", func() {
		scaffoldSettle.Store(int64(settleSpecWindow))
		DeferCleanup(func() { scaffoldSettle.Store(0) })
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.DisplayName = "Orders API"
		mustCreate(newHandProblem(ns, "webshop-core"))
		created := time.Now()
		mustCreate(unit)

		By("waiting, Settling, while the window is open")
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitPending))
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionScaffolded)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonSettling))
		}).Should(Succeed())
		Expect(gitFake.Repo(ns, "orders-api").Commits).To(BeEmpty(), "nothing is scaffolded inside the window")

		By("naming its Connector a second later, as a quick edit does")
		time.Sleep(time.Until(created.Add(time.Second)))
		Expect(time.Since(created)).To(BeNumerically("<", settleSpecWindow-2*time.Second),
			"the edit is made well inside the window")
		Expect(patch(unit, func() { unit.Spec.ConnectorRefs = []string{"postgres"} })).To(Succeed())

		unit = eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		Expect(unit.Status.ScaffoldedFrom).To(Equal(ordersAPIScaffoldedFrom),
			"the Connector the edit names is scaffolded")
		Expect(unit.CreationTimestamp.Add(settleSpecWindow)).To(BeTemporally("<=",
			condition(unit.Status.Conditions, factoryv1beta1.ConditionScaffolded).LastTransitionTime.Add(time.Second)),
			"not before the window closed")
		Expect(unit.Status.AppliedConnectors).To(ContainElement("postgres"))
	})
})
