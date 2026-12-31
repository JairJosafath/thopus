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
	"slices"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
)

// createOrDelete passes only creations and deletions: enough for watches that
// resolve references by name.
func createOrDelete() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc:  func(event.UpdateEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
	})
}

// specOrAsked passes a Unit's creation, deletion and spec changes, and
// changes to the annotations a person asks with (retry, standard-take and
// standard-keep), but not the operator's own status and metadata writes: a
// Failed Unit stays failed until one of its inputs changes or someone
// asks for a retry.
func specOrAsked() builder.Predicates {
	asked := predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			for _, key := range []string{factoryv1beta1.AnnotationRetry, factoryv1beta1.AnnotationStandardTake,
				factoryv1beta1.AnnotationStandardKeep} {
				if e.ObjectOld.GetAnnotations()[key] != e.ObjectNew.GetAnnotations()[key] {
					return true
				}
			}
			return false
		},
	}
	return builder.WithPredicates(predicate.Or(predicate.GenerationChangedPredicate{}, asked))
}

// sessionPhaseChanges ignores heartbeats: a Session matters to its ancestors only
// when it appears, disappears or changes phase.
func sessionPhaseChanges() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldSession, ok1 := e.ObjectOld.(*factoryv1beta1.Session)
			newSession, ok2 := e.ObjectNew.(*factoryv1beta1.Session)
			return !ok1 || !ok2 || oldSession.Status.Phase != newSession.Status.Phase
		},
	})
}

// specChanged passes creations, deletions and spec changes, but not status or
// metadata writes such as adoption: resolving a reference reads only spec.
func specChanged() builder.WatchesOption {
	return builder.WithPredicates(predicate.GenerationChangedPredicate{})
}

// problemDomainsChanged passes a Problem's spec changes and a round
// recording its Domains (status.domains): its Units scaffold with them and
// report them.
func problemDomainsChanged() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldProblem, ok1 := e.ObjectOld.(*factoryv1beta1.Problem)
			newProblem, ok2 := e.ObjectNew.(*factoryv1beta1.Problem)
			return !ok1 || !ok2 || oldProblem.Generation != newProblem.Generation ||
				!slices.Equal(oldProblem.Status.Domains, newProblem.Status.Domains)
		},
	})
}

// unitPhaseChanges passes a Unit's creation, deletion and phase changes:
// the Project's work on each repository (its read token, #418, and the
// owner's Actions variables) waits for the Unit's repository.
func unitPhaseChanges() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldUnit, ok1 := e.ObjectOld.(*factoryv1beta1.Unit)
			newUnit, ok2 := e.ObjectNew.(*factoryv1beta1.Unit)
			return !ok1 || !ok2 || oldUnit.Status.Phase != newUnit.Status.Phase
		},
	})
}

// unitPhaseOrStandardRecorded passes what unitPhaseChanges passes, and a
// Unit's Standard being recorded (status.standard going from unset
// to set): the Task and the Crew that wait for an adopted repository's
// Standard to be on main go on then, not at their next timed recheck (#97);
// and a change to its outside accounts' access (#308).
func unitPhaseOrStandardRecorded() builder.WatchesOption {
	return builder.WithPredicates(phaseOrStandardRecorded())
}

// phaseOrStandardRecorded is unitPhaseOrStandardRecorded's predicate.
func phaseOrStandardRecorded() predicate.Funcs {
	return predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldUnit, ok1 := e.ObjectOld.(*factoryv1beta1.Unit)
			newUnit, ok2 := e.ObjectNew.(*factoryv1beta1.Unit)
			return !ok1 || !ok2 || oldUnit.Status.Phase != newUnit.Status.Phase ||
				(oldUnit.Status.Standard == nil && newUnit.Status.Standard != nil) ||
				// An outside account given, refused or taken away lets a Task
				// offer its run outside, or stops it (#308).
				!slices.Equal(oldUnit.Status.OutsideAccounts, newUnit.Status.OutsideAccounts)
		},
	}
}

