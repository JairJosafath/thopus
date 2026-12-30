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
	"strings"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
	psaapi "k8s.io/pod-security-admission/api"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/fenceprobe"
	"github.com/JairJosafath/thopus/internal/model"
)

const fenceTestImage = "registry.test/thopus:1.2.3"

// operatorPod is the operator's own pod, with a sidecar before the manager.
func operatorPod(ns string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: objectMeta(ns, "operator"), Spec: corev1.PodSpec{
		ImagePullSecrets: []corev1.LocalObjectReference{{Name: "ghcr"}},
		Containers: []corev1.Container{{Name: "sidecar", Image: "registry.test/sidecar:1"},
			{Name: "manager", Image: fenceTestImage, ImagePullPolicy: corev1.PullIfNotPresent}}}}
}

// #778: the check's pods hold no right a cluster could refuse them for: they
// pass Pod Security restricted, carry no token and run the operator's image.
func TestFenceCheckPods778(t *testing.T) {
	t.Parallel()
	f := &FenceChecker{Namespace: "thopus-system", Placement: SandboxPlacement{
		NodeSelector: map[string]string{"pool": "agents"}, RuntimeClassName: "gvisor"}}
	pod := f.fencePod(operatorPod("thopus-system"), "abcde", fenceControl, fenceprobe.Dial, "--addr=10.0.0.7:8080")
	if refused := podSecurityRefusals(t, psaapi.LevelRestricted, &pod.Spec); len(refused) != 0 {
		t.Errorf("Pod Security restricted refuses it: %v", refused)
	}
	c := pod.Spec.Containers[0]
	if c.Image != fenceTestImage || c.ImagePullPolicy != corev1.PullIfNotPresent || len(pod.Spec.ImagePullSecrets) != 1 {
		t.Errorf("it runs %s (%s, %v), want the manager's image and pull Secrets", c.Image, c.ImagePullPolicy, pod.Spec.ImagePullSecrets)
	}
	if token := pod.Spec.AutomountServiceAccountToken; token == nil || *token {
		t.Error("it mounts a ServiceAccount token")
	}
	if !*c.SecurityContext.ReadOnlyRootFilesystem || len(pod.Spec.Volumes) != 0 {
		t.Error("it can write to its node")
	}
	if pod.Spec.NodeSelector["pool"] != "agents" || pod.Spec.RuntimeClassName == nil {
		t.Error("it isn't placed where agents run")
	}
}

// upToLastHyphen is what the Amazon VPC CNI's network policy agent tells the
// pods of a namespace apart by (GetPodIdentifier in aws-network-policy-agent's
// pkg/utils/utils.go): pods on one node that share it share their policies.
func upToLastHyphen(pod string) string {
	if before, _, found := strings.CutLast(pod, "-"); found {
		return before
	}
	return pod
}

// #914: no two pods of the check, of one run or of two, have the same name up
// to the last hyphen, so the fenced pod's policy never applies to the control
// or the listener, nor one check's to the next's.
func TestFenceCheckPodNames914(t *testing.T) {
	t.Parallel()
	f := &FenceChecker{Namespace: "thopus-system"}
	seen := map[string]string{}
	for _, run := range []string{"abcde", "fghij"} {
		for _, part := range []string{fenceListener, fenceControl, fenceFenced} {
			name := f.fencePod(operatorPod("thopus-system"), run, part, fenceprobe.Dial).Name
			if other, taken := seen[upToLastHyphen(name)]; taken {
				t.Errorf("%s and %s are both %s up to the last hyphen", name, other, upToLastHyphen(name))
			}
			seen[upToLastHyphen(name)] = name
			if wrong := validation.IsDNS1123Label(name); len(wrong) != 0 {
				t.Errorf("%s is no DNS label, which a pod's hostname is: %v", name, wrong)
			}
		}
	}
}

