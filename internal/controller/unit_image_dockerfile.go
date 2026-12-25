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
	"time"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// reportImageBuildable sets ImageBuildable, at the scaffold and at each
// pass after it, on a Unit whose Deployment leaves the Dockerfile to a
// Framework it doesn't know (model.DockerfileOwed): False, NoDockerfile,
// while main has none, since the release's image job then builds nothing
// and still passes (#806). It reads main, not what the scaffold rendered,
// so the condition clears when a change adds the file, and says the same of
// a Unit scaffolded before it or adopted. Reading main is a clone, so it
// reads only when it doesn't know: a file it found stays found, and one
// that was missing is looked for again once main has another commit. It
// returns how soon to look again, zero for no need.
func (r *UnitReconciler) reportImageBuildable(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) time.Duration {
	owed := model.DockerfileOwed(unit.Choices().Deployment, unit.Path())
	if owed == "" {
		apimeta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionImageBuildable)
		return 0
	}
	again := hostRecheck(ctx, r.checksRecheck())
	// A move to another place is a new generation, and is read anew.
	known := apimeta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionImageBuildable)
	if known != nil && known.ObservedGeneration == unit.Generation {
		if known.Status == metav1.ConditionTrue {
			return 0
		}
		if sameMain(unit.Status.Checks, status.Checks) {
			return again
		}
	}
	found, err := r.onMain(ctx, unit, owed)
	if err != nil {
		// Not known at this commit: without the condition the next pass reads.
		logf.FromContext(ctx).Error(err, "Failed to look for the Unit's Dockerfile", "path", owed)
		apimeta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionImageBuildable)
		return again
	}
	if found {
		setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionImageBuildable,
			metav1.ConditionTrue, model.ReasonDockerfileFound, "")
		return 0
	}
	setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionImageBuildable,
		metav1.ConditionFalse, model.ReasonNoDockerfile, model.NoDockerfileMessage(string(unit.Spec.Type), unit.Path()))
	return again
}

// sameMain reports whether two readings of main's checks saw the same commit;
// a Unit whose checks aren't read has none to compare.
func sameMain(before, now *factoryv1beta1.CheckStatus) bool {
	return before != nil && now != nil && now.Commit != "" && before.Commit == now.Commit
}

// onMain reports whether main of the Unit's repository has the file path.
func (r *UnitReconciler) onMain(ctx context.Context, unit *factoryv1beta1.Unit, path string) (bool, error) {
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, unit.Namespace, unit.Spec.GitProviderRef.Name)
	if err != nil {
		return false, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, defaultGitTimeout)
	defer cancel()
	files, _, err := provider.ReadFiles(gitCtx, provider.Repository(unit.Repository()), ports.DefaultBranch, []string{path})
	if err != nil {
		return false, err
	}
	_, ok := files[path]
	return ok, nil
}
