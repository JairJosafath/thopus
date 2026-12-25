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
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

var _ = Describe("The Dockerfile a Unit's image is built from (#806)", func() {
	buildable := func(g Gomega, ns string) *metav1.Condition {
		unit := &factoryv1beta1.Unit{}
		g.Expect(k8sClient.Get(ctx, key(ns, "game"), unit)).To(Succeed())
		g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
		return condition(unit.Status.Conditions, factoryv1beta1.ConditionImageBuildable)
	}
	// scaffoldGame makes the Unit game from a Framework k8s-manifests doesn't
	// know, whose template is files.
	scaffoldGame := func(files scaffold.Tree, change func(*factoryv1beta1.Unit)) string {
		GinkgoHelper()
		ns := newProjectNamespace()
		createFactory(ns)
		url := templatesURL + "godot-web-" + ns
		gitFake.AddTemplate(url, "v1.0.0", files)
		framework := &factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "godot-web"),
			Spec: newFrameworkSpec(url, "v1.0.0", factoryv1beta1.UnitTypeService)}
		unit := newUnit(ns, "game", "webshop-core", factoryv1beta1.UnitTypeService)
		unit.Spec.FrameworkRef.Name = framework.Name
		change(unit)
		mustCreate(newHandProblem(ns, "webshop-core"), framework, unit)
		eventuallyUnit(ns, "game", factoryv1beta1.UnitReady)
		return ns
	}
	project := scaffold.File{Data: []byte("config_version=5\n")}
	dockerfile := scaffold.File{Data: []byte("FROM scratch\n")}

	DescribeTable("is missed until main has one",
		func(change func(*factoryv1beta1.Unit), repository, path string) {
			ns := scaffoldGame(scaffold.Tree{"project.godot": project}, change)
			Eventually(func(g Gomega) {
				g.Expect(buildable(g, ns)).To(And(HaveField("Status", metav1.ConditionFalse),
					HaveField("Reason", model.ReasonNoDockerfile),
					HaveField("Message", And(ContainSubstring("there is no "+path+","), ContainSubstring("port 8000")))))
			}).Should(Succeed())

			By("clearing once a change adds it")
			gitFake.CommitToMain(ns, repository, scaffold.Tree{path: dockerfile})
			Eventually(func(g Gomega) {
				g.Expect(buildable(g, ns)).To(And(HaveField("Status", metav1.ConditionTrue),
					HaveField("Reason", model.ReasonDockerfileFound)))
			}).Should(Succeed())
		},
		Entry("at the root", func(*factoryv1beta1.Unit) {}, "game", "Dockerfile"),
		Entry("in its folder", func(u *factoryv1beta1.Unit) {
			u.Spec.Place = &factoryv1beta1.UnitPlace{Repository: "shop", Path: "apps/game"}
		}, "shop", "apps/game/Dockerfile"),
	)

	It("is found when the Framework brings its own", func() {
		ns := scaffoldGame(scaffold.Tree{"project.godot": project, "Dockerfile": dockerfile},
			func(*factoryv1beta1.Unit) {})
		Eventually(func(g Gomega) {
			g.Expect(buildable(g, ns)).To(HaveField("Status", metav1.ConditionTrue))
		}).Should(Succeed())
	})

	It("is not asked of a Unit with another Deployment", func() {
		ns := scaffoldGame(scaffold.Tree{"project.godot": project},
			func(u *factoryv1beta1.Unit) { u.Spec.DeploymentRef = nil })
		Consistently(func(g Gomega) { g.Expect(buildable(g, ns)).To(BeNil()) }, "2s").Should(Succeed())
	})
})
