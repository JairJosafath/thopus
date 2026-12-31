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
	"errors"
	"strings"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	eventsv1 "k8s.io/api/events/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/ports"
)

// connectSkew moves the clock of the one-time codes ahead of the real one.
var connectSkew atomic.Int64

// connectNow is the AgentConnectReconciler's clock in the suite.
func connectNow() time.Time { return time.Now().Add(time.Duration(connectSkew.Load())) }

// newConnectCode stores a one-time code as the page does, as c's user, and
// returns it with its Secret's name.
func newConnectCode(c client.Client, ns string) (secret, code string) {
	GinkgoHelper()
	secret, code = "ui-"+strings.ToLower(rand.Text()), rand.Text()+rand.Text()
	Expect(c.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: secret,
		Labels: map[string]string{factoryv1beta1.LabelMadeIn: factoryv1beta1.MadeInUI}}, Immutable: new(true),
		Type: corev1.SecretTypeOpaque, Data: map[string][]byte{codeSecretKey: []byte(code)}})).To(Succeed())
	return secret, code
}

// connectingAgent registers external Agent my-ai as account, with a new code.
func connectingAgent(ns, account string) (agent *factoryv1beta1.Agent, code string) {
	GinkgoHelper()
	secret, code := newConnectCode(k8sClient, ns)
	agent = externalAgentNamed(ns, "my-ai", factoryv1beta1.ExternalImplementer, factoryv1beta1.ExternalPlanner)
	agent.Spec.External.Account = account
	agent.Spec.External.CodeSecretRef = &factoryv1beta1.LocalRef{Name: secret}
	mustCreate(agent)
	DeferCleanup(func() { Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, agent))).To(Succeed()) })
	return agent, code
}

// expectConnection waits for the Agent's condition Connected to have reason and
// for the Secret of its code to be gone, and returns the condition's message.
func expectConnection(agent *factoryv1beta1.Agent, reason string) string {
	GinkgoHelper()
	message := ""
	Eventually(func(g Gomega) {
		g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(agent), agent)).To(Succeed())
		c := condition(agent.Status.Conditions, factoryv1beta1.ConditionConnected)
		g.Expect(c).NotTo(BeNil())
		g.Expect(c.Reason).To(Equal(reason), c.Message)
		err := k8sClient.Get(ctx, key(agent.Namespace, agent.Spec.External.CodeSecretRef.Name), &corev1.Secret{})
		g.Expect(apierrors.IsNotFound(err)).To(BeTrue(), "the code's Secret is still there")
		message = c.Message
	}, "15s").Should(Succeed())
	return message
}

