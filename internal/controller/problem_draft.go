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
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	factoryv1beta1 "github.com/JairJosafath/thopus/api/v1beta1"
	"github.com/JairJosafath/thopus/internal/model"
	"github.com/JairJosafath/thopus/internal/modelfacts"
	"github.com/JairJosafath/thopus/internal/ports"
	"github.com/JairJosafath/thopus/internal/scaffold"
	"github.com/JairJosafath/thopus/internal/templatelist"
)

// A template that agents drafted (#814; docs/design.md). A round whose plan names a
// Framework nothing installed has goes through model.NextDraftStep's steps,
// one Plan Task each: an agent drafts, then a sandbox without one proves the
// draft. A proven draft is put on a branch for a person, and only their yes to
// exactly its files has the operator tag and install it.

const (
	eventTemplateWaits     = "TemplateWaits"
	eventTemplateInstalled = "TemplateInstalled"
	// firstTemplateTag is the tag of an accepted draft.
	firstTemplateTag = "v0.1.0"
)

// roundDraft is the drafting of the running or last round, nil when it has none.
func roundDraft(status *factoryv1beta1.ProblemStatus) *factoryv1beta1.ProblemDraft {
	if status.Draft == nil || status.Draft.Round != status.Round {
		return nil
	}
	return status.Draft
}

// roundStep is the step of the round that has a Task of its own running, "" for none.
func roundStep(status *factoryv1beta1.ProblemStatus) string {
	if passes := roundPasses(status); passes != nil && passes.Running != "" {
		return passes.Running
	}
	if draft := roundDraft(status); draft != nil {
		return draft.Running
	}
	return ""
}

// templateAdded reports whether the last round stopped for want of a template
// that is installed since.
func templateAdded(status *factoryv1beta1.ProblemStatus) bool {
	n := len(status.History)
	return status.Draft != nil && status.Draft.State == factoryv1beta1.DraftAccepted &&
		status.Draft.AcceptedRound == status.Round && n > 0 && status.History[n-1].Outcome == model.ReasonPlannerNeedsInput
}

// draftFeedback is what was wrong with the draft the running step goes on from.
func draftFeedback(draft *factoryv1beta1.ProblemDraft) string {
	if n := len(draft.Steps); n > 0 && draft.Steps[n-1].Failed {
		if n == 1 && model.PassStep(draft.Steps[0].Step).Proves() {
			return "" // a listed template's proof, which no draft went before
		}
		return draft.Steps[n-1].Why
	}
	return ""
}

// draftsTemplates reports whether the project has missing templates drafted.
func (r *ProblemReconciler) draftsTemplates(ctx context.Context, namespace string) (bool, error) {
	var project factoryv1beta1.Project
	err := r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: namespace}, &project)
	return project.Spec.TemplateDrafts != factoryv1beta1.TemplateDraftsOff, client.IgnoreNotFound(err)
}

// problemCI is the CI system of the Problem's Git host.
func problemCI(ctx context.Context, c client.Reader, problem *factoryv1beta1.Problem) (model.CI, error) {
	return providerCI(ctx, c, client.ObjectKey{Namespace: problem.Namespace, Name: problem.Spec.GitProviderRef.Name})
}

// providerCI is the CI system of the GitProvider key names.
func providerCI(ctx context.Context, c client.Reader, key client.ObjectKey) (model.CI, error) {
	var provider factoryv1beta1.GitProvider
	if err := c.Get(ctx, key, &provider); err != nil {
		return model.CI{}, err
	}
	return modelfacts.CI(&provider)
}

// installed is all a plan's parts can be made of.
func (r *ProblemReconciler) installed(ctx context.Context, namespace string) (model.Installed, error) {
	var have model.Installed
	var err error
	if have.Catalog, err = installedCatalog(ctx, r.Client, namespace); err != nil {
		return have, err
	}
	if have.Bundles, err = installedBundles(ctx, r.Client, namespace); err != nil {
		return have, err
	}
	environments, err := projectEnvironments(ctx, r.Client, namespace)
	for _, e := range environments {
		have.Environments = append(have.Environments, e.Name)
	}
	return have, err
}

