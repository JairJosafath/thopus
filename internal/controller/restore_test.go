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
	"encoding/json"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// A backup and a restore of an install (#615, step 5 of
// docs/plans/hosted-dedicated.md): deploy/dedicated/backup.sh writes every
// factory.thopus.io object with its status, without uid, resourceVersion and
// ownerReferences, and deploy/dedicated/restore.sh creates each on the new
// cluster, then writes its status through the status subresource, while the
// operator is scaled to zero. These specs play the restore on the suite's
// running operator: a gate the operator already has (the scaffold's settle
// window, a Task's missing Agent) stands in for it being down until the
// status is written, and the spec waits for the operator's one write from the
// gate before it writes the restored status.

// stripForRestore drops what backup.sh drops: what the API server sets on
// create and the ownerReferences the operator sets again.
func stripForRestore(obj client.Object) {
	obj.SetUID("")
	obj.SetResourceVersion("")
	obj.SetOwnerReferences(nil)
	obj.SetCreationTimestamp(metav1.Time{})
	obj.SetManagedFields(nil)
	obj.SetGeneration(0)
}

// writeRestoredStatus writes status as restore.sh does: the whole of it,
// through the status subresource.
func writeRestoredStatus(obj client.Object, status any) {
	GinkgoHelper()
	raw, err := json.Marshal([]map[string]any{{"op": "add", "path": "/status", "value": status}})
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient.Status().Patch(ctx, obj, client.RawPatch(types.JSONPatchType, raw))).To(Succeed())
}

// settledWrites waits until the operator has stopped writing to owner/name
// and returns what it wrote.
func settledWrites(owner, name string) []string {
	GinkgoHelper()
	var writes []string
	Eventually(func(g Gomega) {
		writes = gitFake.Writes(owner, name)
		g.Consistently(func() []string { return gitFake.Writes(owner, name) }, "2s", "200ms").
			Should(Equal(writes))
	}, "30s").Should(Succeed())
	return writes
}

// restoreOrdersAPI backs up the Ready Unit orders-api, deletes it, as a lost
// cluster loses it while its repository stays on the Git host the dump brings
// back, and restores it: created without its status, its status written once
// the operator has written its own, inside a settle window that keeps it from
// scaffolding meanwhile. It returns the Unit as it was backed up.
func restoreOrdersAPI(ns string) *factoryv1beta1.Unit {
	GinkgoHelper()
	backup := &factoryv1beta1.Unit{}
	Expect(k8sClient.Get(ctx, key(ns, "orders-api"), backup)).To(Succeed())
	Expect(backup.Status.Phase).To(Equal(factoryv1beta1.UnitReady))

	By("losing the cluster: the Unit goes, its repository stays")
	Expect(k8sClient.Delete(ctx, backup.DeepCopy())).To(Succeed())
	Eventually(func() bool {
		return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "orders-api"), &factoryv1beta1.Unit{}))
	}).Should(BeTrue())

	By("creating it again as restore.sh does, without uid, resourceVersion and ownerReferences")
	scaffoldSettle.Store(int64(time.Hour))
	DeferCleanup(func() { scaffoldSettle.Store(0) })
	restored := backup.DeepCopy()
	stripForRestore(restored)
	status := restored.Status
	restored.Status = factoryv1beta1.UnitStatus{}
	mustCreate(restored)
	Eventually(func(g Gomega) {
		g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), restored)).To(Succeed())
		cond := condition(restored.Status.Conditions, factoryv1beta1.ConditionScaffolded)
		g.Expect(cond).NotTo(BeNil())
		g.Expect(cond.Reason).To(Equal(factoryv1beta1.ReasonSettling))
	}).Should(Succeed())

	By("writing its status through the status subresource, then letting the operator at it")
	writeRestoredStatus(restored, status)
	scaffoldSettle.Store(0)
	// A status write doesn't wake the Unit's reconciler; a person's retry does.
	Expect(patch(restored, func() {
		restored.SetAnnotations(map[string]string{factoryv1beta1.AnnotationRetry: "restored"})
	})).To(Succeed())
	return backup
}

