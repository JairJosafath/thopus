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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// reasonAgentImageUnknown is the Progressing reason of a Task whose Agent
// has no image while the operator has none to give it.
const reasonAgentImageUnknown = "AgentImageUnknown"

// agentImage is the image the Agent's next run is made with: its own, or
// release, the image of the operator's release (--agent-image). Empty for an
// external Agent, which the factory runs nothing for, and when neither has one.
func agentImage(agent *factoryv1beta1.Agent, release string) string {
	switch {
	case agent.Spec.Harness == factoryv1beta1.HarnessExternal:
		return ""
	case agent.Spec.Image != "":
		return agent.Spec.Image
	}
	return release
}

// useAgentImage gives agent, a copy a run is made from, the image agentImage
// says, so what makes its sandbox reads one image and knows nothing of the
// release's. It reports false when the Agent needs an image and there is none.
func useAgentImage(agent *factoryv1beta1.Agent, release string) bool {
	agent.Spec.Image = agentImage(agent, release)
	return agent.Spec.Image != "" || agent.Spec.Harness == factoryv1beta1.HarnessExternal
}

// taskAgent reads the Agent a Task names, with the image its runs are made
// with filled in. Nil means that the Task can't go on without a change
// somebody makes, and that status says which: the Agent is missing, or
// neither it nor the operator has an image. The Agent's change, or the
// restart that gives the operator an image, wakes the Task.
func (r *TaskReconciler) taskAgent(ctx context.Context, task *factoryv1beta1.Task,
	status *factoryv1beta1.TaskStatus, name string) (*factoryv1beta1.Agent, error) {
	agent := &factoryv1beta1.Agent{}
	err := r.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: name}, agent)
	if apierrors.IsNotFound(err) {
		r.progress(task, status, metav1.ConditionFalse, "AgentNotFound", "Agent "+name+" not found")
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !useAgentImage(agent, r.AgentImage) {
		r.progress(task, status, metav1.ConditionFalse, reasonAgentImageUnknown, "Agent "+name+
			" names no image, and this operator has none to give it: set the Agent's spec.image, or the operator's --agent-image")
		return nil, nil
	}
	return agent, nil
}

// AgentReconciler says in each Agent's status which image its next run is
// made with. It decides nothing: the Task reconciler reads spec, and the
// operator's own --agent-image, never this status.
type AgentReconciler struct {
	client.Client
	// APIReader reads an Agent live, only while the cache is behind.
	APIReader client.Reader
	// AgentImage is the image of the operator's release (--agent-image).
	AgentImage string

	// newest tells a cache that is behind the reconciler's own last write of
	// an Agent, whose status it is compared with (#969).
	newest newestSeen
}

// +kubebuilder:rbac:groups=factory.thopus.io,resources=agents,verbs=get;list;watch
// +kubebuilder:rbac:groups=factory.thopus.io,resources=agents/status,verbs=get;update;patch

// Reconcile writes status.image. A new release's operator reconciles every
// Agent as it starts, so an upgrade shows there at once.
func (r *AgentReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var agent factoryv1beta1.Agent
	if err := getNewest(ctx, &r.newest, r.Client, r.APIReader, req.NamespacedName, &agent); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	defer r.newest.saw(&agent)
	image := agentImage(&agent, r.AgentImage)
	if agent.Status.Image == image || !agent.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, nil
	}
	orig := agent.DeepCopy()
	agent.Status.Image = image
	return ctrl.Result{}, client.IgnoreNotFound(r.Status().Patch(ctx, &agent, client.MergeFrom(orig)))
}

// SetupWithManager sets up the controller with the Manager.
func (r *AgentReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&factoryv1beta1.Agent{}, builder.WithPredicates(predicate.GenerationChangedPredicate{})).
		Named("agent").
		Complete(r)
}
