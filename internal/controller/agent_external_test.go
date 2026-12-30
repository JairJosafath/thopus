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
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

var (
	envtestAdminOnce sync.Once
	envtestAdminName string
)

// envtestAdmin is the user k8sClient authenticates as, which the API server
// says: envtest's admin, in system:masters. A person, to
// config/policy/external_agent_policy.yaml, so an external Agent k8sClient
// writes names it as delegateOf (#309).
func envtestAdmin() string {
	GinkgoHelper()
	envtestAdminOnce.Do(func() {
		review := &authenticationv1.SelfSubjectReview{}
		Expect(k8sClient.Create(ctx, review)).To(Succeed())
		envtestAdminName = review.Status.UserInfo.Username
	})
	Expect(envtestAdminName).NotTo(BeEmpty())
	Expect(envtestAdminName).NotTo(HavePrefix("system:"))
	return envtestAdminName
}

// externalAgentNamed is an external Agent that works as account laptop and
// may fill roles, registered by envtest's admin as its own delegate.
func externalAgentNamed(ns, name string, roles ...factoryv1beta1.ExternalRole) *factoryv1beta1.Agent {
	return &factoryv1beta1.Agent{ObjectMeta: objectMeta(ns, name), Spec: factoryv1beta1.AgentSpec{
		Harness: factoryv1beta1.HarnessExternal,
		External: &factoryv1beta1.AgentExternal{Account: "laptop", Roles: roles,
			DelegateOf: envtestAdmin()},
	}}
}