// recordParts reports on each part of a round's plan: what exists, what is
// missing, and what would have to be made.
func (r *ProblemReconciler) recordParts(ctx context.Context, problem *factoryv1beta1.Problem, plan model.Plan) error {
	domains := plan.Domains
	if len(domains) == 0 {
		domains = modelfacts.DomainNames(problem)
	}
	parts := model.PartsOf(plan.Objects, domains)
	if plan.NeedsTemplate != nil {
		parts = plan.NeedsTemplate.Parts
	}
	if len(parts) == 0 {
		return nil
	}
	have, err := r.installed(ctx, problem.Namespace)
	if err != nil {
		return err
	}
	problem.Status.Parts = nil
	for _, report := range model.ReportParts(parts, have) {
		part := factoryv1beta1.ProblemPart{Name: model.Clip(report.Part, 63), Type: report.Type}
		for _, n := range report.Needs {
			part.Needs = append(part.Needs, factoryv1beta1.ProblemPartNeed{For: n.For, Status: string(n.Status), What: n.What, Make: n.Make})
		}
		problem.Status.Parts = append(problem.Status.Parts, part)
	}
	return nil
}

// refuseNeed says why nothing can be drafted for what a plan says it lacks. A
// project that drafts nothing takes the plan as the question it also is.
func (r *ProblemReconciler) refuseNeed(ctx context.Context, problem *factoryv1beta1.Problem, plan model.Plan) (string, error) {
	drafts, err := r.draftsTemplates(ctx, problem.Namespace)
	if err != nil || !drafts {
		return "", err
	}
	have, err := r.installed(ctx, problem.Namespace)
	if err != nil {
		return "", err
	}
	wrong := model.CheckTemplateNeed(*plan.NeedsTemplate, have)
	if len(plan.Context) > 0 {
		wrong = append(wrong, model.PlanNeedsTemplateFile+": leave "+model.PlanContextDir+"/ out: the round plans again once the Framework is there")
	}
	return strings.Join(wrong, "\n"), nil
}

// stopOrDraft ends a round whose plan needs input with its question, unless
// what it lacks is a Framework that is drafted first.
func (r *ProblemReconciler) stopOrDraft(ctx context.Context, problem, orig *factoryv1beta1.Problem, task *factoryv1beta1.Task,
	plan model.Plan) error {
	if plan.NeedsTemplate != nil {
		if going, err := r.draftOrAsk(ctx, problem, orig, &plan); err != nil || going {
			return err
		}
	}
	r.plannerNeedsInput(ctx, problem, task, plan)
	return nil
}

// draftOrAsk decides what a round does that lacks a Framework. It has one
// drafted, and going is true; or it ends the round with a question, and plan
// says why there is no template.
func (r *ProblemReconciler) draftOrAsk(ctx context.Context, problem, orig *factoryv1beta1.Problem, plan *model.Plan) (
	going bool, err error) {
	status, need := &problem.Status, plan.NeedsTemplate
	drafts, err := r.draftsTemplates(ctx, problem.Namespace)
	if err != nil || !drafts {
		return false, err
	}
	answer := problem.Spec.TemplateAnswer
	switch d := status.Draft; {
	case d == nil:
	case d.Round != status.Round && d.State == factoryv1beta1.DraftUnproven, !draftedFor(d, need.Template.Name):
	case d.State == factoryv1beta1.DraftUnproven:
		plan.NeedsInput += fmt.Sprintf(" A template for it was drafted, and no try was proven: %s", d.Why)
		return false, nil
	case d.State == factoryv1beta1.DraftWaiting:
		plan.NeedsInput += draftWaits(d)
		return false, nil
	case d.State == factoryv1beta1.DraftDeclined && answer != nil && answer.Digest == d.Digest:
		plan.NeedsInput += draftDeclined(d)
		return false, nil
	case d.State == factoryv1beta1.DraftAccepted && d.AcceptedRound == status.Round:
		// Installed while this round planned: the next one starts from it.
		return false, nil
	}
	if problem.Spec.Paused {
		return true, nil // it starts no agent; the drafting waits for the resume
	}
	part, ok := need.Part()
	if !ok {
		return false, fmt.Errorf("the accepted %s names no part", model.PlanNeedsTemplateFile)
	}
	next, _ := model.NextDraftStep(nil)
	draft := &factoryv1beta1.ProblemDraft{Round: status.Round, Framework: need.Template.Name, Part: part.Name, Type: part.Type,
		State: factoryv1beta1.DraftDrafting, Running: string(next), Branch: model.PlanBranch(int(status.Round)),
		Since: &metav1.Time{Time: r.now()}, Listed: turnedDown(status.Draft)}
	shared, ok, err := r.takeShared(ctx, problem, *need, draft)
	if err != nil {
		return false, err
	}
	if ok {
		logf.FromContext(ctx).Info("Took a shared template to prove", "round", status.Round, "template", shared.Listed.Template,
			"framework", shared.Framework, "part", shared.Part)
		return true, r.recordDraft(ctx, problem, orig, shared)
	}
	logf.FromContext(ctx).Info("Started drafting a template", "round", status.Round, "framework", draft.Framework, "part", draft.Part)
	return true, r.recordDraft(ctx, problem, orig, draft)
}

