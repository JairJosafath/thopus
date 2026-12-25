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
	"fmt"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
)

// operationsChoices is spec.operations as model reads it; nil leaves every
// field out. It and specOperations forward to modelfacts and stay as the
// reconcilers' and their unit tests' names, so this part (#268) moves no
// call site.
func operationsChoices(spec *factoryv1beta1.OperationsSpec) model.OperationsChoices {
	return modelfacts.OperationsChoices(spec)
}

// specOperations is the Unit's operations block, the defaults filled in.
func specOperations(unit *factoryv1beta1.Unit) model.Operations {
	return modelfacts.Operations(unit)
}

// operationsStatus is a resolved block as status.operations records it, every
// field set.
func operationsStatus(o model.Operations) *factoryv1beta1.OperationsSpec {
	days := o.Backups.RetentionDays
	return &factoryv1beta1.OperationsSpec{
		Backups:  &factoryv1beta1.OperationsBackups{RetentionDays: &days, CopyToRegion: o.Backups.CopyToRegion},
		Recovery: &factoryv1beta1.OperationsRecovery{RPO: o.Recovery.RPO, RTO: o.Recovery.RTO},
		Alerts:   &factoryv1beta1.OperationsAlerts{Email: o.Alerts.Email},
	}
}

// scaffoldedOperations is the block the repository was last rendered with, at
// the scaffold or by an operations update, for a Standard update to render the
// same; a Unit scaffolded before the
// factory kept it renders its block as it is now.
func scaffoldedOperations(unit *factoryv1beta1.Unit, status *factoryv1beta1.UnitStatus) model.Operations {
	if status.Operations == nil {
		return specOperations(unit)
	}
	return recordedOperations(status.Operations, status.Callers)
}

// recordedOperations is a block as status records it, with the callers
// rendered with it.
func recordedOperations(block *factoryv1beta1.OperationsSpec, callers []factoryv1beta1.UnitCaller) model.Operations {
	o := model.ResolveOperations(operationsChoices(block))
	o.Callers = callerSet(callers)
	return o
}

// wantedOperations is what infra/operations.ts should render: spec.operations,
// the defaults filled in, and the Units in a cluster that may call this one.
func wantedOperations(unit *factoryv1beta1.Unit, callers model.CallerSet) model.Operations {
	o := specOperations(unit)
	o.Callers = callers
	return o
}

// reportOperationsApplied sets OperationsApplied where no operations update
// acts, and reports false where one does: spec.operations, the defaults
// filled in, or the callers changed from what the repository was last rendered
// with, or an update hasn't ended. A Unit that isn't scaffolded has no
// condition. One whose Framework doesn't read the block (status.operations
// is nil: readsOperations isn't set on the Framework, or the Unit was
// scaffolded before the factory kept the block) has it only once
// spec.operations says something, and then False, NotReadByFramework: its
// repository has none of the block, so a Task changes it (#1209).
func (r *UnitReconciler) reportOperationsApplied(unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus, callers model.CallerSet) bool {
	if status.Phase != factoryv1beta1.UnitReady {
		meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionOperationsApplied)
		return true
	}
	if status.Operations == nil {
		if operationsChoices(unit.Spec.Operations) == (model.OperationsChoices{}) {
			meta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionOperationsApplied)
			return true
		}
		message := fmt.Sprintf("Framework %s doesn't read spec.operations (readsOperations is not set), so its "+
			"repository has none of it; change the repository by a Task", unit.Choices().Framework)
		if unit.Choices().Framework == "" {
			// An adopted repository with no Framework (#60).
			message = "The Unit names no Framework to read spec.operations, so its repository has none of " +
				"it; change the repository by a Task"
		}
		r.condition(unit, status, factoryv1beta1.ConditionOperationsApplied, metav1.ConditionFalse,
			factoryv1beta1.ReasonNotReadByFramework, message)
		return true
	}
	if model.NextOperationsStep(operationsFacts(unit, status, callers)).Action != model.OperationsUpToDate {
		return false
	}
	r.operationsUpToDate(unit, status)
	return true
}

// operationsUpToDate reports the repository's infra/operations.ts rendered
// from spec.operations: at the scaffold, by the update that merged, or found
// so on main.
func (r *UnitReconciler) operationsUpToDate(unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) {
	reason, message := factoryv1beta1.ReasonAppliedAtScaffold, ""
	switch u := status.OperationsUpdate; {
	case u != nil && u.MergeCommit != "" && u.PullRequestURL != "":
		reason, message = factoryv1beta1.ReasonUpdateMerged, fmt.Sprintf(
			"Pull request %s merged spec.operations into %s as %s", u.PullRequestURL, model.OperationsFile,
			u.MergeCommit)
	case u != nil && u.PullRequestURL != "":
		// The host named no commit for the merge, and main couldn't be read.
		reason, message = factoryv1beta1.ReasonUpdateMerged, fmt.Sprintf(
			"Pull request %s merged spec.operations into %s", u.PullRequestURL, model.OperationsFile)
	case u != nil && u.MergeCommit != "":
		reason, message = factoryv1beta1.ReasonUpToDate, fmt.Sprintf("%s at %s already renders spec.operations",
			model.OperationsFile, u.MergeCommit)
	}
	r.condition(unit, status, factoryv1beta1.ConditionOperationsApplied, metav1.ConditionTrue, reason, message)
}
