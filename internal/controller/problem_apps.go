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
	"net/url"
	"strings"

	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
)

// The Problem's apps (docs/plans/done/problem-releases.md, R8): a line per Unit the
// Problem made, copied from its Crew, so the person sees each app's latest
// release and where it went without reading the Crews.

const (
	maxProblemApps = 100

	releasesOn  = "On"
	releasesOff = "Off"

	// MessageReleasesOff tells the person how to turn an app's releases on.
	MessageReleasesOff = "Releases are off: ask for them in a prompt, or name this app in spec.releases."
)

// listApps returns the Problem's app lines: one per Unit it made, in the
// order it made them, then one per spec.releases entry naming none of them.
func (r *ProblemReconciler) listApps(ctx context.Context, problem *factoryv1beta1.Problem) ([]factoryv1beta1.ProblemApp, error) {
	var apps []factoryv1beta1.ProblemApp
	made := map[string]bool{}
	for _, o := range problem.Status.Created {
		if o.Kind != model.KindUnit || made[o.Name] {
			continue
		}
		made[o.Name] = true
		app, err := r.app(ctx, problem, o.Name)
		if err != nil {
			return nil, err
		}
		apps = append(apps, app)
	}
	for _, entry := range problem.Spec.Releases {
		if made[entry.Unit] {
			continue
		}
		apps = append(apps, factoryv1beta1.ProblemApp{Unit: entry.Unit, Releases: releasesOff,
			Message: fmt.Sprintf("The Problem hasn't made a Unit named %s: its releases start once a round makes it.",
				entry.Unit)})
	}
	if len(apps) > maxProblemApps {
		apps = apps[:maxProblemApps]
	}
	return apps, nil
}

// app is the line of a Unit the Problem made, from its Crew, named after
// it (ensureCrew), and its repository.
func (r *ProblemReconciler) app(ctx context.Context, problem *factoryv1beta1.Problem, unit string) (
	factoryv1beta1.ProblemApp, error) {
	app := factoryv1beta1.ProblemApp{Unit: unit, Releases: releasesOff}
	var crew factoryv1beta1.Crew
	err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: unit}, &crew)
	if apierrors.IsNotFound(err) {
		app.Message = "The app has no Crew yet, so nothing releases it."
		return app, nil
	}
	if err != nil {
		return app, err
	}
	app.Crew = crew.Name
	app.Parallel = crew.Spec.Parallel
	if crew.Spec.TagReleases {
		app.Releases = releasesOn
	}
	if crew.Spec.PublishReleases != nil {
		app.PublishTo = crew.Spec.PublishReleases.GitHub.Repository
	}
	app.NextRelease = appNextRelease(&crew)
	if release := crew.Status.LastRelease; release != nil {
		app.LastRelease = &factoryv1beta1.ProblemAppRelease{Tag: release.Tag, Time: release.Time.DeepCopy(),
			Run: release.Run}
		if release.Publish != nil {
			app.LastRelease.PublishState = release.Publish.State
			app.LastRelease.PublishedURL = release.Publish.URL
		}
		if module := release.GoModule; module != nil {
			app.LastRelease.ModuleState = module.State
			app.LastRelease.ModulePath = module.Path
			app.LastRelease.ModuleMessage = module.Message
		}
		var c factoryv1beta1.Unit
		if err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: unit}, &c); err == nil {
			app.LastRelease.URL = releasePageURL(c.Status.RepositoryURL, release.Tag)
		} else if !apierrors.IsNotFound(err) {
			return app, err
		}
	}
	app.Message = appMessage(&app, crew.Labels[factoryv1beta1.LabelProblem] == problem.Name)
	return app, nil
}

// releasePageURL is the page of tag's release in the repository at repoURL,
// as the Git host serves it at /releases/tag/<tag>; empty without a repository.
func releasePageURL(repoURL, tag string) string {
	if repoURL == "" {
		return ""
	}
	return strings.TrimSuffix(repoURL, "/") + "/releases/tag/" + url.PathEscape(tag)
}

// appMessage says in one sentence how an app's releases go.
func appMessage(app *factoryv1beta1.ProblemApp, problemsCrew bool) string {
	if app.Releases == releasesOff {
		if !problemsCrew {
			return fmt.Sprintf("Releases are off, and they are for the owner of Crew %s to turn on: the Problem didn't make it.",
				app.Crew)
		}
		return MessageReleasesOff
	}
	release := app.LastRelease
	if release == nil {
		return "Releases are on: the next one follows once the issues of its milestone are merged."
	}
	switch {
	case release.Run == "Failed":
		return fmt.Sprintf("Release %s was tagged, but its CI run failed.", release.Tag)
	case release.PublishState == "Failed":
		return fmt.Sprintf("Release %s could not be published to %s; the Crew says why and tries again.",
			release.Tag, app.PublishTo)
	case release.ModuleState == "Invalid" || release.ModuleState == "NotFetchable":
		return fmt.Sprintf("Released %s, but Go can't fetch its module %s; the Crew says why.",
			release.Tag, release.ModulePath)
	case release.PublishState == "Published":
		return fmt.Sprintf("Released %s and published it to %s.", release.Tag, app.PublishTo)
	case release.PublishState != "":
		return fmt.Sprintf("Released %s; publishing it to %s.", release.Tag, app.PublishTo)
	default:
		return fmt.Sprintf("Released %s.", release.Tag)
	}
}

// crewReleaseChanges passes a Crew's creation, deletion, spec changes, the
// release target its Problem marked on it (problemTarget), whether it is held
// at another (its ReleaseTarget condition) and
// changes to its latest release and its next cut: all the Problem's app lines
// read from it.
func crewReleaseChanges() builder.WatchesOption {
	return builder.WithPredicates(predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldCrew, ok1 := e.ObjectOld.(*factoryv1beta1.Crew)
			newCrew, ok2 := e.ObjectNew.(*factoryv1beta1.Crew)
			return !ok1 || !ok2 || oldCrew.Generation != newCrew.Generation ||
				oldCrew.Annotations[factoryv1beta1.AnnotationProblemPublishReleases] !=
					newCrew.Annotations[factoryv1beta1.AnnotationProblemPublishReleases] ||
				releaseTargetHeld(oldCrew) != releaseTargetHeld(newCrew) ||
				!equality.Semantic.DeepEqual(oldCrew.Status.LastRelease, newCrew.Status.LastRelease) ||
				!equality.Semantic.DeepEqual(oldCrew.Status.NextCut, newCrew.Status.NextCut)
		},
	})
}

// releaseTargetHeld reports whether the Crew's ReleaseTarget condition says
// its target differs from its Problem's.
func releaseTargetHeld(crew *factoryv1beta1.Crew) bool {
	return meta.IsStatusConditionFalse(crew.Status.Conditions, factoryv1beta1.ConditionReleaseTarget)
}