// #305: Agent's CEL rules for the external harness, each one's failing case.
var _ = Describe("An external Agent's rules", func() {
	var ns string
	BeforeEach(func() { ns = newProjectNamespace() })

	It("is taken with an account, roles and nothing of a sandbox, and gets the lease's defaults", func() {
		agent := externalAgentNamed(ns, "laptop", factoryv1beta1.ExternalImplementer, factoryv1beta1.ExternalSpecWriter)
		mustCreate(agent)
		Expect(k8sClient.Get(ctx, key(ns, "laptop"), agent)).To(Succeed())
		Expect(agent.Spec.External.LeaseMinutes).To(Equal(int32(60)))
		Expect(agent.Spec.External.GraceMinutes).To(Equal(int32(5)))
		Expect(agent.Spec.Image).To(BeEmpty())
	})

	It("takes all four roles and a code, and keeps what the operator reports (#962)", func() {
		agent := externalAgentNamed(ns, "your-ai", factoryv1beta1.ExternalImplementer,
			factoryv1beta1.ExternalSpecWriter, factoryv1beta1.ExternalTriager, factoryv1beta1.ExternalPlanner)
		agent.Spec.External.CodeSecretRef = &factoryv1beta1.LocalRef{Name: "ui-" + strings.Repeat("a", 20)}
		mustCreate(agent)

		By("the operator writing the status under its own role")
		at := metav1.NewTime(time.Now().Truncate(time.Second))
		operator := asUser(managerUser)
		orig := agent.DeepCopy()
		agent.Status.External = &factoryv1beta1.AgentExternalStatus{Account: "laptop", AccountMade: true,
			CodeSecret: agent.Spec.External.CodeSecretRef.Name, CodeExpiresAt: &at, ConnectedAt: &at, LastSignAt: &at}
		setCondition(&agent.Status.Conditions, agent.Generation, factoryv1beta1.ConditionConnected,
			metav1.ConditionTrue, factoryv1beta1.ReasonAgentConnected, "Account laptop is connected")
		want := agent.Status.DeepCopy()
		Expect(operator.Status().Patch(ctx, agent, client.MergeFrom(orig))).To(Succeed())
		Expect(k8sClient.Get(ctx, key(ns, agent.Name), agent)).To(Succeed())
		Expect(agent.Status.External).To(Equal(want.External))
		Expect(condition(agent.Status.Conditions, factoryv1beta1.ConditionConnected)).NotTo(BeNil())
	})

	DescribeTable("refuses a bad Agent",
		func(mutate func(*factoryv1beta1.Agent), message string) {
			agent := externalAgentNamed(ns, "bad", factoryv1beta1.ExternalImplementer)
			mutate(agent)
			Expect(k8sClient.Create(ctx, agent)).To(MatchError(ContainSubstring(message)))
		},
		Entry("a role outside the enum", func(a *factoryv1beta1.Agent) {
			a.Spec.External.Roles = []factoryv1beta1.ExternalRole{"reviewer"}
		}, `Unsupported value: "reviewer"`),
		Entry("an empty roles", func(a *factoryv1beta1.Agent) {
			a.Spec.External.Roles = []factoryv1beta1.ExternalRole{}
		}, "spec.external.roles"),
		Entry("external without the harness", func(a *factoryv1beta1.Agent) {
			a.Spec.Harness = factoryv1beta1.HarnessClaudeCode
			a.Spec.Image = "thopus/agent-go:dev"
		}, "set external exactly when harness is external"),
		Entry("the harness without external", func(a *factoryv1beta1.Agent) {
			a.Spec.External = nil
		}, "set external exactly when harness is external"),
		Entry("an image beside it", func(a *factoryv1beta1.Agent) {
			a.Spec.Image = "thopus/agent-go:dev"
		}, "an external Agent has no image, model, credentialsSecretRef, resources or env"),
		Entry("a model beside it", func(a *factoryv1beta1.Agent) {
			a.Spec.Model = "claude-sonnet-5-5"
		}, "an external Agent has no image, model, credentialsSecretRef, resources or env"),
		Entry("a credentialsSecretRef beside it", func(a *factoryv1beta1.Agent) {
			a.Spec.CredentialsSecretRef = &factoryv1beta1.LocalRef{Name: "claude-credentials"}
		}, "an external Agent has no image, model, credentialsSecretRef, resources or env"),
		Entry("resources beside it", func(a *factoryv1beta1.Agent) {
			a.Spec.Resources = corev1.ResourceRequirements{Limits: corev1.ResourceList{
				corev1.ResourceMemory: resource.MustParse("1Gi")}}
		}, "an external Agent has no image, model, credentialsSecretRef, resources or env"),
		Entry("resource requests beside it", func(a *factoryv1beta1.Agent) {
			a.Spec.Resources = corev1.ResourceRequirements{Requests: corev1.ResourceList{
				corev1.ResourceCPU: resource.MustParse("1")}}
		}, "an external Agent has no image, model, credentialsSecretRef, resources or env"),
		Entry("env beside it", func(a *factoryv1beta1.Agent) {
			a.Spec.Env = []corev1.EnvVar{{Name: "THOPUS_AGENT_FAKE", Value: "1"}}
		}, "an external Agent has no image, model, credentialsSecretRef, resources or env"),
		Entry("a nodeSelector beside it (#123)", func(a *factoryv1beta1.Agent) {
			a.Spec.NodeSelector = map[string]string{"pool": "agents"}
		}, "an external Agent has no nodeSelector, tolerations, affinity or runtimeClassName"),
		Entry("tolerations beside it (#123)", func(a *factoryv1beta1.Agent) {
			a.Spec.Tolerations = []corev1.Toleration{{Key: "spot", Operator: corev1.TolerationOpExists}}
		}, "an external Agent has no nodeSelector, tolerations, affinity or runtimeClassName"),
		Entry("an affinity beside it (#123)", func(a *factoryv1beta1.Agent) {
			a.Spec.Affinity = &corev1.Affinity{}
		}, "an external Agent has no nodeSelector, tolerations, affinity or runtimeClassName"),
		Entry("a runtimeClassName beside it (#123)", func(a *factoryv1beta1.Agent) {
			a.Spec.RuntimeClassName = "gvisor"
		}, "an external Agent has no nodeSelector, tolerations, affinity or runtimeClassName"),
		Entry("OpenCode without a model (#787)", func(a *factoryv1beta1.Agent) {
			a.Spec.Harness, a.Spec.Image = factoryv1beta1.HarnessOpenCode, "thopus/agent-go:dev"
			a.Spec.External = nil
		}, "harness opencode needs a model"),
		Entry("a lease under its bound", func(a *factoryv1beta1.Agent) {
			a.Spec.External.LeaseMinutes = 9
		}, "spec.external.leaseMinutes"),
		Entry("a lease over its bound", func(a *factoryv1beta1.Agent) {
			a.Spec.External.LeaseMinutes = 1441
		}, "spec.external.leaseMinutes"),
		Entry("a grace under its bound", func(a *factoryv1beta1.Agent) {
			a.Spec.External.GraceMinutes = -1
		}, "spec.external.graceMinutes"),
		Entry("a grace over its bound", func(a *factoryv1beta1.Agent) {
			a.Spec.External.GraceMinutes = 61
		}, "spec.external.graceMinutes"),
		Entry("a code in a Secret that holds a token for an address (#962)", func(a *factoryv1beta1.Agent) {
			a.Spec.External.CodeSecretRef = &factoryv1beta1.LocalRef{Name: "ui-" + strings.Repeat("a", 20) + ".github.com"}
		}, "codeSecretRef names a one-time code's Secret"),
		Entry("a code in the factory's own Secret (#962)", func(a *factoryv1beta1.Agent) {
			a.Spec.External.CodeSecretRef = &factoryv1beta1.LocalRef{Name: "claude-credentials"}
		}, "codeSecretRef names a one-time code's Secret"),
		Entry("an account that is no login", func(a *factoryv1beta1.Agent) {
			a.Spec.External.Account = "jane doe"
		}, "spec.external.account"),
	)

	It("keeps its harness on either side of external", func() {
		outside := externalAgentNamed(ns, "laptop", factoryv1beta1.ExternalImplementer)
		inside := newAgent(ns, 2)
		mustCreate(outside, inside)
		Expect(patch(outside, func() {
			outside.Spec.Harness = factoryv1beta1.HarnessClaudeCode
			outside.Spec.External = nil
			outside.Spec.Image = "thopus/agent-go:dev"
		})).To(MatchError(ContainSubstring("harness can't change to or from external")))
		Expect(patch(inside, func() {
			inside.Spec.Harness = factoryv1beta1.HarnessExternal
			inside.Spec.Image = ""
			inside.Spec.External = &factoryv1beta1.AgentExternal{Account: "laptop",
				Roles: []factoryv1beta1.ExternalRole{factoryv1beta1.ExternalImplementer}, DelegateOf: envtestAdmin()}
		})).To(MatchError(ContainSubstring("harness can't change to or from external")))

		By("changing between the harnesses the factory runs, and an external Agent's roles")
		Expect(k8sClient.Get(ctx, key(ns, inside.Name), inside)).To(Succeed())
		Expect(k8sClient.Get(ctx, key(ns, outside.Name), outside)).To(Succeed())
		Expect(patch(inside, func() { inside.Spec.Harness = factoryv1beta1.HarnessStandIn })).To(Succeed())
		Expect(patch(outside, func() {
			outside.Spec.External.Roles = []factoryv1beta1.ExternalRole{factoryv1beta1.ExternalTriager}
		})).To(Succeed())
	})
})

