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
	"maps"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
	"github.com/JairJosafath/thopus/internal/templatelist"
)

// Before a round has a template drafted, the operator looks for one on the
// project's list of shared templates (#816; docs/design.md, "Shared
// templates"). One that fits is put where a draft would be, and from there on it
// is one: proven in a sandbox without an agent, and installed after a person's
// yes. The operator reads the list and the template, so no agent gets a reach
// for it, and no agent is given what a stranger wrote before a person read it.

const (
	// sharedBranch is the step a listed template's branch is named after.
	sharedBranch model.PassStep = "shared"
	// maxSharedLooks is how many listed templates a round fetches at most.
	maxSharedLooks = 3
	// shareFile is the page beside an accepted draft's proof that says how a
	// person shares it.
	shareFile = scaffold.ProofDir + "/SHARE.md"
)

// fromList is the listed template a drafting is of, nil when an agent drafts it.
func fromList(draft *factoryv1beta1.ProblemDraft) *factoryv1beta1.ProblemDraftListed {
	if draft == nil || draft.Listed == nil || draft.Listed.Refused != "" {
		return nil
	}
	return draft.Listed
}

// draftedFor reports whether a drafting is for the Framework a plan names. A
// listed template has a name of its own, which a later plan may use.
func draftedFor(draft *factoryv1beta1.ProblemDraft, framework string) bool {
	listed := fromList(draft)
	return draft.Framework == framework || listed != nil && listed.Wanted == framework
}

// cameFrom says of a drafting where its template is from.
func cameFrom(draft *factoryv1beta1.ProblemDraft) string {
	if listed := fromList(draft); listed != nil {
		return "is from the shared template " + listed.Template
	}
	return "was drafted for it"
}

// turnedDown is the listed template that isn't to be taken again after draft.
func turnedDown(draft *factoryv1beta1.ProblemDraft) *factoryv1beta1.ProblemDraftListed {
	if draft == nil || draft.Listed == nil {
		return nil
	}
	listed := draft.Listed.DeepCopy()
	if listed.Refused == "" {
		if draft.State != factoryv1beta1.DraftDeclined {
			return nil
		}
		listed.Refused = "a person said no to it"
	}
	return listed
}

// refuseListed has an agent draft what a listed template, whose proof failed
// here, was to be. The agent starts from the plan and isn't given that template.
func refuseListed(draft *factoryv1beta1.ProblemDraft, why string) {
	draft.Listed.Refused = model.Clip(why, 1000)
	draft.Framework, draft.Branch = draft.Listed.Wanted, model.PlanBranch(int(draft.Round))
	draft.Digest, draft.Guides, draft.ForAPerson = "", nil, nil
}

// projectList is the list of shared templates the namespace's project reads.
func (r *ProblemReconciler) projectList(ctx context.Context, namespace string) (string, error) {
	var project factoryv1beta1.Project
	err := r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: namespace}, &project)
	return templatelist.ListOf(&project), client.IgnoreNotFound(err)
}

// sharedLooks are the templates on the project's list that fit need, the best
// one first, and the list's address. A list that can't be read has none: the
// round goes on without it.
func (r *ProblemReconciler) sharedLooks(ctx context.Context, namespace string, need model.TemplateNeed) (
	looks []templatelist.Look, address string, err error) {
	address, err = r.projectList(ctx, namespace)
	if err != nil || address == templatelist.None || r.SharedList == nil {
		return nil, address, err
	}
	log := logf.FromContext(ctx)
	if !strings.HasPrefix(address, "https://") {
		// A file is on a person's machine, never one of the operator's own.
		log.Info("Left out the project's list of shared templates, which is no https address")
		return nil, address, nil
	}
	data, err := r.SharedList(ctx, address)
	if err != nil {
		log.Info("Couldn't read the list of shared templates", "reason", err.Error())
		return nil, address, nil
	}
	list, err := templatelist.Parse(data)
	if err != nil {
		log.Info("Couldn't read the list of shared templates", "reason", err.Error())
		return nil, address, nil
	}
	part, _ := need.Part()
	for _, look := range list.For(part.Type, need.Template.Name+" "+need.Template.What) {
		if look.Fits() {
			looks = append(looks, look)
		}
	}
	return looks, address, nil
}

