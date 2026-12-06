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
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// newWiredConnector returns a Connector for services that the named Frameworks
// wire, served by the fake Git host with one file.
func newWiredConnector(ns, name string, wiredBy ...string) *factoryv1beta1.Connector {
	gitFake.AddTemplate(templatesURL+name, "v1.0.0", scaffold.Tree{
		"infra/connector_" + name + ".ts": {Data: []byte("export const " + name + " = true\n")},
	})
	return &factoryv1beta1.Connector{
		ObjectMeta: objectMeta(ns, name),
		Spec: factoryv1beta1.ConnectorSpec{
			CatalogEntrySpec: newCatalogSpec(templatesURL+name, "v1.0.0", factoryv1beta1.UnitTypeService),
			WiredBy:          wiredBy,
		},
	}
}

// linkToStore creates a DataStore on the Connector and the Relationship from
// orders-api to it; it runs before the Unit exists, so the scaffold
// sees the Connector (a Relationship added later is AddedAfterScaffold).
func linkToStore(ns, connector string) {
	mustCreate(
		&factoryv1beta1.DataStore{
			ObjectMeta: objectMeta(ns, "orders-db"),
			Spec: factoryv1beta1.DataStoreSpec{
				SoftwareSystemRef: factoryv1beta1.LocalRef{Name: "webshop-core"},
				ConnectorRef:      factoryv1beta1.LocalRef{Name: connector},
			},
		},
		newRelationship(ns, "orders-api-to-orders-db",
			element(factoryv1beta1.ElementUnit, "orders-api"),
			element(factoryv1beta1.ElementDataStore, "orders-db")),
	)
}

// The plan's decision 7 (docs/plans/done/aws-rds.md, #1920): a Connector that lists
// the Frameworks wiring it is refused for a Unit on any other Framework.
var _ = Describe("Unit Connector wiring", func() {
	It("fails a Unit whose Framework is not among the Connector's wiredBy", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(newSystem(ns, "webshop-core"), newWiredConnector(ns, "dynamodb", "aws-lambda-ts", "aws-lambda-go"))
		linkToStore(ns, "dynamodb")
		mustCreate(unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitFailed))
			cond := condition(unit.Status.Conditions, factoryv1beta1.ConditionChoicesValid)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonNotWired))
			g.Expect(cond.Message).To(Equal("dynamodb is not wired by python-fastapi, only by aws-lambda-ts and aws-lambda-go"))
		}).Should(Succeed())
	})

	It("accepts a Unit whose Framework is among the Connector's wiredBy", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(newSystem(ns, "webshop-core"), newWiredConnector(ns, "dynamodb", "aws-lambda-ts", "python-fastapi"))
		linkToStore(ns, "dynamodb")
		mustCreate(unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionChoicesValid)).
				To(HaveField("Status", metav1.ConditionTrue))
			g.Expect(unit.Status.AppliedConnectors).To(HaveLen(1))
		}).Should(Succeed())
	})

	It("accepts a Unit on any Framework when wiredBy is unset", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		unit := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		mustCreate(newSystem(ns, "webshop-core"), newWiredConnector(ns, "redis"))
		linkToStore(ns, "redis")
		mustCreate(unit)

		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(condition(unit.Status.Conditions, factoryv1beta1.ConditionChoicesValid)).
				To(HaveField("Status", metav1.ConditionTrue))
			g.Expect(unit.Status.AppliedConnectors).To(HaveLen(1))
		}).Should(Succeed())
	})
})