// recordDraft writes what was decided, and only then makes the next step's Task.
func (r *ProblemReconciler) recordDraft(ctx context.Context, problem, orig *factoryv1beta1.Problem, draft *factoryv1beta1.ProblemDraft) error {
	problem.Status.Draft = draft
	if err := r.patchStatusLocked(ctx, problem, orig); err != nil {
		return err
	}
	*orig = *problem.DeepCopy()
	if draft.Running == "" {
		return nil
	}
	return r.ensureRoundTask(ctx, problem, orig)
}

// draftRound takes the next step of the round's drafting once the running one
// is over. going is true while the round waits for it. task is the step's.
func (r *ProblemReconciler) draftRound(ctx context.Context, problem, orig *factoryv1beta1.Problem, task *factoryv1beta1.Task) (
	going bool, err error) {
	draft := roundDraft(&problem.Status)
	if draft == nil || draft.Running == "" {
		return false, nil
	}
	if !isFinal(task.Status.Phase) {
		return true, nil
	}
	draft = draft.DeepCopy()
	step := model.PassStep(draft.Running)
	over := factoryv1beta1.ProblemDraftStep{Step: draft.Running, CostMilliUSD: task.Status.CostMilliUSD,
		RunsWithoutCost: task.Status.RunsWithoutCost, Tokens: task.Status.Tokens.DeepCopy()}
	if task.Status.Phase != factoryv1beta1.TaskMerged {
		over.Failed, over.Why = true, model.Clip(stepFailure(task), 2000)
	} else if step.Drafts() {
		if err := r.acceptDraft(ctx, problem, draft, task.Status.Commit); err != nil {
			return false, err
		}
	}
	if task.Status.Commit != "" {
		// A refused draft is where the next try starts, its proof's output with it.
		draft.Branch = planTaskBranch(task, int(draft.Round))
	}
	if over.Failed && fromList(draft) != nil {
		refuseListed(draft, over.Why)
	}
	draft.Steps = append(draft.Steps, over)
	done := make([]model.DraftStepDone, 0, len(draft.Steps))
	for _, s := range draft.Steps {
		done = append(done, model.DraftStepDone{Step: model.PassStep(s.Step), Failed: s.Failed})
	}
	next, proven := model.NextDraftStep(done)
	if next != "" && problem.Spec.Paused {
		return true, nil // decided again after the resume
	}
	draft.Running = string(next)
	log := logf.FromContext(ctx)
	switch {
	case proven:
		if err := r.publishDraft(ctx, problem, draft, task.Status.Commit); err != nil {
			return false, err
		}
		draft.State, draft.Since = factoryv1beta1.DraftWaiting, &metav1.Time{Time: r.now()}
		log.Info("Proved a drafted template", "round", draft.Round, "framework", draft.Framework, "digest", draft.Digest)
	case next == "":
		draft.State, draft.Since = factoryv1beta1.DraftUnproven, &metav1.Time{Time: r.now()}
		draft.Why = model.Clip(over.Why, 1000)
		log.Info("Gave up drafting a template", "round", draft.Round, "framework", draft.Framework, "reason", firstLine(over.Why))
	default:
		log.Info("Took a step of drafting a template", "round", draft.Round, "framework", draft.Framework, "step", next)
	}
	if err := r.recordDraft(ctx, problem, orig, draft); err != nil {
		return false, err
	}
	if proven {
		r.event(problem, corev1.EventTypeNormal, eventTemplateWaits, "Draft",
			fmt.Sprintf("Framework %s is proven, and waits for a person's yes", draft.Framework))
	}
	return next != "", nil
}