// #305: an external Agent stands only where decision 5 lets it; anywhere
// else the Crew or the Task stops with ExternalNotAllowed and nothing runs.
// A hand-made Task runs outside only while a Crew names its Agent (#308).
var _ = Describe("Where an external Agent may stand", func() {
	It("stops a Crew whose reviewer is external, and starts no Task", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		mustCreate(newAgent(ns, 2), externalAgentNamed(ns, "reviewer", factoryv1beta1.ExternalImplementer))
		gitFake.AddIssue(ns, "orders-api", "Validate orders", clearIssue, []string{model.LabelReady})
		mustCreate(newCrew(ns))

		Eventually(func(g Gomega) {
			crew := getCrew(g, ns)
			g.Expect(crew.Status.Phase).To(Equal(factoryv1beta1.CrewWaiting))
			cond := condition(crew.Status.Conditions, ConditionReady)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(model.ReasonExternalNotAllowed))
			g.Expect(cond.Message).To(Equal("Agent reviewer is external, and a reviewer always runs in the cluster"))
		}).Should(Succeed())
		Consistently(func() []factoryv1beta1.Task {
			var tasks factoryv1beta1.TaskList
			Expect(k8sClient.List(ctx, &tasks)).To(Succeed())
			var mine []factoryv1beta1.Task
			for _, t := range tasks.Items {
				if t.Namespace == ns {
					mine = append(mine, t)
				}
			}
			return mine
		}, 3*time.Second).Should(BeEmpty())
	})

	It("stops a Crew whose external implementer does not list the role", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		mustCreate(externalAgentNamed(ns, "claude", factoryv1beta1.ExternalTriager), &factoryv1beta1.Agent{
			ObjectMeta: objectMeta(ns, "reviewer"), Spec: factoryv1beta1.AgentSpec{Image: "thopus/agent-go:dev"}})
		mustCreate(newCrew(ns))
		Eventually(func(g Gomega) {
			cond := condition(getCrew(g, ns).Status.Conditions, ConditionReady)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(model.ReasonExternalNotAllowed))
			g.Expect(cond.Message).To(ContainSubstring("do not list implementer"))
		}).Should(Succeed())

		By("going on once the Agent lists it")
		agent := &factoryv1beta1.Agent{}
		Expect(k8sClient.Get(ctx, key(ns, "claude"), agent)).To(Succeed())
		Expect(patch(agent, func() {
			agent.Spec.External.Roles = append(agent.Spec.External.Roles, factoryv1beta1.ExternalImplementer)
		})).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(getCrew(g, ns).Status.Phase).To(Equal(factoryv1beta1.CrewIdle))
		}).Should(Succeed())
	})

	DescribeTable("stops a hand-made Task and runs nothing",
		func(build func(ns string) *factoryv1beta1.Task, reason, message string) {
			ns := newProjectNamespace()
			readyUnit(ns)
			mustCreate(externalAgentNamed(ns, "laptop", factoryv1beta1.ExternalImplementer),
				newAgent(ns, 2))
			task := build(ns)
			mustCreate(task)
			Eventually(func(g Gomega) {
				cond := condition(getTask(g, ns, task.Name).Status.Conditions, ConditionProgressing)
				g.Expect(cond).NotTo(BeNil())
				g.Expect(cond.Reason).To(Equal(reason))
				g.Expect(cond.Message).To(ContainSubstring(message))
			}).Should(Succeed())
			Consistently(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, task.Name+"-r1-implement"), newSandbox()))
			}, 2*time.Second).Should(BeTrue())
			Expect(getTask(Default, ns, task.Name).Status.Phase).To(Equal(factoryv1beta1.TaskPending))
		},
		Entry("its reviewer external", func(ns string) *factoryv1beta1.Task {
			task := newTask(ns, "reviewed-outside", "")
			task.Spec.Issue = 2
			task.Spec.ReviewerRef = &factoryv1beta1.LocalRef{Name: "laptop"}
			return task
		}, model.ReasonExternalNotAllowed, "Agent laptop is external, and a reviewer always runs in the cluster"),
		Entry("its external implementer with no reviewer, reviewing its own work", func(ns string) *factoryv1beta1.Task {
			task := newTask(ns, "self-reviewed", "")
			task.Spec.Issue = 2
			task.Spec.AgentRef = factoryv1beta1.LocalRef{Name: "laptop"}
			return task
		}, model.ReasonExternalNotAllowed, "Agent laptop is external, and a reviewer always runs in the cluster"),
		Entry("its external implementer on a goal", func(ns string) *factoryv1beta1.Task {
			task := newTask(ns, "goal", "Validate orders.")
			task.Spec.AgentRef = factoryv1beta1.LocalRef{Name: "laptop"}
			task.Spec.ReviewerRef = &factoryv1beta1.LocalRef{Name: "claude"}
			return task
		}, model.ReasonExternalNotAllowed, "needs a Task with an issue"),
		Entry("#308 its external implementer on an issue, which no Crew of its Unit names",
			func(ns string) *factoryv1beta1.Task {
				task := newTask(ns, "outside", "")
				task.Spec.Issue = 2
				task.Spec.AgentRef = factoryv1beta1.LocalRef{Name: "laptop"}
				task.Spec.ReviewerRef = &factoryv1beta1.LocalRef{Name: "claude"}
				return task
			}, model.ReasonExternalNotAllowed, "no Crew of Unit orders-api names it as its implementer"),
	)

	It("stops a Plan Task whose external planner lists the role, until one is built (#962)", func() {
		ns := newProjectNamespace()
		mustCreate(externalAgentNamed(ns, "your-ai", factoryv1beta1.ExternalPlanner))
		mustCreate(newProblem(ns, "shop"))
		task := newPlanTask(ns, "shop-plan-9")
		task.Spec.ProblemRef = &factoryv1beta1.LocalRef{Name: "shop"}
		task.Spec.Issue = 2
		task.Spec.AgentRef = factoryv1beta1.LocalRef{Name: "your-ai"}
		task.Labels = map[string]string{factoryv1beta1.LabelProblemRound: "9"}
		mustCreate(task)
		Eventually(func(g Gomega) {
			cond := condition(getTask(g, ns, task.Name).Status.Conditions, ConditionProgressing)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(model.ReasonExternalNotAllowed))
			g.Expect(cond.Message).To(ContainSubstring("a planner always runs in the cluster"))
		}).Should(Succeed())
	})

	It("stops a Triage Task whose external triager does not list the role", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		mustCreate(externalAgentNamed(ns, "laptop", factoryv1beta1.ExternalImplementer))
		task := newTask(ns, "triage", "")
		task.Spec.Kind = factoryv1beta1.TaskTriage
		task.Spec.Issue = 2
		task.Spec.AgentRef = factoryv1beta1.LocalRef{Name: "laptop"}
		mustCreate(task)
		Eventually(func(g Gomega) {
			cond := condition(getTask(g, ns, "triage").Status.Conditions, ConditionProgressing)
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(model.ReasonExternalNotAllowed))
			g.Expect(cond.Message).To(ContainSubstring("do not list triager"))
		}).Should(Succeed())
	})
})
