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
	"strings"
	"time"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// imageRunnerRecheck is how soon a Unit without an image runner looks for
// one again: the host doesn't tell when one registers.
const imageRunnerRecheck = time.Minute

// reportImageRunner sets ImageRunner on a Ready Unit whose release builds an
// image where the project's own runners take the jobs, a GitProvider with a
// runner pool: False, NoImageRunner, while no runner of its owner takes the
// label image, before the first release waits for one (#685). The factory
// keeps none (model.ImageRunnerLabel); a person registers it. A Unit that
// builds none, or one on a host with runners of its own, has no such
// condition. A host that can't be asked leaves it as it was. It returns how
// soon to look again, zero for no need.
func (r *UnitReconciler) reportImageRunner(ctx context.Context, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.UnitStatus) time.Duration {
	log := logf.FromContext(ctx)
	drop := func() time.Duration {
		apimeta.RemoveStatusCondition(&status.Conditions, factoryv1beta1.ConditionImageRunner)
		return 0
	}
	if !buildsImage(unit) {
		return drop()
	}
	var gp factoryv1beta1.GitProvider
	name := client.ObjectKey{Namespace: unit.Namespace, Name: unit.Spec.GitProviderRef.Name}
	if err := r.Get(ctx, name, &gp); err != nil {
		log.Error(err, "Failed to read the Unit's GitProvider for its image runner")
		return imageRunnerRecheck
	}
	if runnerPool(&gp) == nil {
		return drop()
	}
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, unit.Namespace, gp.Name)
	if err != nil {
		log.Error(err, "Failed to reach the Unit's Git host for its image runner")
		return imageRunnerRecheck
	}
	host, ok := provider.(ports.OwnerRunners)
	if !ok {
		return drop()
	}
	gitCtx, cancel := context.WithTimeout(ctx, defaultGitTimeout)
	defer cancel()
	runners, err := host.Runners(gitCtx)
	if err != nil {
		log.Error(err, "Failed to list the CI runners for the Unit's image runner")
		return imageRunnerRecheck
	}
	for _, runner := range runners {
		// A pod of a pool an earlier operator kept for the label can't build.
		pool := strings.HasPrefix(runner.Name, runnerPodPrefix(gp.Name, model.ImageRunnerLabel))
		if !pool && model.RunnerTakes(runner.Labels, model.ImageRunnerLabel) {
			setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionImageRunner,
				metav1.ConditionTrue, model.ReasonImageRunnerRegistered, "")
			return 0
		}
	}
	setCondition(&status.Conditions, unit.Generation, factoryv1beta1.ConditionImageRunner,
		metav1.ConditionFalse, model.ReasonNoImageRunner, model.NoImageRunnerMessage(gp.Spec.Owner))
	return imageRunnerRecheck
}
