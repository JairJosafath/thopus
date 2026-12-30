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
	"testing"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	. "github.com/onsi/gomega"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// #941: a run's image is the Agent's own, else the release's, and none for an
// external Agent.
func TestAgentImage941(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, own     string
		harness       factoryv1beta1.AgentHarness
		release, want string
		usable        bool
	}{
		{"its own", "own:1", "", "release:2", "own:1", true},
		{"the release's", "", "", "release:2", "release:2", true},
		{"its own without a release's", "own:1", "", "", "own:1", true},
		{"neither", "", "", "", "", false},
		{"external", "", factoryv1beta1.HarnessExternal, "release:2", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			agent := &factoryv1beta1.Agent{Spec: factoryv1beta1.AgentSpec{Image: tc.own, Harness: tc.harness}}
			if usable := useAgentImage(agent, tc.release); usable != tc.usable || agent.Spec.Image != tc.want {
				t.Errorf("useAgentImage() = %v with image %q, want %v with %q", usable, agent.Spec.Image, tc.usable, tc.want)
			}
		})
	}
}

// #941: a new release's operator says its image in the status of the Agents
// that name none, and leaves the others.
func TestAgentStatusFollowsTheRelease941(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	follows := &factoryv1beta1.Agent{ObjectMeta: objectMeta("apps", "follows")}
	pinned := &factoryv1beta1.Agent{ObjectMeta: objectMeta("apps", "pinned"),
		Spec: factoryv1beta1.AgentSpec{Image: "own:1"}}
	c := fake.NewClientBuilder().WithScheme(checkpointScheme(t)).WithObjects(follows, pinned).
		WithStatusSubresource(&factoryv1beta1.Agent{}).Build()
	for _, release := range []string{"release:1", "release:2"} {
		r := &AgentReconciler{Client: c, APIReader: c, AgentImage: release}
		for name, want := range map[string]string{"follows": release, "pinned": "own:1"} {
			at := client.ObjectKey{Namespace: "apps", Name: name}
			if _, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: at}); err != nil {
				t.Fatal(err)
			}
			var got factoryv1beta1.Agent
			if err := c.Get(ctx, at, &got); err != nil {
				t.Fatal(err)
			}
			if got.Status.Image != want {
				t.Errorf("on %s, Agent %s has status.image %q, want %q", release, name, got.Status.Image, want)
			}
		}
	}
}

// #941, #969: an Agent's image changes and changes back before the cache shows
// the status that the first change got. The cached copy then has the right
// image in its status and the API server the wrong one: the reconcile must
// see that, for one live read, and make none once the cache follows.
func TestAgentStatusIsRightWhileTheCacheIsBehind941(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	ctx := t.Context()
	l := newLaggingCache(t, &factoryv1beta1.Agent{ObjectMeta: objectMeta("apps", "implementer"),
		Spec: factoryv1beta1.AgentSpec{Image: "own:1"}})
	r := &AgentReconciler{Client: l.manager, APIReader: l.apiReader}
	at := client.ObjectKey{Namespace: "apps", Name: "implementer"}
	live := func() *factoryv1beta1.Agent {
		return l.read(&factoryv1beta1.Agent{ObjectMeta: objectMeta("apps", "implementer")}).(*factoryv1beta1.Agent)
	}
	setImage := func(image string) *factoryv1beta1.Agent {
		agent := live()
		agent.Spec.Image = image
		g.Expect(l.live.Update(ctx, agent)).To(Succeed())
		return live()
	}
	reconcile := func() {
		_, err := r.Reconcile(ctx, ctrl.Request{NamespacedName: at})
		g.Expect(err).NotTo(HaveOccurred())
	}
	reconcile()
	changed, back := setImage("own:2"), setImage("own:1")

	l.held = changed
	reconcile()
	g.Expect(live().Status.Image).To(Equal("own:2"))
	l.held = back
	reconcile()
	g.Expect(live().Status.Image).To(Equal("own:1"), "the image it changed back to")
	g.Expect(l.apiReader.gets[at]).To(Equal(1))

	l.held, l.writes = nil, 0
	reconcile()
	g.Expect(l.apiReader.gets[at]).To(Equal(1), "no live read once the cache follows")
	g.Expect(l.writes).To(BeZero())
}

// #941: a Task whose Agent has no image, on an operator that has none, waits
// and says what to set; it makes no run, and goes on once there is one.
func TestTaskWaitsForAnAgentImage941(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	ctx := context.Background()
	agent := &factoryv1beta1.Agent{ObjectMeta: objectMeta("apps", "implementer")}
	c := fake.NewClientBuilder().WithScheme(checkpointScheme(t)).WithObjects(agent).Build()
	r := &TaskReconciler{Client: c, APIReader: c}
	task := workersTask("apps")
	status := task.Status.DeepCopy()

	got, err := r.taskAgent(ctx, task, status, "implementer")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(got).To(BeNil())
	cond := apimeta.FindStatusCondition(status.Conditions, ConditionProgressing)
	g.Expect(cond).NotTo(BeNil())
	g.Expect(cond.Status).To(Equal(metav1.ConditionFalse))
	g.Expect(cond.Reason).To(Equal(reasonAgentImageUnknown))
	g.Expect(cond.Message).To(And(ContainSubstring("spec.image"), ContainSubstring("--agent-image")))

	r.AgentImage = testAgentImage
	got, err = r.taskAgent(ctx, task, status, "implementer")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(got.Spec.Image).To(Equal(testAgentImage))

	// The last read before a run gives it the image too, and starts none
	// without one.
	agents := taskAgents{implementer: got, reviewer: got}
	g.Expect(agents.reread(ctx, c, "thopus/agent-go:next")).To(Succeed())
	g.Expect(got.Spec.Image).To(Equal("thopus/agent-go:next"))
	g.Expect(agents.reread(ctx, c, "")).To(MatchError(ContainSubstring("lost its image")))
}

// #941: an operator of a new release leaves the run that is going on with the
// image it started on. The same run resumed after a suspend, and the next
// one, get the new release's.
func TestANewReleaseLeavesTheGoingRun941(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	ctx := context.Background()
	w, c := workersOn(t)
	release := "thopus/agent-go:1"
	build := w.build
	w.build = func(ctx context.Context, order ports.WorkOrder, name string) (sandboxRun, error) {
		run, err := build(ctx, order, name)
		run.agent.Spec.Image = ""
		useAgentImage(run.agent, release)
		return run, err
	}
	image := func(name string) string { return sandboxPodSpec(g, sandboxOf(t, c, name)).Containers[0].Image }

	order := implementTurn(w)
	g.Expect(w.Offer(ctx, order)).To(Succeed())
	going := w.status.Sandbox
	g.Expect(image(going)).To(Equal("thopus/agent-go:1"))

	release = "thopus/agent-go:2"
	g.Expect(w.Offer(ctx, order)).To(Succeed())
	g.Expect(image(going)).To(Equal("thopus/agent-go:1"), "the run going on keeps its image")

	_, err := w.Suspend(ctx, w.task.Name, 1, model.RoleImplementer, ports.Suspension{Kind: ports.SuspendInterrupted})
	g.Expect(err).NotTo(HaveOccurred())
	resumed, err := w.Resume(ctx, order)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(resumed).To(BeTrue())
	g.Expect(image(going)).To(Equal("thopus/agent-go:2"), "the resumed run gets the new release's image")

	next := order
	next.Round = 2
	g.Expect(w.Offer(ctx, next)).To(Succeed())
	g.Expect(w.status.Sandbox).NotTo(Equal(going))
	g.Expect(image(w.status.Sandbox)).To(Equal("thopus/agent-go:2"))
}