// unitPhaseOrBehindChanges passes what unitPhaseChanges passes, a change
// of the Unit's Standard files waiting on a person, which its Problem lists
// under Needs you, and one of an adopting Unit's conditions, which its
// Problem's Adopted and ChecksProposed follow (#994).
func unitPhaseOrBehindChanges() builder.WatchesOption {
	behind := func(c *factoryv1beta1.Unit) string {
		if cond := filesBehind(c); cond != nil {
			return cond.Message
		}
		return ""
	}
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldUnit, ok1 := e.ObjectOld.(*factoryv1beta1.Unit)
			newUnit, ok2 := e.ObjectNew.(*factoryv1beta1.Unit)
			return !ok1 || !ok2 || oldUnit.Status.Phase != newUnit.Status.Phase ||
				behind(oldUnit) != behind(newUnit) || newUnit.Spec.Adopt &&
				!equality.Semantic.DeepEqual(oldUnit.Status.Conditions, newUnit.Status.Conditions)
		},
	})
}

// taskPhaseChanges passes a Task's creation, deletion and phase changes: a Task
// finishing lets the next one on its Unit start.
func taskPhaseChanges() builder.Predicates {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldTask, ok1 := e.ObjectOld.(*factoryv1beta1.Task)
			newTask, ok2 := e.ObjectNew.(*factoryv1beta1.Task)
			return !ok1 || !ok2 || oldTask.Status.Phase != newTask.Status.Phase
		},
	})
}

// crewBudgetOrPauseChanges passes a Crew's deletion, a change of its cost cap
// (spec.taskBudgetUSD), which resume its Tasks waiting at the cap (#1893), a
// change of its pause of their runs (spec.paused with spec.pauseRuns), and one
// of the Agents it names, which stops or resumes an outside Agent's work (#985).
func crewBudgetOrPauseChanges() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldCrew, ok1 := e.ObjectOld.(*factoryv1beta1.Crew)
			newCrew, ok2 := e.ObjectNew.(*factoryv1beta1.Crew)
			return !ok1 || !ok2 || oldCrew.Spec.TaskBudgetUSD != newCrew.Spec.TaskBudgetUSD ||
				crewPause(oldCrew) != crewPause(newCrew) ||
				!slices.Equal(crewSpots(&oldCrew.Spec), crewSpots(&newCrew.Spec))
		},
	})
}

// problemPauseOrBudgetChanges passes a change of a Problem's pause of its runs
// (spec.paused with spec.pauseRuns), which pauses or resumes its planner's,
// and of its daily budget (spec.dailyBudgetUSD), which stops its app's Tasks
// or lets them go on (#755). A change of its planner, or of the access it gave an
// outside one's account, passes too: its Plan Task waits for that (#962).
func problemPauseOrBudgetChanges() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldProblem, ok1 := e.ObjectOld.(*factoryv1beta1.Problem)
			newProblem, ok2 := e.ObjectNew.(*factoryv1beta1.Problem)
			return !ok1 || !ok2 || problemPause(oldProblem) != problemPause(newProblem) ||
				oldProblem.Spec.DailyBudgetUSD != newProblem.Spec.DailyBudgetUSD ||
				oldProblem.Spec.Agents.Planner != newProblem.Spec.Agents.Planner ||
				!slices.Equal(oldProblem.Status.OutsideAccounts, newProblem.Status.OutsideAccounts)
		},
	})
}

// projectBudgetChanges passes a change of a Project's daily budget
// (spec.dailyBudgetUSD), and its deletion, which takes the budget off: either
// stops the project's Tasks or lets them go on (#943).
func projectBudgetChanges() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldProject, ok1 := e.ObjectOld.(*factoryv1beta1.Project)
			newProject, ok2 := e.ObjectNew.(*factoryv1beta1.Project)
			return !ok1 || !ok2 || oldProject.Spec.DailyBudgetUSD != newProject.Spec.DailyBudgetUSD
		},
	})
}

