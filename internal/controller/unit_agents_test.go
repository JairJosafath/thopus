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
	"errors"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/adapters/git"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
)

// agentCredentials are what Secret agentGitSecret of the Unit holds.
func agentCredentials(ns, unit string) ports.Credentials {
	GinkgoHelper()
	var secret corev1.Secret
	Expect(k8sClient.Get(ctx, key(ns, agentGitSecret(unit)), &secret)).To(Succeed())
	return ports.Credentials{Username: string(secret.Data["username"]), Token: string(secret.Data["token"])}
}

// agentAtWork makes Task add-crop on orders-api, waits for its run and returns
// the credentials the Unit's agents have.
func agentAtWork(ns string) ports.Credentials {
	GinkgoHelper()
	mustCreate(newAgent(ns, 1), newTask(ns, "add-crop", "Add crop"))
	Eventually(func(g Gomega) { sandboxExists(g, ns, "add-crop-r1-implement") }).Should(Succeed())
	return agentCredentials(ns, "orders-api")
}

// nextAgentAtWork is agentAtWork for the Task after add-crop, add-fruit.
func nextAgentAtWork(ns string) ports.Credentials {
	GinkgoHelper()
	Expect(k8sClient.Delete(ctx, &factoryv1beta1.Task{ObjectMeta: objectMeta(ns, "add-crop")})).To(Succeed())
	mustCreate(newTask(ns, "add-fruit", "Add fruit"))
	Eventually(func(g Gomega) { sandboxExists(g, ns, "add-fruit-r1-implement") }).Should(Succeed())
	return agentCredentials(ns, "orders-api")
}

// deleteOrdersAPI deletes the Unit orders-api.
func deleteOrdersAPI(ns string) {
	GinkgoHelper()
	Expect(k8sClient.Delete(ctx, &factoryv1beta1.Unit{ObjectMeta: objectMeta(ns, "orders-api")})).To(Succeed())
}

// ordersAPIGone reports whether the Unit orders-api is gone.
func ordersAPIGone(ns string) func() bool {
	return func() bool {
		return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "orders-api"), &factoryv1beta1.Unit{}))
	}
}

// moveOrdersAPI moves orders-api to repository orders-home, as a round of its
// Problem does, and waits until it is there.
func moveOrdersAPI(ns string) {
	GinkgoHelper()
	unit := &factoryv1beta1.Unit{}
	Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
	Expect(patch(unit, func() {
		unit.Spec.Place = &factoryv1beta1.UnitPlace{Repository: "orders-home"}
		unit.Spec.Reshape = &factoryv1beta1.UnitReshape{Round: 2, Kind: model.ReshapeMove,
			From: factoryv1beta1.UnitReshapeSource{Unit: "orders-api", Repository: "orders-api"}}
	})).To(Succeed())
	Eventually(func(g Gomega) {
		g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
		g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
		g.Expect(unit.Status.ScaffoldedPlace).To(Equal(&factoryv1beta1.UnitPlace{Repository: "orders-home"}))
	}).Should(Succeed())
}

// pushes is the error of as pushing branch to repository on the fake host.
func pushes(ns, repository string, as ports.Credentials, branch string) error {
	_, err := gitFake.PushAs(ctx, as, ports.Repository{Owner: ns, Name: repository},
		gitFake.MainHead(ns, repository).Hash, branch, scaffold.Tree{branch + ".txt": {Data: []byte(branch)}})
	return err
}

// gitlabPushes is the error of as pushing branch to repository on the fake GitLab.
func gitlabPushes(ns, repository string, as ports.Credentials, branch string) error {
	GinkgoHelper()
	h := gitlabHostOf(ns)
	repo := h.Repository(repository)
	base, err := h.BranchCommit(ctx, repo, ports.DefaultBranch)
	Expect(err).NotTo(HaveOccurred())
	_, err = git.PushBranch(ctx, repo.CloneURL, &as, base, branch, scaffold.Tree{branch + ".txt": {Data: []byte(branch)}},
		nil, branch, ports.Signature{Name: as.Username, Email: model.AgentEmail(as.Username), When: time.Now()})
	return err
}

// readyGitLabUnit makes orders-api Ready on the fake GitLab.
func readyGitLabUnit(ns string) {
	GinkgoHelper()
	service := factoryv1beta1.UnitTypeService
	unit := newUnit(ns, "orders-api", "webshop-core", service)
	unit.Spec.GitProviderRef = factoryv1beta1.LocalRef{Name: "gitlab"}
	unit.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
	mustCreate(gitlabProvider(ns), newStandard(ns, "python-strict", "python-fastapi"),
		&factoryv1beta1.Framework{ObjectMeta: objectMeta(ns, "python-fastapi"),
			Spec: newFrameworkSpec(templatesURL+"python-fastapi", "v1.9.0", service)},
		&factoryv1beta1.Compute{ObjectMeta: objectMeta(ns, "small"),
			Spec: newCatalogSpec(templatesURL+"small", "v1.3.0", service)},
		&factoryv1beta1.Deployment{ObjectMeta: objectMeta(ns, "k8s-manifests"),
			Spec: newCatalogSpec(templatesURL+"k8s-manifests", "v1.17.0", service)},
		newHandProblem(ns, "webshop-core"), unit)
	eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
}

