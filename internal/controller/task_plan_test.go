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
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/agentrunner"
)

// newPlanTask is a planning round of the Problem cel-lens.
func newPlanTask(ns, name string) *factoryv1beta1.Task {
	return &factoryv1beta1.Task{ObjectMeta: objectMeta(ns, name), Spec: factoryv1beta1.TaskSpec{
		Kind:       factoryv1beta1.TaskPlan,
		ProblemRef: &factoryv1beta1.LocalRef{Name: "cel-lens"},
		AgentRef:   factoryv1beta1.LocalRef{Name: "planner"},
	}}
}

// A Plan Task's CEL rules (docs/plans/done/problem.md, B3).
var _ = Describe("Plan Task", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("defaults a Task's kind to Implement", func() {
		task := newTask(ns, "implement", "Do it")
		mustCreate(task)
		Expect(task.Spec.Kind).To(Equal(factoryv1beta1.TaskImplement))
	})

	It("names a Problem and no Unit", func() {
		mustCreate(newPlanTask(ns, "round-1"))
		withGoal := newPlanTask(ns, "with-goal")
		withGoal.Spec.Goal = "Plan the idea."
		mustCreate(withGoal)

		both := newPlanTask(ns, "both")
		both.Spec.UnitRef = factoryv1beta1.LocalRef{Name: "orders-api"}
		Expect(k8sClient.Create(ctx, both)).To(MatchError(ContainSubstring("set exactly one of unitRef and problemRef")))

		neither := newPlanTask(ns, "neither")
		neither.Spec.ProblemRef = nil
		Expect(k8sClient.Create(ctx, neither)).To(MatchError(ContainSubstring("set exactly one of unitRef and problemRef")))
		Expect(k8sClient.Create(ctx, neither)).To(MatchError(ContainSubstring("a Plan Task needs a problemRef")))

		noParent := newTask(ns, "no-parent", "Do it")
		noParent.Spec.UnitRef = factoryv1beta1.LocalRef{}
		Expect(k8sClient.Create(ctx, noParent)).To(MatchError(ContainSubstring("set exactly one of unitRef and problemRef")))
	})

	It("takes a problemRef only as kind Plan", func() {
		implement := newPlanTask(ns, "implement-problem")
		implement.Spec.Kind = factoryv1beta1.TaskImplement
		implement.Spec.Goal = "Do it"
		Expect(k8sClient.Create(ctx, implement)).To(MatchError(ContainSubstring("problemRef needs kind Plan")))

		defaulted := newPlanTask(ns, "default-problem")
		defaulted.Spec.Kind = ""
		defaulted.Spec.Goal = "Do it"
		Expect(k8sClient.Create(ctx, defaulted)).To(MatchError(ContainSubstring("problemRef needs kind Plan")))
	})

	It("has no reviewer, and a goal or an issue at most (#962)", func() {
		reviewed := newPlanTask(ns, "reviewed")
		reviewed.Spec.ReviewerRef = &factoryv1beta1.LocalRef{Name: "reviewer"}
		Expect(k8sClient.Create(ctx, reviewed)).To(MatchError(ContainSubstring("a Plan Task has no reviewerRef")))

		both := newPlanTask(ns, "both")
		both.Spec.Goal, both.Spec.Issue = "Plan the idea.", 2
		Expect(k8sClient.Create(ctx, both)).To(MatchError(ContainSubstring("a Plan Task has at most one")))

		issue := newPlanTask(ns, "issue")
		issue.Spec.Issue = 2
		mustCreate(issue, newPlanTask(ns, "neither"))
		Expect(patch(issue, func() { issue.Spec.Issue = 3 })).
			To(MatchError(ContainSubstring("issue is immutable; create a new Task")))
		Expect(k8sClient.Get(ctx, key(ns, issue.Name), issue)).To(Succeed())
		Expect(patch(issue, func() { issue.Spec.Issue = 0 })).
			To(MatchError(ContainSubstring("goal and issue are immutable; create a new Task")))
	})

	It("keeps its kind and its Problem for life", func() {
		task := newPlanTask(ns, "keep")
		task.Spec.Goal = "Plan the idea."
		mustCreate(task)
		Expect(patch(task, func() { task.Spec.Kind = factoryv1beta1.TaskImplement })).
			To(MatchError(ContainSubstring("kind is immutable; create a new Task")))
		task = newPlanTask(ns, "keep-problem")
		mustCreate(task)
		Expect(patch(task, func() { task.Spec.ProblemRef.Name = "another" })).
			To(MatchError(ContainSubstring("problemRef is immutable")))
		Expect(patch(task, func() { task.Spec.ProblemRef, task.Spec.UnitRef = nil, factoryv1beta1.LocalRef{Name: "orders-api"} })).
			To(MatchError(ContainSubstring("unitRef and problemRef are immutable; create a new Task")))

		implement := newTask(ns, "keep-implement", "Do it")
		mustCreate(implement)
		Expect(patch(implement, func() { implement.Spec.Kind = factoryv1beta1.TaskPlan })).
			To(MatchError(ContainSubstring("kind is immutable; create a new Task")))
	})

})

