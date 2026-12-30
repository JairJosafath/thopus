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
	"time"

	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
)

// reasonBumpFiled is the Event of a filed bump issue.
const reasonBumpFiled = "BumpFiled"

// fileBumps files a bump issue for the Crew's last release in each Unit
// that bundles its Unit and has none yet, once the release's runs have
// built its files and, when the Crew publishes its releases, the release is
// published (model.ReleaseBumpable). Where the release's workflow always makes
// a release (model.ShipsRelease), the bumps also wait until the Git host has it
// (#923), and PackagesPublished says so. A failure is logged and tried again on
// the next poll. It runs after publishPackages, which sets that condition anew.
func (r *CrewReconciler) fileBumps(ctx context.Context, crew *factoryv1beta1.Crew, unit *factoryv1beta1.Unit,
	status *factoryv1beta1.CrewStatus, provider ports.GitHost, repo ports.Repository) {
	release := status.LastRelease
	if release == nil {
		return
	}
	published := release.Publish != nil && release.Publish.State == publishPublished
	if !model.ReleaseBumpable(release.Run, crew.Spec.PublishReleases != nil, published, release.Time.Time, r.now()) {
		return
	}
	log := logf.FromContext(ctx)
	bundlers, err := r.bundlers(ctx, crew.Namespace, crew.Spec.UnitRef.Name)
	if err != nil {
		log.Error(err, "Failed to read the Units that bundle this one")
		return
	}
	filed := make([]string, 0, len(release.Bumps))
	for _, b := range release.Bumps {
		filed = append(filed, b.Unit)
	}
	toBump := model.BundlersToBump(release.Time.Time, bundlers, filed)
	if len(toBump) == 0 {
		return
	}
	if model.ShipsRelease(unit.Spec.Adopt, unit.Status.ScaffoldedFrom) {
		gitCtx, cancel := context.WithTimeout(ctx, time.Minute)
		made, err := provider.GetRelease(gitCtx, repo, repo.ReleaseTag(release.Tag))
		cancel()
		if err != nil {
			log.Error(err, "Failed to read the release its bumps wait for", "tag", release.Tag)
			return
		}
		if made == nil {
			r.noteBumpsHeld(ctx, crew, status, model.BumpsHeldNote(release.Tag, toBump))
			return
		}
	}
	for _, b := range toBump {
		bump := model.Bump{Bundled: crew.Spec.UnitRef.Name, Tag: release.Tag, Commit: release.Commit,
			TagURL: repo.WebURL + "/src/tag/" + release.Tag, Bundler: b}
		issue, isNew, err := r.fileBump(ctx, crew.Namespace, bump)
		if err != nil {
			log.Error(err, "Failed to file a bump issue", "bundler", b.Unit, "tag", release.Tag)
			continue
		}
		release.Bumps = append(release.Bumps, factoryv1beta1.CrewReleaseBump{Unit: b.Unit, IssueURL: issue.URL})
		if isNew {
			log.Info("Filed a bump issue", "bundler", b.Unit, "tag", release.Tag, "issue", issue.URL)
			if r.Recorder != nil {
				r.Recorder.Eventf(crew, nil, corev1.EventTypeNormal, reasonBumpFiled, "FileBump",
					"Filed %s to bump %s to %s in %s", issue.URL, bump.Bundled, release.Tag, b.Unit)
			}
		}
	}
}

// noteBumpsHeld adds note, that bumps wait for the release, to the message of
// PackagesPublished, which says why there is no release, and logs it once.
func (r *CrewReconciler) noteBumpsHeld(ctx context.Context, crew *factoryv1beta1.Crew,
	status *factoryv1beta1.CrewStatus, note string) {
	cond := apimeta.FindStatusCondition(status.Conditions, ConditionPackagesPublished)
	if cond == nil {
		return
	}
	// publishPackages leaves the last poll's message where the cached Crew
	// predates a newer release.
	message := strings.TrimSuffix(cond.Message, note) + note
	// The Crew as read says whether an earlier poll logged it already.
	if read := apimeta.FindStatusCondition(crew.Status.Conditions, ConditionPackagesPublished); read == nil ||
		read.Message != message {
		logf.FromContext(ctx).Info("Release bumps wait for the release", "tag", status.LastRelease.Tag,
			"message", message)
	}
	setCondition(&status.Conditions, crew.Generation, ConditionPackagesPublished, cond.Status, cond.Reason, message)
}

