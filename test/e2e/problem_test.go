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

package e2e

import (
	"fmt"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/rand"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// scaffoldCommits counts the commits on main of apps/<repo> that scaffolded it.
func scaffoldCommits(repo string) int {
	GinkgoHelper()
	var commits []struct {
		Commit struct {
			Message string `json:"message"`
		} `json:"commit"`
	}
	giteaGet(fmt.Sprintf("/api/v1/repos/apps/%s/commits?sha=main&limit=50", repo), &commits)
	n := 0
	for _, c := range commits {
		if strings.Contains(c.Commit.Message, "thopus-Unit:") {
			n++
		}
	}
	return n
}

// A Problem plans the hello page: the stand-in planner plans from the fixture's
// catalog, so the loop runs without a model key: the Plan Task's sandbox, the
// plan on the problem repository, the check, the apply, the scaffold of a
// Unit on hello-html, the Crew and its issue. Prompt rounds are covered
// below Kind (StandInPlan's table test and problem_round_test.go).
var _ = Describe("Problems", Ordered, func() {
	var ns, name string
	var unit factoryv1beta1.Unit

	BeforeAll(func() {
		ns = newNamespace("e2e-problem")
		name = "e2e-" + rand.String(5)
		DeferCleanup(func() {
			giteaDelete("/api/v1/repos/apps/" + name)
			giteaDelete("/api/v1/repos/apps/problem-" + name)
		})
		kubectl("apply", "-n", ns, "-f", "test/e2e/testdata/apps/factory.yaml")
		copySecret(apps, ns, "gitea-credentials")
		Expect(k8s.Create(ctx, &factoryv1beta1.Project{ObjectMeta: objMeta(ns, ns)})).To(Succeed())
		problem := &factoryv1beta1.Problem{ObjectMeta: objMeta(ns, name), Spec: factoryv1beta1.ProblemSpec{
			Idea: "A small tool the e2e test asks for, planned by the stand-in.",
			Agents: factoryv1beta1.ProblemAgents{
				Planner: ref("stand-in"), Implementer: ref("stand-in"), Reviewer: ref("stand-in"),
			},
		}}
		Expect(k8s.Create(ctx, problem)).To(Succeed())
		// Before the repositories go: the Problem's finalizer removes its bot.
		DeferCleanup(func() {
			_ = k8s.Delete(ctx, problem)
			Eventually(func() bool {
				return apierrors.IsNotFound(k8s.Get(ctx, client.ObjectKeyFromObject(problem), problem))
			}).WithTimeout(2 * time.Minute).Should(BeTrue())
		})
	})

	It("plans a Unit on hello-html, its Crew and an issue the Crew picks up", func() {
		var problem factoryv1beta1.Problem
		Eventually(func(g Gomega) {
			g.Expect(k8s.Get(ctx, key(ns, name), &problem)).To(Succeed())
			g.Expect(problem.Status.Phase).NotTo(BeElementOf(factoryv1beta1.ProblemFailed, factoryv1beta1.ProblemNeedsInput),
				"status: %+v", problem.Status)
			g.Expect(problem.Status.Phase).To(Equal(factoryv1beta1.ProblemPlanned))
		}).WithTimeout(15 * time.Minute).WithPolling(10 * time.Second).Should(Succeed())
		Expect(problem.Status.Round).To(Equal(int32(1)))
		Expect(problem.Status.Created).To(ContainElement(factoryv1beta1.ProblemObject{Kind: "Unit", Name: name}))
		Expect(problem.Status.Choices).NotTo(BeEmpty())
		Expect(problem.Status.Issues).To(ConsistOf(And(
			HaveField("Repository", "apps/"+name), HaveField("Round", int32(1)),
			HaveField("Title", "Stand-in: start "+name))))
		issue := problem.Status.Issues[0].Number

		Expect(k8s.Get(ctx, key(ns, name), &unit)).To(Succeed())
		Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
		Expect(unit.Spec.FrameworkRef.Name).To(Equal("hello-html"))
		Expect(unit.Spec.StandardRef).To(HaveField("Name", "hello-html-standard"))
		Expect(scaffoldCommits(name)).To(Equal(1))

		By("the Crew starting a Task for the issue")
		var crew factoryv1beta1.Crew
		Expect(k8s.Get(ctx, key(ns, name), &crew)).To(Succeed())
		Eventually(func(g Gomega) {
			var tasks factoryv1beta1.TaskList
			g.Expect(k8s.List(ctx, &tasks, client.InNamespace(ns), client.MatchingLabels{
				"factory.thopus.io/crew": name, "factory.thopus.io/issue": fmt.Sprint(issue),
			})).To(Succeed())
			g.Expect(tasks.Items).To(HaveLen(1))
		}).WithTimeout(15 * time.Minute).WithPolling(10 * time.Second).Should(Succeed())
		// The rest is the Crew's loop, which the Task spec covers.
		kubectl("-n", ns, "patch", "crew", name, "--type=merge", "-p", `{"spec":{"paused":true}}`)
	})
})