// #778: the checker asks the cluster with three pods, and tells an open fence
// from a check that couldn't run. The spec stands in for the kubelet.
var _ = Describe("Fence check", func() {
	var (
		ns      string
		checker *FenceChecker
	)
	BeforeEach(func() {
		ns = newProjectNamespace()
		checker = &FenceChecker{Client: managerClient, APIReader: managerAPIReader, Namespace: ns,
			PodName: "operator", ClosedRanges: []string{"100.64.0.0/10"}, Poll: 50 * time.Millisecond}
	})

	type answer struct {
		state model.FenceState
		why   string
	}
	probe := func(ctx context.Context) <-chan answer {
		got := make(chan answer, 1)
		go func() {
			defer GinkgoRecover()
			state, why := checker.probe(ctx)
			got <- answer{state, why}
		}()
		return got
	}
	part := func(g Gomega, name string) *corev1.Pod {
		GinkgoHelper()
		var pods corev1.PodList
		g.Expect(k8sClient.List(ctx, &pods, client.InNamespace(ns), client.MatchingLabels{LabelFenceCheck: name})).To(Succeed())
		g.Expect(pods.Items).To(HaveLen(1))
		return &pods.Items[0]
	}
	setStatus := func(name string, change func(*corev1.PodStatus)) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			pod := part(g, name)
			change(&pod.Status)
			g.Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		}).Should(Succeed())
	}
	listen := func() {
		GinkgoHelper()
		setStatus(fenceListener, func(s *corev1.PodStatus) {
			s.Phase, s.PodIP, s.PodIPs = corev1.PodRunning, "10.1.2.3", []corev1.PodIP{{IP: "10.1.2.3"}}
		})
	}
	schedule := func(name string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.SubResource("binding").Create(ctx, part(g, name),
				&corev1.Binding{Target: corev1.ObjectReference{Kind: "Node", Name: "node-1"}})).To(Succeed())
		}).Should(Succeed())
	}
	finish := func(name string, result model.DialResult) {
		GinkgoHelper()
		setStatus(name, func(s *corev1.PodStatus) {
			s.Phase = corev1.PodSucceeded
			s.ContainerStatuses = []corev1.ContainerStatus{{Name: fenceprobe.Command, State: corev1.ContainerState{
				Terminated: &corev1.ContainerStateTerminated{Reason: "Completed", Message: string(result)}}}}
		})
	}
	nothingLeft := func() {
		GinkgoHelper()
		for _, list := range []client.ObjectList{&corev1.PodList{}, &networkingv1.NetworkPolicyList{}} {
			Expect(k8sClient.List(ctx, list, client.InNamespace(ns), client.HasLabels{LabelFenceCheck})).To(Succeed())
			Expect(metaItems(list)).To(BeEmpty())
		}
	}

	DescribeTable("reads the cluster's answer and leaves nothing behind",
		func(control, fenced model.DialResult, want model.FenceState, why string) {
			mustCreate(operatorPod(ns))
			got := probe(ctx)
			listen()
			schedule(fenceControl)

			By("fencing the third pod as an agent's, on the control's node")
			Eventually(func(g Gomega) {
				pod := part(g, fenceFenced)
				g.Expect(pod.Spec.Affinity).To(Equal(onNode("node-1")))
				g.Expect(pod.Spec.Containers[0].Args).To(ContainElement("--addr=10.1.2.3:8080"))
				var policies networkingv1.NetworkPolicyList
				g.Expect(k8sClient.List(ctx, &policies, client.InNamespace(ns), client.HasLabels{LabelFenceCheck})).To(Succeed())
				g.Expect(policies.Items).To(HaveLen(1))
				g.Expect(policies.Items[0].Spec).To(Equal(
					fencePolicySpec(map[string]string{LabelFenceCheck: fenceFenced}, fenceEgress(nil, []string{"100.64.0.0/10"}, nil))))
				g.Expect(part(g, fenceControl).Labels).NotTo(HaveKeyWithValue(LabelFenceCheck, fenceFenced))
				// #914: nor does it share the fenced pod's policy by its name.
				names := map[string]bool{}
				for _, name := range []string{fenceListener, fenceControl, fenceFenced} {
					names[upToLastHyphen(part(g, name).Name)] = true
				}
				g.Expect(names).To(HaveLen(3))
			}).Should(Succeed())
			finish(fenceControl, control)
			finish(fenceFenced, fenced)

			var a answer
			Eventually(got).Should(Receive(&a))
			Expect(a.state).To(Equal(want))
			Expect(a.why).To(ContainSubstring(why))
			nothingLeft()
		},
		Entry("enforced", model.DialReached, model.DialRefused, model.FenceEnforced, ""),
		Entry("ignored", model.DialReached, model.DialReached, model.FenceOpen, ""),
		Entry("a network that carries nothing", model.DialRefused, model.DialRefused, model.FenceUnknown, "proves nothing"),
		Entry("a pod that told nothing", model.DialReached, model.DialResult(""), model.FenceUnknown, "without an answer"),
	)

	It("says what held a pod that never ran", func() {
		mustCreate(operatorPod(ns))
		short, stop := context.WithTimeout(ctx, 2*time.Second)
		defer stop()
		got := probe(short)
		setStatus(fenceListener, func(s *corev1.PodStatus) {
			s.ContainerStatuses = []corev1.ContainerStatus{{Name: fenceprobe.Command, State: corev1.ContainerState{
				Waiting: &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff"}}}}
		})
		var a answer
		Eventually(got).Should(Receive(&a))
		Expect(a.state).To(Equal(model.FenceUnknown))
		Expect(a.why).To(Equal("its listening pod didn't get there in time: ImagePullBackOff"))
		nothingLeft()
	})

	It("believes no refusal once the listening pod is gone", func() {
		mustCreate(operatorPod(ns))
		got := probe(ctx)
		listen()
		schedule(fenceControl)
		finish(fenceControl, model.DialReached)
		setStatus(fenceListener, func(s *corev1.PodStatus) { s.Phase = corev1.PodFailed })
		finish(fenceFenced, model.DialRefused)
		Eventually(got).Should(Receive(Equal(answer{model.FenceUnknown, "the listening pod ended before the check did"})))
	})

	It("can't tell without its own pod", func() {
		state, why := checker.probe(ctx)
		Expect(state).To(Equal(model.FenceUnknown))
		Expect(why).To(ContainSubstring("couldn't read its own pod"))
	})
})

// #778: what a check found is on every Project, and on or before every Task.
var _ = Describe("Fence answer", func() {
	var ns string
	knows := func(state model.FenceState, hold bool) {
		suiteFence.mu.Lock()
		suiteFence.HoldUnfenced = hold
		suiteFence.mu.Unlock()
		suiteFence.set(model.FenceCheck{State: state, At: time.Now()})
	}
	BeforeEach(func() {
		ns = newProjectNamespace()
		DeferCleanup(func() {
			knows(model.FenceEnforced, false)
			suiteFence.mu.Lock()
			defer suiteFence.mu.Unlock()
			suiteFence.known, suiteFence.check = false, model.FenceCheck{}
		})
	})
	projectSays := func(status metav1.ConditionStatus, reason string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			var project factoryv1beta1.Project
			g.Expect(k8sClient.Get(ctx, key(ns, ns), &project)).To(Succeed())
			g.Expect(condition(project.Status.Conditions, factoryv1beta1.ConditionFenceEnforced)).To(And(
				Not(BeNil()), HaveField("Status", status), HaveField("Reason", reason)))
		}).Should(Succeed())
	}
	fenced := func(g Gomega, name string) *metav1.Condition {
		return condition(getTask(g, ns, name).Status.Conditions, factoryv1beta1.ConditionFenced)
	}

	It("reports each change on the Project, and reads the last one back after a restart", func() {
		readyUnit(ns)
		knows(model.FenceEnforced, false)
		projectSays(metav1.ConditionTrue, model.ReasonFenceEnforced)
		knows(model.FenceOpen, false)
		projectSays(metav1.ConditionFalse, model.ReasonFenceOpen)

		restarted := &FenceChecker{Client: managerClient, APIReader: managerAPIReader}
		Eventually(func(g Gomega) {
			g.Expect(restarted.recall(ctx)).To(Succeed())
			g.Expect(restarted.open()).To(BeTrue())
		}).Should(Succeed())
		knows(model.FenceUnknown, false)
		projectSays(metav1.ConditionUnknown, model.ReasonFenceChecking)
	})

	It("runs an agent on an open fence by default, and says so on its Task", func() {
		knows(model.FenceOpen, false)
		readyUnit(ns)
		mustCreate(newAgent(ns, 3), newTask(ns, "add-crop", "Add crop"))
		Eventually(func(g Gomega) {
			sandboxExists(g, ns, "add-crop-r1-implement")
			g.Expect(fenced(g, "add-crop")).To(And(Not(BeNil()), HaveField("Status", metav1.ConditionFalse),
				HaveField("Reason", model.ReasonFenceNotEnforced)))
		}).Should(Succeed())
	})

	It("records a run that was under way when the fence was found open, and none on an enforced one", func() {
		knows(model.FenceEnforced, false)
		readyUnit(ns)
		mustCreate(newAgent(ns, 3), newTask(ns, "add-crop", "Add crop"))
		Eventually(func(g Gomega) { sandboxExists(g, ns, "add-crop-r1-implement") }).Should(Succeed())
		Consistently(func(g Gomega) { g.Expect(fenced(g, "add-crop")).To(BeNil()) }).Should(Succeed())
		knows(model.FenceOpen, false)
		Eventually(func(g Gomega) { g.Expect(fenced(g, "add-crop")).NotTo(BeNil()) }).Should(Succeed())
	})

	It("holds agents until a check finds the fence, when the install says so", func() {
		knows(model.FenceUnknown, true)
		readyUnit(ns)
		mustCreate(newAgent(ns, 3), newTask(ns, "add-crop", "Add crop"))
		waits := func(message string) {
			GinkgoHelper()
			Eventually(func(g Gomega) {
				g.Expect(condition(getTask(g, ns, "add-crop").Status.Conditions, ConditionProgressing)).To(And(Not(BeNil()),
					HaveField("Reason", model.ReasonFenceNotEnforced), HaveField("Message", ContainSubstring(message))))
			}).Should(Succeed())
		}
		waits("is checking whether")
		knows(model.FenceOpen, true)
		waits("ignores NetworkPolicies")
		Consistently(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "add-crop-r1-implement"), newSandbox()))
		}).Should(BeTrue())
		knows(model.FenceEnforced, true)
		Eventually(func(g Gomega) { sandboxExists(g, ns, "add-crop-r1-implement") }).Should(Succeed())
		Expect(fenced(Default, "add-crop")).To(BeNil())
	})
})
