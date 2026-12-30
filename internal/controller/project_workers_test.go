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
	corev1 "k8s.io/api/core/v1"
)

var _ = Describe("Projects reconciled at the same time", func() {
	It("sets one project up while another's Git host doesn't answer (#992)", func() {
		held := newProjectNamespace()
		release := gitFake.HoldRunnerToken(held)
		DeferCleanup(release)
		newCIProvider(held)
		Eventually(func() int { return gitFake.HeldRunnerTokens(held) }).Should(Equal(1), "a worker waits for the host")

		ns := newProjectNamespace()
		newCIProvider(ns)
		Eventually(func() []corev1.Pod { return labelPods(ns, "go") }).Should(HaveLen(2))
		Expect(gitFake.HeldRunnerTokens(held)).To(Equal(1), "the other project still waits, once")
		Expect(labelPods(held, "go")).To(BeEmpty())

		By("setting the other up once its host answers")
		release()
		Eventually(func() []corev1.Pod { return labelPods(held, "go") }).Should(HaveLen(2))
	})
})