// takeShared starts draft from a listed template, when one fits what the round
// lacks and could be installed: its files are on a branch, and its proof is
// the next step. ok is false when there is none.
func (r *ProblemReconciler) takeShared(ctx context.Context, problem *factoryv1beta1.Problem, need model.TemplateNeed,
	draft *factoryv1beta1.ProblemDraft) (taken *factoryv1beta1.ProblemDraft, ok bool, err error) {
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	looks, address, err := r.sharedLooks(gitCtx, problem.Namespace, need)
	if err != nil {
		return nil, false, err
	}
	log := logf.FromContext(ctx)
	fetched := 0
	for _, look := range looks {
		t, v := look.Template, look.Version
		listed := &factoryv1beta1.ProblemDraftListed{Template: t.Name + "@" + v.Ref, List: address, Repository: t.Repository,
			Path: t.Path, Commit: v.Proof.Commit, Wanted: need.Template.Name}
		if no := draft.Listed; no != nil && no.Template == listed.Template && no.Commit == listed.Commit {
			log.Info("Left out a shared template", "template", listed.Template, "reason", no.Refused)
			continue
		}
		if fetched++; fetched > maxSharedLooks {
			break
		}
		// The commit that was proven, never the version's tag, which can move.
		tree, err := r.Git.FetchTemplate(gitCtx, t.Repository, v.Proof.Commit, t.Path, nil)
		if err != nil {
			log.Info("Left out a shared template", "template", listed.Template, "reason", err.Error())
			continue
		}
		taken, why, err := r.startShared(gitCtx, problem, draft, listed, tree)
		if err != nil {
			return nil, false, err
		}
		if why != "" {
			log.Info("Left out a shared template", "template", listed.Template, "reason", why)
			continue
		}
		return taken, true, nil
	}
	return nil, false, nil
}

// startShared puts a listed template on a branch as the draft of the round. why is
// why it can't be one: no Unit could start from it, or the project has
// something of its name.
func (r *ProblemReconciler) startShared(ctx context.Context, problem *factoryv1beta1.Problem, start *factoryv1beta1.ProblemDraft,
	listed *factoryv1beta1.ProblemDraftListed, tree scaffold.Tree) (taken *factoryv1beta1.ProblemDraft, why string, err error) {
	files, framework, err := templatelist.ListedDraft(tree)
	if err != nil {
		return nil, err.Error(), nil
	}
	ci, err := problemCI(ctx, r.Client, problem)
	if err != nil {
		return nil, "", err
	}
	if err := files.CheckRender(ci); err != nil {
		return nil, err.Error(), nil
	}
	taken = start.DeepCopy()
	taken.Framework, taken.Listed, taken.Running = framework, listed, string(model.ProveStep(1))
	if why, err = r.refuseEntries(ctx, problem, taken, files); err != nil || why != "" {
		return nil, why, err
	}
	if err := describeDraft(taken, files, ci); err != nil {
		return nil, "", err
	}
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return nil, "", err
	}
	plan, _, err := provider.ReadFiles(ctx, provider.Repository(model.ProblemRepository(problem.Name)), start.Branch,
		[]string{model.PlanDir + "/"})
	if err != nil {
		return nil, "", err
	}
	out := maps.Clone(plan)
	for p, f := range files.Files() {
		out[model.PlanDraftDir+"/"+p] = f
	}
	taken.Branch = model.PassBranch(int(start.Round), sharedBranch)
	_, err = r.pushPlanBranch(ctx, problem, taken.Branch, out, fmt.Sprintf("Shared template %s, to be proven\n", listed.Template))
	return taken, "", err
}

// sharePage is what a person does to share an accepted draft, or "" when there
// is nothing to say: the project reads no list, or has it from one.
func (r *ProblemReconciler) sharePage(ctx context.Context, problem *factoryv1beta1.Problem, draft *factoryv1beta1.ProblemDraft,
	framework templatelist.Entry, repository ports.Repository) (string, error) {
	if fromList(draft) != nil {
		return "", nil
	}
	list, err := r.projectList(ctx, problem.Namespace)
	if err != nil {
		return "", err
	}
	offer, err := templatelist.DraftOffer(framework, repository.WebURL, firstTemplateTag, list)
	if err != nil {
		return "", err
	}
	page, err := offer.Text()
	if err != nil {
		// A page nobody needs to go on doesn't hold up the install.
		logf.FromContext(ctx).Info("Left out how to share a template", "framework", draft.Framework, "reason", err.Error())
		return "", nil
	}
	return page, nil
}