var _ = Describe("An install restored from a backup", func() {
	It("does not scaffold a Unit restored with its status again: it opens no repository and pushes nothing "+
		"(#615)", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		writes := settledWrites(ns, "orders-api")
		Expect(writes).To(ContainElement("PushInitialCommit"), "the Unit was scaffolded once")
		commits := gitFake.Repo(ns, "orders-api").Commits

		backup := restoreOrdersAPI(ns)

		Eventually(func(g Gomega) {
			unit := &factoryv1beta1.Unit{}
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Annotations).To(HaveKey(factoryv1beta1.AnnotationRetry))
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
			g.Expect(unit.Status.ObservedGeneration).To(Equal(unit.Generation), "the operator has reconciled it")
		}).Should(Succeed())
		Consistently(func(g Gomega) {
			unit := &factoryv1beta1.Unit{}
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(unit.Status.Phase).To(Equal(factoryv1beta1.UnitReady))
			g.Expect(unit.Status.ScaffoldedFrom).To(Equal(backup.Status.ScaffoldedFrom))
			g.Expect(gitFake.Writes(ns, "orders-api")).To(Equal(writes),
				"the fake Git host records no call that writes")
			g.Expect(gitFake.Repo(ns, "orders-api").Commits).To(Equal(commits))
		}, "5s", "250ms").Should(Succeed())
	})

	It("gives a restored child its ownerReference again (#615)", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		restoreOrdersAPI(ns)

		problem := &factoryv1beta1.Problem{}
		Expect(k8sClient.Get(ctx, key(ns, "webshop-core"), problem)).To(Succeed())
		Eventually(func(g Gomega) {
			unit := &factoryv1beta1.Unit{}
			g.Expect(k8sClient.Get(ctx, key(ns, "orders-api"), unit)).To(Succeed())
			g.Expect(controlledBy(unit, problem)).To(BeTrue(), "the Unit's Problem owns it again")
		}).Should(Succeed())
	})

	It("runs a restored Running Task's round again when its Sandbox is gone, and does not fail it (#615)", func() {
		ns := newProjectNamespace()
		readyUnit(ns)
		mustCreate(newAgent(ns, 3), newTask(ns, "add-crop", "Add crop"))
		const run = "add-crop-r1-implement"
		Eventually(func(g Gomega) { sandboxExists(g, ns, run) }).Should(Succeed())
		backup := &factoryv1beta1.Task{}
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "add-crop"), backup)).To(Succeed())
			g.Expect(backup.Status.Phase).To(Equal(factoryv1beta1.TaskImplementing))
			g.Expect(backup.Status.Sandbox).To(Equal(run))
		}).Should(Succeed())
		agent := &factoryv1beta1.Agent{}
		Expect(k8sClient.Get(ctx, key(ns, "claude"), agent)).To(Succeed())

		By("losing the cluster: the Task, its Agent and its Sandbox go")
		Expect(k8sClient.Delete(ctx, backup.DeepCopy())).To(Succeed())
		Expect(k8sClient.Delete(ctx, agent.DeepCopy())).To(Succeed())
		sandbox := newSandbox()
		sandbox.SetNamespace(ns)
		sandbox.SetName(run)
		Expect(k8sClient.Delete(ctx, sandbox)).To(Succeed())
		Eventually(func(g Gomega) {
			g.Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "add-crop"), &factoryv1beta1.Task{}))).To(BeTrue())
			g.Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, "claude"), &factoryv1beta1.Agent{}))).To(BeTrue())
			g.Expect(apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, run), newSandbox()))).To(BeTrue())
		}).Should(Succeed())

		By("restoring the Task with its status while its Agent is missing, which holds it from a round")
		restored := backup.DeepCopy()
		stripForRestore(restored)
		status := restored.Status
		restored.Status = factoryv1beta1.TaskStatus{}
		mustCreate(restored)
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, key(ns, "add-crop"), restored)).To(Succeed())
			g.Expect(condition(restored.Status.Conditions, ConditionProgressing)).
				To(HaveField("Reason", "AgentNotFound"))
		}).Should(Succeed())
		writeRestoredStatus(restored, status)

		By("restoring its Agent")
		restoredAgent := agent.DeepCopy()
		stripForRestore(restoredAgent)
		mustCreate(restoredAgent)

		var unit factoryv1beta1.Unit
		Expect(k8sClient.Get(ctx, key(ns, "orders-api"), &unit)).To(Succeed())
		Eventually(func(g Gomega) {
			task := getTask(g, ns, "add-crop")
			g.Expect(task.Status.Phase).To(Equal(factoryv1beta1.TaskImplementing))
			g.Expect(task.Status.Round).To(Equal(int32(1)), "the round is run again, not spent")
			g.Expect(task.Status.Sandbox).NotTo(BeEmpty())
			sandboxExists(g, ns, task.Status.Sandbox)
			g.Expect(controlledBy(task, &unit)).To(BeTrue(), "the Task's Unit owns it again")
			g.Expect(len(task.Status.History)).To(BeNumerically(">=", len(backup.Status.History)))
			g.Expect(task.Status.History[:len(backup.Status.History)]).To(Equal(backup.Status.History),
				"the Task carries on from its restored status")
		}, "20s").Should(Succeed())
		Consistently(func(g Gomega) {
			g.Expect(getTask(g, ns, "add-crop").Status.Phase).NotTo(Equal(factoryv1beta1.TaskFailed))
		}, "2s").Should(Succeed())
	})
})