// stepFailure is why a step's Task failed: the operator's refusal, or else its run.
func stepFailure(task *factoryv1beta1.Task) string {
	if why := task.Annotations[factoryv1beta1.AnnotationPlanRefusals]; why != "" {
		return why
	}
	if cond := meta.FindStatusCondition(task.Status.Conditions, ConditionSucceeded); cond != nil && cond.Message != "" {
		return cond.Message
	}
	return "the Plan Task failed"
}

// draftedFiles are a draft and its proof/ in the plan of a branch.
func draftedFiles(tree scaffold.Tree) (scaffold.Draft, scaffold.Tree, error) {
	files, ok := tree.Sub(model.PlanDraftDir)
	if !ok {
		return scaffold.Draft{}, nil, fmt.Errorf("there is no draft in %s/", model.PlanDraftDir)
	}
	files, proof := scaffold.SplitProof(files)
	draft, err := scaffold.ReadDraft(files)
	return draft, proof, err
}

// draftNeed is the need a drafting is for, as the operator accepted it: what the
// branch of a step says of it counts for nothing.
func draftNeed(draft *factoryv1beta1.ProblemDraft) model.TemplateNeed {
	return model.TemplateNeed{Template: model.TemplateWanted{Name: draft.Framework, For: draft.Part},
		Parts: []model.Part{{Name: draft.Part, Type: draft.Type, Framework: draft.Framework}}}
}

// refuseDraft says why a step's branch doesn't stand: a draft no Unit could
// start from, or one that isn't proven. The operator works out itself what
// the files say, and takes only from the record how the commands ended,
// which thopus-agent wrote in a sandbox where no agent ran.
func (r *ProblemReconciler) refuseDraft(ctx context.Context, problem *factoryv1beta1.Problem, step model.PassStep, tree scaffold.Tree) (
	string, error) {
	status := roundDraft(&problem.Status)
	if status == nil {
		return "", fmt.Errorf("round %d has no drafting, and a Task for one", problem.Status.Round)
	}
	ci, err := problemCI(ctx, r.Client, problem)
	if err != nil {
		return "", err
	}
	draft, proof, err := draftedFiles(tree)
	if err != nil {
		return err.Error(), nil
	}
	if step.Proves() {
		if draft.Digest() != status.Digest {
			return "the files changed after the operator accepted the draft", nil
		}
		if err := draft.CheckProof(proof, ci); err != nil {
			return "not proven: " + err.Error(), nil
		}
		return "", nil
	}
	if len(proof) > 0 {
		return fmt.Sprintf("the draft has a %s/ folder, which only the prover writes", scaffold.ProofDir), nil
	}
	if err := draft.CheckRender(ci); err != nil {
		return err.Error(), nil
	}
	return r.refuseEntries(ctx, problem, status, draft)
}

// draftSource is where the entries of a template are installed from: the
// commit the list proved, or the repository a draft gets, at no commit yet.
func (r *ProblemReconciler) draftSource(ctx context.Context, problem *factoryv1beta1.Problem, status *factoryv1beta1.ProblemDraft) (
	factoryv1beta1.TemplateSource, error) {
	if listed := fromList(status); listed != nil {
		return factoryv1beta1.TemplateSource{URL: listed.Repository, Ref: listed.Commit, Path: listed.Path}, nil
	}
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return factoryv1beta1.TemplateSource{}, err
	}
	return factoryv1beta1.TemplateSource{URL: provider.Repository(model.TemplateRepository(status.Framework)).CloneURL,
		Ref: strings.Repeat("0", 40)}, nil
}

