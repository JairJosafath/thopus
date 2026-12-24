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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports/fake"
)

var _ = Describe("The runner that builds a Unit's image (#685)", func() {
	unitCondition := func(g Gomega, ns string) *metav1.Condition {
		unit := &factoryv1beta1.Unit{}
		g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
		g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
		return condition(unit.Status.Conditions, factoryv1beta1.ConditionImageRunner)
	}

	It("is missed before the first release, until one registers", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		By("saying nothing where the factory keeps no runners, so doesn't know them")
		Eventually(func(g Gomega) { g.Expect(unitCondition(g, ns)).To(BeNil()) }).Should(Succeed())

		poke := func(value string) {
			GinkgoHelper()
			unit := &factoryv1beta1.Unit{}
			Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			Expect(patch(unit, func() { metav1.SetMetaDataAnnotation(&unit.ObjectMeta, "test.thopus.io/poke", value) })).
				To(Succeed())
		}
		provider := &factoryv1beta1.GitProvider{}
		Expect(k8sClient.Get(ctx, key(ns, "forge"), provider)).To(Succeed())
		Expect(patch(provider, func() {
			provider.Spec.CI = factoryv1beta1.RunnerPoolCI(factoryv1beta1.RunnerPoolSpec{Runners: []factoryv1beta1.CIRunnerSpec{
				{Label: "go", Image: "thopus/runner-go:dev", Size: 1}}})
		})).To(Succeed())
		Expect(untilCached(ctx, func(ctx context.Context) (bool, error) {
			var cached factoryv1beta1.GitProvider
			err := managerClient.Get(ctx, key(ns, "forge"), &cached)
			return cached.Spec.CI != nil, err
		})).To(Succeed())
		poke("pool")
		Eventually(func(g Gomega) {
			g.Expect(unitCondition(g, ns)).To(And(HaveField("Status", metav1.ConditionFalse),
				HaveField("Reason", model.ReasonNoImageRunner), HaveField("Message", ContainSubstring(ns+" has none registered"))))
		}).Should(Succeed())

		By("not taking a pod of the factory's own for one")
		_, err := gitFake.RegisterRunner(fake.RunnerTokenPrefix+ns, "ci-forge-image-x7k2p", "image:host")
		Expect(err).NotTo(HaveOccurred())
		poke("own")
		Consistently(func(g Gomega) {
			g.Expect(unitCondition(g, ns)).To(HaveField("Status", metav1.ConditionFalse))
		}, "1s").Should(Succeed())

		_, err = gitFake.RegisterRunner(fake.RunnerTokenPrefix+ns, "webshop-image-runner", "image:host")
		Expect(err).NotTo(HaveOccurred())
		poke("registered")
		Eventually(func(g Gomega) {
			g.Expect(unitCondition(g, ns)).To(And(HaveField("Status", metav1.ConditionTrue),
				HaveField("Reason", model.ReasonImageRunnerRegistered)))
		}).Should(Succeed())
	})
})
