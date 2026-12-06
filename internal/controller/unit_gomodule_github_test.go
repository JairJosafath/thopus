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
	"net/url"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/ports"
)

var _ = Describe("A Go Framework on GitHub (#418)", func() {
	It("declares the repository's own module path, the one go fetches it by", func() {
		ns := newProjectNamespace()
		provider := githubProvider(ns, false)
		unit := newUnit(ns, "orders-cli", "webshop-core", factoryv1beta1.UnitTypeCLI)
		unit.Spec.GitProviderRef = factoryv1beta1.LocalRef{Name: "github"}
		unit.Spec.FrameworkRef = factoryv1beta1.LocalRef{Name: "go-cli"}
		unit.Spec.ComputeRef, unit.Spec.DeploymentRef = nil, nil
		mustCreate(provider,
			&factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "go-cli"),
				Spec: newFrameworkSpec(templatesURL+"go-cli", "v1.2.0", factoryv1beta1.UnitTypeCLI)},
			newHandProblem(ns, "webshop-core"), unit)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-cli"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady), "%v", unit.Status.Conditions)
		}).Should(Succeed())

		h := githubHostOf(ns)
		repo := h.Repository("orders-cli")
		files, _, err := h.ReadFiles(ctx, repo, ports.DefaultBranch, []string{"go.mod"})
		Expect(err).NotTo(HaveOccurred())
		web, err := url.Parse(githubHostFake.URL())
		Expect(err).NotTo(HaveOccurred())
		Expect(repo.GoPrivate).To(Equal(web.Hostname() + "/" + ns))
		Expect(string(files["go.mod"].Data)).To(HavePrefix("module " + web.Hostname() + "/" + ns + "/orders-cli\n"))
	})
})