// refuseEntries says why the catalog wouldn't take a draft's entries, asking
// the API server without making them.
func (r *ProblemReconciler) refuseEntries(ctx context.Context, problem *factoryv1beta1.Problem, status *factoryv1beta1.ProblemDraft,
	draft scaffold.Draft) (string, error) {
	source, err := r.draftSource(ctx, problem, status)
	if err != nil {
		return "", err
	}
	framework, standard, err := templatelist.DraftEntries(draft, draftNeed(status), source, problem.Namespace)
	if err != nil {
		return err.Error(), nil
	}
	for _, e := range []templatelist.Entry{framework, standard} {
		err := r.Create(ctx, e.Object.(client.Object), client.DryRunAll)
		switch {
		case apierrors.IsAlreadyExists(err):
			return fmt.Sprintf("%s: %s is installed already; give it another name", scaffold.CatalogFile, e.Name()), nil
		case apierrors.IsInvalid(err), apierrors.IsBadRequest(err):
			return fmt.Sprintf("%s: %s", scaffold.CatalogFile, err), nil
		case err != nil:
			return "", err
		}
	}
	return "", nil
}

// acceptDraft keeps which files the operator accepted from a draft step, and
// what they bring.
func (r *ProblemReconciler) acceptDraft(ctx context.Context, problem *factoryv1beta1.Problem, status *factoryv1beta1.ProblemDraft,
	commit string) error {
	tree, ok, err := r.readPlan(ctx, problem, model.PassBranch(int(status.Round), model.PassStep(status.Running)), commit)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("the branch of %s moved past the accepted draft %s", status.Running, commit)
	}
	draft, _, err := draftedFiles(tree)
	if err != nil {
		return err
	}
	ci, err := problemCI(ctx, r.Client, problem)
	if err != nil {
		return err
	}
	return describeDraft(status, draft, ci)
}

// describeDraft records which files a draft is and what they bring.
func describeDraft(status *factoryv1beta1.ProblemDraft, draft scaffold.Draft, ci model.CI) error {
	checks, err := draft.PersonChecks(ci)
	if err != nil {
		return err
	}
	status.Digest = draft.Digest()
	status.Guides = model.ClipList(scaffold.AgentGuides(draft.Layers()), 20, 255)
	status.ForAPerson = nil
	for _, c := range checks[:min(len(checks), 20)] {
		status.ForAPerson = append(status.ForAPerson, factoryv1beta1.ProblemDraftCheck{Needs: model.Clip(c.Needs, 20), What: model.Clip(c.What, 300)})
	}
	return nil
}

// publishDraft puts the proven draft of commit, its proof and the review on a
// branch of the Problem's repository, for a person to read.
func (r *ProblemReconciler) publishDraft(ctx context.Context, problem *factoryv1beta1.Problem, status *factoryv1beta1.ProblemDraft,
	commit string) error {
	tree, ok, err := r.readPlan(ctx, problem, status.Branch, commit)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("branch %s moved past the proven draft %s", status.Branch, commit)
	}
	draft, _, err := draftedFiles(tree)
	if err != nil {
		return err
	}
	source, err := r.draftSource(ctx, problem, status)
	if err != nil {
		return err
	}
	ci, err := problemCI(ctx, r.Client, problem)
	if err != nil {
		return err
	}
	framework, standard, err := templatelist.DraftEntries(draft, draftNeed(status), source, problem.Namespace)
	if err != nil {
		return err
	}
	status.Entries = []string{framework.Name(), standard.Name()}
	checks, err := draft.PersonChecks(ci)
	if err != nil {
		return err
	}
	var origin *templatelist.Origin
	if listed := fromList(status); listed != nil {
		origin = &templatelist.Origin{Template: listed.Template, List: listed.List, Repository: listed.Repository,
			Path: listed.Path, Commit: listed.Commit}
	}
	review, err := templatelist.DraftReview(draft, []templatelist.Entry{framework, standard}, checks, origin)
	if err != nil {
		return err
	}
	out := scaffold.Tree{model.PlanDraftReviewFile: {Data: []byte(review)}}
	for p, f := range tree {
		if strings.HasPrefix(p, model.PlanDraftDir+"/") || p == model.PlanNeedsTemplateFile {
			out[p] = f
		}
	}
	branch := model.PassBranch(int(status.Round), "template")
	status.Commit, err = r.pushPlanBranch(ctx, problem, branch, out,
		fmt.Sprintf("Template %s, for a person to read\n", status.Framework))
	status.Branch = branch
	return err
}

