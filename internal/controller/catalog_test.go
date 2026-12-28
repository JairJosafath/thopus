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
	"crypto/rand"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports/fake"
)

// defaultCI is the CI system of a GitProvider of the default kind, the one
// the suite's GitProvider forge is.
func defaultCI() model.CI {
	ci, err := model.HostCI(string(factoryv1beta1.GitProviderDefault))
	if err != nil {
		panic(err)
	}
	return ci
}

const templatesURL = fake.TemplatesURL

// createFactory creates the sample GitProvider and catalog: the smallest set that
// exercises every layer, with the supported types from the design.
func createFactory(ns string) {
	GinkgoHelper()
	createFactoryAt(ns, "v1.9.0")
}

// createFactoryAt creates the factory createFactory does, with the Framework
// python-fastapi at frameworkRef.
func createFactoryAt(ns, frameworkRef string) {
	GinkgoHelper()
	service, worker, job := factoryv1beta1.UnitTypeService, factoryv1beta1.UnitTypeWorker, factoryv1beta1.UnitTypeJob
	operator := factoryv1beta1.UnitTypeOperator
	mustCreate(&corev1.Secret{
		ObjectMeta: objectMeta(ns, "forge-credentials"),
		StringData: map[string]string{"username": "c4admin", "token": rand.Text()},
	},
		&factoryv1beta1.GitProvider{
			ObjectMeta: objectMeta(ns, "forge"),
			Spec: factoryv1beta1.GitProviderSpec{
				URL:                  "http://forge.forge.svc.cluster.local:3000",
				Owner:                ns,
				CredentialsSecretRef: factoryv1beta1.LocalRef{Name: "forge-credentials"},
			},
		},
		&factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "python-fastapi"),
			Spec: newFrameworkSpec(templatesURL+"python-fastapi", frameworkRef, service)},
		&factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "go-kubebuilder"),
			Spec: newFrameworkSpec(templatesURL+"go-kubebuilder", "v1.0.0", operator)},
		&factoryv1beta1.Compute{ObjectMeta: objectMeta(ns, "small"),
			Spec: newCatalogSpec(templatesURL+"small", "v1.3.0", service, worker, job, operator)},
		&factoryv1beta1.Deployment{ObjectMeta: objectMeta(ns, "k8s-manifests"),
			Spec: newCatalogSpec(templatesURL+"k8s-manifests", "v1.17.0", service, worker, job)},
		&factoryv1beta1.Connector{ObjectMeta: objectMeta(ns, "postgres"),
			Spec: factoryv1beta1.ConnectorSpec{CatalogEntrySpec: newCatalogSpec(templatesURL+"postgres", "v1.5.0", service, worker)}},
	)
}

