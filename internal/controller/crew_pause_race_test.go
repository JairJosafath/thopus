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
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// crewReads runs a spec's step inside the Crew reconciler, right after it read
// a chosen Crew live: what a reconcile already under way when the step happens
// does (#1050).
var crewReads = &agentReads{after: map[client.ObjectKey]agentReadStep{}}

// reader is r with its Crew reads followed by the steps.
func (f *agentReads) reader(r client.Reader) client.Reader {
	return crewReadReader{Reader: r, reads: f}
}

type crewReadReader struct {
	client.Reader
	reads *agentReads
}

func (r crewReadReader) Get(ctx context.Context, key client.ObjectKey, obj client.Object,
	opts ...client.GetOption) error {
	err := r.Reader.Get(ctx, key, obj, opts...)
	if _, ok := obj.(*factoryv1beta1.Crew); ok && err == nil {
		if s, ok := r.reads.take(key); ok {
			s.done <- s.step(ctx)
		}
	}
	return err
}

// A reconcile of a Crew reads it once, then its Unit, releases and issues,
// which can take minutes: a pause set meanwhile holds too.
var _ = Describe("Crew paused while its reconcile is under way (#1050)", func() {
	// pausedMidway makes an idle Crew, and pauses it in a reconcile that read it unpaused, before that reads the
	// issues, among them a new one labelled label.
	pausedMidway := func(label string, mutate func(*factoryv1beta1.Crew)) string {
		GinkgoHelper()
		ns := newProjectNamespace()
		readyUnit(ns)
		crewAgents(ns, 1)
		mustCreate(&factoryv1beta1.Agent{ObjectMeta: objectMeta(ns, "triager"),
			Spec: factoryv1beta1.AgentSpec{Image: "thopus/agent-go:dev", MaxRounds: 1}})
		crew := newCrew(ns)
		mutate(crew)
		mustCreate(crew)
		Eventually(func(g Gomega) {
			g.Expect(getCrew(g, ns).Status.Phase).To(Equal(factoryv1beta1.CrewIdle))
		}).Should(Succeed())
		paused := crewReads.afterNext(client.ObjectKeyFromObject(crew), func(context.Context) error {
			crew := &factoryv1beta1.Crew{ObjectMeta: objectMeta(ns, crew.Name)}
			if err := k8sClient.Patch(ctx, crew, client.RawPatch(types.MergePatchType,
				[]byte(`{"spec":{"paused":true}}`))); err != nil {
				return err
			}
			gitFake.AddIssue(ns, "orders-api", "Validate orders", clearIssue, []string{label})
			return nil
		})
		Eventually(paused).Should(Receive(Succeed()))
		return ns
	}
	holds := func(ns, task string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			g.Expect(getCrew(g, ns).Status.Phase).To(Equal(factoryv1beta1.CrewPaused))
		}).Should(Succeed())
		Consistently(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, key(ns, task), &factoryv1beta1.Task{}))
		}, "3s").Should(BeTrue(), "Task %s started after the pause", task)

		By("resuming it: the Task starts")
		crew := getCrew(Default, ns)
		Expect(patch(crew, func() { crew.Spec.Paused = false })).To(Succeed())
		Eventually(func(g Gomega) { getTask(g, ns, task) }).Should(Succeed())
	}

	It("starts no Task for a ready issue", func() {
		holds(pausedMidway(model.LabelReady, func(*factoryv1beta1.Crew) {}), "orders-api-1")
	})

	It("starts no Triage Task for a proposed issue", func() {
		holds(pausedMidway(model.LabelProposed, func(crew *factoryv1beta1.Crew) {
			crew.Spec.Triager = &factoryv1beta1.LocalRef{Name: "triager"}
		}), model.TriageTaskName("orders-api", 1, 1))
	})
})