// pushPlanBranch pushes a branch of the Problem's repository whose plan/ is out
// and nothing else.
func (r *ProblemReconciler) pushPlanBranch(ctx context.Context, problem *factoryv1beta1.Problem, branch string, out scaffold.Tree,
	message string) (string, error) {
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return "", err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	repo := provider.Repository(problemRepository(problem))
	main, head, err := provider.ReadFiles(gitCtx, repo, ports.DefaultBranch, []string{model.PlanDir + "/"})
	if err != nil {
		return "", err
	}
	var removes []string
	for _, p := range main.Paths() {
		if _, ok := out[p]; !ok {
			removes = append(removes, p)
		}
	}
	return provider.PushBranch(gitCtx, repo, head, branch, out, removes, message, problemAuthor())
}

// waitingTemplate is the status.needsYou item of a proven draft.
func waitingTemplate(problem *factoryv1beta1.Problem) []model.NeedsYou {
	d := problem.Status.Draft
	if d == nil || d.State != factoryv1beta1.DraftWaiting {
		return nil
	}
	t := model.WaitingTemplate{Namespace: problem.Namespace, Problem: problem.Name, Framework: d.Framework, Part: d.Part,
		Guides: d.Guides, Checks: len(d.ForAPerson), Repository: problem.Status.RepositoryURL, Branch: d.Branch, Commit: d.Commit,
		Digest: d.Digest}
	if d.Since != nil {
		t.Since = d.Since.Time
	}
	if listed := fromList(d); listed != nil {
		t.Listed, t.List = listed.Template, listed.List
	}
	return []model.NeedsYou{model.TemplateNeedsYou(t)}
}

// draftWaits is what a round's question says of a proven draft that nobody answered.
func draftWaits(d *factoryv1beta1.ProblemDraft) string {
	return fmt.Sprintf(" Framework %s %s and proven, and waits for your yes: see needsYou.", d.Framework, cameFrom(d))
}

// draftDeclined is what it says after a no.
func draftDeclined(d *factoryv1beta1.ProblemDraft) string {
	return fmt.Sprintf(" You said no to the template %s that %s: "+
		"say yes after all on the app's page, or say here what to build it with instead.", d.Framework, cameFrom(d))
}

// askAfterNo changes the open question of the round that waited for the answer:
// it says that the draft got a no, and no longer that it waits for a yes (#994).
func askAfterNo(problem *factoryv1beta1.Problem, d *factoryv1beta1.ProblemDraft) {
	status := &problem.Status
	after := func(question string) string {
		return model.Clip(strings.Replace(question, draftWaits(d), draftDeclined(d), 1), 1000)
	}
	if roundOver(status) {
		last := &status.History[len(status.History)-1]
		last.NeedsInput = after(last.NeedsInput)
	}
	cond := meta.FindStatusCondition(status.Conditions, factoryv1beta1.ConditionNeedsInput)
	if cond != nil && cond.Status == metav1.ConditionTrue && cond.Reason == model.ReasonPlannerNeedsInput {
		setCondition(&status.Conditions, problem.Generation, factoryv1beta1.ConditionNeedsInput, metav1.ConditionTrue,
			model.ReasonPlannerNeedsInput, after(cond.Message))
	}
}

// takeTemplateAnswer does what a person answered about the drafted template, once
// its proof held. That it was a person the admission policy sees to
// (config/policy/template_answer_policy.yaml).
func (r *ProblemReconciler) takeTemplateAnswer(ctx context.Context, problem *factoryv1beta1.Problem) error {
	status, answer := &problem.Status, problem.Spec.TemplateAnswer
	d := status.Draft
	if d == nil || answer == nil || answer.Digest != d.Digest ||
		d.State != factoryv1beta1.DraftWaiting && d.State != factoryv1beta1.DraftDeclined {
		return nil
	}
	if answer.Answer != factoryv1beta1.TemplateYes {
		if d.State == factoryv1beta1.DraftWaiting {
			d.State, d.Since, d.Why = factoryv1beta1.DraftDeclined, &metav1.Time{Time: r.now()}, ""
			askAfterNo(problem, d)
			logf.FromContext(ctx).Info("A person declined the drafted template", "framework", d.Framework)
		}
		return nil
	}
	repo, ref, err := r.installDraft(ctx, problem, d)
	if err != nil {
		d.Why = model.Clip("The template you said yes to isn't installed yet: "+err.Error(), 1000)
		return err
	}
	d.State, d.Since, d.Why = factoryv1beta1.DraftAccepted, &metav1.Time{Time: r.now()}, ""
	d.Repository, d.Ref, d.AcceptedRound = repo, ref, status.Round
	logf.FromContext(ctx).Info("Installed the accepted template", "framework", d.Framework, "repository", repo, "tag", ref)
	r.eventAfterStatusWrite(ctx, problem, corev1.EventTypeNormal, eventTemplateInstalled, "Install",
		fmt.Sprintf("Installed %s from %s at %s", strings.Join(d.Entries, " and "), repo, ref))
	return nil
}