var _ = Describe("The access of a Unit's agents", func() {
	It("ends with the Unit, whose repository stays", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		agent := agentAtWork(ns)
		Expect(pushes(ns, "orders-api", agent, "before")).To(Succeed())

		deleteOrdersAPI(ns)
		Eventually(ordersAPIGone(ns)).Should(BeTrue())
		Expect(gitFake.HasAgentAccount(ctx, agent.Username)).To(BeFalse())
		Expect(pushes(ns, "orders-api", agent, "after")).NotTo(Succeed())
		Expect(gitFake.CommitCount(ns, "orders-api")).NotTo(BeZero(), "the repository stays")
	})

	It("ends in the repository a moved Unit leaves, and is given in the new one", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		old := agentAtWork(ns)
		moveOrdersAPI(ns)
		Expect(pushes(ns, "orders-api", old, "after")).NotTo(Succeed())

		agent := nextAgentAtWork(ns)
		Expect(pushes(ns, "orders-home", agent, "after")).To(Succeed())
		Expect(pushes(ns, "orders-api", agent, "after")).NotTo(Succeed())
	})

	It("ends on GitLab too, whose agents have no account, when the Unit moves and when it goes", func() {
		ns := newProjectNamespace()
		readyGitLabUnit(ns)
		old := agentAtWork(ns)
		Expect(gitlabPushes(ns, "orders-api", old, "before")).To(Succeed())
		moveOrdersAPI(ns)
		Expect(gitlabPushes(ns, "orders-api", old, "after")).NotTo(Succeed())

		agent := nextAgentAtWork(ns)
		Expect(gitlabPushes(ns, "orders-home", agent, "before")).To(Succeed())

		deleteOrdersAPI(ns)
		Eventually(ordersAPIGone(ns)).Should(BeTrue())
		Expect(gitlabPushes(ns, "orders-home", agent, "after")).NotTo(Succeed())
	})

	It("lets a deleted Unit go at once when its GitLab project is gone, and the access with it", func() {
		ns := newProjectNamespace()
		readyGitLabUnit(ns)
		agentAtWork(ns)
		gitlabHostFake.DeleteProject(ns + "/orders-api")
		deleteOrdersAPI(ns)
		Eventually(ordersAPIGone(ns)).WithTimeout(testBotDeleteTimeout - 2*time.Second).Should(BeTrue())
		Consistently(func(g Gomega) {
			g.Expect(unitEvents(g, ns, eventAgentAccessLeft)).To(BeEmpty())
		}, time.Second).Should(Succeed())
	})

	It("leaves another part of the same repository its own", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		orders := newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService)
		orders.Spec.Place = &factoryv1beta1.UnitPlace{Repository: "shop", Path: "services/orders"}
		stock := newUnit(ns, "stock-api", "webshop-core", factoryv1beta1.UnitTypeService)
		stock.Spec.Place = &factoryv1beta1.UnitPlace{Repository: "shop", Path: "services/stock"}
		orders.Spec.StandardRef = &factoryv1beta1.LocalRef{Name: "python-strict"}
		stock.Spec.StandardRef = orders.Spec.StandardRef
		mustCreate(newHandProblem(ns, "webshop-core"), newStandard(ns, "python-strict", "python-fastapi"), orders, stock)
		eventuallyUnit(ns, "orders-api", factoryv1beta1.UnitReady)
		eventuallyUnit(ns, "stock-api", factoryv1beta1.UnitReady)
		gone := agentAtWork(ns)
		task := newTask(ns, "count-stock", "Count stock")
		task.Spec.UnitRef.Name = "stock-api"
		mustCreate(task)
		Eventually(func(g Gomega) { sandboxExists(g, ns, "count-stock-r1-implement") }).Should(Succeed())
		stays := agentCredentials(ns, "stock-api")
		Expect(stays.Username).NotTo(Equal(gone.Username))

		deleteOrdersAPI(ns)
		Eventually(ordersAPIGone(ns)).Should(BeTrue())
		Expect(pushes(ns, "shop", gone, "after")).NotTo(Succeed())
		Expect(pushes(ns, "shop", stays, "after")).To(Succeed())
	})

	It("stays while the planner of a Problem works as the same account", func() {
		ns := newProjectNamespace()
		createFactory(ns)
		mustCreate(newHandProblem(ns, "webshop-core"),
			newUnit(ns, "orders-api", "webshop-core", factoryv1beta1.UnitTypeService))
		unit := eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		same := newUnit(ns, model.ProblemRepository("webshop-core"), "webshop-core", factoryv1beta1.UnitTypeService)
		r := &UnitReconciler{Client: k8sClient}
		Expect(r.sharesAgentAccount(ctx, same, "shop", true)).To(Equal("Problem webshop-core"))
		Expect(r.sharesAgentAccount(ctx, unit, "orders-api", true)).To(BeEmpty())
		Expect(r.sharesAgentAccount(ctx, unit, "orders-api", false)).To(BeEmpty())
	})

	It("is left when the Git host fails for too long, and the Unit goes, saying what is left", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		agent := agentAtWork(ns)
		gitFake.FailAgentRemoval(agent.Username, errors.New("connection refused"))

		deleteOrdersAPI(ns)
		notes := func(g Gomega, reason string) []string {
			events := unitEvents(g, ns, reason)
			out := make([]string, 0, len(events))
			for _, e := range events {
				out = append(out, e.Note)
			}
			return out
		}
		Eventually(func(g Gomega) {
			g.Expect(notes(g, eventAgentAccessNotEnded)).To(ContainElement(And(ContainSubstring(agent.Username),
				ContainSubstring("connection refused"))))
		}).Should(Succeed())
		Eventually(ordersAPIGone(ns), 3*testBotDeleteTimeout).Should(BeTrue(), "the finalizer held the Unit past its wait")
		Eventually(func(g Gomega) {
			g.Expect(notes(g, eventAgentAccessLeft)).To(ContainElement(And(ContainSubstring(agent.Username),
				ContainSubstring("waited "+testBotDeleteTimeout.String()), ContainSubstring("by hand"))))
		}).Should(Succeed())
	})

	It("is left at once in a terminating namespace whose Git host fails, and when the GitProvider is gone", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		agent := agentAtWork(ns)
		gitFake.FailAgentRemoval(agent.Username, errors.New("connection refused"))
		// envtest runs no namespace controller: the Unit is deleted by hand.
		Expect(k8sClient.Delete(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}})).To(Succeed())
		deleteOrdersAPI(ns)
		Eventually(ordersAPIGone(ns)).WithTimeout(testBotDeleteTimeout - 2*time.Second).Should(BeTrue())

		ns = newProjectNamespace()
		readyUnit(ns)
		agentAtWork(ns)
		provider := &factoryv1beta1.GitProvider{ObjectMeta: objectMeta(ns, "forge")}
		Expect(k8sClient.Delete(ctx, provider)).To(Succeed())
		Eventually(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "forge"), provider))
		}).Should(BeTrue())
		deleteOrdersAPI(ns)
		Eventually(ordersAPIGone(ns)).WithTimeout(testBotDeleteTimeout - 2*time.Second).Should(BeTrue())
		Eventually(func(g Gomega) {
			left := unitEvents(g, ns, eventAgentAccessLeft)
			g.Expect(left).NotTo(BeEmpty())
			g.Expect(left[0].Note).To(ContainSubstring("GitProvider forge is gone"))
		}).Should(Succeed())
	})

	It("ends for a Unit whose agents got it from an earlier release", func() {
		ns := newProjectNamespace()
		repo := ports.Repository{Owner: ns, Name: "orders-api"}
		user, _, err := gitFake.ClaimAgentAccount(ctx, repo, agentHolder(ns, "orders-api"), ports.Credentials{})
		Expect(err).NotTo(HaveOccurred())
		agent, err := gitFake.EnsureAgentAccess(ctx, repo, user)
		Expect(err).NotTo(HaveOccurred())
		mustCreate(&corev1.Secret{ObjectMeta: objectMeta(ns, agentGitSecret("orders-api")),
			StringData: map[string]string{"username": user, "token": agent.Token}})
		readyUnit(ns)
		Eventually(func(g Gomega) {
			unit := &factoryv1beta1.Unit{}
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(controllerutil.ContainsFinalizer(unit, unitAgentsFinalizer)).To(BeTrue())
		}).Should(Succeed())
		deleteOrdersAPI(ns)
		Eventually(ordersAPIGone(ns)).Should(BeTrue())
		Expect(gitFake.HasAgentAccount(ctx, user)).To(BeFalse())
	})

	It("is taken back when the Unit went while it was given, and given to none that is going", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		unit := eventuallyOrdersAPI(ns, factoryv1beta1.UnitReady)
		r := &TaskReconciler{Client: k8sClient, APIReader: k8sClient}
		repo := ports.Repository{Owner: ns, Name: "orders-api"}
		user := model.AgentUsername(ns, "orders-api")
		creds, err := r.giveAgentAccess(ctx, unit, gitFake, repo, user)
		Expect(err).NotTo(HaveOccurred())
		Expect(pushes(ns, "orders-api", creds, "before")).To(Succeed())

		deleteOrdersAPI(ns)
		Eventually(ordersAPIGone(ns)).Should(BeTrue(), "a Unit that gave no access is held by nothing")
		_, err = r.giveAgentAccess(ctx, unit, gitFake, repo, user)
		Expect(err).To(MatchError(ContainSubstring("is being deleted")))
		Expect(gitFake.HasAgentAccount(ctx, user)).To(BeFalse())
		Expect(r.holdForAgents(ctx, unit, repo)).To(MatchError(ContainSubstring("is being deleted")))
	})
})
