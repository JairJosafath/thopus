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

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// A Problem's preferences (docs/plans/done/ontology.md, step 6; #504): the
// layout and the sentences the person states on the Problem, else on the
// namespace's Project, and the ones the planner learned, which wait in the
// status for the person's yes.

// problemPreferences are the Problem's preferences as its planner reads them
// and its plans are checked against.
func (r *ProblemReconciler) problemPreferences(ctx context.Context, problem *factoryv1beta1.Problem) (
	model.Preferences, error) {
	var project factoryv1beta1.Project
	if err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: problem.Namespace}, &project); err != nil &&
		!apierrors.IsNotFound(err) {
		return model.Preferences{}, err
	}
	prefs := model.Preferences{Layout: model.Layout(string(problem.Spec.Layout), string(project.Spec.Layout))}
	switch {
	case problem.Spec.Layout != "":
		prefs.LayoutFrom = "Problem"
	case project.Spec.Layout != "":
		prefs.LayoutFrom = "Project"
	}
	prefs.Stated, prefs.StatedFrom = model.StatedPreferences(problem.Spec.Preferences, project.Spec.Preferences)
	status := &problem.Status
	prefs.Learned = modelPreferences(status.LearnedPreferences)
	prefs.Waiting = modelPreferences(status.PreferenceProposals)
	prefs.Refused = modelPreferences(status.RefusedPreferences)
	return prefs, nil
}

// modelPreferences are the status's preferences as the model reads them.
func modelPreferences(in []factoryv1beta1.ProblemPreference) []model.Preference {
	out := make([]model.Preference, 0, len(in))
	for _, p := range in {
		m := model.Preference{Name: p.Name, Sentence: p.Sentence, Evidence: p.Evidence, Round: int(p.Round)}
		if p.ProposedAt != nil {
			m.Since = p.ProposedAt.Time
		}
		out = append(out, m)
	}
	return out
}

// statusPreferences are the model's preferences as the status holds them.
func statusPreferences(in []model.Preference) []factoryv1beta1.ProblemPreference {
	if len(in) == 0 {
		return nil
	}
	out := make([]factoryv1beta1.ProblemPreference, 0, len(in))
	for _, p := range in {
		s := factoryv1beta1.ProblemPreference{Name: p.Name, Sentence: model.Clip(p.Sentence, model.MaxPreferenceSentence),
			Evidence: model.Clip(p.Evidence, model.MaxPreferenceEvidence), Round: int32(p.Round)}
		if !p.Since.IsZero() {
			s.ProposedAt = &metav1.Time{Time: p.Since}
		}
		out = append(out, s)
	}
	return out
}

// recordPreferences records what an applied round's plan proposed and
// answered: a yes moves a proposal to status.learnedPreferences, a no to
// status.refusedPreferences, and each new proposal waits.
func recordPreferences(ctx context.Context, problem *factoryv1beta1.Problem, plan model.Plan, now time.Time) {
	if len(plan.Proposals) == 0 && len(plan.PreferenceAnswers) == 0 {
		return
	}
	status := &problem.Status
	before := model.Preferences{Learned: modelPreferences(status.LearnedPreferences),
		Waiting: modelPreferences(status.PreferenceProposals), Refused: modelPreferences(status.RefusedPreferences)}
	after := model.ApplyPreferences(before, plan, int(status.Round), now.Truncate(time.Second))
	status.LearnedPreferences = statusPreferences(after.Learned)
	status.PreferenceProposals = statusPreferences(after.Waiting)
	status.RefusedPreferences = statusPreferences(after.Refused)
	log := logf.FromContext(ctx)
	for _, a := range plan.PreferenceAnswers {
		log.Info("The person answered a learned preference", "preference", a.Name, "yes", a.Yes,
			"round", status.Round)
	}
	for _, p := range plan.Proposals {
		log.Info("The planner proposes a learned preference", "preference", p.Name, "round", status.Round)
	}
}

// waitingPreferences are the status.needsYou items of the preferences
// that wait for the person's yes.
func waitingPreferences(problem *factoryv1beta1.Problem) []model.NeedsYou {
	out := make([]model.NeedsYou, 0, len(problem.Status.PreferenceProposals))
	for _, p := range modelPreferences(problem.Status.PreferenceProposals) {
		out = append(out, model.PreferenceNeedsYou(p))
	}
	return out
}
