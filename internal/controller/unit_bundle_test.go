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
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// newBundle returns a Bundle of framework with an optional compute and deployment.
func newBundle(ns, name, framework, compute, deployment string) *factoryv1beta1.Bundle {
	b := &factoryv1beta1.Bundle{ObjectMeta: objectMeta(ns, name),
		Spec: factoryv1beta1.BundleSpec{FrameworkRef: factoryv1beta1.LocalRef{Name: framework}}}
	if compute != "" {
		b.Spec.ComputeRef = &factoryv1beta1.LocalRef{Name: compute}
	}
	if deployment != "" {
		b.Spec.DeploymentRef = &factoryv1beta1.LocalRef{Name: deployment}
	}
	return b
}

// newBundledUnit returns a webshop-core service naming bundle instead of its four sides.
func newBundledUnit(ns, name, bundle string) *factoryv1beta1.Unit {
	c := newUnit(ns, name, "webshop-core", factoryv1beta1.UnitTypeService)
	c.Spec.FrameworkRef, c.Spec.ComputeRef, c.Spec.DeploymentRef = factoryv1beta1.LocalRef{}, nil, nil
	c.Spec.BundleRef = &factoryv1beta1.LocalRef{Name: bundle}
	return c
}

// eventuallyUnit waits for a Unit to reach a phase and returns it.
func eventuallyUnit(ns, name string, phase factoryv1beta1.UnitPhase) *factoryv1beta1.Unit {
	GinkgoHelper()
	var unit factoryv1beta1.Unit
	Eventually(func(g Gomega) {
		g.Expect(k8sClient.Get(ctx, key(ns, name), &unit)).To(Succeed())
		g.Expect(unit.Status.Phase).To(Equal(phase))
	}).Should(Succeed())
	return &unit
}