// taskPhaseOrPausedChanges passes what taskPhaseChanges does, and a change of
// a Task's Paused condition: a paused Crew or Problem counts the runs still
// stopping.
func taskPhaseOrPausedChanges() builder.Predicates {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldTask, ok1 := e.ObjectOld.(*factoryv1beta1.Task)
			newTask, ok2 := e.ObjectNew.(*factoryv1beta1.Task)
			return !ok1 || !ok2 || oldTask.Status.Phase != newTask.Status.Phase ||
				runsStopped(oldTask) != runsStopped(newTask)
		},
	})
}

// taskSpendChanges passes a Task's deletion, and a change of what its runs
// cost or of whether it waits for a daily budget: what a Problem or a Project
// with one records (status.dailySpend, #755, #943).
func taskSpendChanges() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldTask, ok1 := e.ObjectOld.(*factoryv1beta1.Task)
			newTask, ok2 := e.ObjectNew.(*factoryv1beta1.Task)
			return !ok1 || !ok2 || oldTask.Status.CostMilliUSD != newTask.Status.CostMilliUSD ||
				oldTask.Status.RunsWithoutCost != newTask.Status.RunsWithoutCost ||
				dayWait(oldTask) != dayWait(newTask)
		},
	})
}

// podFinished passes agent pods only, and of their updates only the ones that
// finish them: a sandbox's result is read once its pod is done.
func podFinished() builder.WatchesOption {
	isAgent := func(obj client.Object) bool { return obj.GetLabels()[LabelTask] != "" }
	return builder.WithPredicates(predicate.Funcs{
		CreateFunc:  func(e event.CreateEvent) bool { return isAgent(e.Object) },
		DeleteFunc:  func(e event.DeleteEvent) bool { return isAgent(e.Object) },
		GenericFunc: func(e event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldPod, ok1 := e.ObjectOld.(*corev1.Pod)
			newPod, ok2 := e.ObjectNew.(*corev1.Pod)
			return ok1 && ok2 && isAgent(newPod) && oldPod.Status.Phase != newPod.Status.Phase
		},
	})
}

// labelChanged passes only updates that change one label's value, and
// creations that carry the label, such as a namespace made already labeled.
func labelChanged(label string) predicate.Predicate {
	return predicate.Funcs{
		CreateFunc: func(e event.CreateEvent) bool { return e.Object.GetLabels()[label] != "" },
		UpdateFunc: func(e event.UpdateEvent) bool {
			return e.ObjectOld.GetLabels()[label] != e.ObjectNew.GetLabels()[label]
		},
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
	}
}

// deletionStarted passes only the update that starts an object's deletion.
func deletionStarted() predicate.Predicate {
	return predicate.Funcs{
		CreateFunc: func(event.CreateEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			return e.ObjectOld.GetDeletionTimestamp().IsZero() && !e.ObjectNew.GetDeletionTimestamp().IsZero()
		},
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
	}
}

// problemSpecOrOperatorWait passes a Problem's creation, deletion and spec
// changes, and the status write that starts the operator's own wait. A
// GitProvider or Agent that comes back right after it went may reconcile a
// copy of the Problem from before that write, see nothing to clear, and write
// nothing (#783); the write reaching the cache reconciles the Problem again,
// and that reconcile sees the wait.
func problemSpecOrOperatorWait() builder.Predicates {
	return builder.WithPredicates(predicate.Or(predicate.GenerationChangedPredicate{}, startsOperatorWait()))
}

// startsOperatorWait passes the Problem updates that start the operator's own
// NeedsInput.
func startsOperatorWait() predicate.Funcs {
	return predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldProblem, ok1 := e.ObjectOld.(*factoryv1beta1.Problem)
			newProblem, ok2 := e.ObjectNew.(*factoryv1beta1.Problem)
			return ok1 && ok2 && !operatorWaits(&oldProblem.Status) && operatorWaits(&newProblem.Status)
		},
	}
}