// bundlers are the Units that bundle the named one: their spec.uses names
// it with bundles set.
func (r *CrewReconciler) bundlers(ctx context.Context, ns, name string) ([]model.Bundler, error) {
	var users factoryv1beta1.UnitList
	if err := r.List(ctx, &users, client.InNamespace(ns), client.MatchingFields{indexUses: name}); err != nil {
		return nil, err
	}
	var out []model.Bundler
	for _, u := range users.Items {
		if !slices.ContainsFunc(u.Spec.Uses, func(use factoryv1beta1.UnitUse) bool {
			return use.Unit == name && use.Bundles
		}) {
			continue
		}
		out = append(out, model.Bundler{Unit: u.Name, Created: u.CreationTimestamp.Time,
			Ready: madeWhereNamed(&u)})
	}
	return out, nil
}

// fileBump returns the open bump issue for the release in the bundler's
// repository, or files it there: labelled kind/bump and status/ready, in the
// bundler's first release that can still take work (releaseTakingWork). isNew
// says it was filed now.
func (r *CrewReconciler) fileBump(ctx context.Context, ns string, bump model.Bump) (ports.Issue, bool, error) {
	var bundler factoryv1beta1.Unit
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: bump.Bundler.Unit}, &bundler); err != nil {
		return ports.Issue{}, false, err
	}
	provider, err := providerFor(ctx, r.Client, r.APIReader, r.Git, ns, bundler.Spec.GitProviderRef.Name)
	if err != nil {
		return ports.Issue{}, false, err
	}
	provider = forUnit(provider, &bundler)
	repo, err := unitRepository(provider, &bundler)
	if err != nil {
		return ports.Issue{}, false, err
	}
	gitCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	l := model.BumpLabel()
	labels := append(issueLabels(),
		ports.Label{Name: l.Name, Color: l.Color, Description: l.Description, Exclusive: l.Exclusive})
	if err := provider.EnsureLabels(gitCtx, repo, labels); err != nil {
		return ports.Issue{}, false, err
	}
	open, err := provider.ListIssues(gitCtx, repo, model.LabelBump)
	if err != nil {
		return ports.Issue{}, false, err
	}
	for _, issue := range open {
		if model.HasBumpMarker(issue.Body, bump.Bundled, bump.Tag) {
			return issue, false, nil
		}
	}
	release, err := releaseTakingWork(gitCtx, provider, repo)
	if err != nil {
		return ports.Issue{}, false, err
	}
	title, body := model.BumpIssue(bump)
	issue, err := provider.CreateIssue(gitCtx, repo, title, body, []string{model.LabelBump, model.LabelReady},
		release)
	return issue, err == nil, err
}

// releaseTakingWork returns the ID of repo's release due first that has no
// prepare issue, open or closed (model.ReleaseTakingWork), or 0 when there is
// none.
func releaseTakingWork(ctx context.Context, provider ports.Issues, repo ports.Repository) (int64, error) {
	milestones, err := provider.ListMilestones(ctx, repo)
	if err != nil {
		return 0, fmt.Errorf("milestones: %w", err)
	}
	releases := make([]model.ReleaseMilestone, 0, len(milestones))
	for _, m := range milestones {
		if !model.IsReleaseTitle(m.Title) || m.Due.IsZero() {
			continue
		}
		issues, err := provider.MilestoneIssues(ctx, repo, m.ID)
		if err != nil {
			return 0, fmt.Errorf("issues of milestone %s: %w", m.Title, err)
		}
		release := model.ReleaseMilestone{Release: model.Release{Title: m.Title, Due: m.Due}, ID: m.ID}
		for _, i := range issues {
			if slices.Contains(i.Labels, model.LabelRelease) {
				release.Prepared = append(release.Prepared, i.Number)
			}
		}
		releases = append(releases, release)
	}
	return model.ReleaseTakingWork(releases), nil
}