// #962: the account of a person's own AI, by the operator under its own role.
var _ = Describe("The account of a person's own AI (#962)", func() {
	var ns, account string
	BeforeEach(func() {
		ns = newProjectNamespace()
		account = "ai-" + strings.ToLower(rand.Text()[:12])
	})
	state := func(agent *factoryv1beta1.Agent) ports.OutsideAccountState {
		GinkgoHelper()
		found, err := gitFake.OutsideAccount(ctx, string(agent.UID))
		Expect(err).NotTo(HaveOccurred())
		return found.State
	}

	crewOf := func(agent *factoryv1beta1.Agent) {
		GinkgoHelper()
		reviewer := newAgent(ns, 1)
		reviewer.Name = "reviewer"
		crew := newCrew(ns)
		crew.Spec.Implementer = factoryv1beta1.LocalRef{Name: agent.Name}
		mustCreate(reviewer, crew)
	}

	It("is made with the code, connected, renewed, stopped and closed with its Agent", func() {
		createFactory(ns)
		agent, code := connectingAgent(ns, account)
		expectConnection(agent, factoryv1beta1.ReasonWaitingForCode)
		// The Secret goes just before the status says that the account is made.
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(agent), agent)).To(Succeed())
			g.Expect(agent.Status.External.AccountMade).To(BeTrue())
		}).Should(Succeed())
		Expect(agent.Status.External.CodeExpiresAt.Time).To(BeTemporally("~", time.Now().Add(time.Hour), time.Minute))
		Expect(controllerutil.ContainsFinalizer(agent, outsideAccountFinalizer)).To(BeTrue())

		By("the person's machine using the code")
		_, err := gitFake.ConnectWithCode(ctx, account, code)
		Expect(err).NotTo(HaveOccurred())
		expectConnection(agent, factoryv1beta1.ReasonAgentConnected)
		Expect(agent.Status.External.CodeExpiresAt).To(BeNil())
		Expect(state(agent)).To(Equal(ports.OutsideAccountConnected))

		By("a new code")
		secret, again := newConnectCode(k8sClient, ns)
		Expect(patch(agent, func() { agent.Spec.External.CodeSecretRef.Name = secret })).To(Succeed())
		expectConnection(agent, factoryv1beta1.ReasonWaitingForCode)
		Expect(state(agent)).To(Equal(ports.OutsideAccountWaiting))

		By("Stop, before the new code is used")
		Expect(patch(agent, func() { agent.Spec.External.Stopped = true })).To(Succeed())
		expectConnection(agent, factoryv1beta1.ReasonAgentStopped)
		_, err = gitFake.ConnectWithCode(ctx, account, again)
		Expect(errors.Is(err, ports.ErrCodeRefused)).To(BeTrue())

		By("no event holding a code")
		var events eventsv1.EventList
		Expect(k8sClient.List(ctx, &events, client.InNamespace(ns))).To(Succeed())
		for _, e := range events.Items {
			Expect(strings.Contains(e.Note, code) || strings.Contains(e.Note, again)).To(BeFalse())
		}

		By("deleting the Agent")
		uid := agent.UID
		Expect(k8sClient.Delete(ctx, agent)).To(Succeed())
		Eventually(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(agent), agent))
		}).Should(BeTrue())
		agent.UID = uid
		Expect(state(agent)).To(Equal(ports.OutsideAccountClosed))
	})

	It("is closed when nobody uses the code in its hour", func() {
		createFactory(ns)
		agent, code := connectingAgent(ns, account)
		expectConnection(agent, factoryv1beta1.ReasonWaitingForCode)
		connectSkew.Store(int64(time.Hour))
		DeferCleanup(func() { connectSkew.Store(0) })
		expectConnection(agent, factoryv1beta1.ReasonCodeExpired)
		_, err := gitFake.ConnectWithCode(ctx, account, code)
		Expect(errors.Is(err, ports.ErrCodeRefused)).To(BeTrue())
		Expect(state(agent)).To(Equal(ports.OutsideAccountClosed))
	})

	It("is never one that somebody else has, which gets no access either", func() {
		readyUnit(ns)
		gitFake.AddAccount(account)
		agent, _ := connectingAgent(ns, account)
		crewOf(agent)
		Expect(expectConnection(agent, factoryv1beta1.ReasonAccountRefused)).To(ContainSubstring("somebody else's"))
		Expect(agent.Status.External.AccountMade).To(BeFalse())
		Consistently(func() bool { return gitFake.Granted(ns, "orders-api", account) }, "2s").Should(BeFalse())
	})

	It("writes a Unit's repository while a Crew names it, until it is stopped", func() {
		readyUnit(ns)
		agent, _ := connectingAgent(ns, account)
		crewOf(agent)
		expectConnection(agent, factoryv1beta1.ReasonWaitingForCode)
		Eventually(func() bool { return gitFake.Granted(ns, "orders-api", account) }, "15s").Should(BeTrue())
		Expect(patch(agent, func() { agent.Spec.External.Stopped = true })).To(Succeed())
		expectConnection(agent, factoryv1beta1.ReasonAgentStopped)
		Eventually(func() bool { return gitFake.Granted(ns, "orders-api", account) }, "15s").Should(BeFalse())
	})

	It("is its holder's when the Agent names no code, and connected at its first sign", func() {
		agent := externalAgentNamed(ns, "laptop", factoryv1beta1.ExternalImplementer)
		mustCreate(agent)
		reason := func(g Gomega) string {
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(agent), agent)).To(Succeed())
			c := condition(agent.Status.Conditions, factoryv1beta1.ConditionConnected)
			g.Expect(c).NotTo(BeNil())
			return c.Reason
		}
		Eventually(reason).Should(Equal(factoryv1beta1.ReasonWaitingForSign))
		Expect(agent.Finalizers).NotTo(ContainElement(outsideAccountFinalizer))
		orig := agent.DeepCopy()
		at := metav1.NewTime(time.Now().Truncate(time.Second))
		agent.Status.External.LastSignAt = &at
		Expect(k8sClient.Status().Patch(ctx, agent, client.MergeFrom(orig))).To(Succeed())
		Eventually(reason).Should(Equal(factoryv1beta1.ReasonAgentConnected))
	})
})
