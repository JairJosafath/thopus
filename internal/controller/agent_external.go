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
	"fmt"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// externalAgent is what model.ExternalRun reads of an Agent.
func externalAgent(agent *factoryv1beta1.Agent) model.ExternalAgent {
	out := model.ExternalAgent{Name: agent.Name, External: agent.Spec.Harness == factoryv1beta1.HarnessExternal}
	if agent.Spec.External != nil {
		for _, role := range agent.Spec.External.Roles {
			out.Roles = append(out.Roles, model.Spot(role))
		}
	}
	return out
}

// crewSpots are the spots a Crew names its Agents in, its routes' included.
func crewSpots(spec *factoryv1beta1.CrewSpec) []model.NamedSpot {
	var spots []model.NamedSpot
	add := func(spot model.Spot, ref *factoryv1beta1.LocalRef) {
		if ref != nil {
			spots = append(spots, model.NamedSpot{Spot: spot, Agent: ref.Name})
		}
	}
	add(model.SpotImplementer, &spec.Implementer)
	add(model.SpotReviewer, &spec.Reviewer)
	add(model.SpotVerifier, spec.Verifier)
	add(model.SpotTriager, spec.Triager)
	add(model.SpotSpecWriter, spec.SpecWriter)
	for _, route := range spec.Routes {
		add(model.SpotImplementer, route.Implementer)
		add(model.SpotReviewer, route.Reviewer)
		add(model.SpotVerifier, route.Verifier)
	}
	return spots
}

// externalRefused is why one of spots names an external Agent where it may
// not stand, or empty. A Crew's work always has an issue; a Task's has one
// when hasIssue. An Agent that is missing is skipped: AgentNotFound is the
// caller's.
func externalRefused(ctx context.Context, c client.Client, ns string, spots []model.NamedSpot,
	hasIssue bool) (refused string, outside []model.NamedSpot, err error) {
	for _, spot := range spots {
		var agent factoryv1beta1.Agent
		err := c.Get(ctx, client.ObjectKey{Namespace: ns, Name: spot.Agent}, &agent)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return "", nil, err
		}
		isOutside, refused := model.ExternalRun(spot.Spot, externalAgent(&agent), hasIssue)
		if refused == "" && isOutside {
			refused = notConnectable(&agent)
		}
		if refused != "" {
			return refused, nil, nil
		}
		if isOutside {
			outside = append(outside, spot)
		}
	}
	return "", outside, nil
}

// notConnectable says why an external Agent gets no work and no access, ""
// when it may: it is stopped, or it asked for an account (#962) that the
// operator didn't make, and so may be somebody else's, or refused since. One
// whose code isn't used yet may have both: they wait for it.
func notConnectable(agent *factoryv1beta1.Agent) string {
	ext, status := agent.Spec.External, agent.Status.External
	if ext == nil {
		return ""
	}
	if ext.Stopped {
		return fmt.Sprintf("Agent %s is stopped", agent.Name)
	}
	if ext.CodeSecretRef == nil {
		return ""
	}
	reason := ""
	if c := apimeta.FindStatusCondition(agent.Status.Conditions, factoryv1beta1.ConditionConnected); c != nil {
		reason = c.Reason
	}
	holders := status != nil && !status.AccountMade && (reason == factoryv1beta1.ReasonWaitingForSign ||
		reason == factoryv1beta1.ReasonAgentConnected)
	if status == nil || !strings.EqualFold(status.Account, ext.Account) || !status.AccountMade && !holders ||
		reason == factoryv1beta1.ReasonAccountRefused {
		return fmt.Sprintf("Agent %s has no account %s that the operator made for it; its condition Connected says why",
			agent.Name, ext.Account)
	}
	return ""
}

// connectableChanged reports whether notConnectable's answer did.
func connectableChanged(old, cur *factoryv1beta1.Agent) bool {
	return (notConnectable(old) == "") != (notConnectable(cur) == "")
}