// installDraft gives an accepted draft a repository of its own and a tag, and
// adds its two catalog entries at the tagged commit. A listed template keeps
// its author's repository, as after thopus templates add: its entries are at
// the commit the list proved. It returns that repository and tag. Each step
// may have been taken before a restart. Nothing that is there already is changed.
func (r *ProblemReconciler) installDraft(ctx context.Context, problem *factoryv1beta1.Problem, status *factoryv1beta1.ProblemDraft) (
	repository, ref string, err error) {
	tree, ok, err := r.readPlan(ctx, problem, status.Branch, status.Commit)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", fmt.Errorf("branch %s isn't at commit %s any more", status.Branch, status.Commit)
	}
	draft, proof, err := draftedFiles(tree)
	if err != nil {
		return "", "", fmt.Errorf("branch %s: %w", status.Branch, err)
	}
	ci, err := problemCI(ctx, r.Client, problem)
	if err != nil {
		return "", "", err
	}
	// Whoever may push to the branch can't change what a person said yes to.
	if draft.Digest() != status.Digest {
		return "", "", fmt.Errorf("branch %s has other files than you said yes to", status.Branch)
	}
	if err := draft.CheckProof(proof, ci); err != nil {
		return "", "", fmt.Errorf("branch %s: %w", status.Branch, err)
	}
	source, err := r.draftSource(ctx, problem, status)
	if err != nil {
		return "", "", err
	}
	// Refused before a repository is made for them.
	framework, err := r.addEntries(ctx, problem, status, draft, source, false)
	if err != nil {
		return "", "", err
	}
	if listed := fromList(status); listed != nil {
		_, ref, _ := strings.Cut(listed.Template, "@")
		_, err := r.addEntries(ctx, problem, status, draft, source, true)
		return listed.Repository, ref, err
	}
	provider, err := r.problemGit(ctx, problem)
	if err != nil {
		return "", "", err
	}
	name := model.TemplateRepository(status.Framework)
	if err := r.Get(ctx, client.ObjectKey{Namespace: problem.Namespace, Name: name}, &factoryv1beta1.Unit{}); err == nil {
		return "", "", fmt.Errorf("the repository %s is that of the Unit of this name", name)
	} else if !apierrors.IsNotFound(err) {
		return "", "", err
	}
	share, err := r.sharePage(ctx, problem, status, framework, provider.Repository(name))
	if err != nil {
		return "", "", err
	}
	gitCtx, cancel := context.WithTimeout(ctx, r.gitTimeout())
	defer cancel()
	repo, commit, err := keepTemplate(gitCtx, provider, name, status, draft, proof, share)
	if err != nil {
		return "", "", err
	}
	source.Ref = commit
	_, err = r.addEntries(ctx, problem, status, draft, source, true)
	return repo.WebURL, firstTemplateTag, err
}