// A Plan Task's run (docs/plans/done/problem.md, step 5): the planner pushes a plan,
// and the Problem's verdict, two annotations, ends the try.
var _ = Describe("Plan Task run", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	// roundTask makes the Problem cel-lens with its repository and bot, the
	// planner with rounds tries, and the Task planning the Problem's round.
	roundTask := func(name string, rounds int32, round string) *factoryv1beta1.Task {
		GinkgoHelper()
		createFactory(ns)
		// The Problem's own planner is missing, so it plans no round of its own
		// and leaves these Tasks to the test.
		problem := newProblem(ns, "cel-lens")
		problem.Spec.Agents.Planner.Name = "absent"
		mustCreate(problem, &factoryv1beta1.Agent{ObjectMeta: objectMeta(ns, "planner"),
			Spec: factoryv1beta1.AgentSpec{Image: "thopus/agent-go:dev", MaxRounds: rounds}})
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "problem-cel-lens-git"), &corev1.Secret{})).To(Succeed())
		}).Should(Succeed())
		task := newPlanTask(ns, name)
		task.Labels = map[string]string{factoryv1beta1.LabelProblem: "cel-lens", factoryv1beta1.LabelProblemRound: round}
		mustCreate(task)
		return task
	}
	sandboxEnv := func(g Gomega, name string) []any {
		sandbox := sandboxExists(g, ns, name)
		units, _, _ := unstructured.NestedSlice(sandbox.Object, "spec", "podTemplate", "spec", "containers")
		g.Expect(units).To(HaveLen(1))
		env, _ := units[0].(map[string]any)["env"].([]any)
		return env
	}
	verdict := func(name, commit, refusals string) {
		GinkgoHelper()
		task := &factoryv1beta1.Task{}
		Expect(k8sClient.Get(ctx, key(ns, name), task)).To(Succeed())
		Expect(patch(task, func() {
			task.Annotations = map[string]string{factoryv1beta1.AnnotationPlanChecked: commit}
			if refusals != "" {
				task.Annotations[factoryv1beta1.AnnotationPlanRefusals] = refusals
			}
		})).To(Succeed())
	}

	It("runs the planner on the Problem's round and ends Merged when the Problem accepts the plan", func() {
		roundTask("cel-lens-plan-2", 3, "2")

		By("starting the planner on the problem repository with the Problem's bot")
		var env []any
		Eventually(func(g Gomega) {
			env = sandboxEnv(g, "cel-lens-plan-2-r1-plan")
			task := getTask(g, ns, "cel-lens-plan-2")
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskImplementing))
			g.Expect(task.Status.Round).To(Equal(int32(1)))
			g.Expect(task.Status.Branch).To(Equal("plan/2"))
		}).Should(Succeed())
		Expect(env).To(ContainElements(
			map[string]any{"name": "THOPUS_ROLE", "value": "plan"},
			map[string]any{"name": "THOPUS_ROUND", "value": "2"},
			map[string]any{"name": "THOPUS_BRANCH", "value": "plan/2"},
			map[string]any{"name": "THOPUS_PROBLEM", "value": "cel-lens"},
			map[string]any{"name": "THOPUS_REPO_URL",
				"value": "http://forge.forge.svc.cluster.local:3000/" + ns + "/problem-cel-lens.git"},
			HaveKeyWithValue("valueFrom", HaveKeyWithValue("secretKeyRef",
				HaveKeyWithValue("name", "problem-cel-lens-git"))),
		))
		Expect(env).NotTo(ContainElement(HaveKeyWithValue("name", "THOPUS_UNIT")))
		Expect(env).NotTo(ContainElement(HaveKeyWithValue("name", "THOPUS_GOAL")))

		By("waiting for the Problem's verdict on the pushed plan")
		finishSandbox(ns, "cel-lens-plan-2-r1-plan", "cel-lens-plan-2",
			&agentrunner.Result{Role: "plan", Commit: "sha-p1", Summary: "Planned the linter."}, "")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-2")
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskChecking))
			g.Expect(task.Status.Commit).To(Equal("sha-p1"))
			g.Expect(task.Status.Summary).To(Equal("Planned the linter."))
			g.Expect(condition(task.Status.Conditions, ConditionProgressing)).To(
				HaveField("Message", "Waiting for the Problem to check the plan"))
		}).Should(Succeed())

		By("ignoring a verdict on another commit")
		verdict("cel-lens-plan-2", "sha-other", "")
		Consistently(func(g Gomega) {
			g.Expect(getTask(g, ns, "cel-lens-plan-2").Status.Phase).To(Equal(factoryv1beta1.TaskChecking))
		}, "1s").Should(Succeed())

		By("ending Merged when the Problem accepts it")
		verdict("cel-lens-plan-2", "sha-p1", "")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-2")
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskMerged))
			g.Expect(task.Status.CompletedAt).NotTo(BeNil())
			g.Expect(condition(task.Status.Conditions, ConditionSucceeded)).To(And(
				HaveField("Status", metav1.ConditionTrue), HaveField("Message", "The Problem accepted the plan")))
		}).Should(Succeed())
	})

	// The review of step 11: a planner's interrupted run resumes in place too,
	// through planSandbox, with the current Agent's pod template.
	It("resumes an interrupted planner in place with the current Agent", func() {
		roundTask("cel-lens-plan-3", 3, "3")
		const name = "cel-lens-plan-3-r1-plan"
		Eventually(func(g Gomega) { sandboxExists(g, ns, name) }).Should(Succeed())
		finishSandbox(ns, name, "cel-lens-plan-3", &agentrunner.Result{Role: "plan",
			Error: "claude failed: signal: killed", Interrupted: true}, "")
		Eventually(func(g Gomega) {
			mode, _, _ := unstructured.NestedString(sandboxExists(g, ns, name).Object, "spec", "operatingMode")
			g.Expect(mode).To(Equal(operatingModeSuspended))
			task := getTask(g, ns, "cel-lens-plan-3")
			g.Expect(task.Status.Resumes).To(Equal(int32(1)))
			g.Expect(task.Status.SandboxPod).NotTo(BeEmpty(), "the old pod is the run's until it goes")
		}, "20s").Should(Succeed())

		By("resuming it with the planner's new image once the pod is gone")
		// #214, for the planner: the Agent and the pod reach the operator's
		// cache through separate informers, in no set order, so the spec
		// changes the Agent and waits for the cache to have it before it
		// deletes the pod. #533: both happen inside a reconcile, right after
		// it read the Agent, as they could in one already under way; the run
		// it resumes once the pod is gone still gets the new image.
		changed := taskAgentReads.afterNext(key(ns, "planner"), func(ctx context.Context) error {
			var agent factoryv1beta1.Agent
			if err := k8sClient.Get(ctx, key(ns, "planner"), &agent); err != nil {
				return err
			}
			if err := patch(&agent, func() { agent.Spec.Image = "thopus/agent-go:new" }); err != nil {
				return err
			}
			if err := untilCached(ctx, agentCached(key(ns, "planner"), func(a *factoryv1beta1.Agent) bool {
				return a.Spec.Image == "thopus/agent-go:new"
			})); err != nil {
				return err
			}
			pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name}}
			if err := k8sClient.Delete(ctx, pod, client.GracePeriodSeconds(0)); err != nil {
				return err
			}
			return untilCached(ctx, goneFromCache(pod))
		})
		Eventually(changed, "20s").Should(Receive(BeNil()))
		Eventually(func(g Gomega) {
			sandbox := sandboxExists(g, ns, name)
			mode, _, _ := unstructured.NestedString(sandbox.Object, "spec", "operatingMode")
			g.Expect(mode).To(Equal(operatingModeRunning))
			pod := sandboxPodSpec(g, sandbox)
			g.Expect(pod.Containers[0].Image).To(Equal("thopus/agent-go:new"), "the current Agent's image")
			g.Expect(pod.Containers[0].Env).To(ContainElements(
				corev1.EnvVar{Name: "THOPUS_ROLE", Value: "plan"},
				corev1.EnvVar{Name: "THOPUS_ROUND", Value: "3"},
				corev1.EnvVar{Name: "THOPUS_BRANCH", Value: "plan/3"}))
			task := getTask(g, ns, "cel-lens-plan-3")
			g.Expect(task.Status.SandboxPod).To(BeEmpty(), "the Task forgets the old pod")
			g.Expect(task.Status.Sandbox).To(Equal(name))
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskImplementing))
			g.Expect(task.Status.Round).To(Equal(int32(1)))
			g.Expect(task.Status.Reruns).To(BeZero())
		}, "20s").Should(Succeed())
	})

	It("tries again with the Problem's reasons, and fails after the planner's rounds", func() {
		roundTask("cel-lens-plan-1", 2, "1")
		Eventually(func(g Gomega) { sandboxExists(g, ns, "cel-lens-plan-1-r1-plan") }).Should(Succeed())
		finishSandbox(ns, "cel-lens-plan-1-r1-plan", "cel-lens-plan-1",
			&agentrunner.Result{Role: "plan", Commit: "sha-p1"}, "")
		Eventually(func(g Gomega) {
			g.Expect(getTask(g, ns, "cel-lens-plan-1").Status.Commit).To(Equal("sha-p1"))
		}).Should(Succeed())

		By("starting the next try with the reasons as feedback")
		verdict("cel-lens-plan-1", "sha-p1", "Unit/web: type is missing")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(task.Status.Round).To(Equal(int32(2)))
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskImplementing))
			g.Expect(task.Status.Feedback).To(Equal("The Problem refused the plan:\nUnit/web: type is missing"))
			g.Expect(sandboxEnv(g, "cel-lens-plan-1-r2-plan")).To(ContainElements(
				map[string]any{"name": "THOPUS_ROUND", "value": "1"},
				map[string]any{"name": "THOPUS_FEEDBACK", "value": task.Status.Feedback},
			), "every try plans the same Problem round")
		}).Should(Succeed())

		By("waiting for a verdict on the new commit, not the old one")
		finishSandbox(ns, "cel-lens-plan-1-r2-plan", "cel-lens-plan-1",
			&agentrunner.Result{Role: "plan", Commit: "sha-p2"}, "")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskChecking))
			g.Expect(task.Status.Commit).To(Equal("sha-p2"))
		}).Should(Succeed())

		By("failing when the last try is refused too")
		verdict("cel-lens-plan-1", "sha-p2", "Unit/web: still no type")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "cel-lens-plan-1")
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskFailed))
			g.Expect(condition(task.Status.Conditions, ConditionSucceeded)).To(And(
				HaveField("Status", metav1.ConditionFalse), HaveField("Message", ContainSubstring("Failed after 2 rounds"))))
		}).Should(Succeed())
	})

	It("waits for its Problem, and fails without the Problem's round", func() {
		task := newPlanTask(ns, "orphan")
		mustCreate(task)
		Eventually(func(g Gomega) {
			g.Expect(condition(getTask(g, ns, "orphan").Status.Conditions, ConditionProgressing)).To(And(
				HaveField("Reason", "ProblemNotFound"), HaveField("Status", metav1.ConditionFalse)))
		}).Should(Succeed())

		roundTask("unlabelled", 3, "")
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "unlabelled")
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskFailed))
			g.Expect(condition(task.Status.Conditions, ConditionSucceeded)).To(
				HaveField("Message", ContainSubstring(factoryv1beta1.LabelProblemRound)))
		}).Should(Succeed())
		Consistently(func(g Gomega) {
			sandbox := newSandbox()
			err := k8sClient.Get(ctx, key(ns, "unlabelled-r1-plan"), sandbox)
			g.Expect(apierrors.IsNotFound(err)).To(BeTrue())
		}, "1s").Should(Succeed())
	})
})