var _ = Describe("Unit catalog choices", func() {
	It("stays Pending until every reference exists, naming the missing ones", func() {
		ns := newProjectNamespace()
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(newHandProblem(ns, "webshop-core"), unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitPending))
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionReferencesResolved)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Message).To(Equal(
				"GitProvider forge, Framework python-fastapi, Compute small, Deployment k8s-manifests not found"))
		}).Should(Succeed())

		createFactory(ns)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionReferencesResolved)).
				To(HaveField("Status", metav1.ConditionTrue))
			g.Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionChoicesValid)).
				To(HaveField("Status", metav1.ConditionTrue))
		}).Should(Succeed())
	})

	It("fails a static-site that uses python-fastapi, with a clear message", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "storefront", "webshop-core", factoryv1beta1.UnitTypeStaticSite)
		unit.Spec.ComputeRef, unit.Spec.DeploymentRef = nil, nil
		mustCreate(newHandProblem(ns, "webshop-core"), unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "storefront"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitFailed))
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionChoicesValid)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonUnsupportedType))
			g.Expect(cond.Message).To(Equal("python-fastapi does not support static-site"))
		}).Should(Succeed())
	})

	It("fails a Unit on a Framework that deploys itself when it names a Compute or Deployment", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		fargate := &factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "aws-fargate-ts"),
			Spec: newFrameworkSpec(templatesURL+"aws-fargate-ts", "v1.0.0", factoryv1beta1.UnitTypeService)}
		fargate.Spec.DeploysItself = true
		onFargate := func(name string) *factoryv1beta1.Unit {
			unit := newUnit(ns, name, "webshop-core", factoryv1beta1.UnitTypeService)
			unit.Spec.FrameworkRef.Name = "aws-fargate-ts"
			return unit
		}
		deployed, own := onFargate("orders-api"), onFargate("orders-ecs")
		own.Spec.ComputeRef, own.Spec.DeploymentRef = nil, nil
		mustCreate(newHandProblem(ns, "webshop-core"), fargate, deployed, own)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), deployed)).To(Succeed())
			g.Expect(deployed.Status.Phase).To(Equal(factoryv1beta1.UnitFailed))
			cond := condition(deployed.Status.Conditions, factoryv1beta1.ConditionChoicesValid)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonDeploysItself))
			g.Expect(cond.Message).To(Equal("aws-fargate-ts deploys itself: its template's app (on AWS, its CDK app) " +
				"is the Unit's deployment, so it takes no Compute and no Deployment " +
				"but " + model.DeploymentHostRelease + ", which ships its cloud assembly; " +
				"remove computeRef small and deploymentRef k8s-manifests"))

			g.Expect(k8sClient.Get(ctx, key(ns, "orders-ecs"), own)).To(Succeed())
			g.Expect(condition(own.Status.Conditions, factoryv1beta1.ConditionChoicesValid)).
				To(HaveField("Status", metav1.ConditionTrue))
		}).Should(Succeed())
	})

	It("accepts an operator on go-kubebuilder and rejects it on a Framework without operator", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		mustCreate(newHandProblem(ns, "webshop-core"))
		operator := func(name, framework string) *factoryv1beta1.Unit {
			unit := newUnit(ns, name, "webshop-core", factoryv1beta1.UnitTypeOperator)
			unit.Spec.FrameworkRef.Name = framework
			unit.Spec.DeploymentRef = nil
			return unit
		}
		accepted, rejected := operator("orders-operator", "go-kubebuilder"), operator("orders-sync", "python-fastapi")
		mustCreate(accepted, rejected)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-operator"), accepted)).To(Succeed())
			g.Expect(condition(accepted.Status.Conditions, factoryv1beta1.ConditionChoicesValid)).
				To(HaveField("Status", metav1.ConditionTrue))
		}).Should(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-sync"), rejected)).To(Succeed())
			g.Expect(rejected.Status.Phase).To(Equal(factoryv1beta1.UnitFailed))
			cond := condition(rejected.Status.Conditions, factoryv1beta1.ConditionChoicesValid)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonUnsupportedType))
			g.Expect(cond.Message).To(Equal("python-fastapi does not support operator"))
		}).Should(Succeed())
	})

	It("checks the Connectors it names too", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "nightly-export", "webshop-core", factoryv1beta1.UnitTypeJob)
		unit.Spec.FrameworkRef.Name = "python-fastapi"
		unit.Spec.DeploymentRef = nil
		unit.Spec.ConnectorRefs = []string{"postgres"}
		mustCreate(newHandProblem(ns, "webshop-core"), unit)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "nightly-export"), unit)).To(Succeed())
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionChoicesValid)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Message).To(Equal("python-fastapi and postgres do not support job"))
		}).Should(Succeed())
	})

	It("recovers when the spec is fixed", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "storefront", "webshop-core", factoryv1beta1.UnitTypeStaticSite)
		mustCreate(newHandProblem(ns, "webshop-core"), unit)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "storefront"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitFailed))
		}).Should(Succeed())

		Expect(patch(unit, func() { unit.Spec.Type = factoryv1beta1.UnitTypeService })).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "storefront"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).NotTo(Equal(factoryv1beta1.UnitFailed))
			g.Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionChoicesValid)).
				To(HaveField("Status", metav1.ConditionTrue))
		}).Should(Succeed())
	})

	It("waits for a Connector it names", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.ConnectorRefs = []string{"mongo"}
		mustCreate(newHandProblem(ns, "webshop-core"), unit)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionReferencesResolved)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Message).To(Equal("Connector mongo not found"))
		}).Should(Succeed())
	})
})

// #875: a spec went on before the operator knew of the Compute it made, or of
// its change to a Framework.
var _ = Describe("mustCreate and patch", func() {
	It("return once the operator's cache has what they wrote to the catalog (#875)", func() {
		ns := newProjectNamespace()
		for i := range 10 {
			framework := &factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, fmt.Sprintf("framework-%d", i)),
				Spec: newFrameworkSpec(templatesURL+"python-fastapi", "v1.0.0", factoryv1beta1.UnitTypeService)}
			var cached factoryv1beta1.Framework
			mustCreate(framework)
			Expect(managerClient.Get(ctx, key(ns, framework.Name), &cached)).To(Succeed())
			Expect(patch(framework, func() { framework.Spec.Template.Ref = "v1.1.0" })).To(Succeed())
			Expect(managerClient.Get(ctx, key(ns, framework.Name), &cached)).To(Succeed())
			Expect(cached.Spec.Template.Ref).To(Equal("v1.1.0"))
			// An annotation alone leaves the generation as it is.
			Expect(patch(framework, func() { framework.Annotations = map[string]string{"changed": "yes"} })).To(Succeed())
			Expect(managerClient.Get(ctx, key(ns, framework.Name), &cached)).To(Succeed())
			Expect(cached.Annotations).To(HaveKeyWithValue("changed", "yes"))
		}
	})
})
