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
	"fmt"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// contextChange is a change a person sends, of the context as they read it at
// a commit of main.
func contextChange(id, read, text string) factoryv1beta1.ProblemContextChange {
	return factoryv1beta1.ProblemContextChange{ID: id, Read: read, Text: text, By: "a person"}
}

var someCommit = strings.Repeat("ab", 20)

// A person's changes to the open context (docs/design.md, "Changing it"; #808).
var _ = Describe("Problem context changes", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("take 20, and drop some to take more", func() {
		problem := newProblem(ns, "cel-lens")
		for i := range 20 {
			problem.Spec.ContextChanges = append(problem.Spec.ContextChanges,
				contextChange(fmt.Sprintf("ch-%d", i), someCommit, strings.Repeat("x", 4096)))
		}
		mustCreate(problem)
		next := contextChange("ch-20", someCommit, "- {remove: a, why: b}")
		Expect(patch(problem, func() { problem.Spec.ContextChanges = append(problem.Spec.ContextChanges, next) })).
			To(MatchError(ContainSubstring("spec.contextChanges")))
		Expect(k8sClient.Get(ctx, key(ns, "cel-lens"), problem)).To(Succeed())
		Expect(patch(problem, func() { problem.Spec.ContextChanges = append(problem.Spec.ContextChanges[5:], next) })).
			To(Succeed())
	})

	It("refuse one that changes after it was sent, or that is no change", func() {
		problem := newProblem(ns, "cel-lens")
		problem.Spec.ContextChanges = []factoryv1beta1.ProblemContextChange{contextChange("ch-1", someCommit, "- {remove: a, why: b}")}
		mustCreate(problem)
		Expect(patch(problem, func() { problem.Spec.ContextChanges[0].Text = "- {remove: c, why: b}" })).
			To(MatchError(ContainSubstring("a context change can't change")))
		for field, wrong := range map[string]factoryv1beta1.ProblemContextChange{
			"id":   contextChange("Not A Label", someCommit, "x"),
			"read": contextChange("ch-2", "main", "x"),
			"text": contextChange("ch-2", someCommit, strings.Repeat("x", 4097)),
		} {
			other := newProblem(ns, "other")
			other.Spec.ContextChanges = []factoryv1beta1.ProblemContextChange{wrong}
			Expect(k8sClient.Create(ctx, other)).To(MatchError(ContainSubstring("spec.contextChanges[0]." + field)))
		}
	})

	It("need an idea: a Problem written by hand has no context", func() {
		problem := newProblem(ns, "by-hand")
		problem.Spec.Idea = ""
		problem.Spec.ContextChanges = []factoryv1beta1.ProblemContextChange{contextChange("ch-1", someCommit, "x")}
		Expect(k8sClient.Create(ctx, problem)).To(MatchError(ContainSubstring("contextChanges need an idea")))
	})
})