var _ = Describe("Unit naming a Bundle", func() {
	It("names a bundleRef or a frameworkRef, never both, and keeps its bundleRef", func() {
		ns := newProjectNamespace()

		By("naming neither")
		neither := newBundledUnit(ns, "neither", "web-service")
		neither.Spec.BundleRef = nil
		Expect(k8sClient.Create(ctx, neither)).To(MatchError(ContainSubstring("name a bundleRef or a frameworkRef")))

		By("naming both, or a side beside the bundle")
		for side, set := range map[string]func(*factoryv1beta1.Unit){
			"framework":  func(c *factoryv1beta1.Unit) { c.Spec.FrameworkRef = factoryv1beta1.LocalRef{Name: "python-fastapi"} },
			"standard":   func(c *factoryv1beta1.Unit) { c.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-standard"} },
			"compute":    func(c *factoryv1beta1.Unit) { c.Spec.ComputeRef = &factoryv1beta1.LocalRef{Name: "small"} },
			"deployment": func(c *factoryv1beta1.Unit) { c.Spec.DeploymentRef = &factoryv1beta1.LocalRef{Name: "k8s-manifests"} },
		} {
			c := newBundledUnit(ns, "with-"+side, "web-service")
			set(c)
			Expect(k8sClient.Create(ctx, c)).To(MatchError(ContainSubstring(
				"bundleRef replaces frameworkRef, standardRef, computeRef and deploymentRef")), side)
		}

		By("changing, removing or adding a bundleRef")
		bundled := newBundledUnit(ns, "bundled", "web-service")
		plain := newUnit(ns, "plain", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(bundled, plain)
		Expect(patch(bundled, func() { bundled.Spec.BundleRef.Name = "another" })).
			To(MatchError(ContainSubstring("bundleRef is immutable")))
		Expect(patch(bundled, func() {
			bundled.Spec.BundleRef = nil
			bundled.Spec.FrameworkRef = factoryv1beta1.LocalRef{Name: "python-fastapi"}
		})).To(MatchError(ContainSubstring("bundleRef is immutable")))
		Expect(patch(plain, func() {
			plain.Spec.FrameworkRef, plain.Spec.ComputeRef, plain.Spec.DeploymentRef = factoryv1beta1.LocalRef{}, nil, nil
			plain.Spec.BundleRef = &factoryv1beta1.LocalRef{Name: "web-service"}
		})).To(MatchError(ContainSubstring("bundleRef is immutable")))
	})

	It("waits for a missing Bundle, naming it", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		mustCreate(newHandProblem(ns, "webshop-core"), newBundledUnit(ns, "orders-api", "web-service"))

		Eventually(func(g Gomega) {
			var unit factoryv1beta1.Unit
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), &unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitPending))
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionReferencesResolved)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonNotFound))
			g.Expect(cond.Message).To(Equal("Bundle web-service not found"))
		}).Should(Succeed())

		mustCreate(newBundle(ns, "web-service", "python-fastapi", "small", "k8s-manifests"))
		eventuallyUnit(ns, "orders-api", factoryv1beta1.UnitReady)
	})

	It("scaffolds like its twin naming the four entries, and keeps the expansion it scaffolded from", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		bundle := newBundle(ns, "web-service", "python-fastapi", "medium", "k8s-manifests")
		mustCreate(newHandProblem(ns, "webshop-core"), bundle,
			newUnit(ns, "twin", "webshop-core", factoryv1beta1.UnitTypeService),
			newBundledUnit(ns, "bundled", "web-service"))

		By("expanding afresh while it waits: medium is no Compute of the catalog")
		Eventually(func(g Gomega) {
			var unit factoryv1beta1.Unit
			g.Expect(k8sClient.Get(ctx, key(ns, "bundled"), &unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitPending))
			g.Expect(unit.Status.Bundle).To(Equal(&factoryv1beta1.UnitBundleStatus{Name: "web-service",
				Framework: "python-fastapi", Compute: "medium", Deployment: "k8s-manifests"}))
			g.Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionReferencesResolved)).
				To(HaveField("Message", "Compute medium not found"))
		}).Should(Succeed())
		Expect(patch(bundle, func() { bundle.Spec.ComputeRef.Name = "small" })).To(Succeed())

		twin := eventuallyUnit(ns, "twin", factoryv1beta1.UnitReady)
		bundled := eventuallyUnit(ns, "bundled", factoryv1beta1.UnitReady)
		Expect(bundled.Status.ScaffoldedFrom).To(Equal(twin.Status.ScaffoldedFrom))
		Expect(bundled.Status.ScaffoldedFrom).To(Equal([]string{"python-fastapi@v1.8.0", "small@v1.3.0", "k8s-manifests@v1.14.0"}))
		want := &factoryv1beta1.UnitBundleStatus{Name: "web-service",
			Framework: "python-fastapi", Compute: "small", Deployment: "k8s-manifests"}
		Expect(bundled.Status.Bundle).To(Equal(want))
		Expect(bundled.Choices()).To(Equal(factoryv1beta1.UnitChoices{Bundle: "web-service",
			Framework: "python-fastapi", Compute: "small", Deployment: "k8s-manifests"}))
		Expect(gitFake.Repo(ns, "bundled").Files).To(HaveKey("deploy/k8s/compute.yaml"))

		By("a Bundle changed after the scaffold changing nothing")
		pushes := gitFake.PushCount()
		Expect(patch(bundle, func() { bundle.Spec.DeploymentRef = nil })).To(Succeed())
		Expect(patch(bundled, func() {
			bundled.Annotations = map[string]string{factoryv1beta1.AnnotationRetry: time.Now().String()}
		})).To(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(gitFake.PushCount()).To(Equal(pushes))
			g.Expect(k8sClient.Get(ctx, key(ns, "bundled"), bundled)).To(Succeed())
			g.Expect(bundled.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
			g.Expect(bundled.Status.Bundle).To(Equal(want))
		}).WithTimeout(2 * time.Second).Should(Succeed())
		Expect(gitFake.Repo(ns, "bundled").Commits).To(HaveLen(1))
	})

	It("reports a changed or deleted Bundle, never applying it (#1621)", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		bundle := newBundle(ns, "web-service", "python-fastapi", "small", "k8s-manifests")
		mustCreate(newHandProblem(ns, "webshop-core"), bundle,
			newUnit(ns, "twin", "webshop-core", factoryv1beta1.UnitTypeService),
			newBundledUnit(ns, "bundled", "web-service"))
		bundled := eventuallyUnit(ns, "bundled", factoryv1beta1.UnitReady)
		scaffoldedFrom, scaffoldedBundle := bundled.Status.ScaffoldedFrom, bundled.Status.Bundle.DeepCopy()
		Expect(scaffoldedBundle).To(Equal(&factoryv1beta1.UnitBundleStatus{Name: "web-service",
			Framework: "python-fastapi", Compute: "small", Deployment: "k8s-manifests"}))

		bundleCurrent := func(status metav1.ConditionStatus, reason, message string) {
			GinkgoHelper()
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, key(ns, "bundled"), bundled)).To(Succeed())
				cond := condition(bundled.Status.Conditions, factoryv1beta1.ConditionBundleCurrent)
				g.Expect(cond).NotTo(BeNil())
				g.Expect(cond.Status).To(Equal(status))
				g.Expect(cond.Reason).To(Equal(reason))
				g.Expect(cond.Message).To(Equal(message))
			}).Should(Succeed())
			Expect(bundled.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
			Expect(bundled.Status.Bundle).To(Equal(scaffoldedBundle), "status.bundle keeps the expansion it scaffolded from")
			Expect(bundled.Status.ScaffoldedFrom).To(Equal(scaffoldedFrom))
			Expect(gitFake.Repo(ns, "bundled").Commits).To(HaveLen(1), "no second scaffold")
		}

		By("a Bundle still naming what it scaffolded from")
		bundleCurrent(metav1.ConditionTrue, factoryv1beta1.ReasonUpToDate, "")

		By("a Bundle changed since, naming the side")
		Expect(patch(bundle, func() { bundle.Spec.ComputeRef.Name = "large" })).To(Succeed())
		bundleCurrent(metav1.ConditionFalse, factoryv1beta1.ReasonBundleChanged, "compute: small, now large")

		By("a Bundle deleted since")
		Expect(k8sClient.Delete(ctx, bundle)).To(Succeed())
		bundleCurrent(metav1.ConditionFalse, factoryv1beta1.ReasonBundleChanged, "Bundle web-service is gone")

		By("a Unit naming its sides reporting none")
		twin := eventuallyUnit(ns, "twin", factoryv1beta1.UnitReady)
		Expect(condition(twin.Status.Conditions, factoryv1beta1.ConditionBundleCurrent)).To(BeNil())
	})

	It("recovers the expansion the earlier attempt pushed when the Bundle changed since (#1621)", func() {
		ns := newProjectNamespace()
		in := scaffold.Input{Project: ns, Problem: "webshop-core", Unit: "orders-api", Bundle: "web-service",
			Framework: "python-fastapi", Standard: "python-standard", Compute: "small", Deployment: "k8s-manifests"}
		from := []string{"python-fastapi@v1.8.0", "python-standard@v1.0.0", "small@v1.3.0", "k8s-manifests@v1.14.0"}
		gitFake.SeedRepo(ns, "orders-api", scaffold.CommitMessage(in, from, nil))
		pushes := gitFake.PushCount()
		createFactory(ns)
		// The Bundle no longer names the Standard the push used.
		mustCreate(newHandProblem(ns, "webshop-core"), newStandard(ns, "python-standard", "python-fastapi"),
			newBundle(ns, "web-service", "python-fastapi", "small", "k8s-manifests"),
			newBundledUnit(ns, "orders-api", "web-service"))

		unit := eventuallyUnit(ns, "orders-api", factoryv1beta1.UnitReady)
		Expect(unit.Status.Bundle).To(Equal(&factoryv1beta1.UnitBundleStatus{Name: "web-service",
			Framework: "python-fastapi", Standard: "python-standard", Compute: "small", Deployment: "k8s-manifests"}))
		Expect(unit.Status.Standard).To(SatisfyAll(
			HaveField("Name", "python-standard"), HaveField("Ref", "v1.0.0")))
		Expect(unit.Status.ScaffoldedFrom).To(Equal(from))
		Expect(gitFake.PushCount()).To(Equal(pushes))
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionBundleCurrent)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonBundleChanged))
			g.Expect(cond.Message).To(Equal("standard: python-standard, now none"))
		}).Should(Succeed())
		Expect(unit.Status.ScaffoldedFrom).To(Equal(from))
		Expect(gitFake.Repo(ns, "orders-api").Commits).To(HaveLen(1))
	})

	It("fails a Bundle whose entries don't fit the Unit, naming the bundle", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		mustCreate(newHandProblem(ns, "webshop-core"), newBundle(ns, "operator-kit", "go-kubebuilder", "small", ""),
			newBundledUnit(ns, "orders-api", "operator-kit"))

		unit := eventuallyUnit(ns, "orders-api", factoryv1beta1.UnitFailed)
		cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionChoicesValid)
		Expect(cond).NotTo(BeNil())
		Expect(cond.Status).To(Equal(metav1.ConditionFalse))
		Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonUnsupportedType))
		Expect(strings.HasPrefix(cond.Message, "bundle operator-kit: ")).To(BeTrue(), cond.Message)
		Expect(cond.Message).To(ContainSubstring("go-kubebuilder"))
	})
})