// keepTemplate pushes the draft with its proof as the first commit of a
// repository only the operator pushes to, and tags it. share is the page on how
// to share it, "" for none.
func keepTemplate(ctx context.Context, provider ports.GitHost, name string, status *factoryv1beta1.ProblemDraft,
	draft scaffold.Draft, proof scaffold.Tree, share string) (repo ports.Repository, commit string, err error) {
	repo, err = provider.EnsureRepository(ctx, name, "Template "+status.Framework+", drafted by agents and accepted by a person")
	if err != nil {
		return repo, "", err
	}
	folders := []string{draft.Framework.Name + "/", draft.Standard.Name + "/"}
	want, paths := scaffold.Tree{}, slices.Clone(folders)
	for p, f := range draft.Files() {
		want[p] = f
		if !strings.HasPrefix(p, folders[0]) && !strings.HasPrefix(p, folders[1]) {
			paths = append(paths, p)
		}
	}
	have, commit, err := provider.ReadFiles(ctx, repo, ports.DefaultBranch, paths)
	switch {
	case errors.Is(err, ports.ErrBranchNotFound):
		for p, f := range proof {
			want[path.Join(scaffold.ProofDir, p)] = f
		}
		if share != "" {
			want[shareFile] = scaffold.File{Data: []byte(share)}
		}
		if commit, err = provider.PushInitialCommit(ctx, repo, want, fmt.Sprintf("Template %s %s\n", status.Framework, firstTemplateTag),
			problemAuthor()); err != nil {
			return repo, "", err
		}
	case err != nil:
		return repo, "", err
	case scaffold.TreeDigest(have) != status.Digest:
		return repo, "", fmt.Errorf("the repository %s holds something else: rename or delete it", repo.WebURL)
	}
	if err := provider.ProtectBranch(ctx, repo, ports.DefaultBranch, ports.BranchRule{OperatorPushes: true}); err != nil {
		return repo, "", err
	}
	if err := provider.ProtectTags(ctx, repo, "v*"); err != nil {
		return repo, "", err
	}
	switch at, err := provider.GetTag(ctx, repo, firstTemplateTag); {
	case err != nil:
		return repo, "", err
	case at == "":
		return repo, commit, provider.CreateTag(ctx, repo, firstTemplateTag, commit, "Accepted by a person: "+status.Digest)
	case at != commit:
		return repo, "", fmt.Errorf("the repository %s has the tag %s on another commit", repo.WebURL, firstTemplateTag)
	}
	return repo, commit, nil
}

// addEntries makes the draft's catalog entries, or with make false only says
// whether one of another's is in the way. It returns the Framework's.
func (r *ProblemReconciler) addEntries(ctx context.Context, problem *factoryv1beta1.Problem, status *factoryv1beta1.ProblemDraft,
	draft scaffold.Draft, source factoryv1beta1.TemplateSource, create bool) (templatelist.Entry, error) {
	framework, standard, err := templatelist.DraftEntries(draft, draftNeed(status), source, problem.Namespace)
	if err != nil {
		return framework, err
	}
	forRound := fmt.Sprintf("%s/%d", problem.Name, status.Round)
	// The Standard first: a Framework without one could start a Unit with no check.
	for _, e := range []templatelist.Entry{standard, framework} {
		obj := e.Object.(client.Object)
		annotations := obj.GetAnnotations()
		if annotations == nil {
			annotations = map[string]string{}
		}
		annotations[factoryv1beta1.AnnotationDraftedFor] = forRound
		if listed := fromList(status); listed != nil {
			annotations[factoryv1beta1.AnnotationSharedTemplate] = listed.Template
			annotations[factoryv1beta1.AnnotationSharedList] = listed.List
		}
		obj.SetAnnotations(annotations)
		have := obj.DeepCopyObject().(client.Object)
		err := r.APIReader.Get(ctx, client.ObjectKeyFromObject(obj), have)
		switch {
		case err == nil && have.GetAnnotations()[factoryv1beta1.AnnotationDraftedFor] == forRound:
			continue
		case err == nil:
			return framework, fmt.Errorf("the project has another %s: rename or delete it", e.Name())
		case !apierrors.IsNotFound(err):
			return framework, err
		}
		if !create {
			continue
		}
		if err := r.Create(ctx, obj); err != nil {
			return framework, err
		}
	}
	return framework, nil
}

// addDrafting adds what a round's drafting cost and used to its entry in the history.
func addDrafting(entry *factoryv1beta1.ProblemRound, draft *factoryv1beta1.ProblemDraft) {
	for _, s := range draft.Steps {
		entry.CostMilliUSD += s.CostMilliUSD
		entry.RunsWithoutCost += s.RunsWithoutCost
		if s.Tokens != nil {
			entry.Tokens = addTokens(entry.Tokens, model.TokenUsage(*s.Tokens))
		}
	}
}