// stopsOutside stops a Task that names an external Agent where it may not
// stand, ExternalNotAllowed. Where it may, an implementer's, a spec
// writer's (#308) or a triager's (#311) run is offered outside: the Task
// goes on, with outside the external Agent, once a Crew of its Unit
// names the Agent in that spot and the Unit lists its account's access
// as given; until then it waits, saying why. Either way nothing runs while
// it stops, and the Agent's change, the Crew's and the Unit's wake the
// Task. unit is nil for a Score Task, whose Agent never stands outside; a Plan
// Task's is planOutside's. A Crew's work whose Agent no Crew names any more goes on, waits or
// ends as agentLeft says (#985), and looks again after stop.
func (r *TaskReconciler) stopsOutside(ctx context.Context, task *factoryv1beta1.Task,
	status *factoryv1beta1.TaskStatus, unit *factoryv1beta1.Unit) (stop *ctrl.Result, runs *factoryv1beta1.Agent,
	err error) {
	work := model.TaskWork{Kind: string(task.Spec.Kind), Benchmark: task.Spec.Benchmark != nil,
		Agent: task.Spec.AgentRef.Name}
	if task.Spec.ReviewerRef != nil {
		work.Reviewer = task.Spec.ReviewerRef.Name
	}
	if task.Spec.VerifierRef != nil {
		work.Verifier = task.Spec.VerifierRef.Name
	}
	refused, outside, err := externalRefused(ctx, r.Client, task.Namespace, model.TaskSpots(work), task.Spec.Issue != 0)
	if err != nil {
		return nil, nil, err
	}
	if refused != "" {
		if left, err := r.refusedLeft(ctx, task, status, unit); left != nil || err != nil {
			return left, nil, err
		}
		r.progress(task, status, metav1.ConditionFalse, model.ReasonExternalNotAllowed, refused)
		return &ctrl.Result{}, nil, nil
	}
	if len(outside) == 0 {
		return nil, nil, nil
	}
	spot := outside[0]
	var agent factoryv1beta1.Agent
	if err := r.Get(ctx, client.ObjectKey{Namespace: task.Namespace, Name: spot.Agent}, &agent); err != nil {
		return nil, nil, err
	}
	named, err := crewNames(ctx, r.Client, task.Namespace, task.Spec.UnitRef.Name, spot)
	if err != nil {
		return nil, nil, err
	}
	if !named && crewsWork(task, status) {
		goesOn, result, err := r.agentLeft(ctx, task, status, unit, spot, &agent, false)
		if err != nil {
			return nil, nil, err
		}
		if goesOn {
			return nil, &agent, nil // its account needs no access any more
		}
		return &result, nil, nil
	}
	if !named {
		r.progress(task, status, metav1.ConditionFalse, model.ReasonExternalNotAllowed, fmt.Sprintf(
			"Agent %s is external, and no Crew of Unit %s names it as its %s: a Crew gives its account "+
				"access to the repository", spot.Agent, task.Spec.UnitRef.Name, spot.Spot))
		return &ctrl.Result{}, nil, nil
	}
	r.agentNamed(task, status, spot)
	if reason, message := outsideAccessWait("Unit", unit.Name, unit.Status.OutsideAccounts, &agent); reason != "" {
		r.progress(task, status, metav1.ConditionFalse, reason, message)
		return &ctrl.Result{}, nil, nil
	}
	return nil, &agent, nil
}

// outsideOrStop is stopsOutside for the Task's reconcile: the external
// Agent whose turns run outside, nil for none, or, once the status that says
// why it stopped is written, when to look again, nil while it goes on.
func (r *TaskReconciler) outsideOrStop(ctx context.Context, task *factoryv1beta1.Task,
	status *factoryv1beta1.TaskStatus, unit *factoryv1beta1.Unit) (*factoryv1beta1.Agent, *ctrl.Result, error) {
	stop, outside, err := r.stopsOutside(ctx, task, status, unit)
	if err != nil {
		return nil, nil, err
	}
	if stop != nil {
		return nil, stop, r.writeStatus(ctx, task, status)
	}
	return outside, nil, nil
}

// outsideAccessWait says why agent's run waits for its account's access to
// the repository of the Unit or the Problem that lists accounts: not recorded
// yet, refused (decision 7), or not accepted. Empty once given.
func outsideAccessWait(kind, name string, accounts []factoryv1beta1.UnitOutsideAccount,
	agent *factoryv1beta1.Agent) (reason, message string) {
	account := agent.Spec.External.Account
	for _, a := range accounts {
		if a.Agent != agent.Name || !strings.EqualFold(a.Account, account) {
			continue
		}
		switch a.State {
		case factoryv1beta1.OutsideAccessGiven:
			return "", ""
		case factoryv1beta1.OutsideAccessNotInvited:
			return model.ReasonAccountNotInvited, fmt.Sprintf("Account %s was invited to the repository of %s; "+
				"waiting for it to accept the invitation", account, name)
		}
		return a.Reason, a.Message
	}
	return model.ReasonWaitingForAccess, fmt.Sprintf("Waiting for %s %s to give account %s of Agent %s "+
		"write access to its repository", kind, name, account, agent.Name)
}

// crewNames reports whether a Crew of container names spot's Agent in that
// spot: a Crew is what gives an outside account its access (decision 13).
func crewNames(ctx context.Context, c client.Reader, ns, unit string, spot model.NamedSpot) (bool, error) {
	var crews factoryv1beta1.CrewList
	if err := c.List(ctx, &crews, client.InNamespace(ns)); err != nil {
		return false, err
	}
	for i := range crews.Items {
		crew := &crews.Items[i]
		if crew.Spec.UnitRef.Name != unit || !crew.DeletionTimestamp.IsZero() {
			continue
		}
		if slices.Contains(crewSpots(&crew.Spec), spot) {
			return true, nil
		}
	}
	return false, nil
}

// agentCreateDeleteOrExternal passes an Agent's creation and deletion, and a
// change to its spec.external or to whether it may have work: the roles it
// lists and its account decide where it may stand.
func agentCreateDeleteOrExternal() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			old, okOld := e.ObjectOld.(*factoryv1beta1.Agent)
			cur, okNew := e.ObjectNew.(*factoryv1beta1.Agent)
			return okOld && okNew && (!equality.Semantic.DeepEqual(old.Spec.External, cur.Spec.External) ||
				connectableChanged(old, cur))
		},
		GenericFunc: func(event.GenericEvent) bool { return false },
	})
}

// agentCreateDeleteExternalOrImage passes what agentCreateDeleteOrExternal
// does, and an Agent getting or losing its spec.image: a Task waits,
// AgentImageUnknown, while neither the Agent nor the operator has one.
func agentCreateDeleteExternalOrImage() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			old, okOld := e.ObjectOld.(*factoryv1beta1.Agent)
			cur, okNew := e.ObjectNew.(*factoryv1beta1.Agent)
			return okOld && okNew && (!equality.Semantic.DeepEqual(old.Spec.External, cur.Spec.External) ||
				connectableChanged(old, cur) || (old.Spec.Image == "") != (cur.Spec.Image == ""))
		},
		GenericFunc: func(event.GenericEvent) bool { return false },
	})
}
